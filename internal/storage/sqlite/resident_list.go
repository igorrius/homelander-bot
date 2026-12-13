package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// ResidentList implements domain.ResidentListRepo.
type ResidentList struct{ DB DB }

var _ domain.ResidentListRepo = ResidentList{}

const residentListColumns = `id, phone_hash, phone_masked, premise_id, status_id, note, created_by, created_at`

func scanResidentListRow(s scanner) (domain.ResidentListRow, error) {
	var (
		r                        domain.ResidentListRow
		premise, status, creator sql.NullInt64
		at                       string
	)
	if err := s.Scan(&r.ID, &r.PhoneHash, &r.PhoneMasked, &premise, &status, &r.Note, &creator, &at); err != nil {
		return r, mapErr(err)
	}
	r.PremiseID, r.StatusID, r.CreatedBy, r.CreatedAt = intPtr(premise), intPtr(status), intPtr(creator), parseTime(at)
	return r, nil
}

// Add stores the rows and sets their ids.
func (r ResidentList) Add(ctx context.Context, rows []domain.ResidentListRow) error {
	q := r.DB.Q(ctx)
	for i := range rows {
		row := &rows[i]
		res, err := q.ExecContext(ctx, `INSERT INTO resident_list (phone_hash, phone_masked, premise_id, status_id, note, created_by,
			created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, row.PhoneHash, row.PhoneMasked, nullInt(row.PremiseID), nullInt(row.StatusID),
			row.Note, nullInt(row.CreatedBy), fmtTime(row.CreatedAt))
		if err != nil {
			return mapErr(err)
		}
		if row.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	}
	return nil
}

func (r ResidentList) list(ctx context.Context, where string, args ...any) ([]domain.ResidentListRow, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+residentListColumns+` FROM resident_list WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ResidentListRow{}
	for rows.Next() {
		row, err := scanResidentListRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ByPhone returns the rows of one phone hash.
func (r ResidentList) ByPhone(ctx context.Context, hash string) ([]domain.ResidentListRow, error) {
	return r.list(ctx, `phone_hash = ?`, hash)
}

// All returns every row, oldest first.
func (r ResidentList) All(ctx context.Context) ([]domain.ResidentListRow, error) {
	return r.list(ctx, `1`)
}

// Delete removes the rows with these ids (nil: all of them).
func (r ResidentList) Delete(ctx context.Context, ids []int64) (int, error) {
	var (
		res sql.Result
		err error
	)
	if ids == nil {
		res, err = r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM resident_list`)
	} else {
		args := make([]any, len(ids))
		for i, id := range ids {
			args[i] = id
		}
		res, err = r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM resident_list WHERE id IN (?`+strings.Repeat(`, ?`, len(ids)-1)+`)`, args...)
	}
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

type applicationSettingsJSON struct {
	PendingCap        int  `json:"pendingCap,omitempty"`
	JoinFormHours     *int `json:"joinFormHours,omitempty"`
	RejectedEraseDays *int `json:"rejectedEraseDays,omitempty"`
}

// Settings returns the application settings (the zero value when none were saved).
func (r ResidentList) Settings(ctx context.Context) (domain.ApplicationSettings, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'applications'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return domain.ApplicationSettings{}, nil
	} else if err != nil {
		return domain.ApplicationSettings{}, err
	}
	var v applicationSettingsJSON
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return domain.ApplicationSettings{}, err
	}
	return domain.ApplicationSettings{PendingCap: v.PendingCap, JoinFormHours: v.JoinFormHours, RejectedEraseDays: v.RejectedEraseDays}, nil
}

// SaveSettings replaces the application settings.
func (r ResidentList) SaveSettings(ctx context.Context, s domain.ApplicationSettings) error {
	raw, err := json.Marshal(applicationSettingsJSON{PendingCap: s.PendingCap, JoinFormHours: s.JoinFormHours, RejectedEraseDays: s.RejectedEraseDays})
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('applications', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(time.Now()))
	return err
}
