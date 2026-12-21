package domain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// An agent asks to merge duplicate accounts (#497) as role.assign asks for a role: by the phones the admin gave it,
// always as a proposal, and it never learns who has them (D3). Its summary names only the masked phones, its target
// holds an HMAC of them, its preview (the merge report, for the panel only: ProposalHidesPreview) names the people.
// Applying merges as the applier, with every rule of Merge.

// ProposalPersonMerge merges the account with one phone into the account with another.
const ProposalPersonMerge = "person.merge"

// PersonMergePayload names the duplicate (FromPhone) and the primary account (IntoPhone) by phone (E.164, normalized
// by the caller).
type PersonMergePayload struct {
	FromPhone string `json:"from_phone"`
	IntoPhone string `json:"into_phone"`
}

// PersonMergePreview is what a person.merge proposal would do: the masked phones and, when both are accounts that can
// be merged now, the merge report (nil otherwise; the panel then rejects it).
type PersonMergePreview struct {
	FromPhone string       `json:"fromPhone"`
	IntoPhone string       `json:"intoPhone"`
	Report    *MergeReport `json:"report"`
}

// MergeTarget is a person.merge proposal's target: 16 hex digits of an HMAC of both phones, so a second proposal for
// the same pair replaces the first and no phone is in an audit target.
func (s *UserService) MergeTarget(from, into string) (string, error) {
	if len(s.Secret) == 0 {
		return "", errors.New("merge target: no app secret")
	}
	return "person:merge:" + hex.EncodeToString(HashSecret(s.Secret, "person-merge:"+from+">"+into))[:16], nil
}

func (s *UserService) mergePhones(in PersonMergePayload) (from, into string, err error) {
	if from, err = NormalizePhone(in.FromPhone, s.Region); err != nil {
		return "", "", &ValidationError{Fields: map[string]string{"from_phone": "invalid"}}
	}
	if into, err = NormalizePhone(in.IntoPhone, s.Region); err != nil {
		return "", "", &ValidationError{Fields: map[string]string{"into_phone": "invalid"}}
	}
	if from == into {
		return "", "", &ValidationError{Fields: map[string]string{"into_phone": "same"}}
	}
	return from, into, nil
}

// mergeAccounts finds the two accounts of a payload; ok is false when either phone has none.
func (s *UserService) mergeAccounts(ctx context.Context, from, into string) (a, b User, ok bool, err error) {
	if a, err = s.R.Users.GetByPhone(ctx, from); errors.Is(err, ErrNotFound) {
		return User{}, User{}, false, nil
	} else if err != nil {
		return User{}, User{}, false, err
	}
	if b, err = s.R.Users.GetByPhone(ctx, into); errors.Is(err, ErrNotFound) {
		return User{}, User{}, false, nil
	} else if err != nil {
		return User{}, User{}, false, err
	}
	return a, b, true, nil
}

// PersonProposalKinds are the proposals about people: merging duplicate accounts.
func PersonProposalKinds(s *UserService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalPersonMerge: {
			// Check never fails because of who has the phones: nobody, a closed account and anyone else give the same
			// summary; only the panel's preview tells.
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in PersonMergePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				from, into, err := s.mergePhones(in)
				if err != nil {
					return nil, "", err
				}
				p := PersonMergePreview{FromPhone: MaskPhone(from), IntoPhone: MaskPhone(into)}
				a, b, ok, err := s.mergeAccounts(ctx, from, into)
				if err != nil {
					return nil, "", err
				}
				if ok {
					// As the system: the applier's own rights are checked when they apply it.
					if rep, err := s.MergePreview(ctx, a.ID, b.ID, Actor{}); err == nil {
						rep.From.Phone, rep.Into.Phone = p.FromPhone, p.IntoPhone
						p.Report = &rep
					}
				}
				summary := ProposalPersonMerge + " " + p.FromPhone + " > " + p.IntoPhone
				if tr != nil {
					summary = tr.T(lang, "proposal.summary.person_merge", map[string]any{"from": p.FromPhone, "into": p.IntoPhone}, nil)
				}
				return p, summary, nil
			},
			// Apply merges as the applier whoever has the phones now. Nobody is ErrConflict and the proposal stays
			// pending: the panel rejects it.
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in PersonMergePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				from, into, err := s.mergePhones(in)
				if err != nil {
					return nil, err
				}
				dup, prim, ok, err := s.mergeAccounts(ctx, from, into)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, ErrConflict
				}
				if _, err := s.Merge(ctx, dup.ID, prim.ID, a); err != nil {
					return nil, err
				}
				return map[string]any{"merged": true}, nil
			},
		},
	}
}
