package domain

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// Owners' taxpayer numbers (РНОКПП, "ІПН"): a built-in attribute of an owner card, not a custom field, because the
// system itself reads it (a qualified signature names its signer by it). It is very sensitive, so:
//   - it lives apart from the owner card (owner_tax_ids): no owner listing, card, event, module call or report carries
//     it; the card only says that one is set;
//   - it is sealed at rest (AES-GCM, key derived from APP_SECRET), so a database copy or a backup alone does not
//     reveal it; a keyed hash beside it (the one SignatureService computes from a certificate) gives the exact
//     search and the one-card-per-number rule without opening it;
//   - only holders of property.sensitive set, see or search it, every look is audited (owner.tax_id_viewed), and the
//     audit never holds the number.

// PermPropertySensitive lets a staff member set, see and search owners' taxpayer numbers and the values of custom
// fields marked sensitive.
const PermPropertySensitive Permission = "property.sensitive"

// The audit actions of taxpayer numbers.
const (
	ActOwnerTaxIDChanged = "owner.tax_id_changed" // set, changed or cleared; the number is never in the details
	ActOwnerTaxIDViewed  = "owner.tax_id_viewed"  // a holder of property.sensitive opened it
)

// OwnerTaxID is the stored taxpayer number of an owner card: sealed, with its keyed hash.
type OwnerTaxID struct {
	OwnerID   int64
	Sealed    []byte
	Hash      string
	UpdatedBy *int64
	UpdatedAt time.Time
}

// OwnerTaxIDRepo stores owners' taxpayer numbers.
type OwnerTaxIDRepo interface {
	// Get returns the owner's number, or ErrNotFound.
	Get(ctx context.Context, ownerID int64) (OwnerTaxID, error)
	// Set writes the owner's number; a hash another owner holds is ErrConflict.
	Set(ctx context.Context, t OwnerTaxID) error
	// Delete removes the owner's number, if any.
	Delete(ctx context.Context, ownerID int64) error
	// OwnerByHash returns the owner holding the hash, or ErrNotFound.
	OwnerByHash(ctx context.Context, hash string) (int64, error)
}

// NormTaxID returns a taxpayer number with spaces and dashes dropped, and whether it is a valid РНОКПП: ten digits
// whose last one is the checksum of the first nine.
func NormTaxID(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\u00a0' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) != 10 {
		return s, false
	}
	weights := [9]int{-1, 5, 7, 9, 4, 6, 10, 5, 7}
	sum := 0
	for i, r := range s {
		if r < '0' || r > '9' {
			return s, false
		}
		if i < 9 {
			sum += weights[i] * int(r-'0')
		}
	}
	check := ((sum % 11) + 11) % 11 % 10
	return s, int(s[9]-'0') == check
}

// TaxIDHash is the keyed hash of a valid taxpayer number: the same one SignatureService computes from a certificate,
// so a signer can be matched to an owner card.
func TaxIDHash(secret []byte, taxID string) string {
	return hex.EncodeToString(HashSecret(secret, "sign-tax:"+taxID))
}

func taxIDAEAD(secret []byte) (cipher.AEAD, error) {
	if len(secret) == 0 {
		return nil, errors.New("tax id: no app secret")
	}
	block, err := aes.NewCipher(HashSecret(secret, "owner-tax-id-key"))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func taxIDAD(ownerID int64) []byte {
	return binary.BigEndian.AppendUint64([]byte("owner-tax-id:"), uint64(ownerID)) //nolint:gosec // G115: ids are positive
}

// sealTaxID encrypts a number for one owner card (the card's id is bound in, so a sealed value moved to another card
// does not open).
func sealTaxID(secret []byte, ownerID int64, taxID string) ([]byte, error) {
	g, err := taxIDAEAD(secret)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, []byte(taxID), taxIDAD(ownerID)), nil
}

func openTaxID(secret []byte, ownerID int64, sealed []byte) (string, error) {
	g, err := taxIDAEAD(secret)
	if err != nil {
		return "", err
	}
	if len(sealed) < g.NonceSize() {
		return "", errors.New("tax id: sealed value too short")
	}
	plain, err := g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], taxIDAD(ownerID))
	if err != nil {
		return "", errors.New("tax id: cannot open (APP_SECRET changed?)")
	}
	return string(plain), nil
}

// actorCan loads the acting user and reports whether they hold p. A module acting by itself holds nothing.
func (s *PropertyService) actorCan(ctx context.Context, a Actor, p Permission) bool {
	if a.UserID == nil {
		return false
	}
	u, err := s.R.Users.Get(ctx, *a.UserID)
	return err == nil && u.Can(p)
}

// SetOwnerTaxID sets, changes or (with "") clears an owner's taxpayer number. Only a holder of property.sensitive may;
// a number another card holds is refused with the field error "taken".
func (s *PropertyService) SetOwnerTaxID(ctx context.Context, ownerID int64, raw string, a Actor) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	if !s.actorCan(ctx, a, PermPropertySensitive) {
		return ErrForbidden
	}
	taxID, ok := NormTaxID(raw)
	if taxID != "" && !ok {
		return &ValidationError{Fields: map[string]string{"taxId": "invalid"}}
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		changed, err := s.setTaxID(ctx, ownerID, taxID, a)
		if err != nil || !changed {
			return err
		}
		return s.audit(ctx, a, ActOwnerTaxIDChanged, OwnerTarget(ownerID), map[string]any{"set": taxID != ""})
	})
}

// setTaxID writes a valid (or empty) number on a card, inside the caller's transaction, and reports whether it
// changed. The caller audits.
func (s *PropertyService) setTaxID(ctx context.Context, ownerID int64, taxID string, a Actor) (bool, error) {
	if _, err := s.R.Property.Owner(ctx, ownerID); err != nil {
		return false, err
	}
	old, err := s.R.OwnerTaxIDs.Get(ctx, ownerID)
	switch {
	case errors.Is(err, ErrNotFound):
		if taxID == "" {
			return false, nil
		}
	case err != nil:
		return false, err
	case taxID == "":
		return true, s.R.OwnerTaxIDs.Delete(ctx, ownerID)
	}
	hash := TaxIDHash(s.Secret, taxID)
	if err == nil && old.Hash == hash {
		return false, nil
	}
	if holder, err := s.R.OwnerTaxIDs.OwnerByHash(ctx, hash); err == nil && holder != ownerID {
		return false, &ValidationError{Fields: map[string]string{"taxId": "taken"}}
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	sealed, err := sealTaxID(s.Secret, ownerID, taxID)
	if err != nil {
		return false, err
	}
	return true, s.R.OwnerTaxIDs.Set(ctx, OwnerTaxID{OwnerID: ownerID, Sealed: sealed, Hash: hash, UpdatedBy: a.UserID,
		UpdatedAt: s.Now()})
}

// RevealOwnerTaxID opens an owner's taxpayer number for a holder of property.sensitive and audits the look. A card
// without one is ErrNotFound.
func (s *PropertyService) RevealOwnerTaxID(ctx context.Context, ownerID int64, a Actor) (string, error) {
	if err := s.require(ctx); err != nil {
		return "", err
	}
	if !s.actorCan(ctx, a, PermPropertySensitive) {
		return "", ErrForbidden
	}
	t, err := s.R.OwnerTaxIDs.Get(ctx, ownerID)
	if err != nil {
		return "", err
	}
	taxID, err := openTaxID(s.Secret, ownerID, t.Sealed)
	if err != nil {
		return "", err
	}
	return taxID, s.audit(ctx, a, ActOwnerTaxIDViewed, OwnerTarget(ownerID), nil)
}

// ownerTaxIDs opens the numbers of these cards for an export (the export's own audit records that it carried them).
func (s *PropertyService) ownerTaxIDs(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	for _, id := range ids {
		t, err := s.R.OwnerTaxIDs.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		v, err := openTaxID(s.Secret, id, t.Sealed)
		if err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, nil
}

// OwnerByTaxID returns the card holding a valid taxpayer number, or ErrNotFound. The caller checked the viewer.
func (s *PropertyService) OwnerByTaxID(ctx context.Context, taxID string) (int64, error) {
	return s.R.OwnerTaxIDs.OwnerByHash(ctx, TaxIDHash(s.Secret, taxID))
}
