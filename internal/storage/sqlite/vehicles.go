package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/plate"
)

// Vehicles implements domain.VehicleRepo.
type Vehicles struct{ DB DB }

var _ domain.VehicleRepo = Vehicles{}

const vehicleCols = `v.id, v.user_id, v.name, v.plate_norm, v.created_at, v.updated_at, v.qr_code`

func scanVehicle(s scanner, extra ...any) (domain.Vehicle, error) {
	var (
		v                domain.Vehicle
		created, updated string
	)
	err := s.Scan(append([]any{&v.ID, &v.UserID, &v.Name, &v.PlateNorm, &created, &updated, &v.QRCode}, extra...)...)
	if err != nil {
		return domain.Vehicle{}, mapErr(err)
	}
	v.Plate = v.PlateNorm // a plate has one form since 1.13.1
	v.CreatedAt, v.UpdatedAt = parseTime(created), parseTime(updated)
	return v, nil
}

// Create inserts a car.
func (r Vehicles) Create(ctx context.Context, v *domain.Vehicle) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO vehicles (user_id, name, plate_norm, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, v.UserID, v.Name, v.PlateNorm, fmtTime(v.CreatedAt), fmtTime(v.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	v.ID, err = res.LastInsertId()
	return err
}

// Get returns a car.
func (r Vehicles) Get(ctx context.Context, id int64) (domain.Vehicle, error) {
	return scanVehicle(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+vehicleCols+` FROM vehicles v WHERE v.id = ?`, id))
}

// Update changes a car's name and plate.
func (r Vehicles) Update(ctx context.Context, v domain.Vehicle) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE vehicles SET name = ?, plate_norm = ?, updated_at = ? WHERE id = ?`,
		v.Name, v.PlateNorm, fmtTime(v.UpdatedAt), v.ID)
	return affectedOne(res, err)
}

// Delete removes a car.
func (r Vehicles) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM vehicles WHERE id = ?`, id)
	return affectedOne(res, err)
}

// DeleteByUser removes every car of a person.
func (r Vehicles) DeleteByUser(ctx context.Context, userID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM vehicles WHERE user_id = ?`, userID)
	return mapErr(err)
}

// ByQRCode returns the car a printed code belongs to.
func (r Vehicles) ByQRCode(ctx context.Context, code string) (domain.Vehicle, error) {
	if code == "" {
		return domain.Vehicle{}, domain.ErrNotFound
	}
	return scanVehicle(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+vehicleCols+` FROM vehicles v WHERE v.qr_code = ?`, code))
}

// SetQRCode gives a car a code, or takes it away ("").
func (r Vehicles) SetQRCode(ctx context.Context, id int64, code string) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE vehicles SET qr_code = ? WHERE id = ?`, code, id)
	return affectedOne(res, err)
}

func (r Vehicles) list(ctx context.Context, q string, args ...any) ([]domain.Vehicle, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Vehicle{}
	for rows.Next() {
		v, err := scanVehicle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

// ByUser returns a person's cars, oldest first.
func (r Vehicles) ByUser(ctx context.Context, userID int64) ([]domain.Vehicle, error) {
	return r.list(ctx, `SELECT `+vehicleCols+` FROM vehicles v WHERE v.user_id = ? ORDER BY v.id`, userID)
}

// ByPlate returns every car with a normalised plate, oldest first.
func (r Vehicles) ByPlate(ctx context.Context, norm string) ([]domain.Vehicle, error) {
	return r.list(ctx, `SELECT `+vehicleCols+` FROM vehicles v WHERE v.plate_norm = ? ORDER BY v.id`, norm)
}

// List returns a page of cars with their owners, newest first, and the number of matches. Each word of
// q matches the normalised plate (any part) or the owner's name and phone (search_text); with NoContacts only the
// name part of search_text counts, as in Users.List.
func (r Vehicles) List(ctx context.Context, f domain.VehicleQuery) ([]domain.VehicleRow, int, error) {
	where := []string{"1 = 1"}
	var args []any
	text := `u.search_text`
	if f.NoContacts {
		text = `rtrim(u.search_text, '0123456789 ')`
	}
	for _, raw := range strings.Fields(f.Q) {
		cond := text + ` LIKE ? ESCAPE '\'`
		args = append(args, "%"+likeEscape(strings.ToLower(raw))+"%")
		if n := plate.Normalize(raw); n != "" {
			cond += ` OR v.plate_norm LIKE ? ESCAPE '\'`
			args = append(args, "%"+likeEscape(n)+"%")
		}
		where = append(where, "("+cond+")")
	}
	if f.UserID != 0 {
		where = append(where, `v.user_id = ?`)
		args = append(args, f.UserID)
	}
	from := ` FROM vehicles v JOIN users u ON u.id = v.user_id WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, mapErr(err)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+vehicleCols+`, u.first_name, u.last_name`+from+
		` ORDER BY v.id DESC LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.VehicleRow{}
	for rows.Next() {
		var row domain.VehicleRow
		v, err := scanVehicle(rows, &row.FirstName, &row.LastName)
		if err != nil {
			return nil, 0, err
		}
		row.Vehicle = v
		out = append(out, row)
	}
	return out, total, mapErr(rows.Err())
}

// Count returns how many cars there are.
func (r Vehicles) Count(ctx context.Context) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM vehicles`).Scan(&n)
	return n, mapErr(err)
}

// Owners returns how many people registered a car and how many distinct plates there are.
func (r Vehicles) Owners(ctx context.Context) (people, plates int, err error) {
	err = r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT user_id), count(DISTINCT plate_norm) FROM vehicles`).Scan(&people, &plates)
	return people, plates, mapErr(err)
}

// affectedOne turns "no row changed" into ErrNotFound.
func affectedOne(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
