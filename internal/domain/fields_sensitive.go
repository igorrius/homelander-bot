package domain

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strconv"
)

// Sensitive custom fields (a field's Sensitive flag): the general form of what owners' taxpayer numbers do. A value
// is sealed at rest (Sealed), the stored Value is a keyed hash of the text (so the one-record-per-value rule and an
// exact find still work) and Search is empty (no partial search). Lists, cards, the queue, modules and agents get
// only SensitiveValue ("filled"); a holder of property.sensitive opens one value at a time, which is audited
// (field.value_viewed); an export carries the values only for such a holder downloading it themselves.

// ActFieldValueViewed is a holder of property.sensitive opening a sensitive field's value.
const ActFieldValueViewed = "field.value_viewed"

// SensitiveMask is what an import preview or an audit entry shows instead of a sensitive value.
const SensitiveMask = "•••"

// SensitiveValue stands for a sensitive field's value wherever values are listed: it says only that one is set.
type SensitiveValue struct {
	Sensitive bool `json:"sensitive"`
}

func (s *FieldService) secret() []byte {
	if s.Property == nil {
		return nil
	}
	return s.Property.Secret
}

// storedKey is what a field's value is stored and compared as: the text itself, or a sensitive field's keyed hash.
func (s *FieldService) storedKey(d FieldDef, text string) string {
	if !d.Sensitive || text == "" {
		return text
	}
	return "h:" + hex.EncodeToString(HashSecret(s.secret(), "field:"+strconv.FormatInt(d.ID, 10)+":"+text))
}

func fieldAD(fieldID, entityID int64) []byte {
	b := binary.BigEndian.AppendUint64([]byte("field-value:"), uint64(fieldID)) //nolint:gosec // G115: ids are positive
	return binary.BigEndian.AppendUint64(b, uint64(entityID))                   //nolint:gosec // G115: ids are positive
}

func (s *FieldService) sealValue(d FieldDef, entityID int64, text string) ([]byte, error) {
	g, err := taxIDAEAD(s.secret())
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, []byte(text), fieldAD(d.ID, entityID)), nil
}

func (s *FieldService) openValue(v FieldValue) (string, error) {
	g, err := taxIDAEAD(s.secret())
	if err != nil {
		return "", err
	}
	if len(v.Sealed) < g.NonceSize() {
		return "", errors.New("field: sealed value too short")
	}
	plain, err := g.Open(nil, v.Sealed[:g.NonceSize()], v.Sealed[g.NonceSize():], fieldAD(v.FieldID, v.EntityID))
	if err != nil {
		return "", errors.New("field: cannot open a sensitive value (APP_SECRET changed?)")
	}
	return string(plain), nil
}

// RevealValue opens one sensitive value for a holder of property.sensitive and audits the look. A record without
// a value is ErrNotFound; a field that is not sensitive is a validation error (its value is on the card already).
func (s *FieldService) RevealValue(ctx context.Context, entity FieldEntity, id int64, code string, a Actor) (any, error) {
	if s.Property == nil || !s.Property.actorCan(ctx, a, PermPropertySensitive) {
		return nil, ErrForbidden
	}
	d, err := s.DefByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if d.Entity != entity || d.Archived {
		return nil, ErrNotFound
	}
	if !d.Sensitive {
		return nil, &ValidationError{Fields: map[string]string{"code": "not_sensitive"}}
	}
	vals, err := s.R.Fields.Values(ctx, []int64{d.ID}, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(vals) == 0 {
		return nil, ErrNotFound
	}
	text, err := s.openValue(vals[0])
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, a, ActFieldValueViewed, EntityTarget(entity, id), map[string]any{"entity": entity, "field": d.Code}); err != nil {
		return nil, err
	}
	return d.Typed(text), nil
}
