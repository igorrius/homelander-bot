package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Houses implements domain.HouseRepo.
type Houses struct{ DB DB }

var _ domain.HouseRepo = Houses{}

const houseColumns = `id, name, address, latitude, longitude, floors, kind, sort_order, archived`

func nullFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullIntVal(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func scanHouse(s scanner) (domain.House, error) {
	var (
		h        domain.House
		lat, lon sql.NullFloat64
		floors   sql.NullInt64
		archived int
	)
	if err := s.Scan(&h.ID, &h.Name, &h.Address, &lat, &lon, &floors, &h.Kind, &h.SortOrder, &archived); err != nil {
		return domain.House{}, mapErr(err)
	}
	if lat.Valid {
		h.Latitude = &lat.Float64
	}
	if lon.Valid {
		h.Longitude = &lon.Float64
	}
	if floors.Valid {
		f := int(floors.Int64)
		h.Floors = &f
	}
	h.Archived = archived == 1
	return h, nil
}

// houseKind stores an unset kind as residential.
func houseKind(k domain.HouseKind) string {
	if k == "" {
		return string(domain.HouseResidential)
	}
	return string(k)
}

// Create inserts a house.
func (r Houses) Create(ctx context.Context, h *domain.House) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO houses (name, address, latitude, longitude, floors,
		kind, sort_order, archived) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		h.Name, h.Address, nullFloat(h.Latitude), nullFloat(h.Longitude), nullIntVal(h.Floors),
		houseKind(h.Kind), h.SortOrder, boolInt(h.Archived))
	if err != nil {
		return mapErr(err)
	}
	h.ID, err = res.LastInsertId()
	return err
}

// Update writes every field of h.
func (r Houses) Update(ctx context.Context, h *domain.House) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE houses SET name = ?, address = ?, latitude = ?, longitude = ?,
		floors = ?, kind = ?, sort_order = ?, archived = ? WHERE id = ?`,
		h.Name, h.Address, nullFloat(h.Latitude), nullFloat(h.Longitude), nullIntVal(h.Floors),
		houseKind(h.Kind), h.SortOrder, boolInt(h.Archived), h.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns a house or domain.ErrNotFound.
func (r Houses) Get(ctx context.Context, id int64) (domain.House, error) {
	return scanHouse(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+houseColumns+` FROM houses WHERE id = ?`, id))
}

// List returns houses by sort order and name.
func (r Houses) List(ctx context.Context, includeArchived bool) ([]domain.House, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+houseColumns+` FROM houses WHERE archived = 0 OR ?
		ORDER BY sort_order, name, id`, includeArchived)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.House
	for rows.Next() {
		h, err := scanHouse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// countedResidents selects the residencies of a house's premises that statistics count.
const countedResidents = `FROM residencies r JOIN users u ON u.id = r.user_id JOIN premises p ON p.id = r.premise_id
	WHERE p.house_id = ? AND u.is_resident = 1
	AND u.status IN ('pending_approval', 'awaiting_activation', 'active')`

// Stats summarises the house's premises and residents.
func (r Houses) Stats(ctx context.Context, houseID int64) (domain.HouseStats, error) {
	if _, err := r.Get(ctx, houseID); err != nil {
		return domain.HouseStats{}, err
	}
	s := domain.HouseStats{
		ByResidencyStatus: map[int64]int{},
		ByUserStatus:      map[domain.UserStatus]int{},
		ByType:            map[domain.PremiseType]domain.TypeCount{},
	}
	q := r.DB.Q(ctx)
	if err := q.QueryRowContext(ctx, `SELECT count(DISTINCT r.user_id) `+countedResidents, houseID).Scan(&s.People); err != nil {
		return s, err
	}
	groups := []struct {
		sql string
		add func(k any, n int)
	}{
		{`SELECT type, count(*) FROM premises p WHERE p.house_id = ? GROUP BY 1`, func(k any, n int) {
			t := domain.PremiseType(k.(string))
			c := s.ByType[t]
			c.Total = n
			s.ByType[t] = c
		}},
		{`SELECT p.type, count(DISTINCT p.id) ` + countedResidents + ` GROUP BY 1`, func(k any, n int) {
			t := domain.PremiseType(k.(string))
			c := s.ByType[t]
			c.WithResidents = n
			s.ByType[t] = c
		}},
		{`SELECT r.status_id, count(DISTINCT r.user_id) ` + countedResidents + ` GROUP BY 1`,
			func(k any, n int) { s.ByResidencyStatus[k.(int64)] = n }},
		{`SELECT u.status, count(DISTINCT r.user_id) ` + countedResidents + ` GROUP BY 1`,
			func(k any, n int) { s.ByUserStatus[domain.UserStatus(k.(string))] = n }},
	}
	for _, g := range groups {
		if err := groupCount(ctx, q, g.sql, houseID, g.add); err != nil {
			return s, err
		}
	}
	es, err := Entrances(r).ByHouse(ctx, houseID)
	if err != nil {
		return s, err
	}
	s.ByEntrance = make([]domain.EntranceStats, 0, len(es))
	for _, e := range es {
		st := domain.EntranceStats{Entrance: e, Premises: e.Premises}
		if err := q.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE EXISTS (SELECT 1 FROM residencies r
			JOIN users u ON u.id = r.user_id WHERE r.premise_id = p.id AND u.is_resident = 1
			AND u.status IN ('pending_approval', 'awaiting_activation', 'active')))
			FROM premises p WHERE p.entrance_id = ? AND p.type = 'apartment'`, e.ID).Scan(&st.Apartments.Total, &st.Apartments.WithResidents); err != nil {
			return s, err
		}
		s.ByEntrance = append(s.ByEntrance, st)
	}
	return s, nil
}

func groupCount(ctx context.Context, q Querier, query string, houseID int64, add func(k any, n int)) error {
	rows, err := q.QueryContext(ctx, query, houseID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k any
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return err
		}
		add(k, n)
	}
	return rows.Err()
}

// Statuses implements domain.StatusRepo.
type Statuses struct{ DB DB }

var _ domain.StatusRepo = Statuses{}

func scanStatus(s scanner) (domain.ResidencyStatus, error) {
	var st domain.ResidencyStatus
	var names string
	var archived int
	var auto int
	if err := s.Scan(&st.ID, &st.Code, &names, &st.SortOrder, &archived, &auto); err != nil {
		return st, mapErr(err)
	}
	st.Archived, st.AutoLabel = archived == 1, auto == 1
	return st, json.Unmarshal([]byte(names), &st.Names)
}

// Create inserts a status; a taken code is domain.ErrConflict.
func (r Statuses) Create(ctx context.Context, s *domain.ResidencyStatus) error {
	names, err := json.Marshal(s.Names)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO residency_statuses (code, names, sort_order, archived, auto_label)
		VALUES (?, ?, ?, ?, ?)`, s.Code, string(names), s.SortOrder, boolInt(s.Archived), boolInt(s.AutoLabel))
	if err != nil {
		return mapErr(err)
	}
	s.ID, err = res.LastInsertId()
	return err
}

// Update writes every field of s.
func (r Statuses) Update(ctx context.Context, s *domain.ResidencyStatus) error {
	names, err := json.Marshal(s.Names)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE residency_statuses SET code = ?, names = ?, sort_order = ?,
		archived = ?, auto_label = ? WHERE id = ?`, s.Code, string(names), s.SortOrder, boolInt(s.Archived), boolInt(s.AutoLabel), s.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns a status or domain.ErrNotFound.
func (r Statuses) Get(ctx context.Context, id int64) (domain.ResidencyStatus, error) {
	return scanStatus(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id, code, names, sort_order, archived, auto_label
		FROM residency_statuses WHERE id = ?`, id))
}

// List returns statuses by sort order.
func (r Statuses) List(ctx context.Context, includeArchived bool) ([]domain.ResidencyStatus, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, code, names, sort_order, archived, auto_label FROM residency_statuses
		WHERE archived = 0 OR ? ORDER BY sort_order, id`, includeArchived)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ResidencyStatus
	for rows.Next() {
		s, err := scanStatus(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Residencies implements domain.ResidencyRepo.
type Residencies struct{ DB DB }

var _ domain.ResidencyRepo = Residencies{}

// residencySelect reads residencies with their premise's house, number, type and floor.
const residencySelect = `SELECT ` + residencyColumns + `
	FROM residencies r JOIN premises p ON p.id = r.premise_id` + premiseEntranceJoin

// residencyColumns are a residency's columns with its premise's house, number,
// type, floor and entrance (premises p, entrances e).
const residencyColumns = `r.id, r.user_id, r.premise_id, r.status_id, r.created_at, p.house_id, p.number, p.type, p.floor,
	p.entrance_id, e.number, e.name`

// residencyNulls holds the nullable columns of a residency while it is scanned.
type residencyNulls struct {
	created                     string
	house, floor, entrance, eNo sql.NullInt64
	eName                       sql.NullString
}

func residencyDest(r *domain.Residency, n *residencyNulls) []any {
	return []any{&r.ID, &r.UserID, &r.PremiseID, &r.StatusID, &n.created, &n.house, &r.Number, &r.PremiseType, &n.floor,
		&n.entrance, &n.eNo, &n.eName}
}

func finishResidency(r *domain.Residency, n residencyNulls) {
	r.CreatedAt = parseTime(n.created)
	r.HouseID = n.house.Int64
	if n.floor.Valid {
		f := int(n.floor.Int64)
		r.Floor = &f
	}
	r.EntranceID, r.EntranceNumber, r.EntranceName = n.entrance.Int64, int(n.eNo.Int64), n.eName.String
}

func scanResidency(s scanner) (domain.Residency, error) {
	var (
		r domain.Residency
		n residencyNulls
	)
	if err := s.Scan(residencyDest(&r, &n)...); err != nil {
		return r, mapErr(err)
	}
	finishResidency(&r, n)
	return r, nil
}

// Create inserts a residency; a duplicate is domain.ErrConflict.
func (r Residencies) Create(ctx context.Context, res *domain.Residency) error {
	if res.CreatedAt.IsZero() {
		res.CreatedAt = now()
	}
	out, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO residencies (user_id, premise_id, status_id, created_at)
		VALUES (?, ?, ?, ?)`, res.UserID, res.PremiseID, res.StatusID, fmtTime(res.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	res.ID, err = out.LastInsertId()
	return err
}

// Update moves a residency to another premise or status.
func (r Residencies) Update(ctx context.Context, res *domain.Residency) error {
	out, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE residencies SET premise_id = ?, status_id = ?
		WHERE id = ?`, res.PremiseID, res.StatusID, res.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := out.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns a residency or domain.ErrNotFound.
func (r Residencies) Get(ctx context.Context, id int64) (domain.Residency, error) {
	return scanResidency(r.DB.Q(ctx).QueryRowContext(ctx, residencySelect+` WHERE r.id = ?`, id))
}

// Delete removes a residency.
func (r Residencies) Delete(ctx context.Context, id int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM residencies WHERE id = ?`, id)
	return err
}

// ListByUser returns a user's residencies.
func (r Residencies) ListByUser(ctx context.Context, userID int64) ([]domain.Residency, error) {
	return r.query(ctx, residencySelect+` WHERE r.user_id = ? ORDER BY r.id`, userID)
}

// List returns every residency, by user and id.
func (r Residencies) List(ctx context.Context) ([]domain.Residency, error) {
	return r.query(ctx, residencySelect+` ORDER BY r.user_id, r.id`)
}

func (r Residencies) query(ctx context.Context, q string, args ...any) ([]domain.Residency, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Residency
	for rows.Next() {
		res, err := scanResidency(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, rows.Err()
}
