package domain

import (
	"context"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposal kinds of the data space.
const (
	ProposalDataVisibility = "data.visibility"
	ProposalDataDelete     = "data.delete"
)

var visRank = map[Visibility]int{VisAdmins: 0, VisResidents: 1, VisPublic: 2}

// VisibilityWidens reports whether going from one visibility to another shows
// the item to more people (admins → residents → public).
func VisibilityWidens(from, to Visibility) bool { return visRank[to] > visRank[from] }

// DataVisibilityPayload asks to set an item's visibility.
type DataVisibilityPayload struct {
	Key        string     `json:"key"`
	Visibility Visibility `json:"visibility"`
	// Readers, when set, is the module permission whose holders also read an admins item ("" removes it).
	Readers *Permission `json:"readers,omitempty"`
}

// DataDeletePayload asks to delete an item.
type DataDeletePayload struct {
	Key string `json:"key"`
}

// DataProposalPreview is what a data proposal would do.
type DataProposalPreview struct {
	Key         string     `json:"key"`
	Kind        DataKind   `json:"kind"`
	Description string     `json:"description"`
	Owner       string     `json:"owner,omitempty"`
	Rows        int        `json:"rows"`
	From        Visibility `json:"from,omitempty"`
	To          Visibility `json:"to,omitempty"`
	Readers     Permission `json:"readers,omitempty"`
}

func dataPreview(ctx context.Context, d *DataService, key string) (DataProposalPreview, error) {
	v, err := d.Get(ctx, key)
	if err != nil {
		return DataProposalPreview{}, err
	}
	it := v.Item
	return DataProposalPreview{Key: it.Key, Kind: it.Kind, Description: it.Description, Owner: it.Owner, Rows: len(v.Rows), From: it.Visibility}, nil
}

// DataProposalKinds are the proposals of the data space.
func DataProposalKinds(d *DataService, tr *i18n.Bundle) map[string]ProposalKind {
	t := func(lang, id string, data map[string]any) string {
		if tr == nil {
			return id
		}
		return tr.T(lang, id, data, nil)
	}
	return map[string]ProposalKind{
		ProposalDataVisibility: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in DataVisibilityPayload
				if err := json.Unmarshal(raw, &in); err != nil || !in.Visibility.Valid() {
					return nil, "", &ValidationError{Fields: map[string]string{"visibility": "invalid"}}
				}
				p, err := dataPreview(ctx, d, in.Key)
				if err != nil {
					return nil, "", err
				}
				p.To = in.Visibility
				if in.Readers != nil && *in.Readers != "" {
					p.Readers = *in.Readers
					return p, t(lang, "proposal.summary.data_readers", map[string]any{"key": in.Key, "readers": string(*in.Readers)}), nil
				}
				return p, t(lang, "proposal.summary.data_visibility", map[string]any{"key": in.Key,
					"to": t(lang, "proposal.visibility."+string(in.Visibility), nil)}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in DataVisibilityPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				it, err := d.Patch(ctx, in.Key, DataInput{Visibility: &in.Visibility, Readers: in.Readers}, a)
				return map[string]any{"key": it.Key, "visibility": it.Visibility, "readers": it.Readers}, err
			},
		},
		ProposalDataDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in DataDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				p, err := dataPreview(ctx, d, in.Key)
				if err != nil {
					return nil, "", err
				}
				if p.Owner != "" {
					return nil, "", ErrOwned
				}
				return p, t(lang, "proposal.summary.data_delete", map[string]any{"key": in.Key, "rows": p.Rows}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in DataDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				return map[string]any{"key": in.Key, "deleted": true}, d.Delete(ctx, in.Key, a)
			},
		},
	}
}
