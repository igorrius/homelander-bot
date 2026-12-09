package domain

import (
	"context"
	"errors"
	"time"
)

// OwnerStatusCode is the residency status of owners, seeded in every community. A representative under a
// checked power of attorney gets its rights in the premise the power of attorney is for.
const OwnerStatusCode = "owner"

// HasStatus reports whether the residency counts as status id: its own status, or the one a power of
// attorney adds.
func (r Residency) HasStatus(id int64) bool {
	return id != 0 && (r.StatusID == id || r.ProxyStatusID == id)
}

// WithProxyRights adds the owner status to each residency whose person represents an owner of that premise
// under a power of attorney that an admin checked and that acts today. The person keeps their own status; the
// owner status comes on top, for polls and the owner label, and goes when the power of attorney ends, is
// rejected or deleted. Nothing is added while the property module is off or the community has no owner status.
// The grantor never has to be a user: the rights follow the representative, who must live in the premise.
func WithProxyRights(ctx context.Context, r Repos, now time.Time, rs []Residency) ([]Residency, error) {
	if len(rs) == 0 || r.Property == nil {
		return rs, nil
	}
	owner, err := ownerStatusID(ctx, r)
	if err != nil || owner == 0 {
		return rs, err
	}
	on, err := propertyOn(ctx, r)
	if err != nil || !on {
		return rs, err
	}
	var poas []PowerOfAttorney
	users := map[int64]bool{}
	for _, x := range rs {
		users[x.UserID] = true
	}
	if len(users) == 1 {
		poas, err = r.Property.POAsByRep(ctx, rs[0].UserID)
	} else {
		poas, err = r.Property.ExportPOAs(ctx, nil)
	}
	if err != nil {
		return nil, err
	}
	day := Day(now.In(time.Local))
	type key struct{ user, premise int64 }
	held := map[key]bool{}
	for _, p := range poas {
		if p.RepUserID != nil && p.State == StateVerified && p.HeldOn(day) {
			held[key{*p.RepUserID, p.PremiseID}] = true
		}
	}
	if len(held) == 0 {
		return rs, nil
	}
	out := make([]Residency, len(rs))
	for i, x := range rs {
		if held[key{x.UserID, x.PremiseID}] && x.StatusID != owner {
			x.ProxyStatusID = owner
		}
		out[i] = x
	}
	return out, nil
}

// ownerStatusID is the community's active owner status; 0 when it has none.
func ownerStatusID(ctx context.Context, r Repos) (int64, error) {
	sts, err := r.Statuses.List(ctx, false)
	if err != nil {
		return 0, err
	}
	for _, st := range sts {
		if st.Code == OwnerStatusCode && !st.Archived {
			return st.ID, nil
		}
	}
	return 0, nil
}

// propertyOn reports whether the property module is on, reading its stored state (off by default, like
// PropertyService.Def).
func propertyOn(ctx context.Context, r Repos) (bool, error) {
	if r.Modules == nil {
		return true, nil
	}
	st, err := r.Modules.Get(ctx, PropertyCode)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return st.Enabled, nil
}
