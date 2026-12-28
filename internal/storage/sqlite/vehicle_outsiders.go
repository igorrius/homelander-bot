package sqlite

import (
	"context"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// VehicleOutsiders implements domain.VehicleOutsiderRepo.
type VehicleOutsiders struct{ DB DB }

var _ domain.VehicleOutsiderRepo = VehicleOutsiders{}

const outsiderSelect = `SELECT id, messenger, external_id, chat_id, name, phone, last_call_at FROM vehicle_outsiders `

func scanOutsider(s scanner) (domain.VehicleOutsider, error) {
	var (
		o  domain.VehicleOutsider
		at string
	)
	if err := s.Scan(&o.ID, &o.Messenger, &o.ExternalID, &o.ChatID, &o.Name, &o.Phone, &at); err != nil {
		return domain.VehicleOutsider{}, mapErr(err)
	}
	o.LastCallAt = parseTime(at)
	return o, nil
}

// Get returns a person from outside.
func (r VehicleOutsiders) Get(ctx context.Context, id int64) (domain.VehicleOutsider, error) {
	return scanOutsider(r.DB.Q(ctx).QueryRowContext(ctx, outsiderSelect+`WHERE id = ?`, id))
}

// ByAccount returns the person a messenger account belongs to.
func (r VehicleOutsiders) ByAccount(ctx context.Context, messenger, externalID string) (domain.VehicleOutsider, error) {
	return scanOutsider(r.DB.Q(ctx).QueryRowContext(ctx, outsiderSelect+`WHERE messenger = ? AND external_id = ?`, messenger, externalID))
}

// Save stores a person by their account, or brings what is kept about them up to date, and sets their ID.
func (r VehicleOutsiders) Save(ctx context.Context, o *domain.VehicleOutsider) error {
	return mapErr(r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO vehicle_outsiders (messenger, external_id, chat_id, name, phone, last_call_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (messenger, external_id) DO UPDATE SET chat_id = excluded.chat_id, name = excluded.name,
		phone = excluded.phone, last_call_at = excluded.last_call_at RETURNING id`,
		o.Messenger, o.ExternalID, o.ChatID, o.Name, o.Phone, fmtTime(o.LastCallAt)).Scan(&o.ID))
}

// DeleteBefore erases the people whose last call was before t.
func (r VehicleOutsiders) DeleteBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM vehicle_outsiders WHERE last_call_at < ?`, fmtTime(t))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Block stops whoever has one of the hashes from calling a car.
func (r VehicleOutsiders) Block(ctx context.Context, vehicleID int64, who [][]byte, at time.Time) error {
	for _, h := range who {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR IGNORE INTO vehicle_blocks (vehicle_id, who, created_at) VALUES (?, ?, ?)`,
			vehicleID, h, fmtTime(at)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Blocked says whether one of the hashes is blocked for a car.
func (r VehicleOutsiders) Blocked(ctx context.Context, vehicleID int64, who [][]byte) (bool, error) {
	for _, h := range who {
		var n int
		if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM vehicle_blocks WHERE vehicle_id = ? AND who = ?`,
			vehicleID, h).Scan(&n); err != nil {
			return false, mapErr(err)
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}
