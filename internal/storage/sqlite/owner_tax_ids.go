package sqlite

import (
	"context"
	"database/sql"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// OwnerTaxIDs implements domain.OwnerTaxIDRepo.
type OwnerTaxIDs struct{ DB DB }

var _ domain.OwnerTaxIDRepo = OwnerTaxIDs{}

// Get returns the owner's sealed taxpayer number.
func (r OwnerTaxIDs) Get(ctx context.Context, ownerID int64) (domain.OwnerTaxID, error) {
	var (
		t       domain.OwnerTaxID
		by      sql.NullInt64
		updated string
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT owner_id, sealed, hash, updated_by, updated_at FROM owner_tax_ids
		WHERE owner_id = ?`, ownerID).Scan(&t.OwnerID, &t.Sealed, &t.Hash, &by, &updated)
	if err != nil {
		return domain.OwnerTaxID{}, mapErr(err)
	}
	t.UpdatedBy, t.UpdatedAt = intPtr(by), parseTime(updated)
	return t, nil
}

// Set writes the owner's sealed taxpayer number.
func (r OwnerTaxIDs) Set(ctx context.Context, t domain.OwnerTaxID) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO owner_tax_ids (owner_id, sealed, hash, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (owner_id) DO UPDATE SET sealed = excluded.sealed, hash = excluded.hash,
		updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		t.OwnerID, t.Sealed, t.Hash, nullInt(t.UpdatedBy), fmtTime(t.UpdatedAt))
	return mapErr(err)
}

// Delete removes the owner's taxpayer number, if any.
func (r OwnerTaxIDs) Delete(ctx context.Context, ownerID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM owner_tax_ids WHERE owner_id = ?`, ownerID)
	return mapErr(err)
}

// OwnerByHash returns the owner holding the hash.
func (r OwnerTaxIDs) OwnerByHash(ctx context.Context, hash string) (int64, error) {
	var id int64
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT owner_id FROM owner_tax_ids WHERE hash = ?`, hash).Scan(&id)
	return id, mapErr(err)
}
