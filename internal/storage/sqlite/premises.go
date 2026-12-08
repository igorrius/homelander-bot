package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Premises implements domain.PremiseRepo.
type Premises struct{ DB DB }

var _ domain.PremiseRepo = Premises{}

// premiseSelect reads premises with the number of residents counted like house statistics.
const premiseSelect = `SELECT p.id, p.house_id, p.floor, p.number, p.type, p.sort_key, p.notes, p.area_total, p.area_living, p.rooms, p.origin,
	p.rule_id, p.created_by, p.updated_by, p.created_at, p.updated_at,
	(SELECT count(DISTINCT r.user_id) FROM residencies r JOIN users u ON u.id = r.user_id WHERE r.premise_id = p.id
		AND u.is_resident = 1 AND u.status IN ('pending_approval', 'awaiting_activation', 'active')),
	p.entrance_id, e.number, e.name
	FROM premises p` + premiseEntranceJoin

// premiseEntranceJoin reads a premise's entrance number and name.
const premiseEntranceJoin = ` LEFT JOIN entrances e ON e.id = p.entrance_id`

// premiseOrder lists houses in their order, community premises last; inside a
// house entrance by entrance (premises without one after them), each bottom up,
// as the floor grid reads.
const premiseOrder = ` ORDER BY h.sort_order IS NULL, h.sort_order, h.name, p.house_id,
	e.number IS NULL, e.number, p.floor IS NULL, p.floor, p.sort_key, p.id`

func scanPremise(s scanner) (domain.Premise, error) {
	var (
		p                    domain.Premise
		house, floor, rule   sql.NullInt64
		total, living, rooms sql.NullInt64
		entrance, entranceNo sql.NullInt64
		entranceName         sql.NullString
		createdBy, updatedBy sql.NullInt64
		createdAt, updatedAt string
	)
	if err := s.Scan(&p.ID, &house, &floor, &p.Number, &p.Type, &p.SortKey, &p.Notes, &total, &living, &rooms, &p.Origin, &rule,
		&createdBy, &updatedBy, &createdAt, &updatedAt, &p.Residents, &entrance, &entranceNo, &entranceName); err != nil {
		return p, mapErr(err)
	}
	p.HouseID = house.Int64
	if floor.Valid {
		f := int(floor.Int64)
		p.Floor = &f
	}
	p.RuleID, p.CreatedBy, p.UpdatedBy = intPtr(rule), intPtr(createdBy), intPtr(updatedBy)
	p.EntranceID, p.EntranceNumber, p.EntranceName = intPtr(entrance), int(entranceNo.Int64), entranceName.String
	p.AreaTotal, p.AreaLiving = intPtr(total), intPtr(living)
	if rooms.Valid {
		n := int(rooms.Int64)
		p.Rooms = &n
	}
	p.CreatedAt, p.UpdatedAt = parseTime(createdAt), parseTime(updatedAt)
	return p, nil
}

func houseArg(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (r Premises) query(ctx context.Context, q string, args ...any) ([]domain.Premise, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Premise
	for rows.Next() {
		p, err := scanPremise(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Create inserts a premise; a taken number is domain.ErrConflict.
func (r Premises) Create(ctx context.Context, p *domain.Premise) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now()
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = p.CreatedAt
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO premises (house_id, floor, number, type, sort_key, notes, area_total,
		area_living, rooms, origin, rule_id, entrance_id, created_by, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		houseArg(p.HouseID), nullIntVal(p.Floor), p.Number, p.Type, p.SortKey, p.Notes, nullInt(p.AreaTotal),
		nullInt(p.AreaLiving), nullIntVal(p.Rooms), p.Origin, nullInt(p.RuleID), nullInt(p.EntranceID),
		nullInt(p.CreatedBy), nullInt(p.UpdatedBy), fmtTime(p.CreatedAt), fmtTime(p.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// Update writes every field of p but its creation.
func (r Premises) Update(ctx context.Context, p *domain.Premise) error {
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = now()
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE premises SET house_id = ?, floor = ?, number = ?, type = ?,
		sort_key = ?, notes = ?, area_total = ?, area_living = ?, rooms = ?, origin = ?, rule_id = ?, entrance_id = ?,
		updated_by = ?, updated_at = ? WHERE id = ?`,
		houseArg(p.HouseID), nullIntVal(p.Floor), p.Number, p.Type, p.SortKey, p.Notes, nullInt(p.AreaTotal),
		nullInt(p.AreaLiving), nullIntVal(p.Rooms), p.Origin, nullInt(p.RuleID), nullInt(p.EntranceID),
		nullInt(p.UpdatedBy), fmtTime(p.UpdatedAt), p.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Delete removes a premise; one still referenced is domain.ErrConflict.
func (r Premises) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM premises WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns a premise or domain.ErrNotFound.
func (r Premises) Get(ctx context.Context, id int64) (domain.Premise, error) {
	return scanPremise(r.DB.Q(ctx).QueryRowContext(ctx, premiseSelect+` WHERE p.id = ?`, id))
}

// ByHouse returns the premises of a house (0 = community ones), floors bottom up.
func (r Premises) ByHouse(ctx context.Context, houseID int64) ([]domain.Premise, error) {
	return r.query(ctx, premiseSelect+` WHERE p.house_id IS ? ORDER BY p.floor IS NULL, p.floor, p.sort_key, p.id`, houseArg(houseID))
}

// List returns one page of premises matching f and the number of all matches.
func (r Premises) List(ctx context.Context, f domain.PremiseFilter) ([]domain.Premise, int, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.HouseID != nil {
		where, args = append(where, `p.house_id IS ?`), append(args, houseArg(*f.HouseID))
	}
	if f.Floor != nil {
		where, args = append(where, `p.floor = ?`), append(args, *f.Floor)
	}
	if f.EntranceID != nil {
		where, args = append(where, `p.entrance_id IS ?`), append(args, houseArg(*f.EntranceID))
	}
	if f.Type != nil {
		where, args = append(where, `p.type = ?`), append(args, *f.Type)
	}
	if len(f.Types) > 0 {
		where = append(where, `p.type IN (`+strings.TrimSuffix(strings.Repeat("?, ", len(f.Types)), ", ")+`)`)
		for _, t := range f.Types {
			args = append(args, t)
		}
	}
	if f.HasArea != nil {
		if *f.HasArea {
			where = append(where, `p.area_total IS NOT NULL`)
		} else {
			where = append(where, `p.area_total IS NULL`)
		}
	}
	if f.ActiveHouses {
		where = append(where, `(p.house_id IS NULL OR h.archived = 0)`)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		// Numbers are compared as typed and upper-cased, so "н-1" finds "Н-1"
		// (SQLite's own case folding only knows ASCII).
		where = append(where, `(p.number LIKE ? ESCAPE '\' OR p.number LIKE ? ESCAPE '\')`)
		args = append(args, likeEscape(q)+"%", likeEscape(strings.ToUpper(q))+"%")
	}
	from := ` FROM premises p LEFT JOIN houses h ON h.id = p.house_id` + premiseEntranceJoin + ` WHERE ` + strings.Join(where, " AND ")
	if f.Occupied != nil {
		occupied := `EXISTS (SELECT 1 FROM residencies r JOIN users u ON u.id = r.user_id WHERE r.premise_id = p.id
			AND u.is_resident = 1 AND u.status IN ('pending_approval', 'awaiting_activation', 'active'))`
		if !*f.Occupied {
			occupied = `NOT ` + occupied
		}
		from += ` AND ` + occupied
	}
	if f.Ownership != nil {
		held := func(state string) string {
			return `EXISTS (SELECT 1 FROM ownerships o WHERE o.premise_id = p.id AND o.state = '` + state + `'
				AND o.valid_from <= ? AND (o.valid_to IS NULL OR o.valid_to > ?))`
		}
		switch *f.Ownership {
		case domain.OwnershipPending:
			from += ` AND ` + held("pending")
			args = append(args, f.OwnershipDay, f.OwnershipDay)
		case domain.OwnershipVerified:
			from += ` AND NOT ` + held("pending") + ` AND ` + held("verified")
			args = append(args, f.OwnershipDay, f.OwnershipDay, f.OwnershipDay, f.OwnershipDay)
		default:
			from += ` AND NOT ` + held("pending") + ` AND NOT ` + held("verified")
			args = append(args, f.OwnershipDay, f.OwnershipDay, f.OwnershipDay, f.OwnershipDay)
		}
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	sel := strings.Replace(premiseSelect, "FROM premises p"+premiseEntranceJoin, "", 1)
	order := premiseOrder
	if q := strings.TrimSpace(f.Query); q != "" {
		// Exact numbers first: "51" before "510".
		order = strings.Replace(order, "ORDER BY", "ORDER BY p.number NOT IN (?, ?),", 1)
		args = append(args, q, strings.ToUpper(q))
	}
	out, err := r.query(ctx, sel+from+order+` LIMIT ? OFFSET ?`, append(args, limit, f.Offset)...)
	return out, total, err
}

// GetMany returns the premises with these ids that exist.
func (r Premises) GetMany(ctx context.Context, ids []int64) (map[int64]domain.Premise, error) {
	out := map[int64]domain.Premise{}
	for chunk := range slices.Chunk(ids, 500) {
		ps, err := r.query(ctx, premiseSelect+` WHERE p.id IN (`+placeholders(len(chunk))+`)`, int64Args(chunk)...)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			out[p.ID] = p
		}
	}
	return out, nil
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func int64Args(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// InUse says which premises have residents, poll ballots or ballot history, or property records or documents.
func (r Premises) InUse(ctx context.Context, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	for chunk := range slices.Chunk(ids, 500) {
		units := make([]any, len(chunk))
		for i, id := range chunk {
			units[i] = "p" + strconv.FormatInt(id, 10)
		}
		ph := placeholders(len(chunk))
		args := append(int64Args(chunk), units...)
		args = append(args, units...)
		args = append(args, int64Args(chunk)...)
		args = append(args, int64Args(chunk)...)
		args = append(args, int64Args(chunk)...)
		args = append(args, int64Args(chunk)...)
		rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT premise_id FROM residencies WHERE premise_id IN (`+ph+`)
			UNION SELECT CAST(substr(unit, 2) AS INTEGER) FROM poll_ballots WHERE unit IN (`+ph+`)
			UNION SELECT CAST(substr(unit, 2) AS INTEGER) FROM poll_changes WHERE unit IN (`+ph+`)
			UNION SELECT premise_id FROM ownerships WHERE premise_id IN (`+ph+`)
			UNION SELECT premise_id FROM powers_of_attorney WHERE premise_id IN (`+ph+`)
			UNION SELECT premise_id FROM property_documents WHERE premise_id IN (`+ph+`)
			UNION SELECT premise_id FROM project_contributions WHERE premise_id IN (`+ph+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return nil, err
			}
			out[id] = true
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// PendingApplications counts, per premise, the residents whose application waits for approval.
func (r Premises) PendingApplications(ctx context.Context) (map[int64]int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT r.premise_id, count(DISTINCT r.user_id) FROM residencies r
		JOIN users u ON u.id = r.user_id WHERE u.is_resident = 1 AND u.status = 'pending_approval' GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// CountedPeople counts the residents registered in the premises of the active houses and the community's.
func (r Premises) CountedPeople(ctx context.Context) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT r.user_id) FROM residencies r JOIN users u ON u.id = r.user_id
		JOIN premises p ON p.id = r.premise_id LEFT JOIN houses h ON h.id = p.house_id
		WHERE u.is_resident = 1 AND u.status IN ('pending_approval', 'awaiting_activation', 'active')
		AND (p.house_id IS NULL OR h.archived = 0)`).Scan(&n)
	return n, err
}

// Residents lists the users registered in a premise.
func (r Premises) Residents(ctx context.Context, premiseID int64) ([]domain.PremiseResident, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+prefixed("u.", userColumns)+`,
		`+residencyColumns+`
		FROM residencies r JOIN users u ON u.id = r.user_id JOIN premises p ON p.id = r.premise_id`+premiseEntranceJoin+`
		WHERE r.premise_id = ? ORDER BY u.last_name, u.first_name, u.id`, premiseID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.PremiseResident
	for rows.Next() {
		var (
			pr domain.PremiseResident
			n  residencyNulls
		)
		row := &userRow{u: &pr.User}
		if err := rows.Scan(append(row.dest(), residencyDest(&pr.Residency, &n)...)...); err != nil {
			return nil, err
		}
		row.finish()
		finishResidency(&pr.Residency, n)
		out = append(out, pr)
	}
	return out, rows.Err()
}

// Rules returns a house's rules in their order.
func (r Premises) Rules(ctx context.Context, houseID int64) ([]domain.PremiseRule, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, house_id, floor_from, floor_to, per_floor, type, prefix, start,
		sort_order, coalesce(entrance_from, 0), coalesce(entrance_to, 0) FROM premise_rules WHERE house_id = ? ORDER BY sort_order, id`, houseID)
	if err != nil {
		return nil, err
	}
	out := []domain.PremiseRule{}
	for rows.Next() {
		x := domain.PremiseRule{Exceptions: []domain.RuleException{}}
		if err := rows.Scan(&x.ID, &x.HouseID, &x.FloorFrom, &x.FloorTo, &x.PerFloor, &x.Type, &x.Prefix, &x.Start, &x.SortOrder,
			&x.EntranceFrom, &x.EntranceTo); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, x)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	exc, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT x.rule_id, x.entrance, x.floor, x.count FROM premise_rule_exceptions x
		JOIN premise_rules r ON r.id = x.rule_id WHERE r.house_id = ? ORDER BY x.rule_id, x.entrance, x.floor`, houseID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = exc.Close() }()
	for exc.Next() {
		var (
			id int64
			e  domain.RuleException
		)
		if err := exc.Scan(&id, &e.Entrance, &e.Floor, &e.Count); err != nil {
			return nil, err
		}
		for i := range out {
			if out[i].ID == id {
				out[i].Exceptions = append(out[i].Exceptions, e)
			}
		}
	}
	return out, exc.Err()
}

func entranceArg(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

// SaveRules makes the house's rules exactly these, keeping the ids of rules
// that have one (their skips stay) and numbering their order.
func (r Premises) SaveRules(ctx context.Context, houseID int64, rules []domain.PremiseRule) ([]domain.PremiseRule, error) {
	old, err := r.Rules(ctx, houseID)
	if err != nil {
		return nil, err
	}
	keep := map[int64]bool{}
	for _, x := range rules {
		keep[x.ID] = true
	}
	q := r.DB.Q(ctx)
	for _, x := range old {
		if !keep[x.ID] {
			if _, err := q.ExecContext(ctx, `DELETE FROM premise_rules WHERE id = ?`, x.ID); err != nil {
				return nil, err
			}
		}
	}
	out := make([]domain.PremiseRule, 0, len(rules))
	for i, x := range rules {
		x.HouseID, x.SortOrder = houseID, i
		known := slices.ContainsFunc(old, func(o domain.PremiseRule) bool { return o.ID == x.ID })
		if known {
			if _, err := q.ExecContext(ctx, `UPDATE premise_rules SET floor_from = ?, floor_to = ?, per_floor = ?, type = ?,
				prefix = ?, start = ?, sort_order = ?, entrance_from = ?, entrance_to = ? WHERE id = ?`, x.FloorFrom, x.FloorTo,
				x.PerFloor, x.Type, x.Prefix, x.Start, x.SortOrder, entranceArg(x.EntranceFrom), entranceArg(x.EntranceTo), x.ID); err != nil {
				return nil, err
			}
		} else {
			res, err := q.ExecContext(ctx, `INSERT INTO premise_rules (house_id, floor_from, floor_to, per_floor, type, prefix,
				start, sort_order, entrance_from, entrance_to) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, houseID, x.FloorFrom, x.FloorTo,
				x.PerFloor, x.Type, x.Prefix, x.Start, x.SortOrder, entranceArg(x.EntranceFrom), entranceArg(x.EntranceTo))
			if err != nil {
				return nil, mapErr(err)
			}
			if x.ID, err = res.LastInsertId(); err != nil {
				return nil, err
			}
		}
		if _, err := q.ExecContext(ctx, `DELETE FROM premise_rule_exceptions WHERE rule_id = ?`, x.ID); err != nil {
			return nil, err
		}
		for _, e := range x.Exceptions {
			if _, err := q.ExecContext(ctx, `INSERT INTO premise_rule_exceptions (rule_id, entrance, floor, count) VALUES (?, ?, ?, ?)`,
				x.ID, e.Entrance, e.Floor, e.Count); err != nil {
				return nil, mapErr(err)
			}
		}
		if x.Exceptions == nil {
			x.Exceptions = []domain.RuleException{}
		}
		out = append(out, x)
	}
	return out, nil
}

// Skips returns the removed numbers of a house's rules, by rule id.
func (r Premises) Skips(ctx context.Context, houseID int64) (map[int64][]string, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT s.rule_id, s.number FROM premise_rule_skips s
		JOIN premise_rules x ON x.id = s.rule_id WHERE x.house_id = ? ORDER BY s.rule_id, s.number`, houseID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = append(out[id], n)
	}
	return out, rows.Err()
}

// AddSkip remembers that a rule's number was removed.
func (r Premises) AddSkip(ctx context.Context, ruleID int64, number string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR IGNORE INTO premise_rule_skips (rule_id, number) VALUES (?, ?)`, ruleID, number)
	return err
}

// CountByHouse counts premises by type per house (0 = community premises).
func (r Premises) CountByHouse(ctx context.Context) (map[int64]map[domain.PremiseType]int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT coalesce(house_id, 0), type, count(*) FROM premises GROUP BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]map[domain.PremiseType]int{}
	for rows.Next() {
		var (
			h int64
			t domain.PremiseType
			n int
		)
		if err := rows.Scan(&h, &t, &n); err != nil {
			return nil, err
		}
		if out[h] == nil {
			out[h] = map[domain.PremiseType]int{}
		}
		out[h][t] = n
	}
	return out, rows.Err()
}

// MaxFloor returns the highest floor of each house's premises.
func (r Premises) MaxFloor(ctx context.Context) (map[int64]int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT house_id, max(floor) FROM premises
		WHERE house_id IS NOT NULL AND floor IS NOT NULL GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]int{}
	for rows.Next() {
		var h int64
		var f int
		if err := rows.Scan(&h, &f); err != nil {
			return nil, err
		}
		out[h] = f
	}
	return out, rows.Err()
}

// MaxFloorByEntrance returns the highest floor of each entrance's premises.
func (r Premises) MaxFloorByEntrance(ctx context.Context) (map[int64]int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT entrance_id, max(floor) FROM premises
		WHERE entrance_id IS NOT NULL AND floor IS NOT NULL GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]int{}
	for rows.Next() {
		var e int64
		var f int
		if err := rows.Scan(&e, &f); err != nil {
			return nil, err
		}
		out[e] = f
	}
	return out, rows.Err()
}

// AreaByHouse sums areas per house (0 = community premises).
func (r Premises) AreaByHouse(ctx context.Context) (map[int64]domain.AreaStats, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT coalesce(house_id, 0), count(*), count(area_total),
		coalesce(sum(area_total), 0), coalesce(sum(area_living), 0), count(*) FILTER (WHERE type = 'apartment'),
		count(area_total) FILTER (WHERE type = 'apartment'), coalesce(sum(area_total) FILTER (WHERE type = 'apartment'), 0)
		FROM premises GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]domain.AreaStats{}
	for rows.Next() {
		var (
			h int64
			a domain.AreaStats
		)
		if err := rows.Scan(&h, &a.Premises, &a.WithArea, &a.Total, &a.Living, &a.Apartments, &a.ApartmentsWithArea,
			&a.ApartmentArea); err != nil {
			return nil, err
		}
		out[h] = a
	}
	return out, rows.Err()
}

// LegacyUnit maps an old poll unit key to its premise.
func (r Premises) LegacyUnit(ctx context.Context, key string) (int64, error) {
	var id int64
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT premise_id FROM premise_legacy_units WHERE unit = ?`, key).Scan(&id)
	return id, mapErr(err)
}
