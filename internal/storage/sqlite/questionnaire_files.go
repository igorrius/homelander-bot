package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// QuestionnaireFiles implements domain.QFileRepo.
type QuestionnaireFiles struct{ DB DB }

var _ domain.QFileRepo = QuestionnaireFiles{}

const qFileColumns = `id, questionnaire_id, unit, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at,
	deleted_at, backup_name, backup_dest, backed_up_at, backup_attempts`

func scanQFile(s scanner) (domain.QFile, int, error) {
	var (
		f                     domain.QFile
		unit, up              string
		by                    sql.NullInt64
		deletedAt, backedUpAt sql.NullString
		attempts              int
	)
	if err := s.Scan(&f.ID, &f.QuestionnaireID, &unit, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName, &by, &up,
		&deletedAt, &f.BackupName, &f.BackupDest, &backedUpAt, &attempts); err != nil {
		return f, 0, mapErr(err)
	}
	u, err := domain.ParsePollUnit(unit)
	if err != nil {
		return f, 0, err
	}
	f.Unit, f.UploadedBy, f.UploadedAt = u, intPtr(by), parseTime(up)
	f.DeletedAt, f.BackedUpAt = parseTimePtr(deletedAt), parseTimePtr(backedUpAt)
	return f, attempts, nil
}

func (r QuestionnaireFiles) files(ctx context.Context, q string, args ...any) ([]domain.QFile, []int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+qFileColumns+` FROM questionnaire_files `+q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	out, attempts := []domain.QFile{}, []int{}
	for rows.Next() {
		f, n, err := scanQFile(rows)
		if err != nil {
			return nil, nil, err
		}
		out, attempts = append(out, f), append(attempts, n)
	}
	return out, attempts, rows.Err()
}

func (r QuestionnaireFiles) documents(ctx context.Context, q string, args ...any) ([]domain.Document, error) {
	files, attempts, err := r.files(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Document, 0, len(files))
	for i, f := range files {
		d := f.Document()
		d.BackupAttempts = attempts[i]
		out = append(out, d)
	}
	return out, nil
}

// CreateFile inserts f and sets its ID.
func (r QuestionnaireFiles) CreateFile(ctx context.Context, f *domain.QFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO questionnaire_files (questionnaire_id, unit, file_name, content_type, size,
		sha256, stored_name, uploaded_by, uploaded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.QuestionnaireID, f.Unit.Key(), f.FileName, f.ContentType, f.Size, f.SHA256, f.StoredName, nullInt(f.UploadedBy), fmtTime(f.UploadedAt))
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// SetFileStoredName records a file's name in the store.
func (r QuestionnaireFiles) SetFileStoredName(ctx context.Context, id int64, name string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE questionnaire_files SET stored_name = ? WHERE id = ?`, name, id))
}

// FileByName returns a live file by its stored name.
func (r QuestionnaireFiles) FileByName(ctx context.Context, name string) (domain.QFile, error) {
	f, _, err := scanQFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+qFileColumns+` FROM questionnaire_files
		WHERE stored_name = ? AND deleted_at IS NULL`, name))
	return f, err
}

// UnitFiles returns a unit's live files in a questionnaire, oldest first.
func (r QuestionnaireFiles) UnitFiles(ctx context.Context, qid int64, unit domain.PollUnit) ([]domain.QFile, error) {
	f, _, err := r.files(ctx, `WHERE questionnaire_id = ? AND unit = ? AND deleted_at IS NULL ORDER BY id`, qid, unit.Key())
	return f, err
}

// QuestionnaireFiles returns a questionnaire's live files, oldest first.
func (r QuestionnaireFiles) QuestionnaireFiles(ctx context.Context, qid int64) ([]domain.QFile, error) {
	f, _, err := r.files(ctx, `WHERE questionnaire_id = ? AND deleted_at IS NULL AND stored_name <> '' ORDER BY id`, qid)
	return f, err
}

// MarkFileDeleted marks a file deleted; its row stays.
func (r QuestionnaireFiles) MarkFileDeleted(ctx context.Context, id int64, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE questionnaire_files SET deleted_at = ?, next_backup_at = NULL
		WHERE id = ? AND deleted_at IS NULL`, fmtTime(at), id))
}

// AllFiles returns every live file, as documents, oldest first.
func (r QuestionnaireFiles) AllFiles(ctx context.Context) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE deleted_at IS NULL AND stored_name <> '' ORDER BY id`)
}

// PendingBackups returns live files waiting for their backup whose next try is due.
func (r QuestionnaireFiles) PendingBackups(ctx context.Context, at time.Time, limit int) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE backed_up_at IS NULL AND deleted_at IS NULL AND stored_name <> ''
		AND (next_backup_at IS NULL OR next_backup_at <= ?) ORDER BY id LIMIT ?`, fmtTime(at), limit)
}

// BackupDone records a file's backup copy.
func (r QuestionnaireFiles) BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE questionnaire_files SET backup_dest = ?, backup_name = ?, backed_up_at = ?,
		backup_error = '', next_backup_at = NULL WHERE id = ?`, dest, name, fmtTime(at), id))
}

// BackupFailed records why a file is not backed up yet and when to try again.
func (r QuestionnaireFiles) BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE questionnaire_files SET backup_error = ?, next_backup_at = ?,
		backup_attempts = backup_attempts + ? WHERE id = ?`, msg, fmtTime(next), boolInt(counts), id))
}

// BackupStats counts the live files and their backups.
func (r QuestionnaireFiles) BackupStats(ctx context.Context) (domain.DocumentBackupStats, error) {
	var s domain.DocumentBackupStats
	var last sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(backed_up_at), count(*) - count(backed_up_at),
		(SELECT backup_error FROM questionnaire_files WHERE deleted_at IS NULL AND backed_up_at IS NULL AND backup_error <> ''
			ORDER BY id DESC LIMIT 1)
		FROM questionnaire_files WHERE deleted_at IS NULL`).Scan(&s.Total, &s.BackedUp, &s.Waiting, &last)
	s.LastError = last.String
	return s, err
}
