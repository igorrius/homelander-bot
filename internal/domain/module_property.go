package domain

import (
	"context"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// What installed modules read of the property register (#469): a premise's ownership records as facts (share, dates,
// state) with the owner as an id only, never a name, a phone or a linked user (manifest "property": {"read": true}).
// The values of custom fields come with them as far as the manifest reads them.

// ModuleProperty says what a module may read of the property register.
type ModuleProperty struct {
	Read bool `json:"read,omitempty"`
}

// ModuleOwnership is an ownership record as a module sees it.
type ModuleOwnership struct {
	ID       int64  `json:"id"`
	Premise  int64  `json:"premise"`
	Owner    int64  `json:"owner"` // the owner card's id: the same id on another record is the same owner
	Share    string `json:"share"`
	ShareNum int    `json:"share_num"`
	ShareDen int    `json:"share_den"`
	// State is pending, verified or rejected; Current says it stands today (not rejected, not ended).
	State     RecordState  `json:"state"`
	Current   bool         `json:"current"`
	ValidFrom string       `json:"valid_from"`
	ValidTo   *string      `json:"valid_to"`
	Fields    RecordValues `json:"fields"`
}

// propertyOwnerships is property.ownerships(premise): every ownership record of a premise, current first.
func (run *moduleRun) propertyOwnerships(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if !run.mod.Manifest.Property.Read {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module read the property register (property.read)")
	}
	if run.rt.Modules != nil {
		if err := run.rt.Modules.Require(ctx, PropertyCode); err != nil {
			return nil, modrt.Refuse("module_disabled", "the Property module is off")
		}
	}
	var premise int64
	if err := arg(args, 0, &premise); err != nil {
		return nil, err
	}
	if premise <= 0 {
		return nil, modrt.Refuse("invalid", "property.ownerships takes a premise id")
	}
	if _, err := run.rt.R.Premises.Get(ctx, premise); err != nil {
		return nil, refusal("premise", err)
	}
	list, err := run.rt.R.Property.OwnershipsByPremise(ctx, premise)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(list))
	for _, o := range list {
		ids = append(ids, o.ID)
	}
	vals := map[int64]RecordValues{}
	if run.rt.Fields != nil && len(run.mod.Manifest.Fields.Read)+len(run.mod.Manifest.Fields.Write) > 0 && len(ids) > 0 {
		if vals, err = run.rt.Fields.Values(ctx, FieldOnOwnership, ids); err != nil {
			return nil, err
		}
	}
	today := run.rt.Now().Format("2006-01-02")
	if run.rt.Fields != nil && run.rt.Fields.Property != nil {
		today = run.rt.Fields.Property.Today()
	}
	out := make([]ModuleOwnership, 0, len(list))
	for _, o := range list {
		fields := RecordValues{}
		for code, v := range vals[o.ID] {
			if run.mod.Manifest.Fields.CanRead(code) {
				fields[code] = v
			}
		}
		out = append(out, ModuleOwnership{ID: o.ID, Premise: o.PremiseID, Owner: o.OwnerID, Share: o.Share.String(),
			ShareNum: o.Share.Num, ShareDen: o.Share.Den, State: o.State,
			Current:   o.State != StateRejected && (o.ValidTo == nil || *o.ValidTo > today),
			ValidFrom: o.ValidFrom, ValidTo: o.ValidTo, Fields: fields})
	}
	return ok(out)
}
