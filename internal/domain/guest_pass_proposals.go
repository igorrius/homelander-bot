package domain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// What an agent proposes about types of guest passes: saving one so that people may do or give more, and deleting one
// that has live passes. Applying either runs as the administrator who pressed, with the service's own checks.
const (
	ProposalGuestPassTypeSave   = "guest_pass_type.save"
	ProposalGuestPassTypeDelete = "guest_pass_type.delete"
)

// GuestPassTypeDeletePayload deletes a type.
type GuestPassTypeDeletePayload struct {
	TypeID int64 `json:"type_id"`
}

// GuestPassTypeSavePreview is a type before (nil: a new one) and after the save, and how many of its passes live.
type GuestPassTypeSavePreview struct {
	Old    *GuestPassType `json:"old"`
	New    GuestPassType  `json:"new"`
	Active int            `json:"active"`
}

// GuestPassTypeDeletePreview is the type to delete and how many live passes would end.
type GuestPassTypeDeletePreview struct {
	TypeID int64  `json:"typeId"`
	Name   string `json:"name"`
	Active int    `json:"active"`
}

// SaveTarget is the target of a proposal to save t: a second one for the same type, or the same new name, replaces
// the first.
func (s *GuestPassService) SaveTarget(t GuestPassType) string {
	if t.ID != 0 {
		return GuestPassTypeTarget(t.ID)
	}
	return GuestPassTypeTarget(0) + "/new:" + hex.EncodeToString(HashSecret(s.Secret, "guest-pass-type:"+strings.ToLower(strings.TrimSpace(t.Name))))[:16]
}

// LiveCount is how many passes of the type have not ended.
func (s *GuestPassService) LiveCount(ctx context.Context, typeID int64) (int, error) {
	live, err := s.livePasses(ctx, typeID)
	return len(live), err
}

// GuestPassProposalKinds are the proposals about types of guest passes; s.Alerts tells the administrators of a widening.
func GuestPassProposalKinds(s *GuestPassService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalGuestPassTypeSave: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in GuestPassType
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				old, err := s.storedType(ctx, in.ID)
				if err != nil {
					return nil, "", err
				}
				p := GuestPassTypeSavePreview{}
				if p.New, err = s.cleanType(ctx, in, old); err != nil {
					return nil, "", err
				}
				key, name := "guest_pass_type_new", p.New.Name
				if old.ID != 0 {
					key, name, p.Old = "guest_pass_type_save", old.Name, &old
					if p.Active, err = s.LiveCount(ctx, old.ID); err != nil {
						return nil, "", err
					}
				}
				return p, roleSummary(tr, lang, key, map[string]any{"type": name}, ProposalGuestPassTypeSave+" "+name), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in GuestPassType
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				t, err := s.SaveType(ctx, in, a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"type": t.ID, "saved": true}, nil
			},
			Proposed: func(ctx context.Context, p Proposal, a Actor) error {
				return s.Alerts.Tell(ctx, AlertAgentRoleProposal, p.Summary, a)
			},
		},
		ProposalGuestPassTypeDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in GuestPassTypeDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				t, err := s.R.GuestPasses.Type(ctx, in.TypeID)
				if err != nil {
					return nil, "", err
				}
				n, err := s.LiveCount(ctx, t.ID)
				if err != nil {
					return nil, "", err
				}
				return GuestPassTypeDeletePreview{TypeID: t.ID, Name: t.Name, Active: n},
					roleSummary(tr, lang, "guest_pass_type_delete", map[string]any{"type": t.Name}, ProposalGuestPassTypeDelete+" "+t.Name), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in GuestPassTypeDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				if err := s.DeleteType(ctx, in.TypeID, a); err != nil {
					return nil, err
				}
				return map[string]any{"type": in.TypeID, "deleted": true}, nil
			},
		},
	}
}
