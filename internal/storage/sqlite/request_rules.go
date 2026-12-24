package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Rules lists the rules that open requests from events; topic "" is all of them, else the enabled ones on that topic.
func (r Requests) Rules(ctx context.Context, topic string) ([]domain.RequestRule, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, enabled, data, updated_at, fired_at, last_error FROM request_rules
		WHERE ? = '' OR (topic = ? AND enabled = 1) ORDER BY id`, topic, topic)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.RequestRule{}
	for rows.Next() {
		var (
			x                    domain.RequestRule
			id                   int64
			on                   int
			data, updated, fired string
			lastErr              string
		)
		if err := rows.Scan(&id, &on, &data, &updated, &fired, &lastErr); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &x); err != nil {
			return nil, err
		}
		x.ID, x.Enabled, x.UpdatedAt, x.LastError = id, on == 1, parseTime(updated), lastErr
		if fired != "" {
			at := parseTime(fired)
			x.FiredAt = &at
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SaveRule inserts (ID 0) or updates a rule; a saved rule starts watching afresh.
func (r Requests) SaveRule(ctx context.Context, x *domain.RequestRule) error {
	data, err := json.Marshal(x)
	if err != nil {
		return err
	}
	if x.ID != 0 {
		if err := affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_rules SET topic = ?, enabled = ?, data = ?, updated_at = ?,
			last_error = '' WHERE id = ?`, x.Topic, boolInt(x.Enabled), string(data), fmtTime(x.UpdatedAt), x.ID)); err != nil {
			return err
		}
		_, err = r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_rule_states WHERE rule_id = ?`, x.ID)
		return mapErr(err)
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_rules (topic, enabled, data, updated_at) VALUES (?, ?, ?, ?)`,
		x.Topic, boolInt(x.Enabled), string(data), fmtTime(x.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	x.ID, err = res.LastInsertId()
	return err
}

// DeleteRule deletes a rule with what it watches.
func (r Requests) DeleteRule(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_rules WHERE id = ?`, id))
}

// RuleRan keeps when a rule last opened a request, or why it could not.
func (r Requests) RuleRan(ctx context.Context, id int64, at time.Time, problem string) error {
	if problem != "" {
		return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_rules SET last_error = ? WHERE id = ?`, problem, id))
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_rules SET fired_at = ?, last_error = '' WHERE id = ?`, fmtTime(at), id))
}

const ruleStateCols = `rule_id, key, since, opened, hops, payload`

func scanRuleState(s interface{ Scan(...any) error }) (domain.RequestRuleState, error) {
	var (
		x              domain.RequestRuleState
		since, payload string
		opened         int
	)
	err := s.Scan(&x.RuleID, &x.Key, &since, &opened, &x.Hops, &payload)
	x.Since, x.Opened, x.Payload = parseTime(since), opened == 1, json.RawMessage(payload)
	return x, mapErr(err)
}

// RuleState returns what a rule sees of a key; ErrNotFound: nothing.
func (r Requests) RuleState(ctx context.Context, rule int64, key string) (domain.RequestRuleState, error) {
	return scanRuleState(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+ruleStateCols+` FROM request_rule_states WHERE rule_id = ? AND key = ?`, rule, key))
}

// WaitingRuleStates returns the conditions that hold and have opened nothing yet, the oldest first.
func (r Requests) WaitingRuleStates(ctx context.Context) ([]domain.RequestRuleState, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+ruleStateCols+` FROM request_rule_states WHERE opened = 0 ORDER BY since`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.RequestRuleState{}
	for rows.Next() {
		x, err := scanRuleState(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// CountRuleStates counts the keys a rule sees now.
func (r Requests) CountRuleStates(ctx context.Context, rule int64) (int, error) {
	var n sql.NullInt64
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM request_rule_states WHERE rule_id = ?`, rule).Scan(&n)
	return int(n.Int64), mapErr(err)
}

// SetRuleState inserts or replaces what a rule sees of a key.
func (r Requests) SetRuleState(ctx context.Context, x domain.RequestRuleState) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_rule_states (`+ruleStateCols+`) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (rule_id, key) DO UPDATE SET since = excluded.since, opened = excluded.opened, hops = excluded.hops,
		payload = excluded.payload`, x.RuleID, x.Key, fmtTime(x.Since), boolInt(x.Opened), x.Hops, string(x.Payload))
	return mapErr(err)
}

// DropRuleState forgets a key.
func (r Requests) DropRuleState(ctx context.Context, rule int64, key string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_rule_states WHERE rule_id = ? AND key = ?`, rule, key)
	return mapErr(err)
}
