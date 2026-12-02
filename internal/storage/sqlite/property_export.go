package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// exportScope is the condition on a record's premise_id for a house (0 = community premises; nil = all).
func exportScope(houseID *int64) (string, []any) {
	switch {
	case houseID == nil:
		return "1 = 1", nil
	case *houseID == 0:
		return "premise_id IN (SELECT id FROM premises WHERE house_id IS NULL)", nil
	default:
		return "premise_id IN (SELECT id FROM premises WHERE house_id = ?)", []any{*houseID}
	}
}

// ExportOwnerships returns every ownership of the scope's premises, by premise and start.
func (r Property) ExportOwnerships(ctx context.Context, houseID *int64) ([]domain.Ownership, error) {
	cond, args := exportScope(houseID)
	return r.ownerships(ctx, ownershipSelect+` WHERE `+cond+` ORDER BY premise_id, valid_from, id`, args...)
}

// ExportPOAs returns every power of attorney of the scope's premises, by premise and start.
func (r Property) ExportPOAs(ctx context.Context, houseID *int64) ([]domain.PowerOfAttorney, error) {
	cond, args := exportScope(houseID)
	return r.poas(ctx, poaSelect+` WHERE `+cond+` ORDER BY premise_id, valid_from, id`, args...)
}

// ExportDocuments returns every document of the scope's premises, deleted ones too, oldest first.
func (r Property) ExportDocuments(ctx context.Context, houseID *int64) ([]domain.Document, error) {
	cond, args := exportScope(houseID)
	return r.documents(ctx, `SELECT * FROM (`+documentSelect+`) WHERE `+cond+` ORDER BY id`, args...)
}

const exportSelect = `SELECT id, token, scope, house_id, day, lang, status, size, error, counts, created_by, created_at, finished_at,
	expires_at FROM register_exports`

func scanExport(s scanner) (domain.RegisterExport, error) {
	var (
		e               domain.RegisterExport
		house, by       sql.NullInt64
		counts, created string
		finished        sql.NullString
		expires         string
	)
	if err := s.Scan(&e.ID, &e.Token, &e.Scope, &house, &e.Day, &e.Lang, &e.Status, &e.Size, &e.Error, &counts, &by, &created,
		&finished, &expires); err != nil {
		return e, mapErr(err)
	}
	e.HouseID, e.CreatedBy = intPtr(house), intPtr(by)
	e.CreatedAt, e.FinishedAt, e.ExpiresAt = parseTime(created), parseTimePtr(finished), parseTime(expires)
	if err := json.Unmarshal([]byte(counts), &e.Counts); err != nil {
		return e, err
	}
	return e, nil
}

// CreateExport inserts a prepared export.
func (r Property) CreateExport(ctx context.Context, e *domain.RegisterExport) error {
	counts, err := json.Marshal(e.Counts)
	if err != nil {
		return err
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = now()
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO register_exports (token, scope, house_id, day, lang, status, size, error, counts,
		created_by, created_at, finished_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, e.Token, e.Scope, nullInt(e.HouseID),
		e.Day, e.Lang, e.Status, e.Size, e.Error, string(counts), nullInt(e.CreatedBy), fmtTime(e.CreatedAt), fmtTimePtr(e.FinishedAt),
		fmtTime(e.ExpiresAt))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// UpdateExport writes a prepared export's state, size, counts and times.
func (r Property) UpdateExport(ctx context.Context, e *domain.RegisterExport) error {
	counts, err := json.Marshal(e.Counts)
	if err != nil {
		return err
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE register_exports SET status = ?, size = ?, error = ?, counts = ?, finished_at = ?,
		expires_at = ? WHERE id = ?`, e.Status, e.Size, e.Error, string(counts), fmtTimePtr(e.FinishedAt), fmtTime(e.ExpiresAt), e.ID))
}

// ExportByToken returns a prepared export or domain.ErrNotFound.
func (r Property) ExportByToken(ctx context.Context, token string) (domain.RegisterExport, error) {
	return scanExport(r.DB.Q(ctx).QueryRowContext(ctx, exportSelect+` WHERE token = ?`, token))
}

// ListExports returns every prepared export, newest first.
func (r Property) ListExports(ctx context.Context) ([]domain.RegisterExport, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, exportSelect+` ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.RegisterExport{}
	for rows.Next() {
		e, err := scanExport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// DeleteExport removes a prepared export's row (its file is removed by the caller).
func (r Property) DeleteExport(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM register_exports WHERE id = ?`, id))
}
