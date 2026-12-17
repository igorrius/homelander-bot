package domain

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// PropertyCode is the property module: who owns each premise, powers of attorney and their documents (design §10).
const PropertyCode = "property"

// Limits of the property module's texts.
const (
	maxOwnerName   = 200
	maxOwnerNotes  = 1000
	maxPOAScope    = 500
	maxCheckReason = 500
	maxRepName     = 200
)

// Property audit actions (design §14).
const (
	ActOwnerCreated      = "owner.created"
	ActOwnerUpdated      = "owner.updated"
	ActOwnerLinked       = "owner.linked"
	ActOwnerDeleted      = "owner.deleted" // a card no record of any state names, removed with a reason
	ActOwnershipCreated  = "ownership.created"
	ActOwnershipUpdated  = "ownership.updated"
	ActOwnershipVerified = "ownership.verified"
	ActOwnershipRejected = "ownership.rejected"
	ActOwnershipClosed   = "ownership.closed"
	ActOwnershipDeleted  = "ownership.deleted"
	ActPOACreated        = "poa.created"
	ActPOAUpdated        = "poa.updated"
	ActPOAVerified       = "poa.verified"
	ActPOARejected       = "poa.rejected"
	ActPOAClosed         = "poa.closed"
	ActPOADeleted        = "poa.deleted"
	ActDocumentUploaded  = "document.uploaded"
	ActDocumentLinked    = "document.linked"
	ActDocumentUnlinked  = "document.unlinked"
	ActDocumentDeleted   = "document.deleted"
	// ActDocumentViewed is an admin opening a document's file in the panel.
	ActDocumentViewed = "document.viewed"
	// A resident took back their own pending submission (design §11).
	ActOwnershipWithdrawn = "ownership.withdrawn"
	ActPOAWithdrawn       = "poa.withdrawn"
)

// OwnerTarget is the audit target of an owner party.
func OwnerTarget(id int64) string { return "owner:" + strconv.FormatInt(id, 10) }

// OwnershipTarget is the audit target of an ownership.
func OwnershipTarget(id int64) string { return "ownership:" + strconv.FormatInt(id, 10) }

// POATarget is the audit target of a power of attorney.
func POATarget(id int64) string { return "poa:" + strconv.FormatInt(id, 10) }

// DocumentTarget is the audit target of a document.
func DocumentTarget(id int64) string { return "document:" + strconv.FormatInt(id, 10) }

// PropertyService keeps the property register: owner parties, ownerships, powers of attorney and their
// documents, with the rules that keep a verified record verified (design §10.2).
type PropertyService struct {
	R       Repos
	Now     Clock
	Modules *ModuleService
	// Secret is APP_SECRET: owners' taxpayer numbers are sealed and hashed with keys derived from it.
	Secret []byte
	// Store keeps the documents' files.
	Store DocumentStore
	// WakeBackup asks the document backup to run now; may be nil.
	WakeBackup func()
	// RemoveBackup removes a deleted document's backup copy where that can be done (S3); may be nil.
	RemoveBackup func(ctx context.Context, d Document) error
	// Location is the time zone "today" is taken in; nil = the process's (TZ).
	Location *time.Location
	// Limits counts residents' submissions per user (design §11); nil = no limit.
	Limits *ratelimit.Limiter
	// Notifier tells a resident how their submission was checked; nil = nobody is told.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	PublicURL     string
	// Exports keeps the exports prepared in the background (design §10.5); nil = none can be prepared.
	Exports ExportFiles
	// ExportLimit is the largest export downloaded straight away; 0 = ExportStreamLimit.
	ExportLimit int64
	// Log reports background export failures; may be nil.
	Log *slog.Logger
	// Privacy asks residents for consent where the rules want it; nil asks nothing.
	Privacy *PrivacyService

	exportMu sync.Mutex
	exportWG sync.WaitGroup
}

// Def is the property module's registry entry: off by default, no cabinet pages yet (step 4), no data items.
func (s *PropertyService) Def() ModuleDef {
	return ModuleDef{Code: PropertyCode, NameKey: "modules.property.name", DescriptionKey: "modules.property.description",
		Purposes: []Purpose{{Code: PurposePropertyVerification, Category: privacy.CategoryVerification, ThirdParty: true,
			TitleKey: "privacy.purpose.propertyVerification.title", DescriptionKey: "privacy.purpose.propertyVerification.about",
			DataKeys:   []string{"privacy.data.ownershipDocuments", "privacy.data.share", "privacy.data.poa", "privacy.data.grantor"},
			OnWithdraw: s.forgetDocuments}}}
}

// PurposePropertyVerification is checking ownership and powers of attorney from people's papers.
const PurposePropertyVerification = "property.verification"

func (s *PropertyService) require(ctx context.Context) error {
	if s.Modules == nil {
		return nil
	}
	return s.Modules.Require(ctx, PropertyCode)
}

// Today is the current date in the service's time zone.
func (s *PropertyService) Today() string {
	loc := s.Location
	if loc == nil {
		loc = time.Local
	}
	return Day(s.Now().In(loc))
}

func (s *PropertyService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

// --- owners

// OwnerInput is an owner party's fields; nil ones stay. ClearUser removes the link to a user.
type OwnerInput struct {
	Kind      *OwnerKind
	Name      *string
	Notes     *string
	UserID    *int64
	ClearUser bool
}

func (s *PropertyService) checkUser(ctx context.Context, id int64, field string, v validation) {
	if _, err := s.R.Users.Get(ctx, id); err != nil {
		v.add(field, "not_found")
	}
}

// applyOwner copies the input onto o and validates it.
func (s *PropertyService) applyOwner(ctx context.Context, in OwnerInput, o *Owner) error {
	v := validation{}
	if in.Kind != nil {
		o.Kind = *in.Kind
	}
	if !o.Kind.Valid() {
		v.add("kind", "invalid")
	}
	if in.Name != nil {
		o.Name = cleanText(*in.Name)
	}
	switch n := utf8.RuneCountInString(o.Name); {
	case n == 0:
		v.add("name", "required")
	case n > maxOwnerName:
		v.add("name", "too_long")
	}
	if in.Notes != nil {
		o.Notes = strings.TrimSpace(*in.Notes)
	}
	if utf8.RuneCountInString(o.Notes) > maxOwnerNotes {
		v.add("notes", "too_long")
	}
	switch {
	case in.ClearUser:
		o.UserID = nil
	case in.UserID != nil:
		s.checkUser(ctx, *in.UserID, "userId", v)
		o.UserID = ptrTo(*in.UserID)
	}
	return v.err()
}

func ownerDetails(o Owner) map[string]any {
	d := map[string]any{"kind": o.Kind, "name": o.Name, "notes": o.Notes}
	if o.UserID != nil {
		d["user"] = *o.UserID
	}
	return d
}

func (s *PropertyService) createOwner(ctx context.Context, in OwnerInput, a Actor) (Owner, error) {
	o := Owner{Kind: OwnerPerson, CreatedBy: a.UserID, CreatedAt: s.Now()}
	if err := s.applyOwner(ctx, in, &o); err != nil {
		return Owner{}, err
	}
	if err := s.R.Property.CreateOwner(ctx, &o); err != nil {
		return Owner{}, err
	}
	return o, s.audit(ctx, a, ActOwnerCreated, OwnerTarget(o.ID), ownerDetails(o))
}

// CreateOwner adds an owner party.
func (s *PropertyService) CreateOwner(ctx context.Context, in OwnerInput, a Actor) (Owner, error) {
	if err := s.require(ctx); err != nil {
		return Owner{}, err
	}
	var out Owner
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.createOwner(ctx, in, a)
		return err
	})
	return out, err
}

// UpdateOwner changes an owner party. It never changes the state of their records: renaming is audited as
// owner.updated, linking to (or unlinking from) a user as owner.linked.
func (s *PropertyService) UpdateOwner(ctx context.Context, id int64, in OwnerInput, a Actor) (Owner, error) {
	if err := s.require(ctx); err != nil {
		return Owner{}, err
	}
	var out Owner
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		o, err := s.R.Property.Owner(ctx, id)
		if err != nil {
			return err
		}
		before := o
		if err := s.applyOwner(ctx, in, &o); err != nil {
			return err
		}
		o.UpdatedAt = s.Now()
		if err := s.R.Property.UpdateOwner(ctx, &o); err != nil {
			return err
		}
		if !slices.Equal([]any{before.Kind, before.Name, before.Notes}, []any{o.Kind, o.Name, o.Notes}) {
			if err := s.audit(ctx, a, ActOwnerUpdated, OwnerTarget(id), map[string]any{"before": ownerDetails(before), "after": ownerDetails(o)}); err != nil {
				return err
			}
		}
		if !equalPtr(before.UserID, o.UserID) {
			d := map[string]any{"user": nil, "before": nil}
			if o.UserID != nil {
				d["user"] = *o.UserID
			}
			if before.UserID != nil {
				d["before"] = *before.UserID
			}
			if err := s.audit(ctx, a, ActOwnerLinked, OwnerTarget(id), d); err != nil {
				return err
			}
		}
		out, err = s.R.Property.Owner(ctx, id)
		return err
	})
	return out, err
}

// DeleteOwner removes an owner card that no record names: no ownership and no power of attorney of any state,
// current, ended or rejected (those are facts, so a card with them stays). The reason and the card go to the audit.
func (s *PropertyService) DeleteOwner(ctx context.Context, id int64, reason string, a Actor) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	r, err := checkReason(reason)
	if err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		o, err := s.R.Property.Owner(ctx, id)
		if err != nil {
			return err
		}
		if o.Premises > 0 {
			return &ValidationError{Fields: map[string]string{"owner": "has_records"}}
		}
		if err := s.R.Property.DeleteOwner(ctx, id); err != nil {
			return err
		}
		d := ownerDetails(o)
		d["reason"] = r
		return s.audit(ctx, a, ActOwnerDeleted, OwnerTarget(id), d)
	})
}

// dropEmptyOwner removes an owner card that a change in this transaction left without any record (an ownership
// moved to another owner, or a pending record deleted): such a card holds no fact of its own, and the records it
// had keep their history. It is audited as owner.deleted with the record that left it ("cause").
func (s *PropertyService) dropEmptyOwner(ctx context.Context, ownerID int64, cause string, a Actor) error {
	o, err := s.R.Property.Owner(ctx, ownerID)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if o.Premises > 0 {
		return nil
	}
	if err := s.R.Property.DeleteOwner(ctx, ownerID); err != nil {
		return err
	}
	d := ownerDetails(o)
	d["cause"] = cause
	return s.audit(ctx, a, ActOwnerDeleted, OwnerTarget(ownerID), d)
}

// Owners lists owner parties by name.
func (s *PropertyService) Owners(ctx context.Context, f OwnerFilter) ([]Owner, int, error) {
	if err := s.require(ctx); err != nil {
		return nil, 0, err
	}
	f.Today = s.Today()
	if f.TaxSearch {
		if v, ok := NormTaxID(f.Query); ok {
			f.Query, f.TaxHash = "", TaxIDHash(s.Secret, v)
		}
	}
	return s.R.Property.Owners(ctx, f)
}

// CurrentOwnerships returns an owner's records that stand today: not rejected and not ended.
func (s *PropertyService) CurrentOwnerships(ctx context.Context, ownerID int64) ([]Ownership, error) {
	list, err := s.R.Property.OwnershipsByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	today := s.Today()
	return slices.DeleteFunc(list, func(o Ownership) bool {
		return o.State == StateRejected || (o.ValidTo != nil && *o.ValidTo <= today)
	}), nil
}

// OwnersByID returns owner parties by id.
func (s *PropertyService) OwnersByID(ctx context.Context, ids []int64) (map[int64]Owner, error) {
	return s.R.Property.OwnersByID(ctx, ids)
}

// OwnerCard returns an owner with their ownerships and the powers of attorney they gave.
func (s *PropertyService) OwnerCard(ctx context.Context, id int64) (Owner, []Ownership, []PowerOfAttorney, error) {
	if err := s.require(ctx); err != nil {
		return Owner{}, nil, nil, err
	}
	o, err := s.R.Property.Owner(ctx, id)
	if err != nil {
		return Owner{}, nil, nil, err
	}
	os, err := s.R.Property.OwnershipsByOwner(ctx, id)
	if err != nil {
		return Owner{}, nil, nil, err
	}
	ps, err := s.R.Property.POAsByOwner(ctx, id)
	return o, os, ps, err
}

var phoneLike = regexp.MustCompile(`\+?[0-9][0-9 ()\-]{7,}[0-9]`)

// Suggestions are users who may be this owner (at most 5): those with a phone written in the owner's notes
// first, then those whose name has the owner's name words. An admin links one by hand (design call 8). The phones
// count only for a viewer with people.contacts (spec §5.4): to anyone else a match would tell whose number it is.
func (s *PropertyService) Suggestions(ctx context.Context, ownerID int64, viewer User) ([]User, error) {
	if err := s.require(ctx); err != nil {
		return nil, err
	}
	o, err := s.R.Property.Owner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	var out []User
	seen := map[int64]bool{}
	add := func(us []User) {
		for _, u := range us {
			if !seen[u.ID] && len(out) < 5 && (o.UserID == nil || *o.UserID != u.ID) {
				seen[u.ID] = true
				out = append(out, u)
			}
		}
	}
	contacts := viewer.Can(PermPeopleContacts)
	var phones []string
	if contacts {
		phones = phoneLike.FindAllString(o.Notes, 3)
	}
	for _, raw := range phones {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, raw)
		if len(digits) >= 9 {
			us, _, err := s.R.Users.List(ctx, UserFilter{Query: digits[len(digits)-9:], Limit: 5})
			if err != nil {
				return nil, err
			}
			add(us)
		}
	}
	// Every pair of name words, so "Ivanenko Olena Petrivna" finds "Olena Ivanenko".
	words := strings.Fields(o.Name)
	var queries []string
	for i := 0; i < len(words); i++ {
		for j := i + 1; j < len(words); j++ {
			queries = append(queries, words[i]+" "+words[j])
		}
	}
	if len(words) == 1 {
		queries = words
	}
	for _, q := range queries {
		us, _, err := s.R.Users.List(ctx, UserFilter{Query: q, NoContacts: !contacts, Limit: 5})
		if err != nil {
			return nil, err
		}
		add(us)
	}
	if out == nil {
		out = []User{}
	}
	return out, nil
}

// --- shared checks

func checkDay(v validation, field, raw string) {
	if raw == "" {
		v.add(field, "required")
		return
	}
	if _, err := ParseDay(raw); err != nil {
		v.add(field, "invalid")
	}
}

func checkReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	switch n := utf8.RuneCountInString(reason); {
	case n == 0:
		return "", &ValidationError{Fields: map[string]string{"reason": "required"}}
	case n > maxCheckReason:
		return "", &ValidationError{Fields: map[string]string{"reason": "too_long"}}
	}
	return reason, nil
}

// liveDocuments counts the documents in ids that are not deleted.
func (s *PropertyService) liveDocuments(ctx context.Context, ids []int64) (int, error) {
	n := 0
	for _, id := range ids {
		d, err := s.R.Property.Document(ctx, id)
		if err != nil {
			return 0, err
		}
		if !d.Deleted() {
			n++
		}
	}
	return n, nil
}

// checkLinks checks that the documents exist, belong to the premise and are not deleted.
func (s *PropertyService) checkLinks(ctx context.Context, premiseID int64, ids []int64) error {
	for _, id := range ids {
		d, err := s.R.Property.Document(ctx, id)
		switch {
		case errors.Is(err, ErrNotFound):
			return &ValidationError{Fields: map[string]string{"documentIds": "not_found"}}
		case err != nil:
			return err
		case d.PremiseID != premiseID:
			return &ValidationError{Fields: map[string]string{"documentIds": "other_premise"}}
		case d.Deleted():
			return &ValidationError{Fields: map[string]string{"documentIds": "deleted"}}
		}
	}
	return nil
}

// ownerFor resolves the owner of a record: an existing one (OwnerID) or a new party made in the same go.
func (s *PropertyService) ownerFor(ctx context.Context, id *int64, fresh *OwnerInput, a Actor, v validation) (Owner, error) {
	switch {
	case fresh != nil:
		return s.createOwner(ctx, *fresh, a)
	case id != nil:
		o, err := s.R.Property.Owner(ctx, *id)
		if errors.Is(err, ErrNotFound) {
			v.add("ownerId", "not_found")
			return Owner{}, nil
		}
		return o, err
	}
	v.add("ownerId", "required")
	return Owner{}, nil
}

// resetCheck sends a record back to checking after what it asserts changed.
func resetCheck(c *recordCheck) {
	c.State, c.VerifiedBy, c.VerifiedAt, c.RejectReason = StatePending, nil, nil, ""
}

// claimUnique refuses to bring a rejected ownership back (checked again or edited) while another record holds one of
// its unique field values: a rejected record holds none (see FieldRepo.Holders), so its value may be on another.
func (s *PropertyService) claimUnique(ctx context.Context, id int64) error {
	if s.R.Fields == nil {
		return nil
	}
	defs, err := s.R.Fields.Defs(ctx, FieldOnOwnership, false)
	if err != nil {
		return err
	}
	var ids []int64
	for _, d := range defs {
		if d.Rules.Unique {
			ids = append(ids, d.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	vals, err := s.R.Fields.Values(ctx, ids, []int64{id})
	if err != nil {
		return err
	}
	v := validation{}
	for _, x := range vals {
		holders, err := s.R.Fields.Holders(ctx, x.FieldID, x.Value)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(holders, func(h int64) bool { return h != id }) {
			for _, d := range defs {
				if d.ID == x.FieldID {
					v.add("fields."+d.Code, "taken")
				}
			}
		}
	}
	return v.err()
}

// --- ownerships

// OwnershipInput is an ownership's fields; nil ones stay. On create, PremiseID is required and the owner is
// OwnerID or a new party (NewOwner); DocumentIDs are linked on create only.
type OwnershipInput struct {
	PremiseID    int64
	OwnerID      *int64
	NewOwner     *OwnerInput
	Share        *Share
	ValidFrom    *string
	ValidTo      *string
	ClearValidTo bool
	DocumentIDs  []int64
	// AttestationDocumentID is the attestation text the admin confirmed when DocumentIDs are someone else's papers.
	AttestationDocumentID int64
	// Source is set on create only: RecordFromCabinet for a resident's submission.
	Source RecordSource
	// Imported marks, in the audit log, a record a file import added (create only).
	Imported bool
}

func ownershipDetails(o Ownership, owner Owner) map[string]any {
	d := map[string]any{"premise": o.PremiseID, "owner": o.OwnerID, "ownerName": owner.Name, "share": o.Share.String(),
		"validFrom": o.ValidFrom, "validTo": nil, "state": o.State}
	if o.ValidTo != nil {
		d["validTo"] = *o.ValidTo
	}
	if o.RejectReason != "" {
		d["rejectReason"] = o.RejectReason
	}
	return d
}

// validTo applies a ValidTo change and checks it against ValidFrom; it returns whether it changed.
func validTo(cur **string, set *string, clear bool, from string, v validation) bool {
	switch {
	case clear:
		changed := *cur != nil
		*cur = nil
		return changed
	case set != nil:
		if _, err := ParseDay(*set); err != nil {
			v.add("validTo", "invalid")
			return false
		}
		if *set < from {
			v.add("validTo", "before_from")
			return false
		}
		changed := *cur == nil || **cur != *set
		*cur = ptrTo(*set)
		return changed
	}
	return false
}

// CreateOwnership records a share of a premise, pending a check.
func (s *PropertyService) CreateOwnership(ctx context.Context, in OwnershipInput, a Actor) (Ownership, error) {
	if err := s.require(ctx); err != nil {
		return Ownership{}, err
	}
	var out Ownership
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Premises.Get(ctx, in.PremiseID); errors.Is(err, ErrNotFound) {
			return &ValidationError{Fields: map[string]string{"premiseId": "not_found"}}
		} else if err != nil {
			return err
		}
		v := validation{}
		o := Ownership{PremiseID: in.PremiseID}
		o.State, o.CreatedBy, o.CreatedAt, o.Source = StatePending, a.UserID, s.Now(), in.Source
		if in.Share == nil || !in.Share.Valid() {
			v.add("share", "invalid")
		} else {
			o.Share = *in.Share
		}
		if in.ValidFrom != nil {
			o.ValidFrom = *in.ValidFrom
		}
		checkDay(v, "validFrom", o.ValidFrom)
		validTo(&o.ValidTo, in.ValidTo, false, o.ValidFrom, v)
		if err := v.err(); err != nil {
			return err
		}
		if err := s.checkLinks(ctx, in.PremiseID, in.DocumentIDs); err != nil {
			return err
		}
		owner, err := s.ownerFor(ctx, in.OwnerID, in.NewOwner, a, v)
		if err != nil {
			return err
		}
		if err := v.err(); err != nil {
			return err
		}
		o.OwnerID = owner.ID
		if err := s.R.Property.CreateOwnership(ctx, &o); err != nil {
			return err
		}
		for _, id := range in.DocumentIDs {
			if err := s.R.Property.Link(ctx, id, &o.ID, nil); err != nil {
				return err
			}
		}
		if err := s.attestLinks(ctx, in.DocumentIDs, []int64{o.ID}, nil, in.AttestationDocumentID, a); err != nil {
			return err
		}
		d := ownershipDetails(o, owner)
		if len(in.DocumentIDs) > 0 {
			d["documents"] = in.DocumentIDs
		}
		if in.Imported {
			d["import"] = true
		}
		if err := s.audit(ctx, a, ActOwnershipCreated, OwnershipTarget(o.ID), d); err != nil {
			return err
		}
		out, err = s.R.Property.Ownership(ctx, o.ID)
		return err
	})
	return out, err
}

// UpdateOwnership changes an ownership. A new owner, share or start sends a verified or rejected record back to
// checking (before and after in the audit); a new end (ValidTo) keeps the state (ownership.closed).
func (s *PropertyService) UpdateOwnership(ctx context.Context, id int64, in OwnershipInput, a Actor) (Ownership, error) {
	if err := s.require(ctx); err != nil {
		return Ownership{}, err
	}
	var out Ownership
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		o, err := s.R.Property.Ownership(ctx, id)
		if err != nil {
			return err
		}
		before := o
		oldOwner, err := s.R.Property.Owner(ctx, o.OwnerID)
		if err != nil {
			return err
		}
		v := validation{}
		asserted := false
		owner := oldOwner
		if in.OwnerID != nil || in.NewOwner != nil {
			if owner, err = s.ownerFor(ctx, in.OwnerID, in.NewOwner, a, v); err != nil {
				return err
			}
			if owner.ID != 0 && owner.ID != o.OwnerID {
				o.OwnerID, asserted = owner.ID, true
			}
		}
		if in.Share != nil {
			if !in.Share.Valid() {
				v.add("share", "invalid")
			} else if *in.Share != o.Share {
				o.Share, asserted = *in.Share, true
			}
		}
		if in.ValidFrom != nil && *in.ValidFrom != o.ValidFrom {
			checkDay(v, "validFrom", *in.ValidFrom)
			o.ValidFrom, asserted = *in.ValidFrom, true
		}
		closed := validTo(&o.ValidTo, in.ValidTo, in.ClearValidTo, o.ValidFrom, v)
		if o.ValidTo != nil && *o.ValidTo < o.ValidFrom {
			v.add("validTo", "before_from")
		}
		if err := v.err(); err != nil {
			return err
		}
		if !asserted && !closed {
			out = o
			return nil
		}
		if asserted {
			resetCheck(&o.recordCheck)
		}
		o.UpdatedAt = s.Now()
		if err := s.R.Property.UpdateOwnership(ctx, &o); err != nil {
			return err
		}
		if before.State == StateRejected && o.State != StateRejected {
			if err := s.claimUnique(ctx, id); err != nil {
				return err
			}
		}
		if asserted {
			if err := s.audit(ctx, a, ActOwnershipUpdated, OwnershipTarget(id), map[string]any{"premise": o.PremiseID,
				"before": ownershipDetails(before, oldOwner), "after": ownershipDetails(o, owner)}); err != nil {
				return err
			}
		}
		if o.OwnerID != before.OwnerID {
			if err := s.dropEmptyOwner(ctx, before.OwnerID, OwnershipTarget(id), a); err != nil {
				return err
			}
		}
		if closed {
			d := ownershipDetails(o, owner)
			d["before"] = ownershipDetails(before, oldOwner)["validTo"]
			if err := s.audit(ctx, a, ActOwnershipClosed, OwnershipTarget(id), d); err != nil {
				return err
			}
		}
		out, err = s.R.Property.Ownership(ctx, id)
		return err
	})
	return out, err
}

// VerifyOwnership marks an ownership checked against its papers; it needs at least one document.
func (s *PropertyService) VerifyOwnership(ctx context.Context, id int64, a Actor) (Ownership, error) {
	return s.checkOwnership(ctx, id, StateVerified, "", a)
}

// RejectOwnership marks an ownership as not matching its papers, with a reason.
func (s *PropertyService) RejectOwnership(ctx context.Context, id int64, reason string, a Actor) (Ownership, error) {
	r, err := checkReason(reason)
	if err != nil {
		return Ownership{}, err
	}
	return s.checkOwnership(ctx, id, StateRejected, r, a)
}

// setCheck moves a record to a checked state; verifying needs a live document.
func (s *PropertyService) setCheck(ctx context.Context, c *recordCheck, state RecordState, reason string, a Actor) error {
	if c.State == state && state == StateVerified {
		return nil
	}
	if state == StateVerified {
		n, err := s.liveDocuments(ctx, c.DocumentIDs)
		if err != nil {
			return err
		}
		if n == 0 {
			return &ValidationError{Fields: map[string]string{"document": "required"}}
		}
		at := s.Now()
		c.VerifiedBy, c.VerifiedAt, c.RejectReason = a.UserID, &at, ""
	} else {
		c.VerifiedBy, c.VerifiedAt, c.RejectReason = nil, nil, reason
	}
	c.State, c.UpdatedAt = state, s.Now()
	return nil
}

func (s *PropertyService) checkOwnership(ctx context.Context, id int64, state RecordState, reason string, a Actor) (Ownership, error) {
	if err := s.require(ctx); err != nil {
		return Ownership{}, err
	}
	var out Ownership
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		o, err := s.R.Property.Ownership(ctx, id)
		if err != nil {
			return err
		}
		was := o.State
		if err := s.setCheck(ctx, &o.recordCheck, state, reason, a); err != nil {
			return err
		}
		if was == state && state == StateVerified {
			out = o
			return nil
		}
		if err := s.R.Property.UpdateOwnership(ctx, &o); err != nil {
			return err
		}
		if was == StateRejected && state != StateRejected {
			if err := s.claimUnique(ctx, id); err != nil {
				return err
			}
		}
		owner, err := s.R.Property.Owner(ctx, o.OwnerID)
		if err != nil {
			return err
		}
		action := ActOwnershipVerified
		if state == StateRejected {
			action = ActOwnershipRejected
		}
		d := ownershipDetails(o, owner)
		d["documents"] = o.DocumentIDs
		d["previousState"] = was
		if err := s.audit(ctx, a, action, OwnershipTarget(id), d); err != nil {
			return err
		}
		if err := s.notifyCheck(ctx, SubmitOwnership, id, o.PremiseID, o.Source, o.CreatedBy, state, o.RejectReason); err != nil {
			return err
		}
		out, err = s.R.Property.Ownership(ctx, id)
		return err
	})
	return out, err
}

// DeleteOwnership removes an ownership made by mistake: only a pending one, with a reason. The audit keeps it.
func (s *PropertyService) DeleteOwnership(ctx context.Context, id int64, reason string, a Actor) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	r, err := checkReason(reason)
	if err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		o, err := s.R.Property.Ownership(ctx, id)
		if err != nil {
			return err
		}
		if o.State != StatePending {
			return &ValidationError{Fields: map[string]string{"record": "not_pending"}}
		}
		owner, err := s.R.Property.Owner(ctx, o.OwnerID)
		if err != nil {
			return err
		}
		if err := s.R.Property.DeleteOwnership(ctx, id); err != nil {
			return err
		}
		d := ownershipDetails(o, owner)
		d["reason"], d["documents"] = r, o.DocumentIDs
		if err := s.audit(ctx, a, ActOwnershipDeleted, OwnershipTarget(id), d); err != nil {
			return err
		}
		return s.dropEmptyOwner(ctx, o.OwnerID, OwnershipTarget(id), a)
	})
}

// --- powers of attorney

// POAInput is a power of attorney's fields; nil ones stay. The representative is a user (RepUserID) or a name
// (RepName); setting one clears the other. DocumentIDs are linked on create only.
type POAInput struct {
	PremiseID int64
	// OwnerID is the grantor's party; or, on create, Grantor names one: the party of that name on the premise's
	// records, else a new person. The grantor needs no ownership record and no user (design: a power of
	// attorney is checked by its own papers).
	OwnerID      *int64
	Grantor      *string
	RepUserID    *int64
	RepName      *string
	Scope        *string
	ValidFrom    *string
	ValidTo      *string
	ClearValidTo bool
	DocumentIDs  []int64
	// AttestationDocumentID is the attestation text the admin confirmed when DocumentIDs are someone else's papers.
	AttestationDocumentID int64
	// Source is set on create only: RecordFromCabinet for a resident's submission, whose grantor may not be on
	// record yet (the queue warns the admin).
	Source RecordSource
}

func poaDetails(p PowerOfAttorney, owner Owner) map[string]any {
	d := map[string]any{"premise": p.PremiseID, "owner": p.OwnerID, "ownerName": owner.Name, "repUser": nil, "repName": p.RepName,
		"scope": p.Scope, "validFrom": p.ValidFrom, "validTo": nil, "state": p.State}
	if p.RepUserID != nil {
		d["repUser"] = *p.RepUserID
	}
	if p.ValidTo != nil {
		d["validTo"] = *p.ValidTo
	}
	if p.RejectReason != "" {
		d["rejectReason"] = p.RejectReason
	}
	return d
}

// applyPOA copies the asserting fields of the input onto p; it returns whether any changed.
func (s *PropertyService) applyPOA(ctx context.Context, in POAInput, p *PowerOfAttorney, v validation) bool {
	changed := false
	switch {
	case in.RepUserID != nil:
		s.checkUser(ctx, *in.RepUserID, "repUserId", v)
		if !equalPtr(p.RepUserID, in.RepUserID) || p.RepName != "" {
			changed = true
		}
		p.RepUserID, p.RepName = ptrTo(*in.RepUserID), ""
	case in.RepName != nil:
		name := cleanText(*in.RepName)
		if utf8.RuneCountInString(name) > maxRepName {
			v.add("repName", "too_long")
		}
		if name != p.RepName || p.RepUserID != nil {
			changed = true
		}
		p.RepUserID, p.RepName = nil, name
	}
	if p.RepUserID == nil && p.RepName == "" {
		v.add("rep", "required")
	}
	if in.Scope != nil {
		scope := strings.TrimSpace(*in.Scope)
		if scope != p.Scope {
			p.Scope, changed = scope, true
		}
	}
	switch n := utf8.RuneCountInString(p.Scope); {
	case n == 0:
		v.add("scope", "required")
	case n > maxPOAScope:
		v.add("scope", "too_long")
	}
	if in.ValidFrom != nil && *in.ValidFrom != p.ValidFrom {
		p.ValidFrom, changed = *in.ValidFrom, true
	}
	checkDay(v, "validFrom", p.ValidFrom)
	return changed
}

// CreatePOA records a power of attorney, pending a check. Its grantor is any owner party, named or picked; the
// representative gets owner rights once it is checked (WithProxyRights).
func (s *PropertyService) CreatePOA(ctx context.Context, in POAInput, a Actor) (PowerOfAttorney, error) {
	if err := s.require(ctx); err != nil {
		return PowerOfAttorney{}, err
	}
	var out PowerOfAttorney
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Premises.Get(ctx, in.PremiseID); errors.Is(err, ErrNotFound) {
			return &ValidationError{Fields: map[string]string{"premiseId": "not_found"}}
		} else if err != nil {
			return err
		}
		v := validation{}
		p := PowerOfAttorney{PremiseID: in.PremiseID}
		p.State, p.CreatedBy, p.CreatedAt, p.Source = StatePending, a.UserID, s.Now(), in.Source
		s.applyPOA(ctx, in, &p, v)
		validTo(&p.ValidTo, in.ValidTo, false, p.ValidFrom, v)
		var owner Owner
		grantor := ""
		if in.Grantor != nil {
			grantor = cleanText(*in.Grantor)
		}
		switch {
		case in.OwnerID != nil:
			var err error
			owner, err = s.R.Property.Owner(ctx, *in.OwnerID)
			if errors.Is(err, ErrNotFound) {
				v.add("ownerId", "not_found")
			} else if err != nil {
				return err
			}
		case grantor == "":
			v.add("grantor", "required")
		case utf8.RuneCountInString(grantor) > maxGrantorName:
			v.add("grantor", "too_long")
		}
		if err := v.err(); err != nil {
			return err
		}
		if in.OwnerID == nil {
			id, err := s.grantorOn(ctx, in.PremiseID, grantor)
			if err != nil {
				return err
			}
			if id == 0 {
				o, err := s.createOwner(ctx, OwnerInput{Kind: ptrTo(OwnerPerson), Name: &grantor}, a)
				if err != nil {
					return err
				}
				id = o.ID
			}
			if owner, err = s.R.Property.Owner(ctx, id); err != nil {
				return err
			}
		}
		if err := s.checkLinks(ctx, in.PremiseID, in.DocumentIDs); err != nil {
			return err
		}
		p.OwnerID = owner.ID
		if err := s.R.Property.CreatePOA(ctx, &p); err != nil {
			return err
		}
		for _, id := range in.DocumentIDs {
			if err := s.R.Property.Link(ctx, id, nil, &p.ID); err != nil {
				return err
			}
		}
		if err := s.attestLinks(ctx, in.DocumentIDs, nil, []int64{p.ID}, in.AttestationDocumentID, a); err != nil {
			return err
		}
		d := poaDetails(p, owner)
		if len(in.DocumentIDs) > 0 {
			d["documents"] = in.DocumentIDs
		}
		if err := s.audit(ctx, a, ActPOACreated, POATarget(p.ID), d); err != nil {
			return err
		}
		res, err := s.R.Property.POA(ctx, p.ID)
		out = res
		return err
	})
	return out, err
}

// CloseOwnershipsOf ends on day the person's current ownership records (not rejected, no end yet) when they moved
// out (#394), each as UpdateOwnership does (audited as ownership.closed). A record that starts on or after day is
// left alone. It returns how many it ended.
func (s *PropertyService) CloseOwnershipsOf(ctx context.Context, userID int64, day string, a Actor) (int, error) {
	if err := s.require(ctx); err != nil {
		return 0, err
	}
	n := 0
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		own, err := s.R.Property.OwnershipsByUser(ctx, userID)
		if err != nil {
			return err
		}
		for _, o := range own {
			if o.ValidTo != nil || o.State == StateRejected || o.ValidFrom >= day {
				continue
			}
			end := day
			if _, err := s.UpdateOwnership(ctx, o.ID, OwnershipInput{ValidTo: &end}, a); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
