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
	updated_at, deleted_at, estimate_line_id`

func scanExpense(s scanner) (domain.Expense, error) {
	var (
		e             domain.Expense
		state         string
		by, upd, del  sql.NullInt64
		line          sql.NullInt64
		cr, updatedAt string
		deletedAt     sql.NullString
	)
	if err := s.Scan(&e.ID, &e.ProjectID, &e.StageID, &e.What, &e.Amount, &e.Day, &state, &e.Reason, &by, &upd, &del, &cr,
		&updatedAt, &deletedAt, &line); err != nil {
		return e, mapErr(err)
	}
	e.State, e.CreatedBy, e.UpdatedBy, e.DeletedBy = domain.ExpenseState(state), intPtr(by), intPtr(upd), intPtr(del)
	e.LineID = intPtr(line)
	e.CreatedAt, e.UpdatedAt, e.DeletedAt = parseTime(cr), parseTime(updatedAt), parseTimePtr(deletedAt)
	return e, nil
}

// Create inserts e and sets its ID.
func (r Expenses) Create(ctx context.Context, e *domain.Expense) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_expenses (project_id, stage_id, what, amount, day, state, reason,
		created_by, updated_by, deleted_by, created_at, updated_at, deleted_at, estimate_line_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ProjectID, e.StageID, e.What, e.Amount, e.Day, string(e.State), e.Reason, nullInt(e.CreatedBy), nullInt(e.UpdatedBy),
		nullInt(e.DeletedBy), fmtTime(e.CreatedAt), fmtTime(e.UpdatedAt), fmtTimePtr(e.DeletedAt), nullInt(e.LineID))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Update writes e's fields (not its project or creator).
func (r Expenses) Update(ctx context.Context, e *domain.Expense) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_expenses SET stage_id = ?, what = ?, amount = ?, day = ?, state = ?,
		reason = ?, updated_by = ?, deleted_by = ?, updated_at = ?, deleted_at = ?, estimate_line_id = ? WHERE id = ?`,
		e.StageID, e.What, e.Amount, e.Day, string(e.State), e.Reason, nullInt(e.UpdatedBy), nullInt(e.DeletedBy), fmtTime(e.UpdatedAt),
		fmtTimePtr(e.DeletedAt), nullInt(e.LineID), e.ID))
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

const fileColumns = `k.id, k.file_id, k.project_id, k.expense_id, k.stage_id, k.estimate, f.file_name, f.content_type, f.size, f.sha256,
	f.stored_name, f.uploaded_by, f.uploaded_at, k.deleted_by, f.deleted_at, k.delete_reason, f.backup_name, f.backup_dest, f.backed_up_at`

// fileFrom joins a project's files to the file store, which keeps what a file is (#499).
const fileFrom = ` FROM project_files k JOIN files f ON f.id = k.file_id `

func scanFile(s scanner) (domain.ProjectFile, error) {
	var (
		f                     domain.ProjectFile
		expense, stage        sql.NullInt64
		by, delBy             sql.NullInt64
		up                    string
		deletedAt, backedUpAt sql.NullString
	)
	if err := s.Scan(&f.ID, &f.FileID, &f.ProjectID, &expense, &stage, &f.Estimate, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName,
		&by, &up, &delBy, &deletedAt, &f.DeleteReason, &f.BackupName, &f.BackupDest, &backedUpAt); err != nil {
		return f, mapErr(err)
	}
	f.ExpenseID, f.StageID, f.UploadedBy, f.DeletedBy = intPtr(expense), intPtr(stage), intPtr(by), intPtr(delBy)
	f.UploadedAt, f.DeletedAt, f.BackedUpAt = parseTime(up), parseTimePtr(deletedAt), parseTimePtr(backedUpAt)
	return f, nil
}

func (r Expenses) files(ctx context.Context, q string, args ...any) ([]domain.ProjectFile, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+fileColumns+fileFrom+q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ProjectFile{}
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateFile ties f.FileID to its expense, stage or the estimate and sets f.ID.
func (r Expenses) CreateFile(ctx context.Context, f *domain.ProjectFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_files (project_id, expense_id, stage_id, estimate, file_id) VALUES (?, ?, ?, ?, ?)`,
		f.ProjectID, nullInt(f.ExpenseID), nullInt(f.StageID), f.Estimate, f.FileID)
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// File returns one file, deleted or not.
func (r Expenses) File(ctx context.Context, id int64) (domain.ProjectFile, error) {
	return scanFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+fileColumns+fileFrom+`WHERE k.id = ?`, id))
}

// Files returns a project's live files, oldest first.
func (r Expenses) Files(ctx context.Context, projectID int64) ([]domain.ProjectFile, error) {
	return r.files(ctx, `WHERE k.project_id = ? AND f.deleted_at IS NULL ORDER BY k.id`, projectID)
}

// MarkFileDeleted keeps the fact of a deleted file: who, when and why. The file store marks the file deleted.
func (r Expenses) MarkFileDeleted(ctx context.Context, id int64, by *int64, at time.Time, reason string) error {
	if err := affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_files SET deleted_by = ?, delete_reason = ? WHERE id = ?`,
		nullInt(by), reason, id)); err != nil {
		return err
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE files SET deleted_at = ?, next_backup_at = NULL
		WHERE id = (SELECT file_id FROM project_files WHERE id = ?) AND deleted_at IS NULL`, fmtTime(at), id))
}
