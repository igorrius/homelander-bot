package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Residents' submissions from the cabinet (design §11): a resident sends the papers of a premise they live in,
// as an owner or as the representative in a power of attorney. A submission is an ordinary pending record of
// the register (source "cabinet") made through the same code as an admin's, so the admin checks it in the
// same queue. A resident sees only their own records and, as a co-owner, how many owners are verified.

// SubmissionKind is what a resident submits.
type SubmissionKind string

// Submission kinds.
const (
	SubmitOwnership SubmissionKind = "ownership"
	SubmitPOA       SubmissionKind = "poa"
)

// Limits of residents' submissions (design §19: the builder's values).
const (
	maxSubmissionFiles    = 5
	maxPendingSubmissions = 10
	submitPerHour         = 5
	submitPerDay          = 20
	maxGrantorName        = 200
)

// SubmissionFile is one scan a resident attaches.
type SubmissionFile struct {
	Name string
	Data []byte
}

// SubmissionInput is a resident's submission for a premise of one of their residencies. An ownership needs
// Share, ValidFrom and DocumentKind (default extract); a power of attorney Grantor (the owner's name), Scope,
// ValidFrom and maybe ValidTo. Files: 1–5 PDF, JPEG, PNG or WebP, 10 MB each.
type SubmissionInput struct {
	PremiseID    int64
	Kind         SubmissionKind
	Share        *Share
	ValidFrom    *string
	ValidTo      *string
	DocumentKind DocumentKind
	Grantor      string
	Scope        string
	Files        []SubmissionFile
	// AttestationDocumentID is the attestation text the representative confirmed: that they may pass on
	// the grantor's data. Needed for a power of attorney while the rules have such a text.
	AttestationDocumentID int64
}

// MyRecord is a record as its resident sees it: exactly one of Ownership and POA is set.
type MyRecord struct {
	Kind      SubmissionKind
	Ownership *Ownership
	POA       *PowerOfAttorney
	// OwnerName is the record's owner party: the resident's own for an ownership, the grantor for a power of attorney.
	OwnerName string
	// Documents are the record's live documents.
	Documents []Document
	// Withdrawable: the resident's own pending submission, which they may take back.
	Withdrawable bool
}

// CoOwners is what a co-owner sees of the other owners of a premise: counts only.
type CoOwners struct{ Verified, Total int }

// MyPremise is a premise in the resident's cabinet with their records on it.
type MyPremise struct {
	PremiseID int64
	// Resident: the user lives in it (has a residency), so they may submit papers for it.
	Resident bool
	Records  []MyRecord
	// Summary is set for a co-owner (their own verified current ownership) of a premise with 2 or more owners.
	Summary *CoOwners
}

var errNotYours = &ValidationError{Fields: map[string]string{"premiseId": "not_yours"}}

// activeResident returns the user and the premises of their residencies; only an active user may submit.
func (s *PropertyService) activeResident(ctx context.Context, userID int64) (User, []int64, error) {
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return User{}, nil, err
	}
	if u.Status != StatusActive {
		return User{}, nil, ErrForbidden
	}
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return User{}, nil, err
	}
	var ids []int64
	for _, r := range rs {
		if !slices.Contains(ids, r.PremiseID) {
			ids = append(ids, r.PremiseID)
		}
	}
	return u, ids, nil
}

// checkFiles checks the count, size and type of the scans before anything is written.
func checkFiles(fs []SubmissionFile, v validation) {
	switch {
	case len(fs) == 0:
		v.add("files", "required")
		return
	case len(fs) > maxSubmissionFiles:
		v.add("files", "too_many")
		return
	}
	for _, f := range fs {
		switch {
		case len(f.Data) == 0:
			v.add("files", "required")
		case len(f.Data) > MaxDocumentSize:
			v.add("files", "size")
		default:
			if _, ok := SniffDocument(f.Data); !ok {
				v.add("files", "type")
			}
		}
	}
}

// checkSubmission validates the fields of a submission (not the files) and cleans its texts.
func checkSubmission(in *SubmissionInput, v validation) {
	switch in.Kind {
	case SubmitOwnership:
		if in.Share == nil || !in.Share.Valid() {
			v.add("share", "invalid")
		}
		if in.DocumentKind == "" {
			in.DocumentKind = DocExtract
		}
		if !in.DocumentKind.Valid() || in.DocumentKind == DocPOA {
			v.add("documentKind", "invalid")
		}
		in.ValidTo = nil
	case SubmitPOA:
		in.Grantor = cleanText(in.Grantor)
		switch n := utf8.RuneCountInString(in.Grantor); {
		case n == 0:
			v.add("grantor", "required")
		case n > maxGrantorName:
			v.add("grantor", "too_long")
		}
		in.Scope = strings.TrimSpace(in.Scope)
		switch n := utf8.RuneCountInString(in.Scope); {
		case n == 0:
			v.add("scope", "required")
		case n > maxPOAScope:
			v.add("scope", "too_long")
		}
		in.DocumentKind = DocPOA
	}
	from := ""
	if in.ValidFrom != nil {
		from = *in.ValidFrom
	}
	checkDay(v, "validFrom", from)
	if in.ValidTo != nil {
		if _, err := ParseDay(*in.ValidTo); err != nil {
			v.add("validTo", "invalid")
		} else if *in.ValidTo < from {
			v.add("validTo", "before_from")
		}
	}
}

// allowSubmit counts a submission against the user's hourly and daily limits.
func (s *PropertyService) allowSubmit(userID int64) bool {
	if s.Limits == nil {
		return true
	}
	id := strconv.FormatInt(userID, 10)
	return s.Limits.Allow("propsub:h:"+id, submitPerHour, time.Hour) && s.Limits.Allow("propsub:d:"+id, submitPerDay, 24*time.Hour)
}

// Submit records a resident's submission: a pending record of the register with its scans, audited with the
// resident as the actor. Nothing is kept when any part fails.
func (s *PropertyService) Submit(ctx context.Context, userID int64, in SubmissionInput, a Actor) (MyRecord, error) {
	if err := s.require(ctx); err != nil {
		return MyRecord{}, err
	}
	if in.Kind != SubmitOwnership && in.Kind != SubmitPOA {
		return MyRecord{}, &ValidationError{Fields: map[string]string{"kind": "invalid"}}
	}
	u, premises, err := s.activeResident(ctx, userID)
	if err != nil {
		return MyRecord{}, err
	}
	if !slices.Contains(premises, in.PremiseID) {
		return MyRecord{}, errNotYours
	}
	v := validation{}
	checkSubmission(&in, v)
	checkFiles(in.Files, v)
	if err := v.err(); err != nil {
		return MyRecord{}, err
	}
	if s.Privacy != nil {
		if err := s.Privacy.Require(ctx, userID, PurposePropertyVerification, u.Locale); err != nil {
			return MyRecord{}, err
		}
		if in.Kind == SubmitPOA && in.AttestationDocumentID == 0 {
			if _, err := s.Privacy.Text(ctx, DocAttestation, PurposePropertyVerification, u.Locale); err == nil {
				return MyRecord{}, &ValidationError{Fields: map[string]string{"attestation": "required"}}
			} else if !errors.Is(err, ErrNotFound) {
				return MyRecord{}, err
			}
		}
	}
	if !s.allowSubmit(userID) {
		return MyRecord{}, ErrRateLimited
	}
	var (
		out     MyRecord
		written []string
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		n, err := s.R.Property.PendingBySubmitter(ctx, userID)
		if err != nil {
			return err
		}
		if n >= maxPendingSubmissions {
			return &ValidationError{Fields: map[string]string{"submission": "too_many_pending"}}
		}
		var up UploadInput
		if in.Kind == SubmitOwnership {
			o, err := s.submitOwnership(ctx, u, in, a)
			if err != nil {
				return err
			}
			up.OwnershipIDs = []int64{o.ID}
		} else {
			p, err := s.submitPOA(ctx, u, in, a)
			if err != nil {
				return err
			}
			up.POAIDs = []int64{p.ID}
			if s.Privacy != nil && in.AttestationDocumentID != 0 {
				_, err := s.Privacy.Attest(ctx, AttestInput{Purpose: PurposePropertyVerification, UserID: u.ID, DocumentID: in.AttestationDocumentID,
					Target: "poa:" + strconv.FormatInt(p.ID, 10), Via: ViaWeb}, a)
				var ve *ValidationError
				if errors.As(err, &ve) {
					return &ValidationError{Fields: map[string]string{"attestation": ve.Fields["document"]}}
				} else if err != nil {
					return err
				}
			}
		}
		for _, f := range in.Files {
			up.PremiseID, up.Kind, up.FileName, up.Data = in.PremiseID, in.DocumentKind, f.Name, f.Data
			d, err := s.Upload(ctx, up, a)
			if err != nil {
				return err
			}
			written = append(written, d.StoredName)
		}
		mine, err := s.myRecords(ctx, userID)
		if err != nil {
			return err
		}
		for _, r := range mine {
			if (r.Ownership != nil && up.OwnershipIDs != nil && r.Ownership.ID == up.OwnershipIDs[0]) ||
				(r.POA != nil && up.POAIDs != nil && r.POA.ID == up.POAIDs[0]) {
				out = r
			}
		}
		return nil
	})
	if err != nil {
		for _, name := range written {
			_ = s.Store.Remove(name)
		}
		return MyRecord{}, err
	}
	return out, nil
}

// submitOwnership opens a pending ownership for the user's own party (made and linked to them when they have none).
func (s *PropertyService) submitOwnership(ctx context.Context, u User, in SubmissionInput, a Actor) (Ownership, error) {
	parties, err := s.R.Property.OwnersByUser(ctx, u.ID)
	if err != nil {
		return Ownership{}, err
	}
	var party *Owner
	for i := range parties {
		if parties[i].Kind == OwnerPerson {
			party = &parties[i]
			break
		}
	}
	today := s.Today()
	if party != nil {
		own, err := s.R.Property.OwnershipsByUser(ctx, u.ID)
		if err != nil {
			return Ownership{}, err
		}
		for _, o := range own {
			switch {
			case o.PremiseID != in.PremiseID:
			case o.State == StatePending:
				return Ownership{}, &ValidationError{Fields: map[string]string{"submission": "already_pending"}}
			case o.State == StateVerified && o.HeldOn(today):
				return Ownership{}, &ValidationError{Fields: map[string]string{"submission": "already_verified"}}
			}
		}
	}
	oi := OwnershipInput{PremiseID: in.PremiseID, Share: in.Share, ValidFrom: in.ValidFrom, Source: RecordFromCabinet}
	if party != nil {
		oi.OwnerID = &party.ID
	} else {
		name := cleanText(u.FirstName + " " + u.LastName)
		if name == "" {
			name = u.Phone
		}
		oi.NewOwner = &OwnerInput{Kind: ptrTo(OwnerPerson), Name: &name, UserID: &u.ID}
	}
	return s.CreateOwnership(ctx, oi, a)
}

// submitPOA opens a pending power of attorney with the user as the representative. The grantor is an owner of
// a record on the premise with the same name, else a new party of that name (not linked to anyone).
func (s *PropertyService) submitPOA(ctx context.Context, u User, in SubmissionInput, a Actor) (PowerOfAttorney, error) {
	mine, err := s.R.Property.POAsByRep(ctx, u.ID)
	if err != nil {
		return PowerOfAttorney{}, err
	}
	for _, p := range mine {
		if p.PremiseID == in.PremiseID && p.State == StatePending {
			return PowerOfAttorney{}, &ValidationError{Fields: map[string]string{"submission": "already_pending"}}
		}
	}
	grantor, err := s.grantorOn(ctx, in.PremiseID, in.Grantor)
	if err != nil {
		return PowerOfAttorney{}, err
	}
	if grantor == 0 {
		o, err := s.createOwner(ctx, OwnerInput{Kind: ptrTo(OwnerPerson), Name: &in.Grantor}, a)
		if err != nil {
			return PowerOfAttorney{}, err
		}
		grantor = o.ID
	}
	return s.CreatePOA(ctx, POAInput{PremiseID: in.PremiseID, OwnerID: &grantor, RepUserID: &u.ID, Scope: &in.Scope,
		ValidFrom: in.ValidFrom, ValidTo: in.ValidTo, Source: RecordFromCabinet}, a)
}

// grantorOn finds the owner party of a record on the premise named name (spaces folded, case ignored); 0 = none.
func (s *PropertyService) grantorOn(ctx context.Context, premiseID int64, name string) (int64, error) {
	os, err := s.R.Property.OwnershipsByPremise(ctx, premiseID)
	if err != nil {
		return 0, err
	}
	ps, err := s.R.Property.POAsByPremise(ctx, premiseID)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for _, o := range os {
		ids = append(ids, o.OwnerID)
	}
	for _, p := range ps {
		ids = append(ids, p.OwnerID)
	}
	owners, err := s.R.Property.OwnersByID(ctx, ids)
	if err != nil {
		return 0, err
	}
	for _, id := range ids { // in record order, so the answer does not depend on map order
		if o, ok := owners[id]; ok && strings.EqualFold(cleanText(o.Name), name) {
			return id, nil
		}
	}
	return 0, nil
}

// liveDocs returns the documents of ids that are not deleted.
func (s *PropertyService) liveDocs(ctx context.Context, ids []int64) ([]Document, error) {
	out := []Document{}
	for _, id := range ids {
		d, err := s.R.Property.Document(ctx, id)
		if err != nil {
			return nil, err
		}
		if !d.Deleted() {
			out = append(out, d)
		}
	}
	return out, nil
}

// myRecords returns the user's own records: the ownerships of their parties and the powers of attorney they
// are the representative in.
func (s *PropertyService) myRecords(ctx context.Context, userID int64) ([]MyRecord, error) {
	os, err := s.R.Property.OwnershipsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	ps, err := s.R.Property.POAsByRep(ctx, userID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, o := range os {
		ids = append(ids, o.OwnerID)
	}
	for _, p := range ps {
		ids = append(ids, p.OwnerID)
	}
	owners, err := s.R.Property.OwnersByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	own := func(src RecordSource, by *int64, state RecordState) bool {
		return src == RecordFromCabinet && state == StatePending && by != nil && *by == userID
	}
	out := make([]MyRecord, 0, len(os)+len(ps))
	for i := range os {
		o := os[i]
		docs, err := s.liveDocs(ctx, o.DocumentIDs)
		if err != nil {
			return nil, err
		}
		out = append(out, MyRecord{Kind: SubmitOwnership, Ownership: &o, OwnerName: owners[o.OwnerID].Name, Documents: docs,
			Withdrawable: own(o.Source, o.CreatedBy, o.State)})
	}
	for i := range ps {
		p := ps[i]
		docs, err := s.liveDocs(ctx, p.DocumentIDs)
		if err != nil {
			return nil, err
		}
		out = append(out, MyRecord{Kind: SubmitPOA, POA: &p, OwnerName: owners[p.OwnerID].Name, Documents: docs,
			Withdrawable: own(p.Source, p.CreatedBy, p.State)})
	}
	return out, nil
}

// premiseOf is the premise a record is on.
func (r MyRecord) premiseOf() int64 {
	if r.Ownership != nil {
		return r.Ownership.PremiseID
	}
	return r.POA.PremiseID
}

// coOwners counts the owner parties with a current record that is not rejected, and those with a verified one.
func (s *PropertyService) coOwners(ctx context.Context, premiseID int64, today string) (CoOwners, error) {
	os, err := s.R.Property.OwnershipsByPremise(ctx, premiseID)
	if err != nil {
		return CoOwners{}, err
	}
	verified := map[int64]bool{}
	for _, o := range os {
		if o.State == StateRejected || !o.HeldOn(today) {
			continue
		}
		verified[o.OwnerID] = verified[o.OwnerID] || o.State == StateVerified
	}
	c := CoOwners{Total: len(verified)}
	for _, v := range verified {
		if v {
			c.Verified++
		}
	}
	return c, nil
}

// Mine returns the user's premises (their residencies first, then premises they have records on) with their own
// records and, for a co-owner, the count of verified owners. Nothing of other people: no names, shares or files.
func (s *PropertyService) Mine(ctx context.Context, userID int64) ([]MyPremise, error) {
	if err := s.require(ctx); err != nil {
		return nil, err
	}
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	records, err := s.myRecords(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []MyPremise{}
	at := map[int64]int{}
	add := func(id int64, resident bool) int {
		if i, ok := at[id]; ok {
			return i
		}
		at[id] = len(out)
		out = append(out, MyPremise{PremiseID: id, Resident: resident, Records: []MyRecord{}})
		return at[id]
	}
	for _, r := range rs {
		add(r.PremiseID, true)
	}
	today := s.Today()
	for _, r := range records {
		i := add(r.premiseOf(), false)
		out[i].Records = append(out[i].Records, r)
	}
	for i := range out {
		holds := false
		for _, r := range out[i].Records {
			holds = holds || (r.Ownership != nil && r.Ownership.State == StateVerified && r.Ownership.HeldOn(today))
		}
		if !holds {
			continue
		}
		c, err := s.coOwners(ctx, out[i].PremiseID, today)
		if err != nil {
			return nil, err
		}
		if c.Total >= 2 {
			out[i].Summary = &c
		}
	}
	return out, nil
}

// Withdraw deletes the user's own pending submission (audited with them as the actor). Its documents stay
// with the premise, unlinked: only an admin removes documents (design §10.2).
func (s *PropertyService) Withdraw(ctx context.Context, userID int64, kind SubmissionKind, id int64, a Actor) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	notPending := &ValidationError{Fields: map[string]string{"record": "not_pending"}}
	mineOf := func(src RecordSource, by *int64) bool { return src == RecordFromCabinet && by != nil && *by == userID }
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		switch kind {
		case SubmitOwnership:
			o, err := s.R.Property.Ownership(ctx, id)
			if errors.Is(err, ErrNotFound) || (err == nil && !mineOf(o.Source, o.CreatedBy)) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			if o.State != StatePending {
				return notPending
			}
			owner, err := s.R.Property.Owner(ctx, o.OwnerID)
			if err != nil {
				return err
			}
			if err := s.R.Property.DeleteOwnership(ctx, id); err != nil {
				return err
			}
			d := ownershipDetails(o, owner)
			d["documents"] = o.DocumentIDs
			return s.audit(ctx, a, ActOwnershipWithdrawn, OwnershipTarget(id), d)
		case SubmitPOA:
			p, err := s.R.Property.POA(ctx, id)
			if errors.Is(err, ErrNotFound) || (err == nil && !mineOf(p.Source, p.CreatedBy)) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			if p.State != StatePending {
				return notPending
			}
			owner, err := s.R.Property.Owner(ctx, p.OwnerID)
			if err != nil {
				return err
			}
			if err := s.R.Property.DeletePOA(ctx, id); err != nil {
				return err
			}
			d := poaDetails(p, owner)
			d["documents"] = p.DocumentIDs
			return s.audit(ctx, a, ActPOAWithdrawn, POATarget(id), d)
		}
		return ErrNotFound
	})
}

// PropertyOrigin is the outbox origin of a message about a record's check.
func PropertyOrigin(kind SubmissionKind, id int64) string {
	return "property:" + string(kind) + ":" + strconv.FormatInt(id, 10)
}

// notifyCheck tells the resident who submitted a record from the cabinet that an admin verified or rejected it,
// in their language, through their linked messenger (nothing when they have none). Call it in the check's
// transaction, so the message and the check are kept or lost together.
func (s *PropertyService) notifyCheck(ctx context.Context, kind SubmissionKind, id, premiseID int64, src RecordSource, by *int64,
	state RecordState, reason string) error {
	if s.Notifier == nil || s.I18n == nil || src != RecordFromCabinet || by == nil {
		return nil
	}
	u, err := s.R.Users.Get(ctx, *by)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	def := "uk"
	if s.DefaultLocale != nil {
		def = s.DefaultLocale(ctx)
	}
	loc := s.I18n.Pick(u.Locale, def)
	p, err := s.R.Premises.Get(ctx, premiseID)
	if err != nil {
		return err
	}
	house, err := houseName(ctx, s.R, s.I18n, loc, p.HouseID)
	if err != nil {
		return err
	}
	key := "notify.property.verified." + string(kind)
	if state == StateRejected {
		key = "notify.property.rejected." + string(kind)
	}
	text := s.I18n.T(loc, key, map[string]any{"Premise": PremiseLabel(s.I18n, loc, p.Type, p.Number), "House": house, "Reason": reason}, nil)
	m := linkMessage(text, s.I18n.T(loc, "notify.property.button", nil, nil), strings.TrimRight(s.PublicURL, "/")+"/my")
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, PropertyOrigin(kind, id))
	return err
}
