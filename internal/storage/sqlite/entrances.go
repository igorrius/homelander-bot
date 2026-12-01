package sqlite

import (
	"context"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Entrances implements domain.EntranceRepo.
type Entrances struct{ DB DB }

var _ domain.EntranceRepo = Entrances{}

const entranceSelect = `SELECT e.id, e.house_id, e.number, e.name, e.sort_order,
	(SELECT count(*) FROM premises p WHERE p.entrance_id = e.id) FROM entrances e`

func scanEntrance(s scanner) (domain.Entrance, error) {
	var e domain.Entrance
	err := s.Scan(&e.ID, &e.HouseID, &e.Number, &e.Name, &e.SortOrder, &e.Premises)
	return e, mapErr(err)
}

func (r Entrances) query(ctx context.Context, q string, args ...any) ([]domain.Entrance, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Entrance{}
	for rows.Next() {
		e, err := scanEntrance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ByHouse returns a house's entrances by number.
func (r Entrances) ByHouse(ctx context.Context, houseID int64) ([]domain.Entrance, error) {
	return r.query(ctx, entranceSelect+` WHERE e.house_id = ? ORDER BY e.number`, houseID)
}

// All returns every entrance by house order and number.
func (r Entrances) All(ctx context.Context) ([]domain.Entrance, error) {
	return r.query(ctx, entranceSelect+` JOIN houses h ON h.id = e.house_id ORDER BY h.sort_order, h.name, h.id, e.number`)
}

// Get returns an entrance or domain.ErrNotFound.
func (r Entrances) Get(ctx context.Context, id int64) (domain.Entrance, error) {
	return scanEntrance(r.DB.Q(ctx).QueryRowContext(ctx, entranceSelect+` WHERE e.id = ?`, id))
}

// Create inserts an entrance; a taken number is domain.ErrConflict.
func (r Entrances) Create(ctx context.Context, e *domain.Entrance) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO entrances (house_id, number, name, sort_order) VALUES (?, ?, ?, ?)`,
		e.HouseID, e.Number, e.Name, e.SortOrder)
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Update writes an entrance's name and order.
func (r Entrances) Update(ctx context.Context, e *domain.Entrance) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE entrances SET name = ?, sort_order = ? WHERE id = ?`, e.Name, e.SortOrder, e.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Delete removes an entrance; one premises still point at is domain.ErrConflict.
func (r Entrances) Delete(ctx context.Context, id int64) error {
	var used bool
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM premises WHERE entrance_id = ?)`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return domain.ErrConflict
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM entrances WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
