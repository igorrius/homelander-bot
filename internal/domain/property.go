package domain

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// OwnerKind is what an owner party is.
type OwnerKind string

// Owner kinds.
const (
	OwnerPerson       OwnerKind = "person"
	OwnerOrganisation OwnerKind = "organisation"
)

// Valid reports a known kind.
func (k OwnerKind) Valid() bool { return k == OwnerPerson || k == OwnerOrganisation }

// RecordState is where an ownership or a power of attorney is in its check against the papers.
type RecordState string

// Record states.
const (
	StatePending  RecordState = "pending"
	StateVerified RecordState = "verified"
	StateRejected RecordState = "rejected"
)

// RecordSource is where a record was entered: by an admin in the panel or by a resident from the cabinet.
type RecordSource string

// Record sources.
const (
	RecordFromAdmin   RecordSource = "admin"
	RecordFromCabinet RecordSource = "cabinet"
)

// DocumentKind is what a document is.
type DocumentKind string

// Document kinds.
const (
	DocExtract     DocumentKind = "extract" // an extract from the property register
	DocContract    DocumentKind = "contract"
	DocInheritance DocumentKind = "inheritance"
	DocPOA         DocumentKind = "poa"
	DocOther       DocumentKind = "other"
)

// DocumentKinds are the kinds in display order.
var DocumentKinds = []DocumentKind{DocExtract, DocContract, DocInheritance, DocPOA, DocOther}

// Valid reports a known kind.
func (k DocumentKind) Valid() bool {
	for _, x := range DocumentKinds {
		if x == k {
			return true
		}
	}
	return false
}

// MaxShareDen is the largest denominator of a share.
const MaxShareDen = 10000

// Share is a fraction of a premise: Num/Den.
type Share struct{ Num, Den int }

// Valid reports 1 ≤ Num ≤ Den ≤ MaxShareDen.
func (s Share) Valid() bool { return s.Num >= 1 && s.Den >= s.Num && s.Den <= MaxShareDen }

// String writes "2/5".
func (s Share) String() string { return strconv.Itoa(s.Num) + "/" + strconv.Itoa(s.Den) }

// Rat is the share as an exact fraction.
func (s Share) Rat() *big.Rat {
	if s.Den == 0 {
		return new(big.Rat)
	}
	return big.NewRat(int64(s.Num), int64(s.Den))
}

// SumShares adds shares exactly. The result is reduced; it may exceed 1 and is "0/1" for none.
func SumShares(ss []Share) (num, den *big.Int) {
	sum := new(big.Rat)
	for _, s := range ss {
		sum.Add(sum, s.Rat())
	}
	return sum.Num(), sum.Denom()
}

// SharesText writes a sum from SumShares as "2/3" (or "1/1").
func SharesText(num, den *big.Int) string { return num.String() + "/" + den.String() }

// dayLayout is the format of every property date.
const dayLayout = "2006-01-02"

// ParseDay reads a date "YYYY-MM-DD".
func ParseDay(s string) (time.Time, error) {
	t, err := time.Parse(dayLayout, s)
	if err != nil || t.Format(dayLayout) != s {
		return time.Time{}, fmt.Errorf("not a date: %q", s)
	}
	return t, nil
}

// Day writes t's calendar date "YYYY-MM-DD" in its own location.
func Day(t time.Time) string { return t.Format(dayLayout) }

// Owner is a party that owns premises: a person or an organisation, maybe a user of the system.
type Owner struct {
	ID        int64
	Kind      OwnerKind
	Name      string
	UserID    *int64
	Notes     string
	CreatedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
	// Premises counts the premises the owner has records on (read only).
	Premises int
	// HasTaxID says the card has a taxpayer number (read only; the number itself is never on the card).
	HasTaxID bool
}

// recordCheck is what ownerships and powers of attorney share: the check against the papers.
type recordCheck struct {
	State        RecordState
	VerifiedBy   *int64
	VerifiedAt   *time.Time
	RejectReason string
	// Source is where the record was entered; "" on create means RecordFromAdmin.
	Source    RecordSource
	CreatedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
	// DocumentIDs are the documents linked to the record, deleted ones too (read only).
	DocumentIDs []int64
}

// Ownership is a share of a premise owned from ValidFrom. ValidTo is the day it ended (the next owner's
// ValidFrom), nil while current: it holds on D when ValidFrom ≤ D < ValidTo.
type Ownership struct {
	ID        int64
	PremiseID int64
	OwnerID   int64
	Share     Share
	ValidFrom string
	ValidTo   *string
	recordCheck
}

// HeldOn reports whether the ownership holds on day ("YYYY-MM-DD").
func (o Ownership) HeldOn(day string) bool {
	return o.ValidFrom <= day && (o.ValidTo == nil || day < *o.ValidTo)
}

// PowerOfAttorney lets a representative act for an owner of a premise. ValidTo is the last day it acts
// (inclusive), nil = no end: it holds on D when ValidFrom ≤ D ≤ ValidTo.
type PowerOfAttorney struct {
	ID        int64
	PremiseID int64
	OwnerID   int64
	RepUserID *int64
	RepName   string
	Scope     string
	ValidFrom string
	ValidTo   *string
	recordCheck
}

// HeldOn reports whether the power of attorney acts on day ("YYYY-MM-DD").
func (p PowerOfAttorney) HeldOn(day string) bool {
	return p.ValidFrom <= day && (p.ValidTo == nil || day <= *p.ValidTo)
}

// Document is a scanned paper of a premise; its bytes are a file in the document store.
type Document struct {
	ID           int64
	PremiseID    int64
	Kind         DocumentKind
	FileName     string
	ContentType  string
	Size         int64
	SHA256       string
	StoredName   string
	UploadedBy   *int64
	UploadedAt   time.Time
	DeletedBy    *int64
	DeletedAt    *time.Time
	DeleteReason string
	// The document's one encrypted copy outside the server.
	BackupName     string
	BackupDest     string // "s3" or "telegram"
	BackupError    string
	BackedUpAt     *time.Time
	BackupAttempts int
	NextBackupAt   *time.Time
	// The records it backs (read only).
	OwnershipIDs []int64
	POAIDs       []int64
}

// Deleted reports whether an admin deleted the document.
func (d Document) Deleted() bool { return d.DeletedAt != nil }

// Ext is the file extension of the document's type.
func (d Document) Ext() string {
	if d.ContentType == ContentTypeSignature {
		return "p7s"
	}
	return documentExt[d.ContentType]
}

// documentExt maps the allowed content types to file extensions.
var documentExt = map[string]string{"application/pdf": "pdf", "image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}

// StoredDocumentName is a document's file name in the store: "<id>-<sha256[:16]>.<ext>".
func StoredDocumentName(d Document) string {
	return strconv.FormatInt(d.ID, 10) + "-" + d.SHA256[:16] + "." + d.Ext()
}

// OwnerFilter narrows the owners list.
type OwnerFilter struct {
	// Query matches the name, the notes and the searchable custom fields of the owner's ownership records.
	Query string
	// FieldID with FieldOp keeps the owners with a current (not rejected, not ended) ownership record whose custom
	// field is empty (FieldMissing) or filled (FieldFilled).
	FieldID int64
	FieldOp string
	// NoRecords keeps the owner cards that no ownership or power of attorney names, in any state (the ones that
	// can be deleted).
	NoRecords bool
	// TaxSearch lets a Query that is a whole valid taxpayer number find the card holding it (the viewer holds
	// property.sensitive); only an exact number matches. TaxHash is that number's hash (set by the service).
	TaxSearch bool
	TaxHash   string
	// Today is the day "current" is taken on (set by the service).
	Today         string
	Limit, Offset int
}

// Field filters of the owners list.
const (
	FieldMissing = "missing"
	FieldFilled  = "filled"
)

// QueueFilter narrows the verification queue. HouseID 0 means the community premises.
type QueueFilter struct {
	HouseID       *int64
	EntranceID    *int64
	Limit, Offset int
}

// QueueEntry is a pending record: exactly one of Ownership and POA is set.
type QueueEntry struct {
	Ownership *Ownership
	POA       *PowerOfAttorney
}

// PremiseID is the entry's premise.
func (q QueueEntry) PremiseID() int64 {
	if q.Ownership != nil {
		return q.Ownership.PremiseID
	}
	return q.POA.PremiseID
}

// OwnershipState sums up a premise's ownership for the grid.
type OwnershipState string

// Premise ownership states: every current record verified, some waiting for a check, or no current record.
const (
	OwnershipVerified OwnershipState = "verified"
	OwnershipPending  OwnershipState = "pending"
	OwnershipNone     OwnershipState = "none"
)

// Valid reports a known state.
func (s OwnershipState) Valid() bool {
	return s == OwnershipVerified || s == OwnershipPending || s == OwnershipNone
}

// DocumentBackupStats says how far the document backups are.
type DocumentBackupStats struct {
	Total, BackedUp, Waiting int
	// LastError is the newest reason a document is still waiting ("" when none).
	LastError string
}

// PropertyRepo stores owners, ownerships, powers of attorney and documents.
type PropertyRepo interface {
	CreateOwner(ctx context.Context, o *Owner) error
	UpdateOwner(ctx context.Context, o *Owner) error
	// DeleteOwner removes an owner card (the caller checks that no record names it).
	DeleteOwner(ctx context.Context, id int64) error
	Owner(ctx context.Context, id int64) (Owner, error)
	Owners(ctx context.Context, f OwnerFilter) ([]Owner, int, error)
	OwnersByID(ctx context.Context, ids []int64) (map[int64]Owner, error)
	// OwnersByUser returns the parties linked to a user, oldest first.
	OwnersByUser(ctx context.Context, userID int64) ([]Owner, error)

	CreateOwnership(ctx context.Context, o *Ownership) error
	UpdateOwnership(ctx context.Context, o *Ownership) error
	Ownership(ctx context.Context, id int64) (Ownership, error)
	DeleteOwnership(ctx context.Context, id int64) error
	OwnershipsByPremise(ctx context.Context, premiseID int64) ([]Ownership, error)
	OwnershipsByOwner(ctx context.Context, ownerID int64) ([]Ownership, error)
	// OwnershipsByUser returns the ownerships of the parties linked to a user.
	OwnershipsByUser(ctx context.Context, userID int64) ([]Ownership, error)

	CreatePOA(ctx context.Context, p *PowerOfAttorney) error
	UpdatePOA(ctx context.Context, p *PowerOfAttorney) error
	POA(ctx context.Context, id int64) (PowerOfAttorney, error)
	DeletePOA(ctx context.Context, id int64) error
	POAsByPremise(ctx context.Context, premiseID int64) ([]PowerOfAttorney, error)
	POAsByOwner(ctx context.Context, ownerID int64) ([]PowerOfAttorney, error)
	// POAsByRep returns the powers of attorney a user is the representative in.
	POAsByRep(ctx context.Context, userID int64) ([]PowerOfAttorney, error)
	// PendingBySubmitter counts the pending records a user submitted from the cabinet.
	PendingBySubmitter(ctx context.Context, userID int64) (int, error)

	// Queue returns the pending records, the latest changed first.
	Queue(ctx context.Context, f QueueFilter) ([]QueueEntry, int, error)
	PendingCount(ctx context.Context) (int, error)

	CreateDocument(ctx context.Context, d *Document) error
	SetStoredName(ctx context.Context, id int64, name string) error
	Document(ctx context.Context, id int64) (Document, error)
	DocumentsByPremise(ctx context.Context, premiseID int64) ([]Document, error)
	// Link and Unlink tie a document to exactly one of an ownership and a power of attorney.
	Link(ctx context.Context, docID int64, ownershipID, poaID *int64) error
	Unlink(ctx context.Context, docID int64, ownershipID, poaID *int64) error
	MarkDocumentDeleted(ctx context.Context, id int64, by *int64, at time.Time, reason string) error
	// AllDocuments returns every document that is not deleted.
	AllDocuments(ctx context.Context) ([]Document, error)

	// PendingBackups returns not deleted documents without a backup whose next try is due, oldest first.
	PendingBackups(ctx context.Context, now time.Time, limit int) ([]Document, error)
	BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error
	// BackupFailed records why a document is not backed up yet and when to try again; counts adds an attempt.
	BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error
	BackupStats(ctx context.Context) (DocumentBackupStats, error)

	// PremiseStates sums up the ownership of the premises of a house (0 = community premises; nil = all) on day.
	PremiseStates(ctx context.Context, houseID *int64, day string) (map[int64]OwnershipState, error)

	// ExportOwnerships, ExportPOAs and ExportDocuments read every record and document (deleted ones too) of the
	// premises of a house (0 = community premises; nil = all), for the audit export.
	ExportOwnerships(ctx context.Context, houseID *int64) ([]Ownership, error)
	ExportPOAs(ctx context.Context, houseID *int64) ([]PowerOfAttorney, error)
	ExportDocuments(ctx context.Context, houseID *int64) ([]Document, error)

	// The exports prepared in the background (design §10.5).
	CreateExport(ctx context.Context, e *RegisterExport) error
	UpdateExport(ctx context.Context, e *RegisterExport) error
	ExportByToken(ctx context.Context, token string) (RegisterExport, error)
	// ListExports returns every prepared export, newest first.
	ListExports(ctx context.Context) ([]RegisterExport, error)
	DeleteExport(ctx context.Context, id int64) error
}

// cleanText trims s and folds runs of whitespace inside it to one space.
func cleanText(s string) string { return strings.Join(strings.Fields(s), " ") }
