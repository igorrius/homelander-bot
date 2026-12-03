package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Contributions implements domain.ContributionRepo.
type Contributions struct{ DB DB }

var _ domain.ContributionRepo = Contributions{}

const contributionColumns = `id, project_id, stage_id, premise_id, other_name, amount, day, way, note, state, reason, origin,
	created_by, confirmed_by, updated_by, created_at, decided_at, updated_at`

func scanContribution(s scanner) (domain.Contribution, error) {
	var (
		c                      domain.Contribution
		premise, by, conf, upd sql.NullInt64
		way, state, origin, cr string
		decided                sql.NullString
		updated                string
	)
	if err := s.Scan(&c.ID, &c.ProjectID, &c.StageID, &premise, &c.OtherName, &c.Amount, &c.Day, &way, &c.Note, &state, &c.Reason,
		&origin, &by, &conf, &upd, &cr, &decided, &updated); err != nil {
		return c, mapErr(err)
	}
	c.PremiseID, c.CreatedBy, c.ConfirmedBy, c.UpdatedBy = intPtr(premise), intPtr(by), intPtr(conf), intPtr(upd)
	c.Way, c.State, c.Origin = domain.PayWayKind(way), domain.ContributionState(state), domain.ContributionOrigin(origin)
	c.CreatedAt, c.DecidedAt, c.UpdatedAt = parseTime(cr), parseTimePtr(decided), parseTime(updated)
	return c, nil
}

// Create inserts c and sets its ID.
func (r Contributions) Create(ctx context.Context, c *domain.Contribution) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_contributions (project_id, stage_id, premise_id, other_name, amount,
		day, way, note, state, reason, origin, created_by, confirmed_by, updated_by, created_at, decided_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ProjectID, c.StageID, nullInt(c.PremiseID), c.OtherName, c.Amount, c.Day, string(c.Way), c.Note, string(c.State), c.Reason,
		string(c.Origin), nullInt(c.CreatedBy), nullInt(c.ConfirmedBy), nullInt(c.UpdatedBy), fmtTime(c.CreatedAt),
		fmtTimePtr(c.DecidedAt), fmtTime(c.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	c.ID, err = res.LastInsertId()
	return err
}

// Update writes c's fields (not its project, origin or creator).
func (r Contributions) Update(ctx context.Context, c *domain.Contribution) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_contributions SET stage_id = ?, premise_id = ?, other_name = ?, amount = ?,
		day = ?, way = ?, note = ?, state = ?, reason = ?, confirmed_by = ?, updated_by = ?, decided_at = ?, updated_at = ? WHERE id = ?`,
		c.StageID, nullInt(c.PremiseID), c.OtherName, c.Amount, c.Day, string(c.Way), c.Note, string(c.State), c.Reason,
		nullInt(c.ConfirmedBy), nullInt(c.UpdatedBy), fmtTimePtr(c.DecidedAt), fmtTime(c.UpdatedAt), c.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns one contribution.
func (r Contributions) Get(ctx context.Context, id int64) (domain.Contribution, error) {
	return scanContribution(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+contributionColumns+` FROM project_contributions WHERE id = ?`, id))
}

// List returns contributions and their number.
func (r Contributions) List(ctx context.Context, f domain.ContributionFilter) ([]domain.Contribution, int, error) {
	var where []string
	var args []any
	add := func(w string, a ...any) { where, args = append(where, w), append(args, a...) }
	if f.ProjectID != 0 {
		add("project_id = ?", f.ProjectID)
	}
	if f.ProjectIDs != nil {
		w, a := inList("project_id", f.ProjectIDs, func(id int64) any { return id })
		add(w, a...)
	}
	if f.StageID != 0 {
		add("stage_id = ?", f.StageID)
	}
	if len(f.States) > 0 {
		w, a := inList("state", f.States, func(s domain.ContributionState) any { return string(s) })
		add(w, a...)
	}
	if f.CreatedBy != 0 {
		add("created_by = ?", f.CreatedBy)
	}
	if f.Origin != "" {
		add("origin = ?", string(f.Origin))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM project_contributions`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := " ORDER BY id DESC"
	if f.OldestFirst {
		order = " ORDER BY id"
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+contributionColumns+` FROM project_contributions`+cond+order+` LIMIT ? OFFSET ?`,
		append(args, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Contribution{}
	for rows.Next() {
		c, err := scanContribution(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// AddEvent appends a version to a contribution's history.
func (r Contributions) AddEvent(ctx context.Context, e *domain.ContributionEvent) error {
	snap, err := json.Marshal(e.Snapshot)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_contribution_history (contribution_id, at, by_user, action, snapshot, reason)
		VALUES (?, ?, ?, ?, ?, ?)`, e.ContributionID, fmtTime(e.At), nullInt(e.By), e.Action, string(snap), e.Reason)
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Events returns a contribution's history, oldest first.
func (r Contributions) Events(ctx context.Context, contributionID int64) ([]domain.ContributionEvent, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, contribution_id, at, by_user, action, snapshot, reason
		FROM project_contribution_history WHERE contribution_id = ? ORDER BY id`, contributionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ContributionEvent{}
	for rows.Next() {
		var (
			e        domain.ContributionEvent
			at, snap string
			by       sql.NullInt64
		)
		if err := rows.Scan(&e.ID, &e.ContributionID, &at, &by, &e.Action, &snap, &e.Reason); err != nil {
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

// Sums returns each stage's money of a project.
func (r Contributions) Sums(ctx context.Context, projectID int64) (map[int64]domain.StageSums, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT stage_id,
		coalesce(sum(CASE WHEN state = 'confirmed' THEN amount END), 0),
		coalesce(sum(CASE WHEN state = 'confirmed' AND premise_id IS NULL THEN amount END), 0),
		coalesce(sum(CASE WHEN state = 'pending' THEN amount END), 0),
		count(CASE WHEN state = 'pending' THEN 1 END)
		FROM project_contributions WHERE project_id = ? AND state IN ('confirmed', 'pending') GROUP BY stage_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]domain.StageSums{}
	for rows.Next() {
		var id int64
		var s domain.StageSums
		if err := rows.Scan(&id, &s.Collected, &s.OtherSources, &s.Pending, &s.PendingCount); err != nil {
			return nil, err
		}
		out[id] = s
	}
	return out, rows.Err()
}

// OtherSources returns the confirmed money of other sources by stage and name.
func (r Contributions) OtherSources(ctx context.Context, projectID int64) ([]domain.OtherSourceSum, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT stage_id, other_name, sum(amount) FROM project_contributions
		WHERE project_id = ? AND state = 'confirmed' AND premise_id IS NULL GROUP BY stage_id, other_name ORDER BY other_name, stage_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.OtherSourceSum{}
	for rows.Next() {
		var s domain.OtherSourceSum
		if err := rows.Scan(&s.StageID, &s.Name, &s.Amount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Contributed counts the counted premises with a confirmed contribution, per stage and in all.
func (r Contributions) Contributed(ctx context.Context, projectID int64, q domain.ScopeQuery) (map[int64]int, int, error) {
	where, args := scopeWhere(q)
	from := ` FROM project_contributions c JOIN premises p ON p.id = c.premise_id LEFT JOIN houses h ON h.id = p.house_id
		WHERE c.project_id = ? AND c.state = 'confirmed' AND ` + where
	all := append([]any{projectID}, args...)
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT c.stage_id, count(DISTINCT c.premise_id)`+from+` GROUP BY c.stage_id`, all...)
	if err != nil {
		return nil, 0, err
	}
	per := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		per[id] = n
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	var total int
	err = r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT c.premise_id)`+from, all...).Scan(&total)
	return per, total, err
}

// CountedAmong returns those of the premises that count for q, in the given order.
func (r Contributions) CountedAmong(ctx context.Context, q domain.ScopeQuery, premiseIDs []int64) ([]int64, error) {
	out := []int64{}
	if len(premiseIDs) == 0 {
		return out, nil
	}
	where, args := scopeWhere(q)
	in, ids := inList("p.id", premiseIDs, func(id int64) any { return id })
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT p.id FROM premises p LEFT JOIN houses h ON h.id = p.house_id WHERE `+in+` AND `+where,
		append(ids, args...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	found := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range premiseIDs {
		if found[id] {
			out = append(out, id)
			delete(found, id)
		}
	}
	return out, nil
}

// CountedAreas returns how many counted premises have a total area and the sum of those areas.
func (r Contributions) CountedAreas(ctx context.Context, q domain.ScopeQuery) (int, int64, error) {
	where, args := scopeWhere(q)
	var n int
	var sum int64
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(p.area_total), coalesce(sum(p.area_total), 0)
		FROM premises p LEFT JOIN houses h ON h.id = p.house_id WHERE p.area_total > 0 AND `+where, args...).Scan(&n, &sum)
	return n, sum, err
}

// PremiseTotals returns the confirmed money of each premise to the project.
func (r Contributions) PremiseTotals(ctx context.Context, projectID int64, premiseIDs []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(premiseIDs) == 0 {
		return out, nil
	}
	in, ids := inList("premise_id", premiseIDs, func(id int64) any { return id })
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT premise_id, sum(amount) FROM project_contributions
		WHERE project_id = ? AND state = 'confirmed' AND `+in+` GROUP BY premise_id`, append([]any{projectID}, ids...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, sum int64
		if err := rows.Scan(&id, &sum); err != nil {
			return nil, err
		}
		out[id] = sum
	}
	return out, rows.Err()
}

// Contributors returns the premises with a confirmed contribution to the project.
func (r Contributions) Contributors(ctx context.Context, projectID int64) ([]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT DISTINCT premise_id FROM project_contributions
		WHERE project_id = ? AND state = 'confirmed' AND premise_id IS NOT NULL ORDER BY premise_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CountedPremises returns the ids of the premises that count for q, by id.
func (r Contributions) CountedPremises(ctx context.Context, q domain.ScopeQuery) ([]int64, error) {
	where, args := scopeWhere(q)
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT p.id FROM premises p LEFT JOIN houses h ON h.id = p.house_id WHERE `+where+
		` ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PremiseMoney returns each premise's confirmed and pending money per stage of a project.
func (r Contributions) PremiseMoney(ctx context.Context, projectID int64) ([]domain.PremiseStageMoney, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT premise_id, stage_id,
		coalesce(sum(CASE WHEN state = 'confirmed' THEN amount END), 0),
		coalesce(sum(CASE WHEN state = 'pending' THEN amount END), 0)
		FROM project_contributions WHERE project_id = ? AND premise_id IS NOT NULL AND state IN ('confirmed', 'pending')
		GROUP BY premise_id, stage_id ORDER BY premise_id, stage_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.PremiseStageMoney{}
	for rows.Next() {
		var m domain.PremiseStageMoney
		if err := rows.Scan(&m.PremiseID, &m.StageID, &m.Confirmed, &m.Pending); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// StageInUse reports whether a stage has contributions that are not withdrawn.
func (r Contributions) StageInUse(ctx context.Context, stageID int64) (bool, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM project_contributions WHERE stage_id = ? AND state <> 'withdrawn'`,
		stageID).Scan(&n)
	return n > 0, err
}

// AddMessage records a team member's bot message about a contribution.
func (r Contributions) AddMessage(ctx context.Context, m domain.ContributionMessage) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO project_contribution_messages (contribution_id, messenger, chat_id,
		message_id, user_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`, m.ContributionID, m.Messenger, m.To.ChatID, m.MessageID,
		nullInt(m.UserID), fmtTime(m.CreatedAt))
	return mapErr(err)
}

// Messages returns the bot messages about a contribution.
func (r Contributions) Messages(ctx context.Context, contributionID int64) ([]domain.ContributionMessage, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT contribution_id, messenger, chat_id, message_id, user_id, created_at
		FROM project_contribution_messages WHERE contribution_id = ? ORDER BY created_at, message_id`, contributionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ContributionMessage{}
	for rows.Next() {
		var (
			m  domain.ContributionMessage
			u  sql.NullInt64
			at string
		)
		if err := rows.Scan(&m.ContributionID, &m.Messenger, &m.To.ChatID, &m.MessageID, &u, &at); err != nil {
			return nil, err
		}
		m.UserID, m.CreatedAt = intPtr(u), parseTime(at)
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetWait makes w the one wait of its person.
func (r Contributions) SetWait(ctx context.Context, w domain.ReasonWait) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO project_reason_waits (messenger, external_id, contribution_id, chat_id,
		message_id, until) VALUES (?, ?, ?, ?, ?, ?)`, w.Messenger, w.ExternalID, w.ContributionID, w.ChatID, w.MessageID, fmtTime(w.Until))
	return mapErr(err)
}

// Wait returns the person's wait whose time has not passed.
func (r Contributions) Wait(ctx context.Context, messenger, externalID string, now time.Time) (domain.ReasonWait, error) {
	w := domain.ReasonWait{Messenger: messenger, ExternalID: externalID}
	var until string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT contribution_id, chat_id, message_id, until FROM project_reason_waits
		WHERE messenger = ? AND external_id = ? AND until > ?`, messenger, externalID, fmtTime(now)).
		Scan(&w.ContributionID, &w.ChatID, &w.MessageID, &until)
	if err != nil {
		return w, mapErr(err)
	}
	w.Until = parseTime(until)
	return w, nil
}

// DropWait forgets the person's wait.
func (r Contributions) DropWait(ctx context.Context, messenger, externalID string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM project_reason_waits WHERE messenger = ? AND external_id = ?`, messenger, externalID)
	return err
}

// AnonymizeBy takes a resident off the contributions they entered.
func (r Contributions) AnonymizeBy(ctx context.Context, userID int64) error {
	q := r.DB.Q(ctx)
	if _, err := q.ExecContext(ctx, `UPDATE project_contribution_history
		SET by_user = CASE WHEN by_user = ? THEN NULL ELSE by_user END, snapshot = json_set(snapshot, '$.note', '')
		WHERE contribution_id IN (SELECT id FROM project_contributions WHERE created_by = ? AND origin = 'resident')`,
		userID, userID); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE project_contributions SET note = '', created_by = NULL,
		updated_by = CASE WHEN updated_by = ? THEN NULL ELSE updated_by END WHERE created_by = ? AND origin = 'resident'`, userID, userID)
	return err
}
