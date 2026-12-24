package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Deadlines lists the deadline rules, those for the whole request first.
func (r Requests) Deadlines(ctx context.Context) ([]domain.RequestDeadline, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, category_id, urgency_id, process, state, limit_minutes, work_hours,
		steps, enabled, rev, updated_at FROM request_deadlines ORDER BY state <> '', process, id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.RequestDeadline{}
	for rows.Next() {
		var (
			d              domain.RequestDeadline
			cat, urg       sql.NullInt64
			work, on       int
			steps, updated string
		)
		if err := rows.Scan(&d.ID, &cat, &urg, &d.Process, &d.State, &d.Limit, &work, &steps, &on, &d.Rev, &updated); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(steps), &d.Steps); err != nil {
			return nil, err
		}
		d.CategoryID, d.UrgencyID, d.WorkHours, d.Enabled, d.UpdatedAt = intPtr(cat), intPtr(urg), work == 1, on == 1, parseTime(updated)
		out = append(out, d)
	}
	return out, rows.Err()
}

// SaveDeadline inserts or updates a rule.
func (r Requests) SaveDeadline(ctx context.Context, d *domain.RequestDeadline) error {
	steps, err := json.Marshal(d.Steps)
	if err != nil {
		return err
	}
	args := []any{nullInt(d.CategoryID), nullInt(d.UrgencyID), d.Process, d.State, d.Limit, boolInt(d.WorkHours), string(steps),
		boolInt(d.Enabled), d.Rev, fmtTime(d.UpdatedAt)}
	if d.ID != 0 {
		return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_deadlines SET category_id = ?, urgency_id = ?, process = ?,
			state = ?, limit_minutes = ?, work_hours = ?, steps = ?, enabled = ?, rev = ?, updated_at = ? WHERE id = ?`, append(args, d.ID)...))
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_deadlines (category_id, urgency_id, process, state, limit_minutes,
		work_hours, steps, enabled, rev, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	if err != nil {
		return mapErr(err)
	}
	d.ID, err = res.LastInsertId()
	return err
}

// DeleteDeadline deletes a rule with the memory of what it did.
func (r Requests) DeleteDeadline(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_deadlines WHERE id = ?`, id))
}

// DeleteProcessDeadlines deletes the rules on the steps of a process.
func (r Requests) DeleteProcessDeadlines(ctx context.Context, key string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_deadlines WHERE process = ?`, key)
	return mapErr(err)
}

// WorkHours returns the saved working hours, or the built-in ones.
func (r Requests) WorkHours(ctx context.Context) (domain.WorkHours, error) {
	var data string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT data FROM request_work_hours WHERE id = 1`).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultWorkHours(), nil
	}
	if err != nil {
		return domain.WorkHours{}, mapErr(err)
	}
	h := domain.WorkHours{DaysOff: []string{}}
	return h, json.Unmarshal([]byte(data), &h)
}

// SaveWorkHours sets the working hours.
func (r Requests) SaveWorkHours(ctx context.Context, h domain.WorkHours) error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_work_hours (id, data) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET data = excluded.data`, string(b))
	return mapErr(err)
}

// OpenMoves returns the transitions and system entries of open requests, oldest first, by request.
func (r Requests) OpenMoves(ctx context.Context) (map[int64][]domain.RequestEntry, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+entryCols+` FROM request_entries WHERE kind IN ('transition', 'system')
		AND request_id IN (SELECT id FROM requests WHERE closed_at IS NULL) ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]domain.RequestEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out[e.RequestID] = append(out[e.RequestID], e)
	}
	return out, rows.Err()
}

// OpenFired returns what deadlines did to open requests.
func (r Requests) OpenFired(ctx context.Context) (map[domain.DeadlineFired]bool, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT request_id, deadline_id, rev, since_entry, step FROM request_deadline_fired
		WHERE request_id IN (SELECT id FROM requests WHERE closed_at IS NULL)`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[domain.DeadlineFired]bool{}
	for rows.Next() {
		var f domain.DeadlineFired
		if err := rows.Scan(&f.RequestID, &f.DeadlineID, &f.Rev, &f.SinceEntry, &f.Step); err != nil {
			return nil, err
		}
		out[f] = true
	}
	return out, rows.Err()
}

// MarkFired remembers what a deadline did.
func (r Requests) MarkFired(ctx context.Context, f domain.DeadlineFired, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR IGNORE INTO request_deadline_fired (request_id, deadline_id, rev, since_entry,
		step, at) VALUES (?, ?, ?, ?, ?, ?)`, f.RequestID, f.DeadlineID, f.Rev, f.SinceEntry, f.Step, fmtTime(at))
	return mapErr(err)
}
