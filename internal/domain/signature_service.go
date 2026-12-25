package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// SignatureService is the "documents for signature" module (#464).
type SignatureService struct {
	R       Repos
	Now     func() time.Time
	Modules *ModuleService
	Store   DocumentStore
	// Verifier checks signatures; nil refuses every upload (the engine did not start).
	Verifier SignatureVerifier
	// Secret keys the hash of a certificate's tax number. Changing it forgets every confirmed identity.
	Secret  []byte
	Privacy *PrivacyService
	// Notifier and I18n send the signers' and the admins' messages; nil sends none.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// PublicURL is the community's address, for links in messages ("" leaves them out).
	PublicURL string
	// FileAdded is told when a file is stored, so the document backup runs soon; nil: nothing.
	FileAdded func()
	// Copies draws copies with stamps; nil: none.
	Copies SignedCopyDrawer
	// Location is the community's time zone for the copies (nil: the server's).
	Location *time.Location
	// Sources are the modules that make documents for people to sign, by SignDocument.Source.
	Sources map[string]SignSource
}

// Def is the module's registry entry: off by default.
func (s *SignatureService) Def() ModuleDef {
	return ModuleDef{Code: SignaturesCode, NameKey: "modules.signatures.name", DescriptionKey: "modules.signatures.description",
		Nav: []ModuleNav{{Key: "signatures", Path: "/my/signatures", LabelKey: "cabinet.nav.signatures", Icon: "signatures"}},
		Purposes: []Purpose{{Code: PurposeSigning, Category: privacy.CategoryVerification, TitleKey: "privacy.purpose.signing.title",
			DescriptionKey: "privacy.purpose.signing.about",
			DataKeys:       []string{"privacy.data.certificateName", "privacy.data.taxNumberHash", "privacy.data.signatureFile"}}}}
}

// SignatureRetry is how long a check that could not finish waits before the next try; SignatureRetries is how
// many tries it gets (about a day) before the signature is rejected.
const (
	SignatureRetry   = 15 * time.Minute
	SignatureRetries = 96
)

func (s *SignatureService) audit(ctx context.Context, a Actor, action string, docID int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: SignDocTarget(docID), Details: a.AuditDetails(details), IP: a.IP})
}

// taxHash is the keyed hash of a tax number, as stored.
func (s *SignatureService) taxHash(taxID string) (string, error) {
	if len(s.Secret) == 0 {
		return "", errors.New("signatures: no app secret")
	}
	return hex.EncodeToString(HashSecret(s.Secret, "sign-tax:"+taxID)), nil
}

// ---- the panel ----

// SignDocInput is a new document: the PDF, its texts and who must sign (people and labels, expanded once).
type SignDocInput struct {
	Title    string
	Note     string
	File     UploadFile
	UserIDs  []int64
	LabelIDs []int64
}

// SignDocView is a document with its signers, their signatures and its files.
type SignDocView struct {
	SignDocument
	File       SignFile
	Signers    []SignSigner
	Signatures []SignSignature
	Files      []SignFile
}

// Documents lists every document.
func (s *SignatureService) Documents(ctx context.Context) ([]SignDocSummary, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return nil, err
	}
	docs, err := s.R.Signatures.Documents(ctx)
	// A module's own documents show here only while a first certificate waits for its check.
	return slices.DeleteFunc(docs, func(d SignDocSummary) bool { return d.Source != "" && d.Confirm == 0 }), err
}

func cleanSignTexts(v validation, title, note string) (string, string) {
	title = strings.Join(strings.Fields(title), " ")
	switch {
	case title == "":
		v.add("title", "required")
	case utf8.RuneCountInString(title) > MaxSignTitleLen:
		v.add("title", "too_long")
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxSignNoteLen {
		v.add("note", "too_long")
	}
	return title, note
}

// signerPeople expands people and labels into active people, in order, each once.
func (s *SignatureService) signerPeople(ctx context.Context, v validation, userIDs, labelIDs []int64) ([]User, error) {
	ids := slices.Clone(userIDs)
	for _, l := range labelIDs {
		if _, err := s.R.Labels.Get(ctx, l); err != nil {
			if errors.Is(err, ErrNotFound) {
				v.add("labelIds", "invalid")
				continue
			}
			return nil, err
		}
		ts, err := s.R.Labels.Targets(ctx, l)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			if t.Type == TargetUser {
				ids = append(ids, t.ID)
			}
		}
	}
	out, seen := []User{}, map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		u, err := s.R.Users.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			v.add("userIds", "invalid")
			continue
		}
		if err != nil {
			return nil, err
		}
		if u.Status != StatusActive {
			if slices.Contains(userIDs, id) {
				v.add("userIds", "inactive")
			}
			continue // a label's inactive holder is left out
		}
		out = append(out, u)
	}
	if len(out) > MaxSigners {
		v.add("signers", "too_many")
	}
	return out, nil
}

// Create makes a document from a PDF and freezes its signers.
func (s *SignatureService) Create(ctx context.Context, in SignDocInput, a Actor) (SignDocView, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocView{}, err
	}
	if s.Store == nil {
		return SignDocView{}, errors.New("signatures: no file store")
	}
	v := validation{}
	in.Title, in.Note = cleanSignTexts(v, in.Title, in.Note)
	contentType, name := checkDocumentFile(v, "file", in.File.Data, in.File.Name)
	if contentType != "" && contentType != "application/pdf" {
		v.add("file", "type")
	}
	people, err := s.signerPeople(ctx, v, in.UserIDs, in.LabelIDs)
	if err != nil {
		return SignDocView{}, err
	}
	if len(people) == 0 {
		v.add("signers", "required")
	}
	if err := v.err(); err != nil {
		return SignDocView{}, err
	}
	sum := sha256.Sum256(in.File.Data)
	now := s.Now()
	d := SignDocument{Title: in.Title, Note: in.Note, State: SignDocOpen, SHA256: hex.EncodeToString(sum[:]),
		CreatedBy: a.UserID, CreatedAt: now}
	f := SignFile{Kind: SignFileDocument, FileName: name, ContentType: contentType, Size: int64(len(in.File.Data)),
		SHA256: d.SHA256, UploadedBy: a.UserID, UploadedAt: now}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Signatures.CreateDocument(ctx, &d); err != nil {
			return err
		}
		for _, u := range people {
			if err := s.R.Signatures.AddSigner(ctx, &SignSigner{DocumentID: d.ID, UserID: &u.ID, Name: personName(u),
				AddedAt: now}); err != nil {
				return err
			}
		}
		if err := s.storeFile(ctx, &f, d.ID, in.File.Data); err != nil {
			return err
		}
		return s.audit(ctx, a, ActSignCreate, d.ID, map[string]any{"title": d.Title, "fileName": f.FileName,
			"sha256": d.SHA256, "signers": len(people)})
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Store.Remove(f.StoredName)
		}
		return SignDocView{}, err
	}
	s.fileAdded()
	for _, u := range people {
		s.tellSigner(ctx, u.ID, d)
	}
	return s.View(ctx, d.ID)
}

// storeFile puts f's bytes in the file store and ties them to document docID.
func (s *SignatureService) storeFile(ctx context.Context, f *SignFile, docID int64, data []byte) error {
	var by int64
	if f.UploadedBy != nil {
		by = *f.UploadedBy
	}
	sf := newFile(FileOwnerSign, by, f.FileName, f.ContentType, data, f.UploadedAt, true)
	err := putFile(ctx, s.R.Files, s.Store, &sf, data)
	f.FileID, f.DocumentID, f.StoredName = sf.ID, docID, sf.StoredName
	if err != nil {
		return err
	}
	return s.R.Signatures.CreateFile(ctx, f)
}

func (s *SignatureService) fileAdded() {
	if s.FileAdded != nil {
		s.FileAdded()
	}
}

// View returns a document with everything about it.
func (s *SignatureService) View(ctx context.Context, id int64) (SignDocView, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocView{}, err
	}
	return s.view(ctx, id)
}

func (s *SignatureService) view(ctx context.Context, id int64) (SignDocView, error) {
	d, err := s.R.Signatures.Document(ctx, id)
	if err != nil {
		return SignDocView{}, err
	}
	out := SignDocView{SignDocument: d}
	if out.Signers, err = s.R.Signatures.Signers(ctx, id); err != nil {
		return out, err
	}
	if out.Signatures, err = s.R.Signatures.Signatures(ctx, id); err != nil {
		return out, err
	}
	if out.Files, err = s.R.Signatures.Files(ctx, id); err != nil {
		return out, err
	}
	for _, f := range out.Files {
		if f.Kind == SignFileDocument {
			out.File = f
			break
		}
	}
	return out, nil
}

// started reports whether a signature other than a rejected one exists: then the signers are frozen.
func started(sigs []SignSignature) bool {
	return slices.ContainsFunc(sigs, func(g SignSignature) bool { return g.Status != SigRejected })
}

// SetSigners adds and removes signers of an open document nobody has signed yet.
func (s *SignatureService) SetSigners(ctx context.Context, id int64, add, addLabels, remove []int64, a Actor) (SignDocView, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocView{}, err
	}
	var added []int64
	var doc SignDocument
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cur, err := s.view(ctx, id)
		if err != nil {
			return err
		}
		doc = cur.SignDocument
		if cur.State != SignDocOpen || cur.Source != "" || started(cur.Signatures) {
			return ErrConflict
		}
		v := validation{}
		people, err := s.signerPeople(ctx, v, add, addLabels)
		if err != nil {
			return err
		}
		if err := v.err(); err != nil {
			return err
		}
		have := map[int64]SignSigner{}
		for _, sg := range cur.Signers {
			if sg.UserID != nil {
				have[*sg.UserID] = sg
			}
		}
		removed := 0
		for _, uid := range remove {
			if sg, ok := have[uid]; ok {
				if err := s.R.Signatures.RemoveSigner(ctx, sg.ID); err != nil {
					return err
				}
				delete(have, uid)
				removed++
			}
		}
		for _, u := range people {
			if _, ok := have[u.ID]; ok {
				continue
			}
			if err := s.R.Signatures.AddSigner(ctx, &SignSigner{DocumentID: id, UserID: &u.ID, Name: personName(u),
				AddedAt: s.Now()}); err != nil {
				return err
			}
			have[u.ID] = SignSigner{}
			added = append(added, u.ID)
		}
		if len(have) == 0 {
			return &ValidationError{Fields: map[string]string{"signers": "required"}}
		}
		if len(have) > MaxSigners {
			return &ValidationError{Fields: map[string]string{"signers": "too_many"}}
		}
		return s.audit(ctx, a, ActSignSigners, id, map[string]any{"added": len(added), "removed": removed})
	})
	if err != nil {
		return SignDocView{}, err
	}
	for _, uid := range added {
		s.tellSigner(ctx, uid, doc)
	}
	return s.view(ctx, id)
}

// Cancel closes an open document; nobody signs it any more.
func (s *SignatureService) Cancel(ctx context.Context, id int64, a Actor) (SignDocView, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocView{}, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.R.Signatures.Document(ctx, id)
		if err != nil {
			return err
		}
		if d.State != SignDocOpen || d.Source != "" { // a module's document is its own to close
			return ErrConflict
		}
		now := s.Now()
		d.State, d.CancelledAt, d.CancelledBy = SignDocCancelled, &now, a.UserID
		if err := s.R.Signatures.UpdateDocument(ctx, d); err != nil {
			return err
		}
		sigs, err := s.R.Signatures.Signatures(ctx, id)
		if err != nil {
			return err
		}
		for _, g := range sigs {
			if g.Status == SigChecking || g.Status == SigConfirm {
				g.Status, g.Reason, g.NextCheckAt = SigRejected, SigReasonClosed, nil
				if err := s.R.Signatures.UpdateSignature(ctx, g); err != nil {
					return err
				}
			}
		}
		return s.audit(ctx, a, ActSignCancel, id, nil)
	})
	if err != nil {
		return SignDocView{}, err
	}
	return s.view(ctx, id)
}

// Review confirms (or refuses) that the certificate of a person's first signature is theirs. Confirming stores the
// keyed hash of its tax number on the person; every later signature of theirs must carry the same number.
func (s *SignatureService) Review(ctx context.Context, sigID int64, confirm bool, a Actor) (SignDocView, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocView{}, err
	}
	var g SignSignature
	var doc SignDocument
	var signer SignSigner
	completed := false
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if g, err = s.R.Signatures.Signature(ctx, sigID); err != nil {
			return err
		}
		if doc, err = s.R.Signatures.Document(ctx, g.DocumentID); err != nil {
			return err
		}
		if signer, err = s.signer(ctx, g.DocumentID, g.SignerID); err != nil {
			return err
		}
		if g.Status != SigConfirm || !takesSignature(doc, signer) {
			return ErrConflict
		}
		if signer.UserID == nil {
			return ErrConflict
		}
		if a.UserID != nil && *a.UserID == *signer.UserID {
			return ErrForbidden // nobody confirms their own certificate
		}
		now := s.Now()
		g.ReviewedBy, g.ReviewedAt = a.UserID, &now
		if !confirm {
			g.Status, g.Reason = SigRejected, SigReasonNotConfirmed
			if err := s.R.Signatures.UpdateSignature(ctx, g); err != nil {
				return err
			}
			return s.audit(ctx, a, ActSignIdentityRefuse, doc.ID, map[string]any{"signature": g.ID,
				"user": *signer.UserID, "certName": g.CertName})
		}
		if other, err := s.R.Signatures.IdentityByHash(ctx, g.TaxHash); err == nil && other.UserID != *signer.UserID {
			return &ValidationError{Fields: map[string]string{"signature": "other_person"}}
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if cur, err := s.R.Signatures.Identity(ctx, *signer.UserID); err == nil && cur.TaxHash != g.TaxHash {
			return &ValidationError{Fields: map[string]string{"signature": "other_person"}}
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.R.Signatures.SetIdentity(ctx, SignIdentity{UserID: *signer.UserID, TaxHash: g.TaxHash,
			CertName: g.CertName, ConfirmedBy: a.UserID, ConfirmedAt: now}); err != nil {
			return err
		}
		g.Status = SigValid
		if err := s.R.Signatures.UpdateSignature(ctx, g); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActSignIdentityConfirm, doc.ID, map[string]any{"signature": g.ID,
			"user": *signer.UserID, "certName": g.CertName}); err != nil {
			return err
		}
		completed, err = s.completeIfDone(ctx, &doc)
		return err
	})
	if err != nil {
		return SignDocView{}, err
	}
	s.tellResult(ctx, signer, doc, g)
	if completed {
		s.tellCompleted(ctx, doc)
	}
	// The person's other signatures waiting for the same confirmation are settled by it.
	if confirm {
		s.settleWaiting(ctx, *signer.UserID, g.ID)
	}
	return s.view(ctx, doc.ID)
}

// ForgetIdentity drops a person's confirmed certificate (it was wrong, or they got a new tax number): their next
// signature is confirmed again.
func (s *SignatureService) ForgetIdentity(ctx context.Context, userID int64, a Actor) error {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Signatures.DeleteIdentity(ctx, userID); err != nil {
			return err
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActSignIdentityForget,
			Target: UserTarget(userID), Details: a.AuditDetails(nil), IP: a.IP})
	})
}

// Identity returns a person's confirmed certificate name, if any.
func (s *SignatureService) Identity(ctx context.Context, userID int64) (*SignIdentity, error) {
	id, err := s.R.Signatures.Identity(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// settleWaiting re-matches a person's other signatures waiting for confirmation, once one was confirmed.
func (s *SignatureService) settleWaiting(ctx context.Context, userID, except int64) {
	docs, err := s.R.Signatures.DocumentsOf(ctx, userID)
	if err != nil {
		return
	}
	for _, d := range docs {
		if d.Confirm == 0 {
			continue
		}
		sigs, err := s.R.Signatures.Signatures(ctx, d.ID)
		if err != nil {
			continue
		}
		for _, g := range sigs {
			if g.ID == except || g.Status != SigConfirm {
				continue
			}
			sg, err := s.signer(ctx, d.ID, g.SignerID)
			if err != nil || sg.UserID == nil || *sg.UserID != userID {
				continue
			}
			_ = s.rematch(ctx, g.ID)
		}
	}
}

// rematch settles a waiting signature against the person's identity confirmed meanwhile.
func (s *SignatureService) rematch(ctx context.Context, sigID int64) error {
	var g SignSignature
	var doc SignDocument
	var signer SignSigner
	completed := false
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if g, err = s.R.Signatures.Signature(ctx, sigID); err != nil {
			return err
		}
		if doc, err = s.R.Signatures.Document(ctx, g.DocumentID); err != nil {
			return err
		}
		if signer, err = s.signer(ctx, g.DocumentID, g.SignerID); err != nil {
			return err
		}
		if g.Status != SigConfirm || !takesSignature(doc, signer) || signer.UserID == nil {
			return ErrConflict
		}
		id, err := s.R.Signatures.Identity(ctx, *signer.UserID)
		if err != nil {
			return err
		}
		if id.TaxHash == g.TaxHash {
			g.Status = SigValid
		} else {
			g.Status, g.Reason = SigRejected, SigReasonOtherPerson
		}
		if err := s.R.Signatures.UpdateSignature(ctx, g); err != nil {
			return err
		}
		completed, err = s.completeIfDone(ctx, &doc)
		return err
	})
	if err != nil {
		return err
	}
	s.tellResult(ctx, signer, doc, g)
	if completed {
		s.tellCompleted(ctx, doc)
	}
	return nil
}

func (s *SignatureService) signer(ctx context.Context, docID, signerID int64) (SignSigner, error) {
	ss, err := s.R.Signatures.Signers(ctx, docID)
	if err != nil {
		return SignSigner{}, err
	}
	for _, sg := range ss {
		if sg.ID == signerID {
			return sg, nil
		}
	}
	return SignSigner{}, ErrNotFound
}

// completeIfDone marks the document signed when every signer has a valid signature.
func (s *SignatureService) completeIfDone(ctx context.Context, d *SignDocument) (bool, error) {
	if d.State != SignDocOpen {
		return false, nil
	}
	signers, err := s.R.Signatures.Signers(ctx, d.ID)
	if err != nil {
		return false, err
	}
	sigs, err := s.R.Signatures.Signatures(ctx, d.ID)
	if err != nil {
		return false, err
	}
	for _, sg := range signers {
		if !slices.ContainsFunc(sigs, func(g SignSignature) bool { return g.SignerID == sg.ID && g.Status == SigValid }) {
			return false, nil
		}
	}
	now := s.Now()
	d.State, d.CompletedAt = SignDocSigned, &now
	if err := s.R.Signatures.UpdateDocument(ctx, *d); err != nil {
		return false, err
	}
	if err := s.audit(ctx, Actor{}, ActSignComplete, d.ID, nil); err != nil {
		return false, err
	}
	if src := s.Sources[d.Source]; src != nil {
		i := slices.IndexFunc(sigs, func(g SignSignature) bool { return g.Status == SigValid })
		if i < 0 {
			return false, ErrConflict
		}
		return true, src.Signed(ctx, d.ID, sigs[i].UploadedAt)
	}
	return true, nil
}

// OpenFile opens a file of a document for the panel.
func (s *SignatureService) OpenFile(ctx context.Context, docID, fileID int64) (SignFile, io.ReadCloser, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignFile{}, nil, err
	}
	return s.openFile(ctx, docID, fileID)
}

func (s *SignatureService) openFile(ctx context.Context, docID, fileID int64) (SignFile, io.ReadCloser, error) {
	if s.Store == nil {
		return SignFile{}, nil, ErrNotFound
	}
	f, err := s.R.Signatures.File(ctx, fileID)
	if err != nil {
		return SignFile{}, nil, err
	}
	if f.DocumentID != docID || f.StoredName == "" {
		return SignFile{}, nil, ErrNotFound
	}
	body, err := s.Store.Open(f.StoredName)
	return f, body, err
}

func (s *SignatureService) readFile(ctx context.Context, docID, fileID int64) (SignFile, []byte, error) {
	f, body, err := s.openFile(ctx, docID, fileID)
	if err != nil {
		return f, nil, err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(body)
	return f, data, err
}

// ---- the signer ----

// MyDocuments lists the documents the person must sign.
func (s *SignatureService) MyDocuments(ctx context.Context, u User) ([]SignDocSummary, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return nil, err
	}
	docs, err := s.R.Signatures.DocumentsOf(ctx, u.ID)
	return slices.DeleteFunc(docs, func(d SignDocSummary) bool { return d.Source != "" }), err
}

// CreateFor makes a module's document for one person to sign. tie runs in the same transaction with its id.
func (s *SignatureService) CreateFor(ctx context.Context, source, title string, u User, name string, pdf []byte, tie func(ctx context.Context, docID int64) error) (SignDocument, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocument{}, err
	}
	if s.Store == nil {
		return SignDocument{}, ErrTryLater
	}
	sum := sha256.Sum256(pdf)
	now := s.Now()
	d := SignDocument{Title: title, State: SignDocOpen, SHA256: hex.EncodeToString(sum[:]), CreatedBy: &u.ID, CreatedAt: now, Source: source}
	f := SignFile{Kind: SignFileDocument, FileName: name, ContentType: ContentTypePDF, Size: int64(len(pdf)), SHA256: d.SHA256,
		UploadedBy: &u.ID, UploadedAt: now}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Signatures.CreateDocument(ctx, &d); err != nil {
			return err
		}
		if err := s.R.Signatures.AddSigner(ctx, &SignSigner{DocumentID: d.ID, UserID: &u.ID, Name: personName(u), AddedAt: now}); err != nil {
			return err
		}
		if err := s.storeFile(ctx, &f, d.ID, pdf); err != nil {
			return err
		}
		return tie(ctx, d.ID)
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Store.Remove(f.StoredName)
		}
		return SignDocument{}, err
	}
	s.fileAdded()
	return d, nil
}

// DropUnsigned cancels a module's document nobody signed yet; ErrConflict when a signature stands or is being checked.
func (s *SignatureService) DropUnsigned(ctx context.Context, docID int64) error {
	d, err := s.R.Signatures.Document(ctx, docID)
	if err != nil {
		return err
	}
	if d.State == SignDocCancelled {
		return nil
	}
	sigs, err := s.R.Signatures.Signatures(ctx, docID)
	if err != nil {
		return err
	}
	if d.State != SignDocOpen || started(sigs) {
		return ErrConflict
	}
	now := s.Now()
	d.State, d.CancelledAt = SignDocCancelled, &now
	return s.R.Signatures.UpdateDocument(ctx, d)
}

// MySignDoc is a document as one signer sees it: their own signatures only.
type MySignDoc struct {
	SignDocument
	File       SignFile
	Signers    int
	Signed     int
	Signatures []SignSignature
}

// myDoc loads a document the person must sign (cancelled ones are not shown).
func (s *SignatureService) myDoc(ctx context.Context, u User, id int64) (SignDocView, SignSigner, error) {
	if err := s.Modules.Require(ctx, SignaturesCode); err != nil {
		return SignDocView{}, SignSigner{}, err
	}
	v, err := s.view(ctx, id)
	if err != nil {
		return v, SignSigner{}, err
	}
	for _, sg := range v.Signers {
		if sg.Role == "" && sg.UserID != nil && *sg.UserID == u.ID && v.State != SignDocCancelled {
			return v, sg, nil
		}
	}
	return SignDocView{}, SignSigner{}, ErrNotFound
}

// MyDocument returns a document the person must sign.
func (s *SignatureService) MyDocument(ctx context.Context, u User, id int64) (MySignDoc, error) {
	v, me, err := s.myDoc(ctx, u, id)
	if err != nil {
		return MySignDoc{}, err
	}
	out := MySignDoc{SignDocument: v.SignDocument, File: v.File, Signatures: []SignSignature{}}
	asked := map[int64]bool{}
	for _, sg := range v.Signers {
		asked[sg.ID] = sg.Role == ""
		if sg.Role == "" {
			out.Signers++
		}
	}
	for _, g := range v.Signatures {
		if g.Status == SigValid && asked[g.SignerID] {
			out.Signed++
		}
		if g.SignerID == me.ID {
			g.Report, g.TaxHash = nil, ""
			out.Signatures = append(out.Signatures, g)
		}
	}
	return out, nil
}

// MyPDF opens the PDF of a document the person must sign.
func (s *SignatureService) MyPDF(ctx context.Context, u User, id int64) (SignFile, io.ReadCloser, error) {
	v, _, err := s.myDoc(ctx, u, id)
	if err != nil {
		return SignFile{}, nil, err
	}
	return s.openFile(ctx, id, v.File.ID)
}

// MaxSignatureSize bounds an uploaded signature file (a detached one is a few KB; one with the PDF inside is larger).
const MaxSignatureSize = MaxDocumentSize + 1<<20

// takesSignature reports whether a signature of the signer can still be settled: an open document takes everyone's, and
// a surveyor signs once the voters did.
func takesSignature(d SignDocument, sg SignSigner) bool {
	if sg.Role == SignerSurveyor {
		return d.State == SignDocSigned
	}
	return d.State == SignDocOpen
}

// Sign takes the person's signature of the document and checks it at once. The answer is the signature as checked:
// valid, waiting for an admin to confirm the certificate is theirs, still checking, or rejected with a reason.
func (s *SignatureService) Sign(ctx context.Context, u User, id int64, in UploadFile) (SignSignature, error) {
	v, me, err := s.myDoc(ctx, u, id)
	if err != nil {
		return SignSignature{}, err
	}
	if v.State != SignDocOpen {
		return SignSignature{}, ErrConflict
	}
	for _, g := range v.Signatures {
		if g.SignerID == me.ID && g.Status != SigRejected {
			return SignSignature{}, &ValidationError{Fields: map[string]string{"file": "already_" + g.Status}}
		}
	}
	if src := s.Sources[v.Source]; src != nil {
		if err := src.Ready(ctx, id); err != nil {
			return SignSignature{}, err
		}
	}
	return s.take(ctx, u, v, me, in)
}

// Countersign takes the surveyor's signature under a module's document its signer has signed. The module says who may.
// One such signature stands on a document.
func (s *SignatureService) Countersign(ctx context.Context, u User, id int64, in UploadFile) (SignSignature, error) {
	v, err := s.View(ctx, id)
	if err != nil {
		return SignSignature{}, err
	}
	if v.Source == "" || v.State != SignDocSigned {
		return SignSignature{}, ErrConflict
	}
	me := SignSigner{DocumentID: id, UserID: &u.ID, Name: personName(u), Role: SignerSurveyor}
	for _, sg := range v.Signers {
		if sg.Role != SignerSurveyor {
			continue
		}
		if sg.UserID != nil && *sg.UserID == u.ID {
			me = sg
		}
		for _, g := range v.Signatures {
			if g.SignerID == sg.ID && g.Status != SigRejected {
				return SignSignature{}, &ValidationError{Fields: map[string]string{"file": "already_" + g.Status}}
			}
		}
	}
	return s.take(ctx, u, v, me, in)
}

// take checks a signature file and keeps it with what the check found. me is stored when it is not yet (ID 0).
func (s *SignatureService) take(ctx context.Context, u User, v SignDocView, me SignSigner, in UploadFile) (SignSignature, error) {
	id := v.ID
	if s.Privacy != nil {
		if err := s.Privacy.Require(ctx, u.ID, PurposeSigning, s.userLoc(ctx, u)); err != nil {
			return SignSignature{}, err
		}
	}
	switch {
	case len(in.Data) == 0:
		return SignSignature{}, &ValidationError{Fields: map[string]string{"file": "required"}}
	case len(in.Data) > MaxSignatureSize:
		return SignSignature{}, &ValidationError{Fields: map[string]string{"file": "size"}}
	case s.Verifier == nil || s.Store == nil:
		return SignSignature{}, ErrTryLater
	}
	_, name := checkDocumentFile(validation{}, "file", in.Data, in.Name)
	ctype, ext := signatureType(in.Data)
	if !strings.HasSuffix(strings.ToLower(name), ext) {
		name += ext
	}
	_, pdf, err := s.readFile(ctx, id, v.File.ID)
	if err != nil {
		return SignSignature{}, err
	}
	if sum := sha256.Sum256(pdf); hex.EncodeToString(sum[:]) != v.SHA256 {
		return SignSignature{}, fmt.Errorf("signatures: document %d's file does not match its hash", id)
	}
	check, verr := s.Verifier.VerifySignature(ctx, in.Data, pdf)
	if verr != nil {
		return SignSignature{}, &ValidationError{Fields: map[string]string{"file": SigReasonUnreadable}}
	}
	sum := sha256.Sum256(in.Data)
	now := s.Now()
	f := SignFile{Kind: SignFileSignature, FileName: name, ContentType: ctype, Size: int64(len(in.Data)),
		SHA256: hex.EncodeToString(sum[:]), UploadedBy: &u.ID, UploadedAt: now}
	g := SignSignature{DocumentID: id, UploadedBy: &u.ID, UploadedAt: now}
	doc := v.SignDocument
	completed := false
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		// The check takes a while: the document may have been closed meanwhile.
		if doc, err = s.R.Signatures.Document(ctx, id); err != nil {
			return err
		}
		if !takesSignature(doc, me) {
			return ErrConflict
		}
		if me.ID == 0 {
			me.AddedAt = now
			if err := s.R.Signatures.AddSigner(ctx, &me); err != nil {
				return err
			}
		}
		g.SignerID = me.ID
		if err := s.storeFile(ctx, &f, id, in.Data); err != nil {
			return err
		}
		g.FileID = f.ID
		if err := s.apply(ctx, &g, check, u.ID); err != nil {
			return err
		}
		if err := s.R.Signatures.CreateSignature(ctx, &g); err != nil {
			return err
		}
		if err := s.audit(ctx, Actor{UserID: &u.ID}, ActSignUpload, id, map[string]any{"signature": g.ID,
			"status": g.Status, "reason": g.Reason, "certName": g.CertName, "sha256": f.SHA256}); err != nil {
			return err
		}
		if g.Status == SigValid {
			completed, err = s.completeIfDone(ctx, &doc)
		}
		return err
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Store.Remove(f.StoredName)
		}
		return SignSignature{}, err
	}
	s.fileAdded()
	if g.Status == SigConfirm {
		s.tellConfirm(ctx, doc, me)
	}
	if completed {
		s.tellCompleted(ctx, doc)
	}
	g.Report, g.TaxHash = nil, ""
	return g, nil
}

// apply records a check's outcome on a signature and matches the certificate to the person (userID).
func (s *SignatureService) apply(ctx context.Context, g *SignSignature, c SignatureCheck, userID int64) error {
	now := s.Now()
	g.CheckedAt = &now
	g.CheckAttempts++
	g.Format, g.CertName, g.CertIssuer, g.CertSerial = c.Format, c.CertName, c.CertIssuer, c.CertSerial
	g.Qualified, g.QSCD, g.SigningTime, g.Report = c.Qualified, c.QSCD, c.SigningTime, c.Report
	g.Reason, g.Detail, g.NextCheckAt = "", c.Detail, nil
	switch c.Outcome {
	case CheckRetry:
		if g.CheckAttempts >= SignatureRetries {
			g.Status, g.Reason = SigRejected, SigReasonUncheckable
			return nil
		}
		next := now.Add(SignatureRetry)
		g.Status, g.NextCheckAt = SigChecking, &next
		return nil
	case CheckPassed:
	default:
		g.Status, g.Reason = SigRejected, c.Reason
		if g.Reason == "" {
			g.Reason = SigReasonFailed
		}
		return nil
	}
	switch {
	case !c.Qualified:
		g.Status, g.Reason = SigRejected, SigReasonNotQualified
		return nil
	case c.TaxID == "":
		g.Status, g.Reason = SigRejected, SigReasonNoTaxID
		return nil
	}
	h, err := s.taxHash(c.TaxID)
	if err != nil {
		return err
	}
	g.TaxHash = h
	id, err := s.R.Signatures.Identity(ctx, userID)
	switch {
	case err == nil && id.TaxHash == h:
		g.Status = SigValid
	case err == nil:
		g.Status, g.Reason = SigRejected, SigReasonOtherPerson
	case errors.Is(err, ErrNotFound):
		other, oerr := s.R.Signatures.IdentityByHash(ctx, h)
		switch {
		case oerr == nil && other.UserID != userID:
			g.Status, g.Reason = SigRejected, SigReasonOtherPerson
		case oerr == nil || errors.Is(oerr, ErrNotFound):
			g.Status = SigConfirm
		default:
			return oerr
		}
	default:
		return err
	}
	return nil
}

// RecheckDue tries again the checks that could not finish. It returns how many it tried.
func (s *SignatureService) RecheckDue(ctx context.Context) (int, error) {
	if on, err := s.Modules.Enabled(ctx, SignaturesCode); err != nil || !on || s.Verifier == nil {
		return 0, err
	}
	due, err := s.R.Signatures.DueChecks(ctx, s.Now(), 20)
	if err != nil {
		return 0, err
	}
	for _, g := range due {
		if err := s.recheck(ctx, g); err != nil && !errors.Is(err, ErrConflict) {
			return 0, err
		}
	}
	return len(due), nil
}

func (s *SignatureService) recheck(ctx context.Context, g SignSignature) error {
	doc, err := s.R.Signatures.Document(ctx, g.DocumentID)
	if err != nil {
		return err
	}
	signer, err := s.signer(ctx, g.DocumentID, g.SignerID)
	if err != nil {
		return err
	}
	files, err := s.R.Signatures.Files(ctx, g.DocumentID)
	if err != nil {
		return err
	}
	var pdfID int64
	for _, f := range files {
		if f.Kind == SignFileDocument {
			pdfID = f.ID
		}
	}
	_, pdf, err := s.readFile(ctx, g.DocumentID, pdfID)
	if err != nil {
		return err
	}
	_, sig, err := s.readFile(ctx, g.DocumentID, g.FileID)
	if err != nil {
		return err
	}
	check, verr := s.Verifier.VerifySignature(ctx, sig, pdf)
	if verr != nil {
		check = SignatureCheck{Outcome: CheckFailed, Reason: SigReasonUnreadable}
	}
	completed := false
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cur, err := s.R.Signatures.Signature(ctx, g.ID)
		if err != nil {
			return err
		}
		if cur.Status != SigChecking {
			return ErrConflict
		}
		g = cur
		switch {
		case !takesSignature(doc, signer):
			g.Status, g.Reason, g.NextCheckAt = SigRejected, SigReasonClosed, nil
		case signer.UserID == nil:
			g.Status, g.Reason, g.NextCheckAt = SigRejected, SigReasonOtherPerson, nil
		default:
			if err := s.apply(ctx, &g, check, *signer.UserID); err != nil {
				return err
			}
		}
		if err := s.R.Signatures.UpdateSignature(ctx, g); err != nil {
			return err
		}
		if g.Status == SigValid {
			completed, err = s.completeIfDone(ctx, &doc)
		}
		return err
	})
	if err != nil {
		return err
	}
	if g.Status != SigChecking && signer.Role != SignerSurveyor { // a surveyor signs many at once and sees them all in the panel
		s.tellResult(ctx, signer, doc, g)
	}
	if g.Status == SigConfirm {
		s.tellConfirm(ctx, doc, signer)
	}
	if completed {
		s.tellCompleted(ctx, doc)
	}
	return nil
}

// RunChecks retries due checks every minute until ctx ends.
func (s *SignatureService) RunChecks(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_, _ = s.RecheckDue(ctx)
		}
	}
}

// PersonNames are what an admin compares a certificate's name with before confirming it: the person's name in the
// system and the names on the owner records tied to them.
func (s *SignatureService) PersonNames(ctx context.Context, userID int64) (string, []string, error) {
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	names := []string{}
	if s.R.Property != nil {
		owners, err := s.R.Property.OwnersByUser(ctx, userID)
		if err != nil {
			return "", nil, err
		}
		for _, o := range owners {
			if o.Name != "" && !slices.Contains(names, o.Name) {
				names = append(names, o.Name)
			}
		}
	}
	return personName(u), names, nil
}

// EraseSigner forgets a person's confirmed certificate when they are erased. The documents they signed keep their
// signatures and the name they signed under: a signed document is the community's record.
func (s *SignatureService) EraseSigner(ctx context.Context, userID int64) error {
	return s.R.Signatures.DeleteIdentity(ctx, userID)
}

// ConfirmCount is how many signatures wait for the viewer to confirm a certificate (0 while the module is off or
// without signatures.manage).
func (s *SignatureService) ConfirmCount(ctx context.Context, u User) (int, error) {
	if on, err := s.Modules.Enabled(ctx, SignaturesCode); err != nil || !on || !u.Can(PermSignaturesManage) {
		return 0, err
	}
	docs, err := s.R.Signatures.Documents(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range docs {
		n += d.Confirm
	}
	return n, nil
}
