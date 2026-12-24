package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Estimates implements domain.EstimateRepo: projects' estimates and their history.
type Estimates struct{ DB DB }

var _ domain.EstimateRepo = Estimates{}

// Create inserts l and sets its ID.
func (r Estimates) Create(ctx context.Context, l *domain.EstimateLine) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_estimate_lines (project_id, stage_id, what, qty, unit, price, created_at,
		updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ProjectID, l.StageID, l.What, l.Qty, l.Unit, l.Price, fmtTime(l.CreatedAt), fmtTime(l.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	l.ID, err = res.LastInsertId()
	return err
}

// Update writes l's fields (not its project).
func (r Estimates) Update(ctx context.Context, l *domain.EstimateLine) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_estimate_lines SET stage_id = ?, what = ?, qty = ?, unit = ?, price = ?,
		updated_at = ?, deleted_at = ? WHERE id = ?`,
		l.StageID, l.What, l.Qty, l.Unit, l.Price, fmtTime(l.UpdatedAt), fmtTimePtr(l.DeletedAt), l.ID))
}

// List returns a project's live lines in the order they were added.
func (r Estimates) List(ctx context.Context, projectID int64) ([]domain.EstimateLine, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, project_id, stage_id, what, qty, unit, price, created_at, updated_at
		FROM project_estimate_lines WHERE project_id = ? AND deleted_at IS NULL ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.EstimateLine{}
	for rows.Next() {
		var l domain.EstimateLine
		var cr, upd string
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.StageID, &l.What, &l.Qty, &l.Unit, &l.Price, &cr, &upd); err != nil {
			return nil, err
		}
		l.CreatedAt, l.UpdatedAt = parseTime(cr), parseTime(upd)
		out = append(out, l)
	}
	return out, rows.Err()
}

// Spent returns the live expenses' total of each line of a project.
func (r Estimates) Spent(ctx context.Context, projectID int64) (map[int64]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT estimate_line_id, sum(amount) FROM project_expenses
		WHERE project_id = ? AND state = 'live' AND estimate_line_id IS NOT NULL GROUP BY estimate_line_id`, projectID)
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

// AddEvent appends a change to an estimate's history.
func (r Estimates) AddEvent(ctx context.Context, e *domain.EstimateEvent) error {
	snap, err := json.Marshal(e.Snapshot)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_estimate_history (project_id, line_id, at, by_user, action, snapshot)
		VALUES (?, ?, ?, ?, ?, ?)`, e.ProjectID, e.LineID, fmtTime(e.At), nullInt(e.By), e.Action, string(snap))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Events returns an estimate's history, newest first.
func (r Estimates) Events(ctx context.Context, projectID int64, limit int) ([]domain.EstimateEvent, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, project_id, line_id, at, by_user, action, snapshot
		FROM project_estimate_history WHERE project_id = ? ORDER BY id DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.EstimateEvent{}
	for rows.Next() {
		var (
			e        domain.EstimateEvent
			at, snap string
			by       sql.NullInt64
		)
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.LineID, &at, &by, &e.Action, &snap); err != nil {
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
