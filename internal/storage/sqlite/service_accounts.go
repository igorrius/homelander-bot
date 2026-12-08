package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// ServiceAccounts implements domain.ServiceAccountRepo.
type ServiceAccounts struct{ DB DB }

var _ domain.ServiceAccountRepo = ServiceAccounts{}

const serviceAccountColumns = `id, name, note, scopes, token_prefix, token_hash, created_by, created_at, expires_at,
	last_used_at, revoked_at, user_id`

func scanServiceAccount(s scanner) (domain.ServiceAccount, error) {
	var a domain.ServiceAccount
	var scopes, created string
	var by, user sql.NullInt64
	var expires, used, revoked sql.NullString
	if err := s.Scan(&a.ID, &a.Name, &a.Note, &scopes, &a.TokenPrefix, &a.TokenHash, &by, &created, &expires, &used,
		&revoked, &user); err != nil {
		return a, mapErr(err)
	}
	a.Scopes = strings.Fields(scopes)
	a.CreatedBy, a.UserID = intPtr(by), intPtr(user)
	a.CreatedAt = parseTime(created)
	a.ExpiresAt, a.LastUsedAt, a.RevokedAt = parseTimePtr(expires), parseTimePtr(used), parseTimePtr(revoked)
	return a, nil
}

// Create inserts a service account and sets its ID.
func (r ServiceAccounts) Create(ctx context.Context, a *domain.ServiceAccount) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO service_accounts (name, note, scopes, token_prefix, token_hash,
		created_by, created_at, expires_at, user_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.Name, a.Note, strings.Join(a.Scopes, " "),
		a.TokenPrefix, a.TokenHash, nullInt(a.CreatedBy), fmtTime(a.CreatedAt), fmtTimePtr(a.ExpiresAt), nullInt(a.UserID))
	if err != nil {
		return mapErr(err)
	}
	a.ID, err = res.LastInsertId()
	return err
}

// Get returns one service account.
func (r ServiceAccounts) Get(ctx context.Context, id int64) (domain.ServiceAccount, error) {
	return scanServiceAccount(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+serviceAccountColumns+` FROM service_accounts WHERE id = ?`, id))
}

// GetByHash returns the service account of a token's hash.
func (r ServiceAccounts) GetByHash(ctx context.Context, hash string) (domain.ServiceAccount, error) {
	return scanServiceAccount(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+serviceAccountColumns+` FROM service_accounts
		WHERE token_hash = ?`, hash))
}

// List returns every service account: active ones first, then by name.
func (r ServiceAccounts) List(ctx context.Context) ([]domain.ServiceAccount, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+serviceAccountColumns+` FROM service_accounts
		ORDER BY revoked_at IS NOT NULL, name COLLATE NOCASE, id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ServiceAccount{}
	for rows.Next() {
		a, err := scanServiceAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

// Update saves the name, note, scopes and expiry.
func (r ServiceAccounts) Update(ctx context.Context, a domain.ServiceAccount) error {
	return r.exec(ctx, `UPDATE service_accounts SET name = ?, note = ?, scopes = ?, expires_at = ? WHERE id = ?`,
		a.Name, a.Note, strings.Join(a.Scopes, " "), fmtTimePtr(a.ExpiresAt), a.ID)
}

// Revoke stops the token.
func (r ServiceAccounts) Revoke(ctx context.Context, id int64, at time.Time) error {
	return r.exec(ctx, `UPDATE service_accounts SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, fmtTime(at), id)
}

// SetToken replaces the token of an account not revoked.
func (r ServiceAccounts) SetToken(ctx context.Context, id int64, prefix, hash string) error {
	return r.exec(ctx, `UPDATE service_accounts SET token_prefix = ?, token_hash = ? WHERE id = ? AND revoked_at IS NULL`, prefix, hash, id)
}

// Touch notes when the token was last used.
func (r ServiceAccounts) Touch(ctx context.Context, id int64, at time.Time) error {
	return r.exec(ctx, `UPDATE service_accounts SET last_used_at = ? WHERE id = ?`, fmtTime(at), id)
}

func (r ServiceAccounts) exec(ctx context.Context, q string, args ...any) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, q, args...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
