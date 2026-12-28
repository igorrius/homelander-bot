package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// VehicleCalls implements domain.VehicleCallRepo.
type VehicleCalls struct{ DB DB }

var _ domain.VehicleCallRepo = VehicleCalls{}

const callCols = `c.id, c.caller_id, c.caller_module, c.plate_norm, c.reason, c.note, c.state, c.answer, c.answered_by,
	c.answered_at, c.escalated_at, c.created_at, c.expires_at, c.outsider, c.outsider_id`

func scanCall(s scanner) (domain.VehicleCall, error) {
	var (
		c                   domain.VehicleCall
		caller, by, outside sql.NullInt64
		answered, escalated sql.NullString
		created, expires    string
	)
	if err := s.Scan(&c.ID, &caller, &c.CallerModule, &c.PlateNorm, &c.Reason, &c.Note, &c.State, &c.Answer, &by,
		&answered, &escalated, &created, &expires, &c.Outsider, &outside); err != nil {
		return domain.VehicleCall{}, mapErr(err)
	}
	c.Plate = c.PlateNorm // a plate has one form since 1.13.1
	c.CallerID, c.AnsweredBy, c.OutsiderID = intPtr(caller), intPtr(by), intPtr(outside)
	c.AnsweredAt, c.EscalatedAt = parseTimePtr(answered), parseTimePtr(escalated)
	c.CreatedAt, c.ExpiresAt = parseTime(created), parseTime(expires)
	return c, nil
}

// Create stores a call and its targets.
func (r VehicleCalls) Create(ctx context.Context, c *domain.VehicleCall) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO vehicle_calls (caller_id, caller_module, plate_norm, reason, note,
		state, answer, answered_by, answered_at, escalated_at, created_at, expires_at, outsider, outsider_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullInt(c.CallerID), c.CallerModule, c.PlateNorm, c.Reason, c.Note, c.State, c.Answer, nullInt(c.AnsweredBy),
		fmtTimePtr(c.AnsweredAt), fmtTimePtr(c.EscalatedAt), fmtTime(c.CreatedAt), fmtTime(c.ExpiresAt),
		c.Outsider, nullInt(c.OutsiderID))
	if err != nil {
		return mapErr(err)
	}
	if c.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	for i := range c.Targets {
		t := &c.Targets[i]
		t.CallID = c.ID
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO vehicle_call_targets (call_id, user_id, vehicle_id, car_name,
			answer, answered_at) VALUES (?, ?, ?, ?, ?, ?)`, t.CallID, t.UserID, nullInt(t.VehicleID), t.CarName, t.Answer,
			fmtTimePtr(t.AnsweredAt)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (r VehicleCalls) targets(ctx context.Context, ids []int64) (map[int64][]domain.CallTarget, error) {
	out := map[int64][]domain.CallTarget{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT call_id, user_id, vehicle_id, car_name, answer, answered_at
		FROM vehicle_call_targets WHERE call_id IN (?`+strings.Repeat(", ?", len(ids)-1)+`) ORDER BY call_id, user_id`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			t  domain.CallTarget
			v  sql.NullInt64
			at sql.NullString
		)
		if err := rows.Scan(&t.CallID, &t.UserID, &v, &t.CarName, &t.Answer, &at); err != nil {
			return nil, mapErr(err)
		}
		t.VehicleID, t.AnsweredAt = intPtr(v), parseTimePtr(at)
		out[t.CallID] = append(out[t.CallID], t)
	}
	return out, mapErr(rows.Err())
}

func (r VehicleCalls) query(ctx context.Context, q string, args ...any) ([]domain.VehicleCall, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	out := []domain.VehicleCall{}
	var ids []int64
	for rows.Next() {
		c, err := scanCall(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
		ids = append(ids, c.ID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, mapErr(err)
	}
	_ = rows.Close()
	ts, err := r.targets(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Targets = ts[out[i].ID]
		for j := range out[i].Targets {
			out[i].Targets[j].CarPlate = out[i].PlateNorm // every owner's car has the called plate
		}
	}
	return out, nil
}

// Get returns a call with its targets.
func (r VehicleCalls) Get(ctx context.Context, id int64) (domain.VehicleCall, error) {
	cs, err := r.query(ctx, `SELECT `+callCols+` FROM vehicle_calls c WHERE c.id = ?`, id)
	if err != nil {
		return domain.VehicleCall{}, err
	}
	if len(cs) == 0 {
		return domain.VehicleCall{}, domain.ErrNotFound
	}
	return cs[0], nil
}

// Update saves a call's state, answer, escalation and end.
func (r VehicleCalls) Update(ctx context.Context, c domain.VehicleCall) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE vehicle_calls SET state = ?, answer = ?, answered_by = ?, answered_at = ?,
		escalated_at = ?, expires_at = ? WHERE id = ?`, c.State, c.Answer, nullInt(c.AnsweredBy), fmtTimePtr(c.AnsweredAt),
		fmtTimePtr(c.EscalatedAt), fmtTime(c.ExpiresAt), c.ID)
	return affectedOne(res, err)
}

// SetTargetAnswer saves an owner's answer.
func (r VehicleCalls) SetTargetAnswer(ctx context.Context, t domain.CallTarget) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE vehicle_call_targets SET answer = ?, answered_at = ? WHERE call_id = ? AND user_id = ?`,
		t.Answer, fmtTimePtr(t.AnsweredAt), t.CallID, t.UserID)
	return affectedOne(res, err)
}

// List returns a page of calls, newest first, and how many match.
func (r VehicleCalls) List(ctx context.Context, f domain.CallQuery) ([]domain.VehicleCall, int, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.CallerID != 0 {
		where = append(where, `c.caller_id = ?`)
		args = append(args, f.CallerID)
	}
	if f.TargetID != 0 {
		where = append(where, `c.id IN (SELECT call_id FROM vehicle_call_targets WHERE user_id = ?)`)
		args = append(args, f.TargetID)
	}
	if !f.Since.IsZero() {
		where = append(where, `c.created_at >= ?`)
		args = append(args, fmtTime(f.Since))
	}
	from := ` FROM vehicle_calls c WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, mapErr(err)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	cs, err := r.query(ctx, `SELECT `+callCols+from+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, append(args, limit, f.Offset)...)
	return cs, total, err
}

// callerColumn is the column that names who called, and its value.
func callerColumn(by domain.CallCaller) (string, any) {
	switch {
	case by.Module != "":
		return "caller_module", by.Module
	case by.Outsider != 0:
		return "outsider_id", by.Outsider
	}
	return "caller_id", by.UserID
}

// CountByCaller counts a caller's calls since a time (of one plate when plateNorm is set).
func (r VehicleCalls) CountByCaller(ctx context.Context, by domain.CallCaller, plateNorm string, since time.Time) (int, error) {
	col, who := callerColumn(by)
	q, args := `SELECT count(*) FROM vehicle_calls WHERE `+col+` = ? AND created_at >= ?`, []any{who, fmtTime(since)}
	if plateNorm != "" {
		q += ` AND plate_norm = ?`
		args = append(args, plateNorm)
	}
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, q, args...).Scan(&n)
	return n, mapErr(err)
}

// SpamMarks counts the spam answers to a person's calls made since a time.
func (r VehicleCalls) SpamMarks(ctx context.Context, by domain.CallCaller, since time.Time) (int, error) {
	col, who := callerColumn(by)
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM vehicle_call_targets t JOIN vehicle_calls c ON c.id = t.call_id
		WHERE c.`+col+` = ? AND c.created_at >= ? AND t.answer = 'spam'`, who, fmtTime(since)).Scan(&n)
	return n, mapErr(err)
}

// OutsiderCallsTo counts the calls from outside that reached a car since a time.
func (r VehicleCalls) OutsiderCallsTo(ctx context.Context, vehicleID int64, since time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM vehicle_calls c JOIN vehicle_call_targets t ON t.call_id = c.id
		WHERE c.outsider = 1 AND c.created_at >= ? AND t.vehicle_id = ?`, fmtTime(since), vehicleID).Scan(&n)
	return n, mapErr(err)
}

// Due returns the open calls to escalate (from inside, created before escalateBefore, not escalated) or to end (past their end).
func (r VehicleCalls) Due(ctx context.Context, escalateBefore, now time.Time) ([]domain.VehicleCall, error) {
	return r.query(ctx, `SELECT `+callCols+` FROM vehicle_calls c WHERE c.state = 'open'
		AND ((c.escalated_at IS NULL AND c.outsider = 0 AND c.created_at < ?) OR c.expires_at <= ?) ORDER BY c.id`, fmtTime(escalateBefore), fmtTime(now))
}

// DeleteBefore drops the calls made before t.
func (r VehicleCalls) DeleteBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM vehicle_calls WHERE created_at < ?`, fmtTime(t))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// AddMessage records an owner's bot message about a call.
func (r VehicleCalls) AddMessage(ctx context.Context, m domain.CallMessage) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO vehicle_call_messages (call_id, user_id, messenger, chat_id,
		message_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`, m.CallID, nullInt(m.UserID), m.Messenger, m.To.ChatID, m.MessageID,
		fmtTime(m.CreatedAt))
	return mapErr(err)
}

// Messages returns the owners' bot messages about a call.
func (r VehicleCalls) Messages(ctx context.Context, callID int64) ([]domain.CallMessage, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT call_id, user_id, messenger, chat_id, message_id, created_at
		FROM vehicle_call_messages WHERE call_id = ? ORDER BY created_at, message_id`, callID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.CallMessage{}
	for rows.Next() {
		var (
			m  domain.CallMessage
			u  sql.NullInt64
			at string
		)
		if err := rows.Scan(&m.CallID, &u, &m.Messenger, &m.To.ChatID, &m.MessageID, &at); err != nil {
			return nil, mapErr(err)
		}
		m.UserID, m.CreatedAt = intPtr(u), parseTime(at)
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
}

// Days counts the calls made since a time by day (in UTC) and by state, and how many were escalated.
func (r VehicleCalls) Days(ctx context.Context, since time.Time) ([]domain.CallDay, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT substr(created_at, 1, 10) AS day, count(*),
		sum(state = 'answered'), sum(state = 'declined'), sum(state = 'expired'), sum(escalated_at IS NOT NULL)
		FROM vehicle_calls WHERE created_at >= ? GROUP BY day ORDER BY day`, fmtTime(since))
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.CallDay
	for rows.Next() {
		var d domain.CallDay
		if err := rows.Scan(&d.Day, &d.Calls, &d.Answered, &d.Declined, &d.Expired, &d.Escalated); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, d)
	}
	return out, mapErr(rows.Err())
}
