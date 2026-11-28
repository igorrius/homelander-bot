package backup

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	checkEvery = time.Minute
	keepRuns   = 90 * 24 * time.Hour
)

// Engine runs backups with the settings stored in the database: on schedule
// (Run) and on request (Trigger, RunOnce). It implements domain.BackupRunner.
type Engine struct {
	DB  *sql.DB
	R   domain.Repos
	Dir string
	Now func() time.Time
	Log *slog.Logger
	// Scheduled false: only requested runs (BACKUP_DISABLED).
	Scheduled bool
	// S3 is where encrypted backups are copied after the local folder; nil
	// when S3 is not set up. The settings' S3Enabled turns it off.
	S3 Destination

	once sync.Once
	wake chan struct{}
	mu   sync.Mutex // one run at a time
}

var _ domain.BackupRunner = (*Engine)(nil)

func (e *Engine) init() { e.once.Do(func() { e.wake = make(chan struct{}, 1) }) }

// Trigger queues a run; false if one is already queued.
func (e *Engine) Trigger() bool {
	e.init()
	select {
	case e.wake <- struct{}{}:
		return true
	default:
		return false
	}
}

// Run takes backups until ctx is done: when a slot is due (checked every
// minute, and right away on start) and when Trigger asks.
func (e *Engine) Run(ctx context.Context) {
	e.init()
	if n, err := e.R.Backups.Interrupt(ctx, e.Now(), "interrupted: the service stopped during the backup, or the database was restored from a backup taken during it"); err != nil {
		e.Log.Warn("backup runs not checked", "err", err)
	} else if n > 0 {
		e.Log.Warn("unfinished backup runs marked failed", "count", n)
	}
	t := time.NewTicker(checkEvery)
	defer t.Stop()
	for {
		if e.Scheduled {
			e.runIfDue(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-e.wake:
			_, _ = e.RunOnce(ctx, domain.BackupByAdmin)
		}
	}
}

func (e *Engine) runIfDue(ctx context.Context) {
	s, err := e.R.Backups.Settings(ctx)
	if err != nil {
		e.Log.Warn("backup settings not read", "err", err)
		return
	}
	last, err := e.R.Backups.LastStarted(ctx)
	if err != nil {
		e.Log.Warn("backup runs not read", "err", err)
		return
	}
	if s.Due(last, e.Now()) {
		_, _ = e.RunOnce(ctx, domain.BackupBySchedule)
	}
}

// RunOnce takes one backup now with the stored settings, records the run,
// prunes old backups and old run records, and returns the run. The error is
// the run's failure, already logged and recorded.
func (e *Engine) RunOnce(ctx context.Context, trigger string) (domain.BackupRun, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	run := domain.BackupRun{StartedAt: e.Now(), Trigger: trigger, Status: domain.BackupRunning}
	s, err := e.R.Backups.Settings(ctx)
	if err == nil {
		run.ID, err = e.R.Backups.StartRun(ctx, run)
	}
	if err != nil {
		e.Log.Error("database backup not started", "err", err)
		return run, err
	}

	f, err := Write(ctx, e.DB, e.Dir, run.StartedAt, s.PublicKey)
	finished := e.Now()
	run.FinishedAt = &finished
	if err != nil {
		run.Status, run.Error = domain.BackupFailed, err.Error()
		run.Destinations = []domain.BackupDestResult{{Name: "local", Error: err.Error()}}
		e.Log.Error("database backup failed", "trigger", trigger, "err", err)
	} else {
		run.Status, run.File, run.Encrypted = domain.BackupOK, f.Name, f.Encrypted
		if fi, err := os.Stat(f.Path); err == nil {
			run.Size = fi.Size()
		}
		run.Destinations = []domain.BackupDestResult{{Name: "local", OK: true}}
		e.Log.Info("database backup written", "trigger", trigger, "file", f.Name, "bytes", run.Size,
			"encrypted", f.Encrypted, "took", finished.Sub(run.StartedAt).String())
		if n, err := Prune(e.Dir, s.KeepDaily, s.KeepWeekly, s.KeepMonthly); err != nil {
			e.Log.Warn("old database backups not removed", "err", err)
		} else if n > 0 {
			e.Log.Info("old database backups removed", "count", n)
		}
		if e.S3 != nil && s.S3Enabled {
			res := e.copyTo(ctx, e.S3, f, s)
			run.Destinations = append(run.Destinations, res)
			if !res.OK {
				run.Status, run.Error = domain.BackupPartial, res.Name+": "+res.Error
			}
			finished = e.Now()
			run.FinishedAt = &finished
		}
	}
	// Record the outcome even if ctx was cancelled during the run.
	rctx := context.WithoutCancel(ctx)
	if ferr := e.R.Backups.FinishRun(rctx, run); ferr != nil {
		e.Log.Error("backup run not recorded", "err", ferr)
	}
	details := map[string]any{"status": run.Status, "trigger": trigger, "file": run.File, "size": run.Size, "encrypted": run.Encrypted}
	if run.Error != "" {
		details["error"] = run.Error
	}
	if aerr := e.R.Audit.Add(rctx, domain.AuditEntry{At: finished, Action: domain.ActBackupFinished,
		Target: domain.BackupTarget, Details: details}); aerr != nil {
		e.Log.Warn("backup not audited", "err", aerr)
	}
	if _, cerr := e.R.Backups.CleanRuns(rctx, finished.Add(-keepRuns)); cerr != nil {
		e.Log.Warn("old backup runs not removed", "err", cerr)
	}
	return run, err
}

// errNotEncrypted: a copy that leaves the server must be encrypted.
var errNotEncrypted = errors.New("not sent: backups are not encrypted; set an encryption key first")

// copyTo copies the finished backup f to d and prunes d with the same history
// rules as the local folder. Only encrypted backups leave the server.
func (e *Engine) copyTo(ctx context.Context, d Destination, f File, s domain.BackupSettings) domain.BackupDestResult {
	res := domain.BackupDestResult{Name: d.Name()}
	if !f.Encrypted {
		res.Error = errNotEncrypted.Error()
		e.Log.Warn("database backup not copied", "to", d.Name(), "err", errNotEncrypted)
		return res
	}
	if err := d.Put(ctx, f); err != nil {
		res.Error = err.Error()
		e.Log.Error("database backup not copied", "to", d.Name(), "file", f.Name, "err", err)
		return res
	}
	res.OK = true
	e.Log.Info("database backup copied", "to", d.Name(), "file", f.Name)
	if n, err := PruneAt(ctx, d, s.KeepDaily, s.KeepWeekly, s.KeepMonthly); err != nil {
		e.Log.Warn("old database backups not removed", "at", d.Name(), "err", err)
	} else if n > 0 {
		e.Log.Info("old database backups removed", "at", d.Name(), "count", n)
	}
	return res
}
