package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Expenses implements domain.ExpenseRepo: the projects module's expenses, their history and its files.
type Expenses struct{ DB DB }

var _ domain.ExpenseRepo = Expenses{}

const expenseColumns = `id, project_id, stage_id, what, amount, day, state, reason, created_by, updated_by, deleted_by, created_at,
	updated_at, deleted_at`

func scanExpense(s scanner) (domain.Expense, error) {
	var (
		e             domain.Expense
		state         string
		by, upd, del  sql.NullInt64
		cr, updatedAt string
		deletedAt     sql.NullString
	)
	if err := s.Scan(&e.ID, &e.ProjectID, &e.StageID, &e.What, &e.Amount, &e.Day, &state, &e.Reason, &by, &upd, &del, &cr,
		&updatedAt, &deletedAt); err != nil {
		return e, mapErr(err)
	}
	e.State, e.CreatedBy, e.UpdatedBy, e.DeletedBy = domain.ExpenseState(state), intPtr(by), intPtr(upd), intPtr(del)
	e.CreatedAt, e.UpdatedAt, e.DeletedAt = parseTime(cr), parseTime(updatedAt), parseTimePtr(deletedAt)
	return e, nil
}

// Create inserts e and sets its ID.
func (r Expenses) Create(ctx context.Context, e *domain.Expense) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_expenses (project_id, stage_id, what, amount, day, state, reason,
		created_by, updated_by, deleted_by, created_at, updated_at, deleted_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ProjectID, e.StageID, e.What, e.Amount, e.Day, string(e.State), e.Reason, nullInt(e.CreatedBy), nullInt(e.UpdatedBy),
		nullInt(e.DeletedBy), fmtTime(e.CreatedAt), fmtTime(e.UpdatedAt), fmtTimePtr(e.DeletedAt))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Update writes e's fields (not its project or creator).
func (r Expenses) Update(ctx context.Context, e *domain.Expense) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_expenses SET stage_id = ?, what = ?, amount = ?, day = ?, state = ?,
		reason = ?, updated_by = ?, deleted_by = ?, updated_at = ?, deleted_at = ? WHERE id = ?`,
		e.StageID, e.What, e.Amount, e.Day, string(e.State), e.Reason, nullInt(e.UpdatedBy), nullInt(e.DeletedBy), fmtTime(e.UpdatedAt),
		fmtTimePtr(e.DeletedAt), e.ID))
}

// Get returns one expense (without its files).
func (r Expenses) Get(ctx context.Context, id int64) (domain.Expense, error) {
	return scanExpense(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+expenseColumns+` FROM project_expenses WHERE id = ?`, id))
}

// List returns a project's expenses, latest day first; deleted ones only when asked.
func (r Expenses) List(ctx context.Context, projectID int64, withDeleted bool) ([]domain.Expense, error) {
	cond := ` AND state = 'live'`
	if withDeleted {
		cond = ""
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+expenseColumns+` FROM project_expenses WHERE project_id = ?`+cond+`
		ORDER BY day DESC, id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Expense{}
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AddEvent appends a version to an expense's history.
func (r Expenses) AddEvent(ctx context.Context, e *domain.ExpenseEvent) error {
	snap, err := json.Marshal(e.Snapshot)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_expense_history (expense_id, at, by_user, action, snapshot, reason)
		VALUES (?, ?, ?, ?, ?, ?)`, e.ExpenseID, fmtTime(e.At), nullInt(e.By), e.Action, string(snap), e.Reason)
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Events returns an expense's history, oldest first.
func (r Expenses) Events(ctx context.Context, expenseID int64) ([]domain.ExpenseEvent, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, expense_id, at, by_user, action, snapshot, reason
		FROM project_expense_history WHERE expense_id = ? ORDER BY id`, expenseID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ExpenseEvent{}
	for rows.Next() {
		var (
			e        domain.ExpenseEvent
			at, snap string
			by       sql.NullInt64
		)
		if err := rows.Scan(&e.ID, &e.ExpenseID, &at, &by, &e.Action, &snap, &e.Reason); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(snap), &e.Snapshot); err != nil {
			return nil, err
		}
		e.At, e.By = parseTime(at), intPtr(by)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Spent returns the live expenses' total of each stage of a project.
func (r Expenses) Spent(ctx context.Context, projectID int64) (map[int64]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT stage_id, sum(amount) FROM project_expenses
		WHERE project_id = ? AND state = 'live' GROUP BY stage_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]int64{}
	for rows.Next() {
		var id, sum int64
		if err := rows.Scan(&id, &sum); err != nil {
			return nil, err
		}
		out[id] = sum
	}
	return out, rows.Err()
}

// StageInUse reports whether a stage has live expenses.
func (r Expenses) StageInUse(ctx context.Context, stageID int64) (bool, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM project_expenses WHERE stage_id = ? AND state = 'live'`, stageID).Scan(&n)
	return n > 0, err
}

const fileColumns = `id, project_id, expense_id, stage_id, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at,
	deleted_by, deleted_at, delete_reason, backup_name, backup_dest, backed_up_at, backup_attempts`

func scanFile(s scanner) (domain.ProjectFile, int, error) {
	var (
		f                     domain.ProjectFile
		expense, stage        sql.NullInt64
		by, delBy             sql.NullInt64
		up                    string
		deletedAt, backedUpAt sql.NullString
		attempts              int
	)
	if err := s.Scan(&f.ID, &f.ProjectID, &expense, &stage, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName, &by, &up,
		&delBy, &deletedAt, &f.DeleteReason, &f.BackupName, &f.BackupDest, &backedUpAt, &attempts); err != nil {
		return f, 0, mapErr(err)
	}
	f.ExpenseID, f.StageID, f.UploadedBy, f.DeletedBy = intPtr(expense), intPtr(stage), intPtr(by), intPtr(delBy)
	f.UploadedAt, f.DeletedAt, f.BackedUpAt = parseTime(up), parseTimePtr(deletedAt), parseTimePtr(backedUpAt)
	return f, attempts, nil
}

func (r Expenses) files(ctx context.Context, q string, args ...any) ([]domain.ProjectFile, []int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+fileColumns+` FROM project_files `+q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	out, attempts := []domain.ProjectFile{}, []int{}
	for rows.Next() {
		f, n, err := scanFile(rows)
		if err != nil {
			return nil, nil, err
		}
		out, attempts = append(out, f), append(attempts, n)
	}
	return out, attempts, rows.Err()
}

func (r Expenses) documents(ctx context.Context, q string, args ...any) ([]domain.Document, error) {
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
func (r Expenses) CreateFile(ctx context.Context, f *domain.ProjectFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_files (project_id, expense_id, stage_id, file_name, content_type, size,
		sha256, stored_name, uploaded_by, uploaded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ProjectID, nullInt(f.ExpenseID), nullInt(f.StageID), f.FileName, f.ContentType, f.Size, f.SHA256, f.StoredName,
		nullInt(f.UploadedBy), fmtTime(f.UploadedAt))
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// SetFileStoredName records a file's name in the store.
func (r Expenses) SetFileStoredName(ctx context.Context, id int64, name string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_files SET stored_name = ? WHERE id = ?`, name, id))
}

// File returns one file, deleted or not.
func (r Expenses) File(ctx context.Context, id int64) (domain.ProjectFile, error) {
	f, _, err := scanFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+fileColumns+` FROM project_files WHERE id = ?`, id))
	return f, err
}

// Files returns a project's live files, oldest first.
func (r Expenses) Files(ctx context.Context, projectID int64) ([]domain.ProjectFile, error) {
	f, _, err := r.files(ctx, `WHERE project_id = ? AND deleted_at IS NULL ORDER BY id`, projectID)
	return f, err
}

// MarkFileDeleted keeps the fact of a deleted file: who, when and why.
func (r Expenses) MarkFileDeleted(ctx context.Context, id int64, by *int64, at time.Time, reason string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_files SET deleted_by = ?, deleted_at = ?, delete_reason = ?,
		next_backup_at = NULL WHERE id = ? AND deleted_at IS NULL`, nullInt(by), fmtTime(at), reason, id))
}

// AllFiles returns every live file, as documents, oldest first.
func (r Expenses) AllFiles(ctx context.Context) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE deleted_at IS NULL AND stored_name <> '' ORDER BY id`)
}

// PendingBackups returns live files waiting for their backup whose next try is due.
func (r Expenses) PendingBackups(ctx context.Context, at time.Time, limit int) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE backed_up_at IS NULL AND deleted_at IS NULL AND stored_name <> ''
		AND (next_backup_at IS NULL OR next_backup_at <= ?) ORDER BY id LIMIT ?`, fmtTime(at), limit)
}

// BackupDone records a file's backup copy.
func (r Expenses) BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_files SET backup_dest = ?, backup_name = ?, backed_up_at = ?,
		backup_error = '', next_backup_at = NULL WHERE id = ?`, dest, name, fmtTime(at), id))
}

// BackupFailed records why a file is not backed up yet and when to try again.
func (r Expenses) BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_files SET backup_error = ?, next_backup_at = ?,
		backup_attempts = backup_attempts + ? WHERE id = ?`, msg, fmtTime(next), boolInt(counts), id))
}

// BackupStats counts the live files and their backups.
func (r Expenses) BackupStats(ctx context.Context) (domain.DocumentBackupStats, error) {
	var s domain.DocumentBackupStats
	var last sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(backed_up_at), count(*) - count(backed_up_at),
		(SELECT backup_error FROM project_files WHERE deleted_at IS NULL AND backed_up_at IS NULL AND backup_error <> ''
			ORDER BY id DESC LIMIT 1)
		FROM project_files WHERE deleted_at IS NULL`).Scan(&s.Total, &s.BackedUp, &s.Waiting, &last)
	s.LastError = last.String
	return s, err
}
