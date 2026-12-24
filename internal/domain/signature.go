package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// Qualified e-signatures, stage 1 (#464): "documents for signature". An admin uploads a ready PDF and names the people
// who must sign it. Each signs that PDF elsewhere (the Diia portal, any qualified key) and uploads the signature file;
// the server checks it against the PDF, the trusted list of qualified providers and the person, and the document is
// signed once everyone's signature is valid.

// SignaturesCode is the module's code; it is off by default.
const SignaturesCode = "signatures"

// PurposeSigning is checking the qualified signatures people upload: the certificate's name and tax number.
const PurposeSigning = "signatures.signing"

// Document states.
const (
	SignDocOpen      = "open"
	SignDocSigned    = "signed"
	SignDocCancelled = "cancelled"
)

// Signature statuses.
const (
	// SigChecking: the check could not finish (a revocation server did not answer); it is tried again.
	SigChecking = "checking"
	// SigConfirm: valid, but the person's first signature: an admin confirms the certificate is theirs.
	SigConfirm = "confirm"
	SigValid   = "valid"
	// SigRejected: Reason (and Detail) say why.
	SigRejected = "rejected"
)

// Why a signature is rejected (SignSignature.Reason).
const (
	SigReasonUnreadable    = "unreadable"      // not a CAdES signature the engine can read
	SigReasonOtherDocument = "other_document"  // it does not cover this PDF
	SigReasonSeveral       = "several_signers" // more than one signature in the file
	SigReasonInvalid       = "invalid"         // the signature itself is broken
	SigReasonUntrusted     = "untrusted"       // no chain to a provider on the trusted list
	SigReasonRevoked       = "revoked"         // the certificate was revoked
	SigReasonExpired       = "expired"         // the certificate was not valid when signed
	SigReasonFailed        = "failed"          // another failed check (Detail has the engine's indication)
	SigReasonNotQualified  = "not_qualified"   // not made on a qualified certificate
	SigReasonNoTaxID       = "no_tax_id"       // the certificate names no person's tax number
	SigReasonOtherPerson   = "other_person"    // the certificate is someone else's
	SigReasonNotConfirmed  = "not_confirmed"   // an admin did not confirm the certificate is the person's
	SigReasonUncheckable   = "could_not_check" // the check kept failing to finish
	SigReasonClosed        = "document_closed" // the document was cancelled meanwhile
)

// MaxSignTitleLen and MaxSignNoteLen bound a document's texts; MaxSigners bounds its signers.
const (
	MaxSignTitleLen = 200
	MaxSignNoteLen  = 2000
	MaxSigners      = 500
)

// SignDocument is a document for signature. Its PDF never changes: SHA256 is the PDF's.
type SignDocument struct {
	ID          int64
	Title       string
	Note        string
	State       string
	SHA256      string
	CreatedBy   *int64
	CreatedAt   time.Time
	CompletedAt *time.Time
	CancelledAt *time.Time
	CancelledBy *int64
	// Source is the module that made the document for one person to sign ("" for an admin's document).
	Source string
}

// SignSource is a module whose documents people sign (SignDocument.Source).
type SignSource interface {
	// Ready refuses a signature the document can't take any more, before it is checked.
	Ready(ctx context.Context, docID int64) error
	// Signed runs in the transaction that completes the document; at is when the signature was uploaded.
	Signed(ctx context.Context, docID int64, at time.Time) error
	// Tell tells the signer what came of it, after the transaction.
	Tell(ctx context.Context, docID int64)
	// Path is the cabinet page of the document, "" when it has none.
	Path(ctx context.Context, docID int64) string
	// CountersignPath is the panel page where the document is countersigned.
	CountersignPath(ctx context.Context, docID int64) string
}

// SignSigner is a person who must sign a document. UserID is nil once their account is erased; Name is their name
// when the document was made.
type SignSigner struct {
	ID         int64
	DocumentID int64
	UserID     *int64
	Name       string
	AddedAt    time.Time
	// Role is "" for a person the document asks to sign, SignerSurveyor for the one who signs after them.
	Role string
}

// SignerSurveyor is the person who ran a survey and signs its voting sheets once their voters did (Countersign).
const SignerSurveyor = "surveyor"

// SignFile is a stored file of the module: a document's PDF (kind "document") or an uploaded signature, a file of
// the file store (owner "sign") tied to its document.
type SignFile struct {
	ID          int64
	FileID      int64
	DocumentID  int64
	Kind        string
	FileName    string
	ContentType string
	Size        int64
	SHA256      string
	StoredName  string
	UploadedBy  *int64
	UploadedAt  time.Time
}

// Sign file kinds.
const (
	SignFileDocument  = "document"
	SignFileSignature = "signature"
)

// Signature files' content types: a CAdES .p7s, a signed PDF (PAdES), an XML signature (XAdES, Дія's default .xml)
// and the two ASiC containers (a ZIP with the signed file and its XAdES or CAdES signature, ETSI EN 319 162).
const (
	ContentTypeSignature = "application/pkcs7-signature"
	ContentTypePDF       = "application/pdf"
	ContentTypeXAdES     = "application/xml"
	ContentTypeASiCE     = "application/vnd.etsi.asic-e+zip"
	ContentTypeASiCS     = "application/vnd.etsi.asic-s+zip"
)

// signatureExt maps the signature files' own content types to file extensions.
var signatureExt = map[string]string{ContentTypeSignature: "p7s", ContentTypeXAdES: "xml",
	ContentTypeASiCE: "asice", ContentTypeASiCS: "asics"}

// Ext is the stored file's extension.
func (f SignFile) Ext() string {
	if e, ok := signatureExt[f.ContentType]; ok {
		return e
	}
	return documentExt[f.ContentType]
}

// SignSignature is an uploaded signature and what its check found.
type SignSignature struct {
	ID         int64
	DocumentID int64
	SignerID   int64
	FileID     int64
	Status     string
	Reason     string
	Detail     string
	Format     string
	CertName   string
	CertIssuer string
	CertSerial string
	Qualified  bool
	QSCD       bool
	// SigningTime is the best proven time of the signature (a time-stamp's, else the claimed one).
	SigningTime *time.Time
	// TaxHash is the keyed hash of the certificate's tax number (never the number).
	TaxHash       string
	Report        json.RawMessage
	UploadedBy    *int64
	UploadedAt    time.Time
	CheckedAt     *time.Time
	CheckAttempts int
	NextCheckAt   *time.Time
	ReviewedBy    *int64
	ReviewedAt    *time.Time
}

// SignIdentity is whose certificate a person signs with, confirmed once by an admin.
type SignIdentity struct {
	UserID      int64
	TaxHash     string
	CertName    string
	ConfirmedBy *int64
	ConfirmedAt time.Time
}

// SignDocSummary is a document with its counts, for lists.
type SignDocSummary struct {
	SignDocument
	Signers int
	Signed  int
	// Confirm counts signatures waiting for an admin to confirm the signer's certificate.
	Confirm int
}

// SignRepo stores the module's documents, signers, files, signatures and identities.
type SignRepo interface {
	CreateDocument(ctx context.Context, d *SignDocument) error
	Document(ctx context.Context, id int64) (SignDocument, error)
	UpdateDocument(ctx context.Context, d SignDocument) error
	// Documents lists every document, newest first, with counts.
	Documents(ctx context.Context) ([]SignDocSummary, error)
	// DocumentsOf lists the documents a person must sign (not cancelled ones), newest first, with counts.
	DocumentsOf(ctx context.Context, userID int64) ([]SignDocSummary, error)

	AddSigner(ctx context.Context, s *SignSigner) error
	RemoveSigner(ctx context.Context, id int64) error
	Signers(ctx context.Context, documentID int64) ([]SignSigner, error)

	// CreateFile ties f.FileID to its document and sets f.ID.
	CreateFile(ctx context.Context, f *SignFile) error
	File(ctx context.Context, id int64) (SignFile, error)
	// Files lists a document's files, oldest first.
	Files(ctx context.Context, documentID int64) ([]SignFile, error)

	CreateSignature(ctx context.Context, s *SignSignature) error
	UpdateSignature(ctx context.Context, s SignSignature) error
	Signature(ctx context.Context, id int64) (SignSignature, error)
	// Signatures lists a document's signatures, oldest first.
	Signatures(ctx context.Context, documentID int64) ([]SignSignature, error)
	// DueChecks returns the signatures in "checking" whose next try is due.
	DueChecks(ctx context.Context, now time.Time, limit int) ([]SignSignature, error)

	Identity(ctx context.Context, userID int64) (SignIdentity, error)
	// IdentityByHash returns whoever's identity has the tax hash.
	IdentityByHash(ctx context.Context, taxHash string) (SignIdentity, error)
	SetIdentity(ctx context.Context, id SignIdentity) error
	DeleteIdentity(ctx context.Context, userID int64) error
}

// SignatureCheck is what the signature engine found, before the person is matched.
type SignatureCheck struct {
	// Outcome is CheckPassed, CheckFailed or CheckRetry (the check could not finish now; try again later).
	Outcome string
	// Reason is a SigReason* for a failed check; Detail the engine's own indication.
	Reason string
	Detail string
	Format string
	// The signer's certificate.
	CertName   string
	CertIssuer string
	CertSerial string
	// TaxID is the person's tax number (РНОКПП) from the certificate; it is hashed, never stored.
	TaxID       string
	Qualified   bool
	QSCD        bool
	SigningTime *time.Time
	// PAdES: the signature came inside a signed PDF (checked to be the document with only a signature added).
	PAdES  bool
	Report json.RawMessage
}

// Check outcomes.
const (
	CheckPassed = "passed"
	CheckFailed = "failed"
	CheckRetry  = "retry"
)

// SignatureVerifier checks a signature file against the document it must cover: CAdES, detached or with the
// document inside, one signer, a chain to a qualified provider on the trusted list, not revoked. An error is
// returned for a file that is not a signature at all.
type SignatureVerifier interface {
	VerifySignature(ctx context.Context, signature, document []byte) (SignatureCheck, error)
}

// Audit actions.
const (
	ActSignCreate          = "signatures.create"
	ActSignSigners         = "signatures.signers"
	ActSignCancel          = "signatures.cancel"
	ActSignUpload          = "signatures.upload"
	ActSignComplete        = "signatures.complete"
	ActSignIdentityConfirm = "signatures.identity_confirm"
	ActSignIdentityRefuse  = "signatures.identity_refuse"
	ActSignIdentityForget  = "signatures.identity_forget"
)

// SignDocTarget is the audit target of a document.
func SignDocTarget(id int64) string { return "sign_document:" + strconv.FormatInt(id, 10) }

// signatureType says what kind of signature file an upload is, by its first bytes: an ASiC container (a ZIP whose
// first entry "mimetype" names application/vnd.etsi.asic-e+zip or -s+zip), an XML signature (XAdES), a PDF with
// the signature inside (PAdES) or, otherwise, a CAdES .p7s. It gives the content type and the extension.
func signatureType(b []byte) (ctype, ext string) {
	head := b[:min(len(b), 512)]
	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")) && bytes.Contains(head, []byte("mimetype"+ContentTypeASiCE)):
		return ContentTypeASiCE, ".asice"
	case bytes.HasPrefix(head, []byte("PK\x03\x04")) && bytes.Contains(head, []byte("mimetype"+ContentTypeASiCS)):
		return ContentTypeASiCS, ".asics"
	case isPDF(b):
		return ContentTypePDF, ".pdf"
	}
	head = bytes.TrimLeft(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")), " \t\r\n")
	if bytes.HasPrefix(head, []byte("<")) && bytes.Contains(b[:min(len(b), 4096)], []byte("xmldsig#")) {
		return ContentTypeXAdES, ".xml"
	}
	return ContentTypeSignature, ".p7s"
}

// isPDF says whether an uploaded signature is a PDF with the signature inside (PAdES) rather than a .p7s.
func isPDF(b []byte) bool {
	return bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-"))
}
