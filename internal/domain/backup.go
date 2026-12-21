package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
)

// BackupSettings are the backup settings kept in the database. They hold no
// secrets: PublicKey is an age public key, which only encrypts.
type BackupSettings struct {
	Enabled     bool
	EveryHours  int // 6, 12 or 24
	AtHour      int // UTC hour of the first run of the day, 0–23
	KeepDaily   int
	KeepWeekly  int
	KeepMonthly int
	// PublicKey is the age recipient ("age1…") backups are encrypted to; ""
	// stores them unencrypted. The private key never reaches the server.
	PublicKey string
	// S3Enabled sends backups to the S3 storage set up in the environment;
	// it matters only when that storage is set up. On by default.
	S3Enabled bool
	// TelegramLabelID sends backup files to every chat, topic and person
	// carrying the label; 0: not to Telegram.
	TelegramLabelID int64
	// TelegramEvery is how often a file goes there: "backup", "day" or "week".
	TelegramEvery string
}

// DefaultBackupSettings apply until an admin saves the settings: daily at
// 03:00 UTC, 7 daily, 4 weekly and 6 monthly copies, no encryption, copies
// to S3 when S3 is set up.
func DefaultBackupSettings() BackupSettings {
	return BackupSettings{Enabled: true, EveryHours: 24, AtHour: 3, KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 6, S3Enabled: true,
		TelegramEvery: BackupEveryDay}
}

// How often backup files go to Telegram.
const (
	BackupEveryBackup = "backup"
	BackupEveryDay    = "day"
	BackupEveryWeek   = "week"
)

// BackupTelegramEvery are the allowed Telegram frequencies.
var BackupTelegramEvery = []string{BackupEveryBackup, BackupEveryDay, BackupEveryWeek}

// TelegramDue says whether a backup taken at now goes to Telegram, given when
// a file last reached it: every backup, or the first of a UTC day or ISO week.
func (s BackupSettings) TelegramDue(last *time.Time, now time.Time) bool {
	if s.TelegramLabelID == 0 {
		return false
	}
	if last == nil {
		return true
	}
	l, n := last.UTC(), now.UTC()
	switch s.TelegramEvery {
	case BackupEveryBackup:
		return true
	case BackupEveryWeek:
		ly, lw := l.ISOWeek()
		ny, nw := n.ISOWeek()
		return ly != ny || lw != nw
	default:
		return l.Format("2006-01-02") != n.Format("2006-01-02")
	}
}

// BackupEveryHours are the allowed frequencies.
var BackupEveryHours = []int{6, 12, 24}

const maxBackupKeep = 100

// Period is the time between scheduled runs.
func (s BackupSettings) Period() time.Duration { return time.Duration(s.EveryHours) * time.Hour }

// LastSlot is the latest scheduled time at or before now.
func (s BackupSettings) LastSlot(now time.Time) time.Time {
	now = now.UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	first := day.Add(time.Duration(s.AtHour%s.EveryHours) * time.Hour)
	if now.Before(first) {
		// Before today's first slot: the last one was yesterday's last.
		return first.Add(-s.Period())
	}
	return first.Add(now.Sub(first).Truncate(s.Period()))
}

// NextSlot is the first scheduled time after now.
func (s BackupSettings) NextSlot(now time.Time) time.Time { return s.LastSlot(now).Add(s.Period()) }

// Due says whether a scheduled run should start now: none was attempted
// since the latest slot. A service that was down at the slot catches up when
// it starts.
func (s BackupSettings) Due(lastAttempt *time.Time, now time.Time) bool {
	if !s.Enabled {
		return false
	}
	return lastAttempt == nil || lastAttempt.Before(s.LastSlot(now))
}

// Backup run triggers and statuses.
const (
	BackupBySchedule = "schedule"
	BackupByAdmin    = "manual"
	BackupByCLI      = "cli"

	BackupRunning = "running"
	BackupOK      = "ok"
	BackupPartial = "partial"
	BackupFailed  = "failed"
)

// BackupDestResult is what happened at one destination.
type BackupDestResult struct {
	Name  string
	OK    bool
	Error string
}

// BackupRun is one backup attempt.
type BackupRun struct {
	ID           int64
	StartedAt    time.Time
	FinishedAt   *time.Time
	Trigger      string
	Status       string
	File         string
	Size         int64
	Encrypted    bool
	Destinations []BackupDestResult
	Error        string
}

// BackupRepo stores the backup settings and runs.
type BackupRepo interface {
	// Settings returns the saved settings, or DefaultBackupSettings.
	Settings(ctx context.Context) (BackupSettings, error)
	SaveSettings(ctx context.Context, s BackupSettings) error
	// StartRun records a run in status "running" and returns its id.
	StartRun(ctx context.Context, r BackupRun) (int64, error)
	// FinishRun stores the outcome of the run with r.ID.
	FinishRun(ctx context.Context, r BackupRun) error
	// Runs lists the newest runs first.
	Runs(ctx context.Context, limit int) ([]BackupRun, error)
	// LastStarted is when the newest run started (any outcome); nil if none.
	LastStarted(ctx context.Context) (*time.Time, error)
	// LastOK is the newest run that wrote a backup (ok or partial); nil if none.
	LastOK(ctx context.Context) (*BackupRun, error)
	// Interrupt marks runs still "running" as failed (the process stopped
	// during them).
	Interrupt(ctx context.Context, at time.Time, msg string) (int, error)
	// LastDestOK is when the newest run that reached the destination with
	// that name started; nil if none.
	LastDestOK(ctx context.Context, name string) (*time.Time, error)
	// CleanRuns deletes runs that started before t.
	CleanRuns(ctx context.Context, before time.Time) (int, error)
	// DocumentEncryption returns the documents' encryption setting; off when never saved.
	DocumentEncryption(ctx context.Context) (DocumentEncryptionSettings, error)
	SaveDocumentEncryption(ctx context.Context, s DocumentEncryptionSettings) error
}

// Backup audit actions and target.
const (
	ActBackupSettingsSaved = "backup.settings_updated"
	ActBackupRequested     = "backup.requested"
	ActBackupFinished      = "backup.finished"
	BackupTarget           = "backup"
)

// BackupRunner runs backups; Trigger asks for a run as soon as possible and
// returns false if one is already queued.
type BackupRunner interface {
	Trigger() bool
}

// BackupS3Info describes the S3 storage set up in the environment, without
// the keys.
type BackupS3Info struct {
	Endpoint string
	Region   string
	Bucket   string
	Prefix   string
}

// BackupS3Tester checks the S3 connection by writing, listing and deleting a
// tiny object.
type BackupS3Tester interface {
	Test(ctx context.Context, at time.Time) error
}

// BackupStatus is what the admin panel shows.
type BackupStatus struct {
	Settings BackupSettings
	// Dir is the local folder (set by the operator, not in the panel).
	Dir string
	// S3 is the S3 storage set up in the environment; nil if none.
	S3 *BackupS3Info
	// TelegramLabel is the label backup files go to (nil: none, or it was
	// deleted) and TelegramPlaces how many chats, topics and people it reaches.
	TelegramLabel  *Label
	TelegramPlaces int
	// DisabledByEnv: BACKUP_DISABLED is set, nothing runs on schedule.
	DisabledByEnv bool
	Runs          []BackupRun
	LastOK        *BackupRun
	Next          *time.Time
	// Stale: backups are on but none was written within two periods.
	Stale bool
	// Partial: the newest finished run wrote the local copy but did not reach
	// every destination.
	Partial bool
	// Documents is how far the property documents' own backups are.
	Documents DocumentBackupStats
	// DocumentEncryption is how the stored files are kept on the volume; nil when the server cannot encrypt them.
	DocumentEncryption *DocumentEncryptionStatus
	// Files is where the stored files are (the server or S3); nil without S3 storage.
	Files *FilePlaceStatus
}

// BackupService manages the backup settings and reports their health.
type BackupService struct {
	R             Repos
	Now           func() time.Time
	Runner        BackupRunner
	Dir           string
	DisabledByEnv bool
	// S3 and S3Tester are set when S3 storage is set up in the environment.
	S3       *BackupS3Info
	S3Tester BackupS3Tester
	// Files counts the places a label reaches; nil: Telegram is not shown.
	Files *BackupFiles
	// Encryption keeps the stored files encrypted on the volume; nil: not available.
	Encryption *DocumentEncryptionService
	// Place keeps the stored files on the server or in S3, as S3Enabled says; nil: always on the server.
	Place *FilePlaceService
}

const backupRunsShown = 20

// Status returns the settings, the recent runs and the health.
func (s *BackupService) Status(ctx context.Context) (BackupStatus, error) {
	st := BackupStatus{Dir: s.Dir, DisabledByEnv: s.DisabledByEnv, S3: s.S3}
	var err error
	if st.Settings, err = s.R.Backups.Settings(ctx); err != nil {
		return st, err
	}
	if st.Runs, err = s.R.Backups.Runs(ctx, backupRunsShown); err != nil {
		return st, err
	}
	if st.LastOK, err = s.R.Backups.LastOK(ctx); err != nil {
		return st, err
	}
	if id := st.Settings.TelegramLabelID; id != 0 {
		l, err := s.R.Labels.Get(ctx, id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return st, err
		}
		if err == nil {
			st.TelegramLabel = &l
			// A label kept for a role or a status (saved before #426) gets no files: it reaches nobody.
			if s.Files != nil && !l.Managed() {
				if st.TelegramPlaces, err = s.Files.Places(ctx, id); err != nil {
					return st, err
				}
			}
		}
	}
	// Every private file is in the one file store (#499): one count.
	if s.R.Files != nil {
		fs, err := s.R.Files.BackupStats(ctx)
		if err != nil {
			return st, err
		}
		st.Documents = fs
	}
	if st.Files, err = s.Place.Status(ctx); err != nil {
		return st, err
	}
	if s.Encryption != nil && s.Encryption.Cipher != nil {
		enc, err := s.Encryption.Status(ctx)
		if err != nil {
			return st, err
		}
		st.DocumentEncryption = &enc
	}
	for _, r := range st.Runs {
		if r.Status != BackupRunning {
			st.Partial = r.Status == BackupPartial
			break
		}
	}
	if st.Settings.Enabled && !s.DisabledByEnv {
		now := s.Now()
		next := st.Settings.NextSlot(now)
		st.Next = &next
		st.Stale = st.LastOK == nil || now.Sub(st.LastOK.StartedAt) > 2*st.Settings.Period()
	}
	return st, nil
}

// SaveSettings validates and stores the settings.
func (s *BackupService) SaveSettings(ctx context.Context, in BackupSettings, a Actor) error {
	in.PublicKey = strings.TrimSpace(in.PublicKey)
	if in.TelegramEvery == "" {
		in.TelegramEvery = BackupEveryDay
	}
	v := validation{}
	if !slices.Contains(BackupEveryHours, in.EveryHours) {
		v.add("everyHours", "invalid")
	}
	if in.AtHour < 0 || in.AtHour > 23 {
		v.add("atHour", "out_of_range")
	}
	if in.KeepDaily < 1 || in.KeepDaily > maxBackupKeep {
		v.add("keepDaily", "out_of_range")
	}
	if in.KeepWeekly < 0 || in.KeepWeekly > maxBackupKeep {
		v.add("keepWeekly", "out_of_range")
	}
	if in.KeepMonthly < 0 || in.KeepMonthly > maxBackupKeep {
		v.add("keepMonthly", "out_of_range")
	}
	if in.PublicKey != "" {
		if _, err := age.ParseX25519Recipient(in.PublicKey); err != nil { //nolint:staticcheck // SA1019: admins hold X25519 keys; post-quantum keys are a separate change
			v.add("publicKey", "invalid")
		}
	}
	if !slices.Contains(BackupTelegramEvery, in.TelegramEvery) {
		v.add("telegramEvery", "invalid")
	}
	if in.TelegramLabelID != 0 {
		if l, err := s.R.Labels.Get(ctx, in.TelegramLabelID); errors.Is(err, ErrNotFound) {
			v.add("telegramLabelId", "not_found")
		} else if err != nil {
			return err
		} else if l.Managed() {
			// Whoever may give the role or change the residency would choose who gets the backups (#426).
			v.add("telegramLabelId", "kept_label")
		}
	}
	if err := v.err(); err != nil {
		return err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.R.Backups.Settings(ctx)
		if err != nil {
			return err
		}
		if err := s.R.Backups.SaveSettings(ctx, in); err != nil {
			return err
		}
		d := map[string]any{"enabled": in.Enabled, "everyHours": in.EveryHours, "atHour": in.AtHour,
			"keepDaily": in.KeepDaily, "keepWeekly": in.KeepWeekly, "keepMonthly": in.KeepMonthly, "s3Enabled": in.S3Enabled,
			"telegramLabelId": in.TelegramLabelID, "telegramEvery": in.TelegramEvery}
		if old.PublicKey != in.PublicKey {
			// The public key is not a secret; the entry shows which key backups now go to.
			d["publicKey"] = in.PublicKey
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActBackupSettingsSaved,
			Target: BackupTarget, Details: a.AuditDetails(d), IP: a.IP})
	})
	if err != nil {
		return err
	}
	// S3 on or off also says where the stored files are kept: they follow in the background.
	return s.Place.Apply(ctx)
}

// RunNow asks for a backup right away. ErrConflict: one is already queued.
func (s *BackupService) RunNow(ctx context.Context, a Actor) error {
	if s.Runner == nil || !s.Runner.Trigger() {
		return ErrConflict
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActBackupRequested,
		Target: BackupTarget, Details: a.AuditDetails(nil), IP: a.IP})
}

// TestS3 checks the S3 connection. ErrNotFound: no S3 storage is set up. The
// returned error otherwise is the storage's answer, for the admin to read.
func (s *BackupService) TestS3(ctx context.Context) error {
	if s.S3Tester == nil {
		return ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return s.S3Tester.Test(ctx, s.Now())
}
