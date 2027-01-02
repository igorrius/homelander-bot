package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// PetCalls implements domain.PetCallRepo.
type PetCalls struct{ DB DB }

var _ domain.PetCallRepo = PetCalls{}

const petCallCols = `c.id, c.via, c.caller_id, c.outsider, c.outsider_id, c.kind, c.note, c.photo_id, c.lat, c.lon, c.state, c.answer,
	c.answered_by, c.answered_at, c.waited_at, c.announced, c.created_at, c.expires_at`

func scanPetCall(s scanner) (domain.PetCall, error) {
	var (
		c                           domain.PetCall
		caller, outsider, photo, by sql.NullInt64
		lat, lon                    sql.NullFloat64
		answered, waited            sql.NullString
		created, expires            string
	)
	if err := s.Scan(&c.ID, &c.Via, &caller, &c.Outsider, &outsider, &c.Kind, &c.Note, &photo, &lat, &lon, &c.State, &c.Answer, &by,
		&answered, &waited, &c.Announced, &created, &expires); err != nil {
		return domain.PetCall{}, mapErr(err)
	}
	c.CallerID, c.OutsiderID, c.PhotoID, c.AnsweredBy = intPtr(caller), intPtr(outsider), intPtr(photo), intPtr(by)
	if lat.Valid && lon.Valid {
		c.Lat, c.Lon = &lat.Float64, &lon.Float64
	}
	c.AnsweredAt, c.WaitedAt = parseTimePtr(answered), parseTimePtr(waited)
	c.CreatedAt, c.ExpiresAt = parseTime(created), parseTime(expires)
	return c, nil
}

// Create stores a call and its targets.
func (r PetCalls) Create(ctx context.Context, c *domain.PetCall) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO pet_calls (via, caller_id, outsider, outsider_id, kind, note, photo_id, lat, lon,
		state, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.Via, nullInt(c.CallerID), c.Outsider, nullInt(c.OutsiderID),
		c.Kind, c.Note, nullInt(c.PhotoID), c.Lat, c.Lon, c.State, fmtTime(c.CreatedAt), fmtTime(c.ExpiresAt))
	if err != nil {
		return mapErr(err)
	}
	if c.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	for i := range c.Targets {
		c.Targets[i].CallID = c.ID
		if err := r.SaveTarget(ctx, c.Targets[i]); err != nil {
			return err
		}
	}
	return nil
}

// SaveTarget adds an owner to a call, or saves their answer.
func (r PetCalls) SaveTarget(ctx context.Context, t domain.PetCallTarget) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO pet_call_targets (call_id, user_id, pet_id, about, answer, answered_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (call_id, user_id) DO UPDATE SET answer = excluded.answer, answered_at = excluded.answered_at`,
		t.CallID, t.UserID, nullInt(t.PetID), t.About, t.Answer, fmtTimePtr(t.AnsweredAt))
	return mapErr(err)
}

func (r PetCalls) targets(ctx context.Context, cs []domain.PetCall) error {
	if len(cs) == 0 {
		return nil
	}
	at, args := map[int64]int{}, make([]any, len(cs))
	for i, c := range cs {
		at[c.ID], args[i] = i, c.ID
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT call_id, user_id, pet_id, about, answer, answered_at FROM pet_call_targets
		WHERE call_id IN (?`+strings.Repeat(", ?", len(cs)-1)+`) ORDER BY call_id, user_id`, args...)
	if err != nil {
		return mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			t        domain.PetCallTarget
			pet      sql.NullInt64
			answered sql.NullString
		)
		if err := rows.Scan(&t.CallID, &t.UserID, &pet, &t.About, &t.Answer, &answered); err != nil {
			return mapErr(err)
		}
		t.PetID, t.AnsweredAt = intPtr(pet), parseTimePtr(answered)
		c := &cs[at[t.CallID]]
		c.Targets = append(c.Targets, t)
	}
	return mapErr(rows.Err())
}

func (r PetCalls) query(ctx context.Context, q string, args ...any) ([]domain.PetCall, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	out := []domain.PetCall{}
	for rows.Next() {
		c, err := scanPetCall(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, mapErr(err)
	}
	return out, r.targets(ctx, out)
}

// Get returns a call with its targets.
func (r PetCalls) Get(ctx context.Context, id int64) (domain.PetCall, error) {
	cs, err := r.query(ctx, `SELECT `+petCallCols+` FROM pet_calls c WHERE c.id = ?`, id)
	if err != nil {
		return domain.PetCall{}, err
	}
	if len(cs) == 0 {
		return domain.PetCall{}, domain.ErrNotFound
	}
	return cs[0], nil
}

// Update saves a call's state, answer, waiting and end.
func (r PetCalls) Update(ctx context.Context, c domain.PetCall) error {
	return affectedOne(r.DB.Q(ctx).ExecContext(ctx, `UPDATE pet_calls SET state = ?, answer = ?, answered_by = ?, answered_at = ?, waited_at = ?,
		announced = ?, expires_at = ? WHERE id = ?`, c.State, c.Answer, nullInt(c.AnsweredBy), fmtTimePtr(c.AnsweredAt), fmtTimePtr(c.WaitedAt),
		c.Announced, fmtTime(c.ExpiresAt), c.ID))
}

// List returns a page of calls, newest first, and how many match.
func (r PetCalls) List(ctx context.Context, f domain.PetCallQuery) ([]domain.PetCall, int, error) {
	where, args := []string{"1 = 1"}, []any{}
	if f.CallerID != 0 {
		where, args = append(where, `c.caller_id = ?`), append(args, f.CallerID)
	}
	if f.TargetID != 0 {
		where, args = append(where, `c.id IN (SELECT call_id FROM pet_call_targets WHERE user_id = ?)`), append(args, f.TargetID)
	}
	if !f.Since.IsZero() {
		where, args = append(where, `c.created_at >= ?`), append(args, fmtTime(f.Since))
	}
	from := ` FROM pet_calls c WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, mapErr(err)
	}
	cs, err := r.query(ctx, `SELECT `+petCallCols+from+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	return cs, total, err
}

// Found returns the live photo calls, newest first.
func (r PetCalls) Found(ctx context.Context, now time.Time) ([]domain.PetCall, error) {
	return r.query(ctx, `SELECT `+petCallCols+` FROM pet_calls c WHERE c.via = 'photo' AND c.expires_at > ? ORDER BY c.id DESC`, fmtTime(now))
}

// CountBy counts a person's calls since a time: a resident's, or an outsider's.
func (r PetCalls) CountBy(ctx context.Context, userID, outsiderID int64, since time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM pet_calls WHERE created_at >= ? AND (caller_id = ? OR outsider_id = ?)`,
		fmtTime(since), userID, outsiderID).Scan(&n)
	return n, mapErr(err)
}

// SpamMarks counts the spam answers to a person's calls made since a time.
func (r PetCalls) SpamMarks(ctx context.Context, userID, outsiderID int64, since time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT c.id) FROM pet_calls c JOIN pet_call_targets t ON t.call_id = c.id
		WHERE c.created_at >= ? AND (c.caller_id = ? OR c.outsider_id = ?) AND t.answer = 'spam'`, fmtTime(since), userID, outsiderID).Scan(&n)
	return n, mapErr(err)
}

// OutsiderCallsTo counts the calls from outside about a pet since a time.
func (r PetCalls) OutsiderCallsTo(ctx context.Context, petID int64, since time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT c.id) FROM pet_calls c JOIN pet_call_targets t ON t.call_id = c.id
		WHERE c.outsider = 1 AND c.created_at >= ? AND t.pet_id = ?`, fmtTime(since), petID).Scan(&n)
	return n, mapErr(err)
}

// Due returns the open calls nobody answered in time, whose finder was not told yet, and the open ones past their end.
func (r PetCalls) Due(ctx context.Context, waitBefore, now time.Time) ([]domain.PetCall, error) {
	return r.query(ctx, `SELECT `+petCallCols+` FROM pet_calls c WHERE c.state = 'open'
		AND ((c.waited_at IS NULL AND c.created_at < ?) OR c.expires_at <= ?) ORDER BY c.id`, fmtTime(waitBefore), fmtTime(now))
}

// DeleteBefore drops the calls made before t and returns their photos.
func (r PetCalls) DeleteBefore(ctx context.Context, t time.Time) ([]int64, error) {
	photos, err := r.DB.ids(ctx, `SELECT photo_id FROM pet_calls WHERE created_at < ? AND photo_id IS NOT NULL`, fmtTime(t))
	if err != nil {
		return nil, err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM pet_calls WHERE created_at < ?`, fmtTime(t))
	return photos, mapErr(err)
}

// EraseCaller clears the notes and photos of a person's calls, ends them, and returns the photos.
func (r PetCalls) EraseCaller(ctx context.Context, userID int64, now time.Time) ([]int64, error) {
	photos, err := r.DB.ids(ctx, `SELECT photo_id FROM pet_calls WHERE caller_id = ? AND photo_id IS NOT NULL`, userID)
	if err != nil {
		return nil, err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `UPDATE pet_calls SET note = '', photo_id = NULL, state = CASE state WHEN 'open' THEN 'expired' ELSE state END,
		expires_at = min(expires_at, ?) WHERE caller_id = ?`, fmtTime(now), userID)
	return photos, mapErr(err)
}

// AddMessage records a bot message about a call.
func (r PetCalls) AddMessage(ctx context.Context, m domain.CallMessage) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO pet_call_messages (call_id, user_id, messenger, chat_id, message_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, m.CallID, nullInt(m.UserID), m.Messenger, m.To.ChatID, m.MessageID, fmtTime(m.CreatedAt))
	return mapErr(err)
}

// Messages returns the bot messages about a call.
func (r PetCalls) Messages(ctx context.Context, callID int64) ([]domain.CallMessage, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT call_id, user_id, messenger, chat_id, message_id, created_at
		FROM pet_call_messages WHERE call_id = ? ORDER BY created_at, message_id`, callID)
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

// Days counts the calls made since a time by day (in UTC) and by state; Escalated are the photos shown in the chats.
func (r PetCalls) Days(ctx context.Context, since time.Time) ([]domain.CallDay, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT substr(created_at, 1, 10) AS day, count(*), sum(state = 'answered'),
		sum(state = 'declined'), sum(state = 'expired'), sum(announced) FROM pet_calls WHERE created_at >= ? GROUP BY day ORDER BY day`, fmtTime(since))
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.CallDay{}
	for rows.Next() {
		var d domain.CallDay
		if err := rows.Scan(&d.Day, &d.Calls, &d.Answered, &d.Declined, &d.Expired, &d.Escalated); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, d)
	}
	return out, mapErr(rows.Err())
}
