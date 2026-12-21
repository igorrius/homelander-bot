package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Files implements domain.FileRepo: the core's one file store (#499).
type Files struct{ DB DB }

var _ domain.FileRepo = Files{}

const fileCols = `id, owner, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, attached_at,
	deleted_at, backup_name, backup_dest, backed_up_at, backup_attempts`

func scanStoredFile(s scanner) (domain.StoredFile, int, error) {
	var (
		f                                 domain.StoredFile
		by                                sql.NullInt64
		up                                string
		attachedAt, deletedAt, backedUpAt sql.NullString
		attempts                          int
	)
	if err := s.Scan(&f.ID, &f.Owner, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName, &by, &up, &attachedAt,
		&deletedAt, &f.BackupName, &f.BackupDest, &backedUpAt, &attempts); err != nil {
		return f, 0, mapErr(err)
	}
	f.UploadedBy, f.UploadedAt = intPtr(by), parseTime(up)
	f.AttachedAt, f.DeletedAt, f.BackedUpAt = parseTimePtr(attachedAt), parseTimePtr(deletedAt), parseTimePtr(backedUpAt)
	return f, attempts, nil
}

func (r Files) list(ctx context.Context, q string, args ...any) ([]domain.StoredFile, []int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+fileCols+` FROM files `+q, args...)
	if err != nil {
		return nil, nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out, attempts := []domain.StoredFile{}, []int{}
	for rows.Next() {
		f, n, err := scanStoredFile(rows)
		if err != nil {
			return nil, nil, err
		}
		out, attempts = append(out, f), append(attempts, n)
	}
	return out, attempts, rows.Err()
}

func (r Files) documents(ctx context.Context, q string, args ...any) ([]domain.Document, error) {
	files, attempts, err := r.list(ctx, q, args...)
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

// CreateFile inserts an upload.
func (r Files) CreateFile(ctx context.Context, f *domain.StoredFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO files (owner, file_name, content_type, size, sha256, stored_name,
		uploaded_by, uploaded_at, attached_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, f.Owner, f.FileName, f.ContentType, f.Size,
		f.SHA256, f.StoredName, nullInt(f.UploadedBy), fmtTime(f.UploadedAt), fmtTimePtr(f.AttachedAt))
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// SetFileStoredName records a file's name in the store.
func (r Files) SetFileStoredName(ctx context.Context, id int64, name string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE files SET stored_name = ? WHERE id = ?`, name, id))
}

// File returns a file by id.
func (r Files) File(ctx context.Context, id int64) (domain.StoredFile, error) {
	f, _, err := scanStoredFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+fileCols+` FROM files WHERE id = ?`, id))
	return f, err
}

// AttachFiles marks uploads taken.
func (r Files) AttachFiles(ctx context.Context, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	args := []any{fmtTime(at)}
	for _, id := range ids {
		args = append(args, id)
	}
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE files SET attached_at = ? WHERE attached_at IS NULL AND deleted_at IS NULL
		AND id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`, args...)
	return mapErr(err)
}

// OrphanFiles returns the live uploads nothing took, uploaded before t.
func (r Files) OrphanFiles(ctx context.Context, before time.Time) ([]domain.StoredFile, error) {
	fs, _, err := r.list(ctx, `WHERE attached_at IS NULL AND deleted_at IS NULL AND uploaded_at < ? ORDER BY id`, fmtTime(before))
	return fs, err
}

// MarkFileDeleted marks a file deleted; its row stays.
func (r Files) MarkFileDeleted(ctx context.Context, id int64, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE files SET deleted_at = ?, next_backup_at = NULL
		WHERE id = ? AND deleted_at IS NULL`, fmtTime(at), id))
}

// OwnerFiles returns a page of an owner's live attached files, newest first, and how many there are.
func (r Files) OwnerFiles(ctx context.Context, owner string, limit, offset int) ([]domain.StoredFile, int, error) {
	var n int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM files WHERE owner = ? AND deleted_at IS NULL
		AND attached_at IS NOT NULL`, owner).Scan(&n); err != nil {
		return nil, 0, mapErr(err)
	}
	fs, _, err := r.list(ctx, `WHERE owner = ? AND deleted_at IS NULL AND attached_at IS NOT NULL ORDER BY id DESC LIMIT ? OFFSET ?`,
		owner, limit, offset)
	return fs, n, err
}

// OwnerUsage counts an owner's live files and their bytes.
func (r Files) OwnerUsage(ctx context.Context, owner string) (domain.FileUsage, error) {
	var u domain.FileUsage
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), coalesce(sum(size), 0) FROM files WHERE owner = ? AND deleted_at IS NULL`,
		owner).Scan(&u.Files, &u.Bytes)
	return u, mapErr(err)
}

// PendingUploads counts one person's live uploads for an owner that nothing took yet.
func (r Files) PendingUploads(ctx context.Context, owner string, userID int64) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM files WHERE owner = ? AND uploaded_by = ?
		AND attached_at IS NULL AND deleted_at IS NULL`, owner, userID).Scan(&n)
	return n, mapErr(err)
}

// AllFiles returns every live attached file, as documents.
func (r Files) AllFiles(ctx context.Context) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE deleted_at IS NULL AND attached_at IS NOT NULL AND stored_name <> '' ORDER BY id`)
}

// PendingBackups returns live attached files waiting for their backup whose next try is due.
func (r Files) PendingBackups(ctx context.Context, at time.Time, limit int) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE backed_up_at IS NULL AND deleted_at IS NULL AND attached_at IS NOT NULL AND stored_name <> ''
		AND (next_backup_at IS NULL OR next_backup_at <= ?) ORDER BY id LIMIT ?`, fmtTime(at), limit)
}

// BackupDone records a file's backup copy.
func (r Files) BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE files SET backup_dest = ?, backup_name = ?, backed_up_at = ?,
		backup_error = '', next_backup_at = NULL WHERE id = ?`, dest, name, fmtTime(at), id))
}

// BackupFailed records why a file is not backed up yet and when to try again.
func (r Files) BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE files SET backup_error = ?, next_backup_at = ?,
		backup_attempts = backup_attempts + ? WHERE id = ?`, msg, fmtTime(next), boolInt(counts), id))
}

// BackupStats counts the live attached files and their backups.
func (r Files) BackupStats(ctx context.Context) (domain.DocumentBackupStats, error) {
	var s domain.DocumentBackupStats
	var last sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(backed_up_at), count(*) - count(backed_up_at),
		(SELECT backup_error FROM files WHERE deleted_at IS NULL AND attached_at IS NOT NULL AND stored_name <> '' AND backed_up_at IS NULL
			AND backup_error <> '' ORDER BY id DESC LIMIT 1)
		FROM files WHERE deleted_at IS NULL AND attached_at IS NOT NULL AND stored_name <> ''`).Scan(&s.Total, &s.BackedUp, &s.Waiting, &last)
	s.LastError = last.String
	return s, err
}
