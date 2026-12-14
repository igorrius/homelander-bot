package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Backups implements domain.BackupRepo: settings under the "backup" key and
// the backup_runs table.
type Backups struct{ DB DB }

var _ domain.BackupRepo = Backups{}

type backupJSON struct {
	Enabled     bool   `json:"enabled"`
	EveryHours  int    `json:"everyHours"`
	AtHour      int    `json:"atHour"`
	KeepDaily   int    `json:"keepDaily"`
	KeepWeekly  int    `json:"keepWeekly"`
	KeepMonthly int    `json:"keepMonthly"`
	PublicKey   string `json:"publicKey"`
	S3Enabled   bool   `json:"s3Enabled"`
	// TelegramLabelID and TelegramEvery: files to a label's places.
	TelegramLabelID int64  `json:"telegramLabelId"`
	TelegramEvery   string `json:"telegramEvery"`
}

type destJSON struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Settings returns the saved settings, or the defaults.
func (r Backups) Settings(ctx context.Context) (domain.BackupSettings, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'backup'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return domain.DefaultBackupSettings(), nil
	} else if err != nil {
		return domain.BackupSettings{}, err
	}
	v := backupJSON(domain.DefaultBackupSettings())
	err = json.Unmarshal([]byte(raw), &v)
	return domain.BackupSettings(v), err
}

// SaveSettings writes the settings.
func (r Backups) SaveSettings(ctx context.Context, s domain.BackupSettings) error {
	raw, err := json.Marshal(backupJSON(s))
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('backup', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(now()))
	return err
}

// StartRun records a running run.
func (r Backups) StartRun(ctx context.Context, run domain.BackupRun) (int64, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO backup_runs (started_at, trigger, status) VALUES (?, ?, ?)`,
		fmtTime(run.StartedAt), run.Trigger, domain.BackupRunning)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// FinishRun stores a run's outcome.
func (r Backups) FinishRun(ctx context.Context, run domain.BackupRun) error {
	dests := make([]destJSON, 0, len(run.Destinations))
	for _, d := range run.Destinations {
		dests = append(dests, destJSON(d))
	}
	raw, err := json.Marshal(dests)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `UPDATE backup_runs SET finished_at = ?, status = ?, file = ?, size = ?,
		encrypted = ?, destinations = ?, error = ? WHERE id = ?`,
		fmtTimePtr(run.FinishedAt), run.Status, run.File, run.Size, run.Encrypted, string(raw), run.Error, run.ID)
	return err
}

const backupCols = `id, started_at, finished_at, trigger, status, file, size, encrypted, destinations, error`

func scanBackupRun(s interface{ Scan(...any) error }) (domain.BackupRun, error) {
	var (
		run            domain.BackupRun
		started, dests string
		finished       sql.NullString
	)
	if err := s.Scan(&run.ID, &started, &finished, &run.Trigger, &run.Status, &run.File, &run.Size,
		&run.Encrypted, &dests, &run.Error); err != nil {
		return run, err
	}
	run.StartedAt, run.FinishedAt = parseTime(started), parseTimePtr(finished)
	var list []destJSON
	if err := json.Unmarshal([]byte(dests), &list); err != nil {
		return run, err
	}
	for _, d := range list {
		run.Destinations = append(run.Destinations, domain.BackupDestResult(d))
	}
	return run, nil
}

// Runs lists the newest runs first.
func (r Backups) Runs(ctx context.Context, limit int) ([]domain.BackupRun, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+backupCols+` FROM backup_runs ORDER BY started_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.BackupRun
	for rows.Next() {
		run, err := scanBackupRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// LastStarted is when the newest run started.
func (r Backups) LastStarted(ctx context.Context) (*time.Time, error) {
	var s sql.NullString
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT max(started_at) FROM backup_runs`).Scan(&s); err != nil {
		return nil, err
	}
	return parseTimePtr(s), nil
}

// LastOK is the newest run that wrote a backup (ok, or partial: the local
// copy exists but another destination failed).
func (r Backups) LastOK(ctx context.Context) (*domain.BackupRun, error) {
	run, err := scanBackupRun(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+backupCols+` FROM backup_runs
		WHERE status IN ('ok', 'partial') ORDER BY started_at DESC, id DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// LastDestOK is when the newest run that reached the named destination started.
func (r Backups) LastDestOK(ctx context.Context, name string) (*time.Time, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT started_at FROM backup_runs WHERE EXISTS (
		SELECT 1 FROM json_each(backup_runs.destinations)
		WHERE json_extract(value, '$.name') = ? AND json_extract(value, '$.ok') = 1)
		ORDER BY started_at DESC, id DESC LIMIT 1`, name).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t := parseTime(raw)
	return &t, nil
}

// Interrupt fails the runs left "running".
func (r Backups) Interrupt(ctx context.Context, at time.Time, msg string) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE backup_runs SET status = 'failed', finished_at = ?, error = ?
		WHERE status = 'running'`, fmtTime(at), msg)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// CleanRuns deletes runs that started before t.
func (r Backups) CleanRuns(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM backup_runs WHERE started_at < ?`, fmtTime(before))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

type docCryptJSON struct {
	Enabled bool `json:"enabled"`
}

// DocumentEncryption returns the documents' encryption setting (key "documents.encryption"); off when never saved.
func (r Backups) DocumentEncryption(ctx context.Context) (domain.DocumentEncryptionSettings, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'documents.encryption'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return domain.DocumentEncryptionSettings{}, nil
	} else if err != nil {
		return domain.DocumentEncryptionSettings{}, err
	}
	var v docCryptJSON
	err = json.Unmarshal([]byte(raw), &v)
	return domain.DocumentEncryptionSettings(v), err
}

// SaveDocumentEncryption writes the documents' encryption setting.
func (r Backups) SaveDocumentEncryption(ctx context.Context, s domain.DocumentEncryptionSettings) error {
	raw, err := json.Marshal(docCryptJSON(s))
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('documents.encryption', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(now()))
	return err
}
