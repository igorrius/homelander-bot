package domain

import (
	"context"
	"math/big"
)

// UpdatePOA changes a power of attorney. A new owner, representative, scope or start sends a verified or rejected
// one back to checking (before and after in the audit); a new end keeps the state (poa.closed).
func (s *PropertyService) UpdatePOA(ctx context.Context, id int64, in POAInput, a Actor) (PowerOfAttorney, error) {
	if err := s.require(ctx); err != nil {
		return PowerOfAttorney{}, err
	}
	var out PowerOfAttorney
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Property.POA(ctx, id)
		if err != nil {
			return err
		}
		before := p
		oldOwner, err := s.R.Property.Owner(ctx, p.OwnerID)
		if err != nil {
			return err
		}
		v := validation{}
		owner := oldOwner
		asserted := s.applyPOA(ctx, in, &p, v)
		if in.OwnerID != nil && *in.OwnerID != p.OwnerID {
			o, err := s.R.Property.Owner(ctx, *in.OwnerID)
			if err != nil {
				v.add("ownerId", "not_found")
			}
			owner, p.OwnerID, asserted = o, *in.OwnerID, true
		}
		closed := validTo(&p.ValidTo, in.ValidTo, in.ClearValidTo, p.ValidFrom, v)
		if p.ValidTo != nil && *p.ValidTo < p.ValidFrom {
			v.add("validTo", "before_from")
		}
		if err := v.err(); err != nil {
			return err
		}
		if !asserted && !closed {
			out = p
			return nil
		}
		if asserted {
			resetCheck(&p.recordCheck)
		}
		p.UpdatedAt = s.Now()
		if err := s.R.Property.UpdatePOA(ctx, &p); err != nil {
			return err
		}
		if asserted {
			if err := s.audit(ctx, a, ActPOAUpdated, POATarget(id), map[string]any{"premise": p.PremiseID,
				"before": poaDetails(before, oldOwner), "after": poaDetails(p, owner)}); err != nil {
				return err
			}
		}
		if closed {
			d := poaDetails(p, owner)
			d["before"] = poaDetails(before, oldOwner)["validTo"]
			if err := s.audit(ctx, a, ActPOAClosed, POATarget(id), d); err != nil {
				return err
			}
		}
		if p.OwnerID != before.OwnerID {
			if err := s.dropEmptyOwner(ctx, before.OwnerID, POATarget(id), a); err != nil {
				return err
			}
		}
		if err := s.syncRights(ctx, a); err != nil {
			return err
		}
		out, err = s.R.Property.POA(ctx, id)
		return err
	})
	return out, err
}

// VerifyPOA marks a power of attorney checked against its papers; it needs at least one document.
func (s *PropertyService) VerifyPOA(ctx context.Context, id int64, a Actor) (PowerOfAttorney, error) {
	return s.checkPOA(ctx, id, StateVerified, "", a)
}

// RejectPOA marks a power of attorney as not matching its papers, with a reason.
func (s *PropertyService) RejectPOA(ctx context.Context, id int64, reason string, a Actor) (PowerOfAttorney, error) {
	r, err := checkReason(reason)
	if err != nil {
		return PowerOfAttorney{}, err
	}
	return s.checkPOA(ctx, id, StateRejected, r, a)
}

func (s *PropertyService) checkPOA(ctx context.Context, id int64, state RecordState, reason string, a Actor) (PowerOfAttorney, error) {
	if err := s.require(ctx); err != nil {
		return PowerOfAttorney{}, err
	}
	var out PowerOfAttorney
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Property.POA(ctx, id)
		if err != nil {
			return err
		}
		was := p.State
		if err := s.setCheck(ctx, &p.recordCheck, state, reason, a); err != nil {
			return err
		}
		if was == state && state == StateVerified {
			out = p
			return nil
		}
		if err := s.R.Property.UpdatePOA(ctx, &p); err != nil {
			return err
		}
		owner, err := s.R.Property.Owner(ctx, p.OwnerID)
		if err != nil {
			return err
		}
		action := ActPOAVerified
		if state == StateRejected {
			action = ActPOARejected
		}
		d := poaDetails(p, owner)
		d["documents"], d["previousState"] = p.DocumentIDs, was
		if err := s.audit(ctx, a, action, POATarget(id), d); err != nil {
			return err
		}
		if err := s.notifyCheck(ctx, SubmitPOA, id, p.PremiseID, p.Source, p.CreatedBy, state, p.RejectReason); err != nil {
			return err
		}
		if err := s.syncRights(ctx, a); err != nil {
			return err
		}
		out, err = s.R.Property.POA(ctx, id)
		return err
	})
	return out, err
}

// DeletePOA removes a power of attorney made by mistake: only a pending one, with a reason. The audit keeps it.
func (s *PropertyService) DeletePOA(ctx context.Context, id int64, reason string, a Actor) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	r, err := checkReason(reason)
	if err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Property.POA(ctx, id)
		if err != nil {
			return err
		}
		if p.State != StatePending {
			return &ValidationError{Fields: map[string]string{"record": "not_pending"}}
		}
		owner, err := s.R.Property.Owner(ctx, p.OwnerID)
		if err != nil {
			return err
		}
		if err := s.R.Property.DeletePOA(ctx, id); err != nil {
			return err
		}
		d := poaDetails(p, owner)
		d["reason"], d["documents"] = r, p.DocumentIDs
		if err := s.audit(ctx, a, ActPOADeleted, POATarget(id), d); err != nil {
			return err
		}
		return s.dropEmptyOwner(ctx, p.OwnerID, POATarget(id), a)
	})
}

// syncRights gives the owner label to the representatives a checked power of attorney makes owners, and takes
// it back when one no longer does (see WithProxyRights).
func (s *PropertyService) syncRights(ctx context.Context, a Actor) error {
	locale := ""
	if s.DefaultLocale != nil {
		locale = s.DefaultLocale(ctx)
	}
	return SyncStatusLabels(ctx, s.R, s.Now, locale, a)
}

// --- reading

// ShareSum is the sum of a premise's verified shares held on a day; OK when it is exactly 1.
type ShareSum struct {
	Day string
	// Num/Den reduced; 0/1 when nobody holds a verified share.
	Num, Den *big.Int
	OK       bool
}

// Text writes the sum as "2/3".
func (s ShareSum) Text() string { return SharesText(s.Num, s.Den) }

// sumOn adds the shares of the verified ownerships held on day.
func sumOn(os []Ownership, day string) ShareSum {
	var shares []Share
	for _, o := range os {
		if o.State == StateVerified && o.HeldOn(day) {
			shares = append(shares, o.Share)
		}
	}
	num, den := SumShares(shares)
	return ShareSum{Day: day, Num: num, Den: den, OK: num.Cmp(den) == 0}
}

// PremiseProperty is everything the premise card shows about its property.
type PremiseProperty struct {
	Ownerships []Ownership
	POAs       []PowerOfAttorney
	Documents  []Document
	Owners     map[int64]Owner
	// Shares is the sum of verified shares held on the asked day.
	Shares ShareSum
}

// Premise returns a premise's ownerships, powers of attorney, documents (deleted ones too) and the sum of its
// verified shares on day ("" = today).
func (s *PropertyService) Premise(ctx context.Context, premiseID int64, day string) (PremiseProperty, error) {
	if err := s.require(ctx); err != nil {
		return PremiseProperty{}, err
	}
	if day == "" {
		day = s.Today()
	} else if _, err := ParseDay(day); err != nil {
		return PremiseProperty{}, &ValidationError{Fields: map[string]string{"on": "invalid"}}
	}
	if _, err := s.R.Premises.Get(ctx, premiseID); err != nil {
		return PremiseProperty{}, err
	}
	var out PremiseProperty
	var err error
	if out.Ownerships, err = s.R.Property.OwnershipsByPremise(ctx, premiseID); err != nil {
		return out, err
	}
	if out.POAs, err = s.R.Property.POAsByPremise(ctx, premiseID); err != nil {
		return out, err
	}
	if out.Documents, err = s.R.Property.DocumentsByPremise(ctx, premiseID); err != nil {
		return out, err
	}
	var ids []int64
	for _, o := range out.Ownerships {
		ids = append(ids, o.OwnerID)
	}
	for _, p := range out.POAs {
		ids = append(ids, p.OwnerID)
	}
	if out.Owners, err = s.R.Property.OwnersByID(ctx, ids); err != nil {
		return out, err
	}
	out.Shares = sumOn(out.Ownerships, day)
	return out, nil
}

// OwnersOn answers "who owned this premise on day": the verified ownerships held that day.
func (s *PropertyService) OwnersOn(ctx context.Context, premiseID int64, day string) ([]Ownership, error) {
	if _, err := ParseDay(day); err != nil {
		return nil, &ValidationError{Fields: map[string]string{"on": "invalid"}}
	}
	os, err := s.R.Property.OwnershipsByPremise(ctx, premiseID)
	if err != nil {
		return nil, err
	}
	out := []Ownership{}
	for _, o := range os {
		if o.State == StateVerified && o.HeldOn(day) {
			out = append(out, o)
		}
	}
	return out, nil
}

// QueueItem is a pending record with what the checker needs next to it.
type QueueItem struct {
	QueueEntry
	Premise   Premise
	Owner     Owner
	Documents []Document
	// Shares is the premise's sum of verified shares today.
	Shares ShareSum
	// GrantorOwns: the owner has an ownership record on the premise (always true for an ownership). A power of
	// attorney a resident submitted may name an owner who is not on record yet.
	GrantorOwns bool
}

// Queue returns the records waiting for a check, the latest changed first.
func (s *PropertyService) Queue(ctx context.Context, f QueueFilter) ([]QueueItem, int, error) {
	if err := s.require(ctx); err != nil {
		return nil, 0, err
	}
	entries, total, err := s.R.Property.Queue(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	today := s.Today()
	out := make([]QueueItem, 0, len(entries))
	for _, e := range entries {
		it := QueueItem{QueueEntry: e}
		pid := e.PremiseID()
		if it.Premise, err = s.R.Premises.Get(ctx, pid); err != nil {
			return nil, 0, err
		}
		ownerID, docIDs := int64(0), []int64(nil)
		if e.Ownership != nil {
			ownerID, docIDs = e.Ownership.OwnerID, e.Ownership.DocumentIDs
		} else {
			ownerID, docIDs = e.POA.OwnerID, e.POA.DocumentIDs
		}
		if it.Owner, err = s.R.Property.Owner(ctx, ownerID); err != nil {
			return nil, 0, err
		}
		for _, id := range docIDs {
			d, err := s.R.Property.Document(ctx, id)
			if err != nil {
				return nil, 0, err
			}
			if !d.Deleted() {
				it.Documents = append(it.Documents, d)
			}
		}
		os, err := s.R.Property.OwnershipsByPremise(ctx, pid)
		if err != nil {
			return nil, 0, err
		}
		it.Shares = sumOn(os, today)
		it.GrantorOwns = e.Ownership != nil
		for _, o := range os {
			it.GrantorOwns = it.GrantorOwns || o.OwnerID == ownerID
		}
		out = append(out, it)
	}
	return out, total, nil
}

// PendingCount counts the records waiting for a check (0 while the module is off).
func (s *PropertyService) PendingCount(ctx context.Context) (int, error) {
	if s.require(ctx) != nil {
		return 0, nil
	}
	return s.R.Property.PendingCount(ctx)
}

// States sums up the ownership of a house's premises today, for the grid colouring.
func (s *PropertyService) States(ctx context.Context, houseID *int64) (map[int64]OwnershipState, error) {
	if err := s.require(ctx); err != nil {
		return nil, err
	}
	return s.R.Property.PremiseStates(ctx, houseID, s.Today())
}
