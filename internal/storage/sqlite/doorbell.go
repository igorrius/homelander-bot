package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// QRPoints implements domain.QRPointRepo.
type QRPoints struct{ DB DB }

// DoorCalls implements domain.DoorCallRepo.
type DoorCalls struct{ DB DB }

// SignTemplates implements domain.SignTemplateRepo.
type SignTemplates struct{ DB DB }

var (
	_ domain.QRPointRepo      = QRPoints{}
	_ domain.DoorCallRepo     = DoorCalls{}
	_ domain.SignTemplateRepo = SignTemplates{}
)

const pointSelect = `SELECT id, code, kind, entrance_id, house_id, premise_id, name, rings, actions, created_at FROM qr_points `

func scanPoint(s scanner) (domain.QRPoint, error) {
	var (
		p                        domain.QRPoint
		entrance, house, premise sql.NullInt64
		actions, at              string
	)
	if err := s.Scan(&p.ID, &p.Code, &p.Kind, &entrance, &house, &premise, &p.Name, &p.Rings, &actions, &at); err != nil {
		return domain.QRPoint{}, mapErr(err)
	}
	p.EntranceID, p.HouseID, p.PremiseID, p.CreatedAt = intPtr(entrance), intPtr(house), intPtr(premise), parseTime(at)
	return p, json.Unmarshal([]byte(actions), &p.Actions)
}

func pointActions(p domain.QRPoint) (string, error) {
	if len(p.Actions) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(p.Actions)
	return string(b), err
}

// Create stores a point; a place that has one is ErrConflict.
func (r QRPoints) Create(ctx context.Context, p *domain.QRPoint) error {
	actions, err := pointActions(*p)
	if err != nil {
		return err
	}
	return mapErr(r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO qr_points (code, kind, entrance_id, house_id, premise_id, name, rings, actions, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, p.Code, p.Kind, nullInt(p.EntranceID), nullInt(p.HouseID), nullInt(p.PremiseID),
		p.Name, p.Rings, actions, fmtTime(p.CreatedAt)).Scan(&p.ID))
}

func (r QRPoints) one(ctx context.Context, where string, arg any) (domain.QRPoint, error) {
	return scanPoint(r.DB.Q(ctx).QueryRowContext(ctx, pointSelect+where, arg))
}

// Get returns a point.
func (r QRPoints) Get(ctx context.Context, id int64) (domain.QRPoint, error) {
	return r.one(ctx, `WHERE id = ?`, id)
}

// ByCode returns the point a code belongs to.
func (r QRPoints) ByCode(ctx context.Context, code string) (domain.QRPoint, error) {
	return r.one(ctx, `WHERE code = ?`, code)
}

// ByPremise returns a flat's own point.
func (r QRPoints) ByPremise(ctx context.Context, premiseID int64) (domain.QRPoint, error) {
	return r.one(ctx, `WHERE premise_id = ?`, premiseID)
}

// Shared returns every point but the flats' own.
func (r QRPoints) Shared(ctx context.Context) ([]domain.QRPoint, error) {
	return queryAll(ctx, r.DB, scanPoint, pointSelect+`WHERE kind <> 'premise' ORDER BY id`)
}

// CountPremise counts the flats' own points.
func (r QRPoints) CountPremise(ctx context.Context) (int, error) {
	return queryInt(ctx, r.DB, `SELECT count(*) FROM qr_points WHERE kind = 'premise'`)
}

// Update saves a point's code, name and what it does.
func (r QRPoints) Update(ctx context.Context, p domain.QRPoint) error {
	actions, err := pointActions(p)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE qr_points SET code = ?, name = ?, rings = ?, actions = ? WHERE id = ?`, p.Code, p.Name, p.Rings,
		actions, p.ID)
	return affectedOne(res, err)
}

// Delete removes a point; its rings stay.
func (r QRPoints) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM qr_points WHERE id = ?`, id)
	return affectedOne(res, err)
}

// queryAll reads every row of a query.
func queryAll[T any](ctx context.Context, db DB, scan func(scanner) (T, error), q string, args ...any) ([]T, error) {
	rows, err := db.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

func queryInt(ctx context.Context, db DB, q string, args ...any) (int, error) {
	var n int
	err := db.Q(ctx).QueryRowContext(ctx, q, args...).Scan(&n)
	return n, mapErr(err)
}

const doorCallSelect = `SELECT c.id, c.point_id, c.premise_id, c.outsider, c.outsider_id, c.caller_id, c.who, c.state, c.answer,
	c.answered_by, c.created_at, c.expires_at FROM door_calls c `

func scanDoorCall(s scanner) (domain.DoorCall, error) {
	var (
		c                            domain.DoorCall
		point, outsider, caller, who sql.NullInt64
		created, expires             string
	)
	if err := s.Scan(&c.ID, &point, &c.PremiseID, &c.Outsider, &outsider, &caller, &c.Who, &c.State, &c.Answer, &who, &created, &expires); err != nil {
		return domain.DoorCall{}, mapErr(err)
	}
	c.PointID, c.OutsiderID, c.CallerID, c.AnsweredBy = intPtr(point), intPtr(outsider), intPtr(caller), intPtr(who)
	c.CreatedAt, c.ExpiresAt = parseTime(created), parseTime(expires)
	return c, nil
}

// Create stores a ring and its targets.
func (r DoorCalls) Create(ctx context.Context, c *domain.DoorCall) error {
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO door_calls (point_id, premise_id, outsider, outsider_id, caller_id, who, state,
		answer, answered_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, nullInt(c.PointID), c.PremiseID,
		c.Outsider, nullInt(c.OutsiderID), nullInt(c.CallerID), c.Who, c.State, c.Answer, nullInt(c.AnsweredBy), fmtTime(c.CreatedAt),
		fmtTime(c.ExpiresAt)).Scan(&c.ID); err != nil {
		return mapErr(err)
	}
	for _, t := range c.Targets {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO door_call_targets (call_id, user_id, answer) VALUES (?, ?, ?)`,
			c.ID, t.UserID, t.Answer); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (r DoorCalls) query(ctx context.Context, where string, args ...any) ([]domain.DoorCall, error) {
	cs, err := queryAll(ctx, r.DB, scanDoorCall, doorCallSelect+where, args...)
	if err != nil || len(cs) == 0 {
		return cs, err
	}
	ids := make([]any, len(cs))
	at := map[int64]*domain.DoorCall{}
	for i := range cs {
		ids[i], at[cs[i].ID] = cs[i].ID, &cs[i]
	}
	_, err = queryAll(ctx, r.DB, func(s scanner) (struct{}, error) {
		var id int64
		var t domain.DoorTarget
		if err := s.Scan(&id, &t.UserID, &t.Answer); err != nil {
			return struct{}{}, mapErr(err)
		}
		at[id].Targets = append(at[id].Targets, t)
		return struct{}{}, nil
	}, `SELECT call_id, user_id, answer FROM door_call_targets WHERE call_id IN (?`+strings.Repeat(", ?", len(ids)-1)+`) ORDER BY user_id`, ids...)
	return cs, err
}

// Get returns a ring with its targets.
func (r DoorCalls) Get(ctx context.Context, id int64) (domain.DoorCall, error) {
	cs, err := r.query(ctx, `WHERE c.id = ?`, id)
	if err != nil {
		return domain.DoorCall{}, err
	}
	if len(cs) == 0 {
		return domain.DoorCall{}, domain.ErrNotFound
	}
	return cs[0], nil
}

// Update saves a ring's state, answer and end.
func (r DoorCalls) Update(ctx context.Context, c domain.DoorCall) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE door_calls SET state = ?, answer = ?, answered_by = ?, expires_at = ? WHERE id = ?`,
		c.State, c.Answer, nullInt(c.AnsweredBy), fmtTime(c.ExpiresAt), c.ID)
	return affectedOne(res, err)
}

// SetAnswer saves a resident's answer.
func (r DoorCalls) SetAnswer(ctx context.Context, callID, userID int64, answer string) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE door_call_targets SET answer = ? WHERE call_id = ? AND user_id = ?`, answer, callID, userID)
	return affectedOne(res, err)
}

// Incoming returns the rings that reached a person since a time, newest first.
func (r DoorCalls) Incoming(ctx context.Context, userID int64, since time.Time) ([]domain.DoorCall, error) {
	return r.query(ctx, `WHERE c.created_at >= ? AND c.id IN (SELECT call_id FROM door_call_targets WHERE user_id = ?) ORDER BY c.id DESC LIMIT 100`,
		fmtTime(since), userID)
}

// Due returns the open rings whose time ran out.
func (r DoorCalls) Due(ctx context.Context, now time.Time) ([]domain.DoorCall, error) {
	return r.query(ctx, `WHERE c.state = 'open' AND c.expires_at <= ? ORDER BY c.id`, fmtTime(now))
}

// visitorColumn is the column that names a visitor, and its value.
func visitorColumn(outsiderID, userID int64) (string, int64) {
	if outsiderID != 0 {
		return "outsider_id", outsiderID
	}
	return "caller_id", userID
}

// CountBy counts a visitor's rings since a time, of one flat when premiseID is set.
func (r DoorCalls) CountBy(ctx context.Context, outsiderID, userID, premiseID int64, since time.Time) (int, error) {
	col, who := visitorColumn(outsiderID, userID)
	return queryInt(ctx, r.DB, `SELECT count(*) FROM door_calls WHERE `+col+` = ? AND created_at > ? AND (? = 0 OR premise_id = ?)`,
		who, fmtTime(since), premiseID, premiseID)
}

// SpamFlats counts the flats that marked a visitor's rings as spam since a time.
func (r DoorCalls) SpamFlats(ctx context.Context, outsiderID, userID int64, since time.Time) (int, error) {
	col, who := visitorColumn(outsiderID, userID)
	return queryInt(ctx, r.DB, `SELECT count(DISTINCT c.premise_id) FROM door_calls c JOIN door_call_targets t ON t.call_id = c.id
		WHERE c.`+col+` = ? AND c.created_at > ? AND t.answer = 'spam'`, who, fmtTime(since))
}

// CountByPoint counts the rings since a time by point.
func (r DoorCalls) CountByPoint(ctx context.Context, since time.Time) (map[int64]int, error) {
	out := map[int64]int{}
	_, err := queryAll(ctx, r.DB, func(s scanner) (struct{}, error) {
		var id int64
		var n int
		err := s.Scan(&id, &n)
		out[id] = n
		return struct{}{}, mapErr(err)
	}, `SELECT point_id, count(*) FROM door_calls WHERE point_id IS NOT NULL AND created_at >= ? GROUP BY point_id`, fmtTime(since))
	return out, err
}

// Stats counts the rings since a time.
func (r DoorCalls) Stats(ctx context.Context, since time.Time) (domain.DoorStats, error) {
	var s domain.DoorStats
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), coalesce(sum(state = 'answered'), 0), coalesce(sum(state = 'declined'), 0),
		coalesce(sum(state = 'expired'), 0),
		coalesce(sum(EXISTS (SELECT 1 FROM door_call_targets t WHERE t.call_id = c.id AND t.answer = 'spam')), 0)
		FROM door_calls c WHERE created_at >= ?`, fmtTime(since)).Scan(&s.Calls, &s.Answered, &s.Declined, &s.Missed, &s.Spam)
	return s, mapErr(err)
}

// DeleteBefore drops the rings made before t.
func (r DoorCalls) DeleteBefore(ctx context.Context, t time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM door_calls WHERE created_at < ?`, fmtTime(t))
	return mapErr(err)
}

// AddMessage records a resident's bot message about a ring.
func (r DoorCalls) AddMessage(ctx context.Context, m domain.DoorMessage) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO door_call_messages (call_id, user_id, messenger, chat_id, message_id)
		VALUES (?, ?, ?, ?, ?)`, m.CallID, m.UserID, m.Messenger, m.ChatID, m.MessageID)
	return mapErr(err)
}

// Messages returns the residents' bot messages about a ring.
func (r DoorCalls) Messages(ctx context.Context, callID int64) ([]domain.DoorMessage, error) {
	return queryAll(ctx, r.DB, func(s scanner) (domain.DoorMessage, error) {
		var m domain.DoorMessage
		return m, mapErr(s.Scan(&m.CallID, &m.UserID, &m.Messenger, &m.ChatID, &m.MessageID))
	}, `SELECT call_id, user_id, messenger, chat_id, message_id FROM door_call_messages WHERE call_id = ? ORDER BY user_id`, callID)
}

// Block stops whoever has one of the hashes from ringing a person.
func (r DoorCalls) Block(ctx context.Context, userID int64, who [][]byte, at time.Time) error {
	for _, h := range who {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR IGNORE INTO door_blocks (user_id, who, created_at) VALUES (?, ?, ?)`,
			userID, h, fmtTime(at)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Blocked says whether one of the hashes is blocked for a person.
func (r DoorCalls) Blocked(ctx context.Context, userID int64, who [][]byte) (bool, error) {
	for _, h := range who {
		n, err := queryInt(ctx, r.DB, `SELECT count(*) FROM door_blocks WHERE user_id = ? AND who = ?`, userID, h)
		if err != nil || n > 0 {
			return n > 0, err
		}
	}
	return false, nil
}

// Choices are the residents' own choices for a flat, by user.
func (r DoorCalls) Choices(ctx context.Context, premiseID int64) (map[int64]domain.RingChoice, error) {
	out := map[int64]domain.RingChoice{}
	_, err := queryAll(ctx, r.DB, func(s scanner) (struct{}, error) {
		var (
			c     domain.RingChoice
			ring  sql.NullBool
			muted sql.NullString
		)
		if err := s.Scan(&c.UserID, &c.PremiseID, &ring, &muted); err != nil {
			return struct{}{}, mapErr(err)
		}
		if ring.Valid {
			c.Ring = &ring.Bool
		}
		c.MutedUntil = parseTimePtr(muted)
		out[c.UserID] = c
		return struct{}{}, nil
	}, `SELECT user_id, premise_id, ring, muted_until FROM door_rings WHERE premise_id = ?`, premiseID)
	return out, err
}

// SaveChoice stores a resident's choice for a flat; one that says nothing is dropped.
func (r DoorCalls) SaveChoice(ctx context.Context, c domain.RingChoice) error {
	if c.Ring == nil && c.MutedUntil == nil {
		_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM door_rings WHERE user_id = ? AND premise_id = ?`, c.UserID, c.PremiseID)
		return mapErr(err)
	}
	var ring any
	if c.Ring != nil {
		ring = boolInt(*c.Ring)
	}
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO door_rings (user_id, premise_id, ring, muted_until) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, premise_id) DO UPDATE SET ring = excluded.ring, muted_until = excluded.muted_until`,
		c.UserID, c.PremiseID, ring, fmtTimePtr(c.MutedUntil))
	return mapErr(err)
}

const signSelect = `SELECT id, name, kind, house_id, svg, enabled, updated_at FROM sign_templates `

func scanSign(s scanner) (domain.SignTemplate, error) {
	var (
		t     domain.SignTemplate
		house sql.NullInt64
		at    string
	)
	if err := s.Scan(&t.ID, &t.Name, &t.Kind, &house, &t.SVG, &t.Enabled, &at); err != nil {
		return domain.SignTemplate{}, mapErr(err)
	}
	t.HouseID, t.UpdatedAt = house.Int64, parseTime(at)
	return t, nil
}

// List returns every template, oldest first.
func (r SignTemplates) List(ctx context.Context) ([]domain.SignTemplate, error) {
	return queryAll(ctx, r.DB, scanSign, signSelect+`ORDER BY id`)
}

// Get returns a template.
func (r SignTemplates) Get(ctx context.Context, id int64) (domain.SignTemplate, error) {
	return scanSign(r.DB.Q(ctx).QueryRowContext(ctx, signSelect+`WHERE id = ?`, id))
}

// Save creates a template (ID 0) or changes one.
func (r SignTemplates) Save(ctx context.Context, t *domain.SignTemplate) error {
	var house any
	if t.HouseID != 0 {
		house = t.HouseID
	}
	at := fmtTime(t.UpdatedAt)
	if t.ID == 0 {
		return mapErr(r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO sign_templates (name, kind, house_id, svg, enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, t.Name, t.Kind, house, t.SVG, boolInt(t.Enabled), at, at).Scan(&t.ID))
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE sign_templates SET name = ?, kind = ?, house_id = ?, svg = ?, enabled = ?, updated_at = ?
		WHERE id = ?`, t.Name, t.Kind, house, t.SVG, boolInt(t.Enabled), at, t.ID)
	return affectedOne(res, err)
}

// Delete removes a template.
func (r SignTemplates) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM sign_templates WHERE id = ?`, id)
	return affectedOne(res, err)
}
