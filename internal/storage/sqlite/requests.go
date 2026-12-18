package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Requests implements domain.RequestRepo.
type Requests struct{ DB DB }

var _ domain.RequestRepo = Requests{}

// ---- catalog ----

// Categories returns the categories in their order, with their teams.
func (r Requests) Categories(ctx context.Context, withArchived bool) ([]domain.RequestCategory, error) {
	q := `SELECT id, name, icon, default_urgency_id, residents_may_file, process, position, archived, distribution,
		notify_label_id FROM request_categories`
	if !withArchived {
		q += ` WHERE archived = 0`
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY position, id`)
	if err != nil {
		return nil, mapErr(err)
	}
	out := []domain.RequestCategory{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	teams, err := r.teams(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].TeamRoleIDs = append([]int64{}, teams[out[i].ID]...)
	}
	return out, nil
}

func scanCategory(s scanner) (domain.RequestCategory, error) {
	var (
		c        domain.RequestCategory
		urg, lbl sql.NullInt64
		may, arc int
	)
	if err := s.Scan(&c.ID, &c.Name, &c.Icon, &urg, &may, &c.Process, &c.Position, &arc, &c.Distribution, &lbl); err != nil {
		return c, mapErr(err)
	}
	c.DefaultUrgencyID, c.ResidentsMayFile, c.Archived, c.NotifyLabelID = intPtr(urg), may == 1, arc == 1, intPtr(lbl)
	return c, nil
}

func (r Requests) teams(ctx context.Context) (map[int64][]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT category_id, role_id FROM request_category_roles ORDER BY role_id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]int64{}
	for rows.Next() {
		var c, role int64
		if err := rows.Scan(&c, &role); err != nil {
			return nil, err
		}
		out[c] = append(out[c], role)
	}
	return out, rows.Err()
}

// Category returns a category with its team.
func (r Requests) Category(ctx context.Context, id int64) (domain.RequestCategory, error) {
	c, err := scanCategory(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id, name, icon, default_urgency_id, residents_may_file,
		process, position, archived, distribution, notify_label_id FROM request_categories WHERE id = ?`, id))
	if err != nil {
		return c, err
	}
	teams, err := r.teams(ctx)
	c.TeamRoleIDs = append([]int64{}, teams[c.ID]...)
	return c, err
}

// SaveCategory inserts or updates a category and replaces its team.
func (r Requests) SaveCategory(ctx context.Context, c *domain.RequestCategory) error {
	q := r.DB.Q(ctx)
	if c.ID == 0 {
		res, err := q.ExecContext(ctx, `INSERT INTO request_categories (name, icon, default_urgency_id, residents_may_file,
			process, position, archived, distribution, notify_label_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.Name, c.Icon,
			nullInt(c.DefaultUrgencyID), boolInt(c.ResidentsMayFile), c.Process, c.Position, boolInt(c.Archived),
			c.Distribution, nullInt(c.NotifyLabelID))
		if err != nil {
			return mapErr(err)
		}
		if c.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	} else if err := affected(q.ExecContext(ctx, `UPDATE request_categories SET name = ?, icon = ?, default_urgency_id = ?,
		residents_may_file = ?, process = ?, archived = ?, distribution = ?, notify_label_id = ? WHERE id = ?`, c.Name, c.Icon,
		nullInt(c.DefaultUrgencyID), boolInt(c.ResidentsMayFile), c.Process, boolInt(c.Archived), c.Distribution,
		nullInt(c.NotifyLabelID), c.ID)); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM request_category_roles WHERE category_id = ?`, c.ID); err != nil {
		return mapErr(err)
	}
	for _, role := range c.TeamRoleIDs {
		if _, err := q.ExecContext(ctx, `INSERT INTO request_category_roles (category_id, role_id) VALUES (?, ?)`, c.ID, role); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Urgencies returns the urgencies in their order.
func (r Requests) Urgencies(ctx context.Context, withArchived bool) ([]domain.RequestUrgency, error) {
	q := `SELECT id, name, color, position, archived FROM request_urgencies`
	if !withArchived {
		q += ` WHERE archived = 0`
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY position, id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.RequestUrgency{}
	for rows.Next() {
		u, err := scanUrgency(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func scanUrgency(s scanner) (domain.RequestUrgency, error) {
	var (
		u   domain.RequestUrgency
		arc int
	)
	if err := s.Scan(&u.ID, &u.Name, &u.Color, &u.Position, &arc); err != nil {
		return u, mapErr(err)
	}
	u.Archived = arc == 1
	return u, nil
}

// Urgency returns an urgency.
func (r Requests) Urgency(ctx context.Context, id int64) (domain.RequestUrgency, error) {
	return scanUrgency(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id, name, color, position, archived FROM request_urgencies
		WHERE id = ?`, id))
}

// SaveUrgency inserts or updates an urgency.
func (r Requests) SaveUrgency(ctx context.Context, u *domain.RequestUrgency) error {
	if u.ID != 0 {
		return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_urgencies SET name = ?, color = ?, archived = ? WHERE id = ?`,
			u.Name, u.Color, boolInt(u.Archived), u.ID))
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_urgencies (name, color, position, archived) VALUES (?, ?, ?, ?)`,
		u.Name, u.Color, u.Position, boolInt(u.Archived))
	if err != nil {
		return mapErr(err)
	}
	u.ID, err = res.LastInsertId()
	return err
}

// ---- requests ----

const requestCols = `id, number, title, category_id, urgency_id, scope, premise_id, entrance_id, house_id, place_text,
	author_user_id, author_module, on_behalf_user_id, caller_name, caller_phone, source, process, state, created_at,
	updated_at, closed_at, duplicate_of, process_version, fields, (SELECT count(*) FROM requests d WHERE d.duplicate_of = requests.id),
	project_id, project_stage_id`

func scanRequest(s scanner) (domain.Request, error) {
	var (
		x                                   domain.Request
		premise, entrance, house, author, o sql.NullInt64
		dup, project, stage                 sql.NullInt64
		created, updated                    string
		closed                              sql.NullString
		fields                              string
	)
	if err := s.Scan(&x.ID, &x.Number, &x.Title, &x.CategoryID, &x.UrgencyID, &x.Scope, &premise, &entrance, &house,
		&x.PlaceText, &author, &x.AuthorModule, &o, &x.CallerName, &x.CallerPhone, &x.Source, &x.Process, &x.State,
		&created, &updated, &closed, &dup, &x.ProcessVersion, &fields, &x.Duplicates, &project, &stage); err != nil {
		return x, mapErr(err)
	}
	x.Fields = map[string]string{}
	_ = json.Unmarshal([]byte(fields), &x.Fields)
	x.DuplicateOf = intPtr(dup)
	x.ProjectID, x.ProjectStageID = intPtr(project), intPtr(stage)
	x.PremiseID, x.EntranceID, x.HouseID = intPtr(premise), intPtr(entrance), intPtr(house)
	x.AuthorUserID, x.OnBehalfUserID = intPtr(author), intPtr(o)
	x.CreatedAt, x.UpdatedAt, x.ClosedAt = parseTime(created), parseTime(updated), parseTimePtr(closed)
	x.Assignees = []int64{}
	return x, nil
}

// Create inserts a request with the next number.
func (r Requests) Create(ctx context.Context, x *domain.Request) error {
	q := r.DB.Q(ctx)
	if err := q.QueryRowContext(ctx, `SELECT coalesce(max(number), 0) + 1 FROM requests`).Scan(&x.Number); err != nil {
		return mapErr(err)
	}
	res, err := q.ExecContext(ctx, `INSERT INTO requests (number, title, category_id, urgency_id, scope, premise_id, entrance_id,
		house_id, place_text, author_user_id, author_module, on_behalf_user_id, caller_name, caller_phone, source, process,
		state, created_at, updated_at, closed_at, duplicate_of, process_version, fields, project_id, project_stage_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		x.Number, x.Title, x.CategoryID, x.UrgencyID, x.Scope, nullInt(x.PremiseID), nullInt(x.EntranceID), nullInt(x.HouseID),
		x.PlaceText, nullInt(x.AuthorUserID), x.AuthorModule, nullInt(x.OnBehalfUserID), x.CallerName, x.CallerPhone, x.Source,
		x.Process, x.State, fmtTime(x.CreatedAt), fmtTime(x.UpdatedAt), fmtTimePtr(x.ClosedAt), nullInt(x.DuplicateOf),
		max(x.ProcessVersion, 1), fieldsJSON(x.Fields), nullInt(x.ProjectID), nullInt(x.ProjectStageID))
	if err != nil {
		return mapErr(err)
	}
	if x.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	return r.setAssignees(ctx, x.ID, x.Assignees)
}

func (r Requests) setAssignees(ctx context.Context, id int64, ids []int64) error {
	q := r.DB.Q(ctx)
	if _, err := q.ExecContext(ctx, `DELETE FROM request_assignees WHERE request_id = ?`, id); err != nil {
		return mapErr(err)
	}
	for _, u := range ids {
		if _, err := q.ExecContext(ctx, `INSERT INTO request_assignees (request_id, user_id) VALUES (?, ?)`, id, u); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// assignees fills the assignees of the requests.
func (r Requests) assignees(ctx context.Context, xs []domain.Request) error {
	if len(xs) == 0 {
		return nil
	}
	ids := make([]any, 0, len(xs))
	at := map[int64]int{}
	for i, x := range xs {
		ids, at[x.ID] = append(ids, x.ID), i
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT request_id, user_id FROM request_assignees WHERE request_id IN (`+
		placeholders(len(ids))+`) ORDER BY user_id`, ids...)
	if err != nil {
		return mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var req, u int64
		if err := rows.Scan(&req, &u); err != nil {
			return err
		}
		xs[at[req]].Assignees = append(xs[at[req]].Assignees, u)
	}
	return rows.Err()
}

// ByNumber returns the request with that number.
func (r Requests) ByNumber(ctx context.Context, n int64) (domain.Request, error) {
	var id int64
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id FROM requests WHERE number = ?`, n).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Request{}, domain.ErrNotFound
		}
		return domain.Request{}, err
	}
	return r.Get(ctx, id)
}

// Get returns a request with its assignees.
func (r Requests) Get(ctx context.Context, id int64) (domain.Request, error) {
	x, err := scanRequest(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+requestCols+` FROM requests WHERE id = ?`, id))
	if err != nil {
		return x, err
	}
	xs := []domain.Request{x}
	err = r.assignees(ctx, xs)
	return xs[0], err
}

// Update writes what changes on a request.
func (r Requests) Update(ctx context.Context, x domain.Request) error {
	if err := affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE requests SET title = ?, category_id = ?, urgency_id = ?, state = ?,
		updated_at = ?, closed_at = ?, duplicate_of = ?, process_version = ?, fields = ?, project_id = ?, project_stage_id = ?
		WHERE id = ?`, x.Title, x.CategoryID, x.UrgencyID, x.State, fmtTime(x.UpdatedAt), fmtTimePtr(x.ClosedAt), nullInt(x.DuplicateOf),
		max(x.ProcessVersion, 1), fieldsJSON(x.Fields), nullInt(x.ProjectID), nullInt(x.ProjectStageID), x.ID)); err != nil {
		return err
	}
	return r.setAssignees(ctx, x.ID, x.Assignees)
}

func fieldsJSON(m map[string]string) string {
	if len(m) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func idsIn(col string, ids []int64, args *[]any) string {
	if len(ids) == 0 {
		return ""
	}
	for _, id := range ids {
		*args = append(*args, id)
	}
	return col + ` IN (` + placeholders(len(ids)) + `)`
}

// List returns a page of requests, newest first, and how many match.
func (r Requests) List(ctx context.Context, q domain.RequestQuery) ([]domain.Request, int, error) {
	where, args := []string{}, []any{}
	if v := q.Visible; v != nil {
		ors := []string{`author_user_id = ?`, `on_behalf_user_id = ?`}
		args = append(args, v.UserID, v.UserID)
		if !v.ResidentOnly {
			ors = append(ors, `id IN (SELECT request_id FROM request_assignees WHERE user_id = ?)`)
			args = append(args, v.UserID)
			if s := idsIn(`category_id`, v.CategoryIDs, &args); s != "" {
				ors = append(ors, s)
			}
		}
		if s := idsIn(`(scope = 'premise' AND premise_id`, v.PremiseIDs, &args); s != "" {
			ors = append(ors, s+`)`)
		}
		if s := idsIn(`(scope = 'entrance' AND entrance_id`, v.EntranceIDs, &args); s != "" {
			ors = append(ors, s+`)`)
		}
		if s := idsIn(`(scope = 'house' AND house_id`, v.HouseIDs, &args); s != "" {
			ors = append(ors, s+`)`)
		}
		if v.Community {
			ors = append(ors, `scope = 'community'`)
		}
		where = append(where, `(`+strings.Join(ors, ` OR `)+`)`)
	}
	if q.Open != nil {
		if *q.Open {
			where = append(where, `closed_at IS NULL`)
		} else {
			where = append(where, `closed_at IS NOT NULL`)
		}
	}
	if q.HideDuplicates {
		where = append(where, `duplicate_of IS NULL`)
	}
	if q.DuplicateOf != 0 {
		where, args = append(where, `duplicate_of = ?`), append(args, q.DuplicateOf)
	}
	if q.ProjectID != 0 {
		where, args = append(where, `project_id = ?`), append(args, q.ProjectID)
	}
	if q.ProjectStageID != 0 {
		where, args = append(where, `project_stage_id = ?`), append(args, q.ProjectStageID)
	}
	if q.State != "" {
		where, args = append(where, `state = ?`), append(args, q.State)
	}
	if len(q.States) > 0 {
		ph := make([]string, len(q.States))
		for i, st := range q.States {
			ph[i], args = "?", append(args, st)
		}
		where = append(where, `state IN (`+strings.Join(ph, ", ")+`)`)
	}
	if q.Process != "" {
		where, args = append(where, `process = ?`), append(args, q.Process)
	}
	if q.CategoryID != 0 {
		where, args = append(where, `category_id = ?`), append(args, q.CategoryID)
	}
	if q.UrgencyID != 0 {
		where, args = append(where, `urgency_id = ?`), append(args, q.UrgencyID)
	}
	if q.AssigneeID != 0 {
		where, args = append(where, `id IN (SELECT request_id FROM request_assignees WHERE user_id = ?)`), append(args, q.AssigneeID)
	}
	if q.EntranceID != 0 {
		where = append(where, `(entrance_id = ? OR premise_id IN (SELECT id FROM premises WHERE entrance_id = ?))`)
		args = append(args, q.EntranceID, q.EntranceID)
	}
	if s := strings.TrimSpace(q.Q); s != "" {
		if n, err := strconv.ParseInt(strings.TrimPrefix(s, "#"), 10, 64); err == nil {
			where, args = append(where, `number = ?`), append(args, n)
		} else {
			// Every word, in any case and script.
			for _, w := range strings.Fields(strings.ToLower(s)) {
				where, args = append(where, `fold(title) LIKE ? ESCAPE '\'`), append(args, "%"+likeEscape(w)+"%")
			}
		}
	}
	w := ""
	if len(where) > 0 {
		w = ` WHERE ` + strings.Join(where, ` AND `)
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM requests`+w, args...).Scan(&total); err != nil {
		return nil, 0, mapErr(err)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+requestCols+` FROM requests`+w+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, 0, mapErr(err)
	}
	out := []domain.Request{}
	for rows.Next() {
		x, err := scanRequest(rows)
		if err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		out = append(out, x)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, r.assignees(ctx, out)
}

// CountFiledSince counts the requests a person filed since t.
func (r Requests) CountFiledSince(ctx context.Context, userID int64, t time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM requests WHERE author_user_id = ? AND created_at >= ?`,
		userID, fmtTime(t)).Scan(&n)
	return n, mapErr(err)
}

// Stats counts requests by state, category and urgency.
func (r Requests) Stats(ctx context.Context, since time.Time) (domain.RequestStats, error) {
	st := domain.RequestStats{ByState: map[string]int{}, ByCategory: map[int64]int{}, ByUrgency: map[int64]int{}}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT state, category_id, urgency_id, closed_at IS NOT NULL, count(*)
		FROM requests GROUP BY 1, 2, 3, 4`)
	if err != nil {
		return st, mapErr(err)
	}
	for rows.Next() {
		var (
			state     string
			cat, urg  int64
			closed, n int
		)
		if err := rows.Scan(&state, &cat, &urg, &closed, &n); err != nil {
			_ = rows.Close()
			return st, err
		}
		st.ByState[state] += n
		if closed == 1 {
			st.Closed += n
		} else {
			st.Open += n
			st.ByCategory[cat] += n
			st.ByUrgency[urg] += n
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}
	durs, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT created_at, closed_at FROM requests WHERE closed_at >= ?`, fmtTime(since))
	if err != nil {
		return st, mapErr(err)
	}
	defer func() { _ = durs.Close() }()
	hours := []float64{}
	for durs.Next() {
		var a, b string
		if err := durs.Scan(&a, &b); err != nil {
			return st, err
		}
		hours = append(hours, parseTime(b).Sub(parseTime(a)).Hours())
	}
	if len(hours) > 0 {
		sort.Float64s(hours)
		st.MedianCloseHours = hours[len(hours)/2]
		if len(hours)%2 == 0 {
			st.MedianCloseHours = (hours[len(hours)/2-1] + hours[len(hours)/2]) / 2
		}
	}
	return st, durs.Err()
}

// ---- timeline ----

const entryCols = `id, request_id, kind, public, author_user_id, author_module, text, data, created_at, erased_at`

func scanEntry(s scanner) (domain.RequestEntry, error) {
	var (
		e       domain.RequestEntry
		pub     int
		author  sql.NullInt64
		data    string
		created string
		erased  sql.NullString
	)
	if err := s.Scan(&e.ID, &e.RequestID, &e.Kind, &pub, &author, &e.AuthorModule, &e.Text, &data, &created, &erased); err != nil {
		return e, mapErr(err)
	}
	e.Public, e.AuthorUserID, e.CreatedAt, e.ErasedAt = pub == 1, intPtr(author), parseTime(created), parseTimePtr(erased)
	if data != "" && data != "{}" {
		if err := json.Unmarshal([]byte(data), &e.Data); err != nil {
			return e, err
		}
	}
	e.Files = []domain.RequestFile{}
	return e, nil
}

// AddEntry inserts an entry.
func (r Requests) AddEntry(ctx context.Context, e *domain.RequestEntry) error {
	data := []byte("{}")
	if len(e.Data) > 0 {
		var err error
		if data, err = json.Marshal(e.Data); err != nil {
			return err
		}
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_entries (request_id, kind, public, author_user_id, author_module,
		text, data, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, e.RequestID, e.Kind, boolInt(e.Public), nullInt(e.AuthorUserID),
		e.AuthorModule, e.Text, string(data), fmtTime(e.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Entry returns one entry (without files).
func (r Requests) Entry(ctx context.Context, id int64) (domain.RequestEntry, error) {
	return scanEntry(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+entryCols+` FROM request_entries WHERE id = ?`, id))
}

// SetEntryPublic makes an entry public.
func (r Requests) SetEntryPublic(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_entries SET public = 1 WHERE id = ?`, id))
}

// Entries returns a request's timeline with its live files, oldest first.
func (r Requests) Entries(ctx context.Context, requestID int64) ([]domain.RequestEntry, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+entryCols+` FROM request_entries WHERE request_id = ? ORDER BY id`, requestID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := []domain.RequestEntry{}
	at := map[int64]int{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		at[e.ID] = len(out)
		out = append(out, e)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	files, err := r.files(ctx, `WHERE request_id = ? AND entry_id IS NOT NULL AND deleted_at IS NULL ORDER BY id`, requestID)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if i, ok := at[*f.EntryID]; ok {
			out[i].Files = append(out[i].Files, f)
		}
	}
	return out, nil
}

// EraseAuthor blanks a person's entries and deletes their files; it returns the files' stored names.
func (r Requests) EraseAuthor(ctx context.Context, userID int64, at time.Time) ([]string, error) {
	q := r.DB.Q(ctx)
	files, err := r.files(ctx, `WHERE uploaded_by = ? AND deleted_at IS NULL`, userID)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, f := range files {
		names = append(names, f.StoredName)
	}
	if _, err := q.ExecContext(ctx, `UPDATE request_files SET deleted_at = ?, next_backup_at = NULL
		WHERE uploaded_by = ? AND deleted_at IS NULL`, fmtTime(at), userID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := q.ExecContext(ctx, `UPDATE request_entries SET text = '', erased_at = ? WHERE author_user_id = ?
		AND erased_at IS NULL`, fmtTime(at), userID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := q.ExecContext(ctx, `UPDATE requests SET caller_name = '', caller_phone = '' WHERE on_behalf_user_id = ?`, userID); err != nil {
		return nil, mapErr(err)
	}
	return names, nil
}

// ---- followers ----

// Follow adds a follower; following again changes nothing.
func (r Requests) Follow(ctx context.Context, requestID, userID int64, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR IGNORE INTO request_followers (request_id, user_id, created_at)
		VALUES (?, ?, ?)`, requestID, userID, fmtTime(at))
	return mapErr(err)
}

// Unfollow removes a follower.
func (r Requests) Unfollow(ctx context.Context, requestID, userID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_followers WHERE request_id = ? AND user_id = ?`, requestID, userID)
	return mapErr(err)
}

// Followers returns a request's followers.
func (r Requests) Followers(ctx context.Context, requestID int64) ([]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT user_id FROM request_followers WHERE request_id = ? ORDER BY created_at`, requestID)
	if err != nil {
		return nil, mapErr(err)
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

// ---- files ----

const rFileCols = `id, request_id, entry_id, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at,
	deleted_at, backup_name, backup_dest, backed_up_at, backup_attempts`

func scanRFile(s scanner) (domain.RequestFile, int, error) {
	var (
		f                     domain.RequestFile
		req, entry, by        sql.NullInt64
		up                    string
		deletedAt, backedUpAt sql.NullString
		attempts              int
	)
	if err := s.Scan(&f.ID, &req, &entry, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName, &by, &up,
		&deletedAt, &f.BackupName, &f.BackupDest, &backedUpAt, &attempts); err != nil {
		return f, 0, mapErr(err)
	}
	f.RequestID, f.EntryID, f.UploadedBy, f.UploadedAt = intPtr(req), intPtr(entry), intPtr(by), parseTime(up)
	f.DeletedAt, f.BackedUpAt = parseTimePtr(deletedAt), parseTimePtr(backedUpAt)
	return f, attempts, nil
}

func (r Requests) filesWithAttempts(ctx context.Context, q string, args ...any) ([]domain.RequestFile, []int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+rFileCols+` FROM request_files `+q, args...)
	if err != nil {
		return nil, nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out, attempts := []domain.RequestFile{}, []int{}
	for rows.Next() {
		f, n, err := scanRFile(rows)
		if err != nil {
			return nil, nil, err
		}
		out, attempts = append(out, f), append(attempts, n)
	}
	return out, attempts, rows.Err()
}

func (r Requests) files(ctx context.Context, q string, args ...any) ([]domain.RequestFile, error) {
	f, _, err := r.filesWithAttempts(ctx, q, args...)
	return f, err
}

func (r Requests) documents(ctx context.Context, q string, args ...any) ([]domain.Document, error) {
	files, attempts, err := r.filesWithAttempts(ctx, q, args...)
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

// CreateFile inserts an upload.
func (r Requests) CreateFile(ctx context.Context, f *domain.RequestFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_files (request_id, entry_id, file_name, content_type, size,
		sha256, stored_name, uploaded_by, uploaded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, nullInt(f.RequestID), nullInt(f.EntryID),
		f.FileName, f.ContentType, f.Size, f.SHA256, f.StoredName, nullInt(f.UploadedBy), fmtTime(f.UploadedAt))
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// SetFileStoredName records a file's name in the store.
func (r Requests) SetFileStoredName(ctx context.Context, id int64, name string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_files SET stored_name = ? WHERE id = ?`, name, id))
}

// File returns a file by id.
func (r Requests) File(ctx context.Context, id int64) (domain.RequestFile, error) {
	f, _, err := scanRFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+rFileCols+` FROM request_files WHERE id = ?`, id))
	return f, err
}

// FileByName returns a live file by its stored name.
func (r Requests) FileByName(ctx context.Context, name string) (domain.RequestFile, error) {
	f, _, err := scanRFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+rFileCols+` FROM request_files
		WHERE stored_name = ? AND deleted_at IS NULL`, name))
	return f, err
}

// AttachFile ties an upload to an entry.
func (r Requests) AttachFile(ctx context.Context, fileID, requestID, entryID int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_files SET request_id = ?, entry_id = ?
		WHERE id = ? AND request_id IS NULL AND deleted_at IS NULL`, requestID, entryID, fileID))
}

// OrphanFiles returns the live uploads no entry took, uploaded before t.
func (r Requests) OrphanFiles(ctx context.Context, before time.Time) ([]domain.RequestFile, error) {
	return r.files(ctx, `WHERE request_id IS NULL AND deleted_at IS NULL AND uploaded_at < ? ORDER BY id`, fmtTime(before))
}

// MarkFileDeleted marks a file deleted; its row stays.
func (r Requests) MarkFileDeleted(ctx context.Context, id int64, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_files SET deleted_at = ?, next_backup_at = NULL
		WHERE id = ? AND deleted_at IS NULL`, fmtTime(at), id))
}

// AllFiles returns every live attached file, as documents.
func (r Requests) AllFiles(ctx context.Context) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE deleted_at IS NULL AND request_id IS NOT NULL AND stored_name <> '' ORDER BY id`)
}

// PendingBackups returns live attached files waiting for their backup whose next try is due.
func (r Requests) PendingBackups(ctx context.Context, at time.Time, limit int) ([]domain.Document, error) {
	return r.documents(ctx, `WHERE backed_up_at IS NULL AND deleted_at IS NULL AND request_id IS NOT NULL AND stored_name <> ''
		AND (next_backup_at IS NULL OR next_backup_at <= ?) ORDER BY id LIMIT ?`, fmtTime(at), limit)
}

// BackupDone records a file's backup copy.
func (r Requests) BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_files SET backup_dest = ?, backup_name = ?, backed_up_at = ?,
		backup_error = '', next_backup_at = NULL WHERE id = ?`, dest, name, fmtTime(at), id))
}

// BackupFailed records why a file is not backed up yet and when to try again.
func (r Requests) BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE request_files SET backup_error = ?, next_backup_at = ?,
		backup_attempts = backup_attempts + ? WHERE id = ?`, msg, fmtTime(next), boolInt(counts), id))
}

// BackupStats counts the live attached files and their backups.
func (r Requests) BackupStats(ctx context.Context) (domain.DocumentBackupStats, error) {
	var s domain.DocumentBackupStats
	var last sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(backed_up_at), count(*) - count(backed_up_at),
		(SELECT backup_error FROM request_files WHERE deleted_at IS NULL AND request_id IS NOT NULL AND backed_up_at IS NULL
			AND backup_error <> '' ORDER BY id DESC LIMIT 1)
		FROM request_files WHERE deleted_at IS NULL AND request_id IS NOT NULL`).Scan(&s.Total, &s.BackedUp, &s.Waiting, &last)
	s.LastError = last.String
	return s, err
}

// ---- processes ----

func scanProcessRow(s scanner) (domain.ProcessRow, error) {
	var (
		row       domain.ProcessRow
		name, upd string
		draft     sql.NullString
		by        sql.NullInt64
	)
	if err := s.Scan(&row.Key, &name, &draft, &row.Published, &upd, &by); err != nil {
		return row, mapErr(err)
	}
	row.Name = map[string]string{}
	_ = json.Unmarshal([]byte(name), &row.Name)
	if draft.Valid {
		var p domain.Process
		if err := json.Unmarshal([]byte(draft.String), &p); err != nil {
			return row, err
		}
		row.Draft = &p
	}
	row.UpdatedAt, row.UpdatedBy = parseTime(upd), intPtr(by)
	return row, nil
}

const processRowCols = `key, name, draft, published, updated_at, updated_by`

// ProcessRows returns the stored processes by key.
func (r Requests) ProcessRows(ctx context.Context) ([]domain.ProcessRow, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+processRowCols+` FROM request_processes ORDER BY key`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ProcessRow{}
	for rows.Next() {
		row, err := scanProcessRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ProcessRow returns one stored process.
func (r Requests) ProcessRow(ctx context.Context, key string) (domain.ProcessRow, error) {
	return scanProcessRow(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+processRowCols+` FROM request_processes WHERE key = ?`, key))
}

// SaveProcessRow inserts or updates a process.
func (r Requests) SaveProcessRow(ctx context.Context, row domain.ProcessRow) error {
	name, err := json.Marshal(row.Name)
	if err != nil {
		return err
	}
	if row.Name == nil {
		name = []byte("{}")
	}
	var draft sql.NullString
	if row.Draft != nil {
		b, err := json.Marshal(row.Draft)
		if err != nil {
			return err
		}
		draft = sql.NullString{String: string(b), Valid: true}
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_processes (key, name, draft, published, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (key) DO UPDATE SET name = excluded.name, draft = excluded.draft,
		published = excluded.published, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
		row.Key, string(name), draft, row.Published, fmtTime(row.UpdatedAt), nullInt(row.UpdatedBy))
	return mapErr(err)
}

// DeleteProcessRow deletes a process and its versions.
func (r Requests) DeleteProcessRow(ctx context.Context, key string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM request_processes WHERE key = ?`, key))
}

// ProcessVersion returns a published version's graph.
func (r Requests) ProcessVersion(ctx context.Context, key string, version int) (domain.Process, error) {
	var g string
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT graph FROM request_process_versions WHERE process = ? AND version = ?`,
		key, version).Scan(&g); err != nil {
		return domain.Process{}, mapErr(err)
	}
	var p domain.Process
	if err := json.Unmarshal([]byte(g), &p); err != nil {
		return p, err
	}
	return p, nil
}

// ProcessVersions lists a process's versions, oldest first.
func (r Requests) ProcessVersions(ctx context.Context, key string) ([]domain.ProcessVersionInfo, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT version, published_at, published_by FROM request_process_versions
		WHERE process = ? ORDER BY version`, key)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ProcessVersionInfo{}
	for rows.Next() {
		var (
			v  domain.ProcessVersionInfo
			at string
			by sql.NullInt64
		)
		if err := rows.Scan(&v.Version, &at, &by); err != nil {
			return nil, err
		}
		v.PublishedAt, v.PublishedBy = parseTime(at), intPtr(by)
		out = append(out, v)
	}
	return out, rows.Err()
}

// AddProcessVersion stores a published version.
func (r Requests) AddProcessVersion(ctx context.Context, key string, version int, p domain.Process, at time.Time, by *int64) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO request_process_versions (process, version, graph, published_at,
		published_by) VALUES (?, ?, ?, ?, ?)`, key, version, string(b), fmtTime(at), nullInt(by))
	return mapErr(err)
}

// OpenStates counts a process's open requests by version and node.
func (r Requests) OpenStates(ctx context.Context, key string) ([]domain.ProcessStateCount, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT process_version, state, count(*) FROM requests
		WHERE process = ? AND closed_at IS NULL GROUP BY process_version, state ORDER BY process_version, state`, key)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ProcessStateCount{}
	for rows.Next() {
		var c domain.ProcessStateCount
		if err := rows.Scan(&c.Version, &c.State, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
