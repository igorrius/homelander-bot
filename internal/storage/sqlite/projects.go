package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Projects implements domain.ProjectRepo.
type Projects struct{ DB DB }

var _ domain.ProjectRepo = Projects{}

const projectColumns = `id, title, summary, description, cover_asset_id, status, scope, premise_types, planned_start,
	planned_end, actual_end, pay_ways, show_contributors, show_expenses, show_on_site, site_page, published_at,
	collection_on, expenses_on, progress, show_balance, estimate_on, show_estimate,
	created_by, updated_by, created_at, updated_at`

const projectSet = `title = ?, summary = ?, description = ?, cover_asset_id = ?, status = ?, scope = ?, premise_types = ?,
	planned_start = ?, planned_end = ?, actual_end = ?, pay_ways = ?, show_contributors = ?, show_expenses = ?,
	show_on_site = ?, site_page = ?, published_at = ?, collection_on = ?, expenses_on = ?, progress = ?, show_balance = ?,
	estimate_on = ?, show_estimate = ?, updated_by = ?, updated_at = ?`

func nullDay(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func scanProject(s scanner) (domain.Project, error) {
	var (
		p                     domain.Project
		cover, by1, by2       sql.NullInt64
		progress              sql.NullInt64
		status, scope         string
		types, ways           string
		start, end, actualEnd sql.NullString
		published             sql.NullString
		cr, upd               string
	)
	if err := s.Scan(&p.ID, &p.Title, &p.Summary, &p.Description, &cover, &status, &scope, &types, &start, &end, &actualEnd,
		&ways, &p.ShowContributors, &p.ShowExpenses, &p.ShowOnSite, &p.SitePage, &published,
		&p.CollectionOn, &p.ExpensesOn, &progress, &p.ShowBalance, &p.EstimateOn, &p.ShowEstimate, &by1, &by2, &cr, &upd); err != nil {
		return domain.Project{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(types), &p.PremiseTypes); err != nil {
		return domain.Project{}, err
	}
	if err := json.Unmarshal([]byte(ways), &p.PayWays); err != nil {
		return domain.Project{}, err
	}
	p.CoverAssetID, p.CreatedBy, p.UpdatedBy = intPtr(cover), intPtr(by1), intPtr(by2)
	if progress.Valid {
		v := int(progress.Int64)
		p.Progress = &v
	}
	p.Status, p.Scope = domain.ProjectStatus(status), domain.ProjectScope(scope)
	p.PlannedStart, p.PlannedEnd, p.ActualEnd = start.String, end.String, actualEnd.String
	p.PublishedAt, p.CreatedAt, p.UpdatedAt = parseTimePtr(published), parseTime(cr), parseTime(upd)
	return p, nil
}

func projectArgs(p *domain.Project) ([]any, error) {
	if p.PremiseTypes == nil {
		p.PremiseTypes = []domain.PremiseType{}
	}
	if p.PayWays == nil {
		p.PayWays = []domain.PayWay{}
	}
	types, err := jsonArg(p.PremiseTypes)
	if err != nil {
		return nil, err
	}
	ways, err := jsonArg(p.PayWays)
	if err != nil {
		return nil, err
	}
	return []any{p.Title, p.Summary, p.Description, nullInt(p.CoverAssetID), string(p.Status), string(p.Scope), types,
		nullDay(p.PlannedStart), nullDay(p.PlannedEnd), nullDay(p.ActualEnd), ways, p.ShowContributors, p.ShowExpenses,
		p.ShowOnSite, p.SitePage, fmtTimePtr(p.PublishedAt), p.CollectionOn, p.ExpensesOn, progressArg(p.Progress), p.ShowBalance, p.EstimateOn, p.ShowEstimate, nullInt(p.UpdatedBy),
		fmtTime(p.UpdatedAt)}, nil
}

func progressArg(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

// Create inserts p with its links and sets its ID.
func (r Projects) Create(ctx context.Context, p *domain.Project) error {
	args, err := projectArgs(p)
	if err != nil {
		return err
	}
	cols := strings.ReplaceAll(projectSet, " = ?", "")
	q := `INSERT INTO projects (` + cols + `, created_by, created_at) VALUES (?` + strings.Repeat(", ?", len(args)+1) + `)`
	res, err := r.DB.Q(ctx).ExecContext(ctx, q, append(args, nullInt(p.CreatedBy), fmtTime(p.CreatedAt))...)
	if err != nil {
		return mapErr(err)
	}
	if p.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	return r.putLinks(ctx, p)
}

// Update writes p with its links.
func (r Projects) Update(ctx context.Context, p *domain.Project) error {
	args, err := projectArgs(p)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE projects SET `+projectSet+` WHERE id = ?`, append(args, p.ID)...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return r.putLinks(ctx, p)
}

func (r Projects) putLinks(ctx context.Context, p *domain.Project) error {
	q := r.DB.Q(ctx)
	for _, l := range []struct {
		table, col string
		ids        []int64
	}{{"project_houses", "house_id", p.HouseIDs}, {"project_entrances", "entrance_id", p.EntranceIDs}, {"project_polls", "poll_id", p.PollIDs},
		{"project_labels", "label_id", p.LabelIDs}} {
		if _, err := q.ExecContext(ctx, `DELETE FROM `+l.table+` WHERE project_id = ?`, p.ID); err != nil {
			return err
		}
		for i, id := range l.ids {
			var err error
			if l.table == "project_polls" {
				_, err = q.ExecContext(ctx, `INSERT INTO project_polls (project_id, poll_id, position) VALUES (?, ?, ?)`, p.ID, id, i)
			} else {
				_, err = q.ExecContext(ctx, `INSERT INTO `+l.table+` (project_id, `+l.col+`) VALUES (?, ?)`, p.ID, id)
			}
			if err != nil {
				return mapErr(err)
			}
		}
	}
	return nil
}

func (r Projects) ids(ctx context.Context, q string, id int64) ([]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []int64{}
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r Projects) loadLinks(ctx context.Context, p *domain.Project) error {
	var err error
	if p.HouseIDs, err = r.ids(ctx, `SELECT house_id FROM project_houses WHERE project_id = ? ORDER BY house_id`, p.ID); err != nil {
		return err
	}
	if p.EntranceIDs, err = r.ids(ctx, `SELECT entrance_id FROM project_entrances WHERE project_id = ? ORDER BY entrance_id`, p.ID); err != nil {
		return err
	}
	if p.PollIDs, err = r.ids(ctx, `SELECT poll_id FROM project_polls WHERE project_id = ? ORDER BY position, poll_id`, p.ID); err != nil {
		return err
	}
	p.LabelIDs, err = r.ids(ctx, `SELECT label_id FROM project_labels WHERE project_id = ? ORDER BY label_id`, p.ID)
	return err
}

// Get returns a project with its links.
func (r Projects) Get(ctx context.Context, id int64) (domain.Project, error) {
	p, err := scanProject(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+projectColumns+` FROM projects WHERE id = ?`, id))
	if err != nil {
		return p, err
	}
	return p, r.loadLinks(ctx, &p)
}

// Delete removes a project; its stages, team and links go with it.
func (r Projects) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func inList[T any](col string, vals []T, conv func(T) any) (string, []any) {
	if len(vals) == 0 {
		return "0", nil
	}
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = conv(v)
	}
	return col + ` IN (?` + strings.Repeat(", ?", len(vals)-1) + `)`, args
}

// List returns projects newest first and their number.
func (r Projects) List(ctx context.Context, f domain.ProjectFilter) ([]domain.Project, int, error) {
	var where []string
	var args []any
	if len(f.Statuses) > 0 {
		w, a := inList("status", f.Statuses, func(s domain.ProjectStatus) any { return string(s) })
		where, args = append(where, w), append(args, a...)
	}
	if f.Published != nil {
		if *f.Published {
			where = append(where, "published_at IS NOT NULL")
		} else {
			where = append(where, "published_at IS NULL")
		}
	}
	if f.IDs != nil {
		w, a := inList("id", f.IDs, func(id int64) any { return id })
		where, args = append(where, w), append(args, a...)
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM projects`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+projectColumns+` FROM projects`+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	out := []domain.Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	_ = rows.Close()
	for i := range out {
		if err := r.loadLinks(ctx, &out[i]); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

// stageColumns: a target that follows the estimate is always computed from its live lines (none: no target), with
// the rounding of domain.EstimateLine.Sum.
const stageColumns = `id, project_id, position, hidden, title, status,
	CASE target_from_estimate WHEN 1 THEN (SELECT nullif(sum((l.qty * l.price + 500) / 1000), 0) FROM project_estimate_lines l
		WHERE l.stage_id = project_stages.id AND l.deleted_at IS NULL) ELSE target END,
	target_from_estimate, collection_open, suggest, closed_note, closed_by, closed_at,
	created_at, updated_at`

func scanStage(s scanner) (domain.ProjectStage, error) {
	var (
		st               domain.ProjectStage
		status, suggest  string
		target, closedBy sql.NullInt64
		closedAt         sql.NullString
		cr, upd          string
	)
	if err := s.Scan(&st.ID, &st.ProjectID, &st.Position, &st.Hidden, &st.Title, &status, &target, &st.TargetFromEstimate, &st.CollectionOpen,
		&suggest, &st.ClosedNote, &closedBy, &closedAt, &cr, &upd); err != nil {
		return st, mapErr(err)
	}
	st.Status, st.Suggest, st.Target = domain.ProjectStatus(status), domain.SuggestMode(suggest), intPtr(target)
	st.ClosedBy, st.ClosedAt = intPtr(closedBy), parseTimePtr(closedAt)
	st.CreatedAt, st.UpdatedAt = parseTime(cr), parseTime(upd)
	return st, nil
}

// Stages returns a project's stages by position.
func (r Projects) Stages(ctx context.Context, projectID int64) ([]domain.ProjectStage, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+stageColumns+` FROM project_stages WHERE project_id = ? ORDER BY position, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ProjectStage{}
	for rows.Next() {
		st, err := scanStage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// targetArg is a stage's own target: none while its target follows the estimate.
func targetArg(s *domain.ProjectStage) any {
	if s.TargetFromEstimate {
		return nil
	}
	return nullInt(s.Target)
}

func suggestArg(m domain.SuggestMode) string {
	if m == "" {
		return string(domain.SuggestNone)
	}
	return string(m)
}

// CreateStage inserts a stage and sets its ID.
func (r Projects) CreateStage(ctx context.Context, s *domain.ProjectStage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_stages (project_id, position, hidden, title, status, target,
		target_from_estimate, collection_open, suggest, closed_note, closed_by, closed_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ProjectID, s.Position, s.Hidden, s.Title, string(s.Status), targetArg(s), s.TargetFromEstimate, s.CollectionOpen, suggestArg(s.Suggest),
		s.ClosedNote, nullInt(s.ClosedBy), fmtTimePtr(s.ClosedAt), fmtTime(s.CreatedAt), fmtTime(s.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	s.ID, err = res.LastInsertId()
	return err
}

// UpdateStage writes a stage's fields (not its project).
func (r Projects) UpdateStage(ctx context.Context, s *domain.ProjectStage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_stages SET position = ?, hidden = ?, title = ?, status = ?, target = ?,
		target_from_estimate = ?, collection_open = ?, suggest = ?, closed_note = ?, closed_by = ?, closed_at = ?, updated_at = ? WHERE id = ?`,
		s.Position, s.Hidden, s.Title, string(s.Status), targetArg(s), s.TargetFromEstimate, s.CollectionOpen, suggestArg(s.Suggest),
		s.ClosedNote, nullInt(s.ClosedBy), fmtTimePtr(s.ClosedAt), fmtTime(s.UpdatedAt), s.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// DeleteStage removes a stage.
func (r Projects) DeleteStage(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM project_stages WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Team returns a project's members by user id.
func (r Projects) Team(ctx context.Context, projectID int64) ([]domain.TeamMember, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT project_id, user_id, money, work, manage, added_by, added_at
		FROM project_team WHERE project_id = ? ORDER BY user_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.TeamMember{}
	for rows.Next() {
		var (
			m  domain.TeamMember
			by sql.NullInt64
			at string
		)
		if err := rows.Scan(&m.ProjectID, &m.UserID, &m.Perms.Money, &m.Perms.Work, &m.Perms.Manage, &by, &at); err != nil {
			return nil, err
		}
		m.AddedBy, m.AddedAt = intPtr(by), parseTime(at)
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetTeam makes the team exactly these members.
func (r Projects) SetTeam(ctx context.Context, projectID int64, members []domain.TeamMember) error {
	q := r.DB.Q(ctx)
	if _, err := q.ExecContext(ctx, `DELETE FROM project_team WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	for _, m := range members {
		if _, err := q.ExecContext(ctx, `INSERT INTO project_team (project_id, user_id, money, work, manage, added_by, added_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, projectID, m.UserID, m.Perms.Money, m.Perms.Work, m.Perms.Manage, nullInt(m.AddedBy),
			fmtTime(m.AddedAt)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// TeamOf returns the user's permissions by project id.
func (r Projects) TeamOf(ctx context.Context, userID int64) (map[int64]domain.ProjectPerms, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT project_id, money, work, manage FROM project_team WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]domain.ProjectPerms{}
	for rows.Next() {
		var id int64
		var p domain.ProjectPerms
		if err := rows.Scan(&id, &p.Money, &p.Work, &p.Manage); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}

// scopeWhere is the condition on premises p (joined with houses h) that count for q (§4.2): their type is one of
// q's, their house is not archived, and they are in the scope; community premises count only community-wide.
func scopeWhere(q domain.ScopeQuery) (string, []any) {
	if len(q.Types) == 0 {
		return "0", nil
	}
	typeCond, args := inList("p.type", q.Types, func(t domain.PremiseType) any { return string(t) })
	where := typeCond + ` AND (p.house_id IS NULL OR h.archived = 0)`
	switch q.Scope {
	case domain.ScopeHouses:
		w, a := inList("p.house_id", q.HouseIDs, func(id int64) any { return id })
		where, args = where+" AND "+w, append(args, a...)
	case domain.ScopeEntrances:
		w, a := inList("p.entrance_id", q.EntranceIDs, func(id int64) any { return id })
		where, args = where+" AND "+w, append(args, a...)
	}
	return where, args
}

// CountPremises counts the premises that count for a scope (§4.2).
func (r Projects) CountPremises(ctx context.Context, scope domain.ProjectScope, houseIDs, entranceIDs []int64, types []domain.PremiseType) (int, error) {
	where, args := scopeWhere(domain.ScopeQuery{Scope: scope, HouseIDs: houseIDs, EntranceIDs: entranceIDs, Types: types})
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM premises p LEFT JOIN houses h ON h.id = p.house_id WHERE `+where, args...).Scan(&n)
	return n, err
}
