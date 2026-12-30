package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxDocumentSize is the largest document file: 10 MB (design call 9).
const MaxDocumentSize = 10 << 20

const maxDocumentName = 200

// DocumentStore keeps the documents' files, outside the database.
type DocumentStore interface {
	// Put writes a new file atomically (temporary file, then rename).
	Put(name string, data []byte) error
	Open(name string) (io.ReadCloser, error)
	// Remove deletes a file; a missing one is not an error.
	Remove(name string) error
	Exists(name string) bool
}

// UploadInput is a new document of a premise and the records it backs.
type UploadInput struct {
	PremiseID    int64
	Kind         DocumentKind
	FileName     string
	Data         []byte
	OwnershipIDs []int64
	POAIDs       []int64
	// AttestationDocumentID is the attestation text the uploader confirmed: that they may hand over the papers'
	// people's data. An admin needs it for papers of someone else while the rules have such a text.
	AttestationDocumentID int64
}

// SniffDocument returns the content type of a document file when it is one of the allowed ones (PDF, JPEG,
// PNG, WebP), judged by its bytes, never by its name.
func SniffDocument(data []byte) (string, bool) {
	t := http.DetectContentType(data)
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = t[:i]
	}
	_, ok := documentExt[t]
	return t, ok
}

// checkDocumentFile checks a file's bytes (not empty, at most 10 MB, an allowed type by its bytes) under field, and
// returns its content type and its name cleaned of any path, cut to 200 characters.
func checkDocumentFile(v validation, field string, data []byte, fileName string) (string, string) {
	contentType := ""
	switch {
	case len(data) == 0:
		v.add(field, "required")
	case len(data) > MaxDocumentSize:
		v.add(field, "size")
	default:
		t, ok := SniffDocument(data)
		if !ok {
			v.add(field, "type")
		}
		contentType = t
	}
	return contentType, cleanFileName(fileName)
}

// cleanFileName is a file's name without any path, cut to 200 characters.
func cleanFileName(fileName string) string {
	name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(fileName, `\`, "/")))
	if name == "." || name == "/" || name == "" {
		name = "document"
	}
	if utf8.RuneCountInString(name) > maxDocumentName {
		name = string([]rune(name)[:maxDocumentName])
	}
	return name
}

func documentDetails(d Document) map[string]any {
	return map[string]any{"premise": d.PremiseID, "kind": d.Kind, "fileName": d.FileName, "contentType": d.ContentType,
		"size": d.Size, "sha256": d.SHA256}
}

// checkRecordsOf checks that the records exist and are of the premise.
func (s *PropertyService) checkRecordsOf(ctx context.Context, premiseID int64, ownershipIDs, poaIDs []int64) error {
	for _, id := range ownershipIDs {
		o, err := s.R.Property.Ownership(ctx, id)
		if errors.Is(err, ErrNotFound) || (err == nil && o.PremiseID != premiseID) {
			return &ValidationError{Fields: map[string]string{"ownershipIds": "other_premise"}}
		} else if err != nil {
			return err
		}
	}
	for _, id := range poaIDs {
		p, err := s.R.Property.POA(ctx, id)
		if errors.Is(err, ErrNotFound) || (err == nil && p.PremiseID != premiseID) {
			return &ValidationError{Fields: map[string]string{"poaIds": "other_premise"}}
		} else if err != nil {
			return err
		}
	}
	return nil
}

// Upload stores a document an admin uploads for a premise and links it to records of that premise. Papers of
// someone else need the admin's attestation (see attestTargets). Linking never changes a record's state.
func (s *PropertyService) Upload(ctx context.Context, in UploadInput, a Actor) (Document, error) {
	if err := s.require(ctx); err != nil {
		return Document{}, err
	}
	var out Document
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.checkRecordsOf(ctx, in.PremiseID, in.OwnershipIDs, in.POAIDs); err != nil {
			return err
		}
		targets, err := s.attestTargets(ctx, in.OwnershipIDs, in.POAIDs, a.UserID, a)
		if err != nil {
			return err
		}
		if len(in.OwnershipIDs)+len(in.POAIDs) == 0 {
			targets = []attestTarget{{}} // papers of nobody yet: still someone's
		}
		if err := s.needAttestation(ctx, targets, in.AttestationDocumentID); err != nil {
			return err
		}
		if err := s.notUploaded(ctx, in.PremiseID, in.Data); err != nil {
			return err
		}
		d, err := s.upload(ctx, in, a)
		if err != nil {
			return err
		}
		out = d
		for i := range targets {
			if targets[i].ref == "" {
				targets[i].ref = "document:" + strconv.FormatInt(d.ID, 10)
			}
		}
		return s.attest(ctx, targets, in.AttestationDocumentID, a)
	})
	if err != nil {
		if out.StoredName != "" {
			_ = s.Store.Remove(out.StoredName)
		}
		return Document{}, err
	}
	if s.WakeBackup != nil {
		s.WakeBackup()
	}
	return out, nil
}

// notUploaded refuses a file the premise already has (same SHA-256, not deleted) with file: already_uploaded: one
// scan backs any number of records by linking it, and a second copy could not be told apart from the first. A
// resident's submission from the cabinet is not checked: they cannot see or link the premise's documents.
func (s *PropertyService) notUploaded(ctx context.Context, premiseID int64, data []byte) error {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	docs, err := s.R.Property.DocumentsByPremise(ctx, premiseID)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if !d.Deleted() && d.SHA256 == hash {
			return &ValidationError{Fields: map[string]string{"file": "already_uploaded"}}
		}
	}
	return nil
}

// upload stores a document of a premise and links it to records of that premise. The file goes to the store,
// its one encrypted copy to the backup (in the background, woken by the caller).
func (s *PropertyService) upload(ctx context.Context, in UploadInput, a Actor) (Document, error) {
	v := validation{}
	if !in.Kind.Valid() {
		v.add("kind", "invalid")
	}
	contentType, name := checkDocumentFile(v, "file", in.Data, in.FileName)
	if err := v.err(); err != nil {
		return Document{}, err
	}
	var by int64
	if a.UserID != nil {
		by = *a.UserID
	}
	d := Document{PremiseID: in.PremiseID, Kind: in.Kind}
	written := ""
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Premises.Get(ctx, in.PremiseID); errors.Is(err, ErrNotFound) {
			return &ValidationError{Fields: map[string]string{"premiseId": "not_found"}}
		} else if err != nil {
			return err
		}
		if err := s.checkRecordsOf(ctx, in.PremiseID, in.OwnershipIDs, in.POAIDs); err != nil {
			return err
		}
		f := newFile(FileOwnerProperty, by, name, contentType, in.Data, s.Now(), true)
		err := putFile(ctx, s.R.Files, s.Store, &f, in.Data)
		written = f.StoredName
		if err != nil {
			return err
		}
		d.FileID, d.FileName, d.ContentType, d.Size, d.SHA256 = f.ID, f.FileName, f.ContentType, f.Size, f.SHA256
		d.StoredName, d.UploadedBy, d.UploadedAt = f.StoredName, f.UploadedBy, f.UploadedAt
		if err := s.R.Property.CreateDocument(ctx, &d); err != nil {
			return err
		}
		for _, id := range in.OwnershipIDs {
			if err := s.R.Property.Link(ctx, d.ID, &id, nil); err != nil {
				return err
			}
		}
		for _, id := range in.POAIDs {
			if err := s.R.Property.Link(ctx, d.ID, nil, &id); err != nil {
				return err
			}
		}
		details := documentDetails(d)
		details["ownerships"], details["poas"] = nonNil(in.OwnershipIDs), nonNil(in.POAIDs)
		if err := s.audit(ctx, a, ActDocumentUploaded, DocumentTarget(d.ID), details); err != nil {
			return err
		}
		d, err = s.R.Property.Document(ctx, d.ID)
		return err
	})
	if err != nil {
		if written != "" {
			_ = s.Store.Remove(written)
		}
		return Document{}, err
	}
	return d, nil
}

func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// lastOfVerified reports whether removing document docID from the records it backs would leave a verified
// record with no live document.
func (s *PropertyService) lastOfVerified(ctx context.Context, docID int64, ownershipIDs, poaIDs []int64) (bool, error) {
	check := func(state RecordState, ids []int64) (bool, error) {
		if state != StateVerified {
			return false, nil
		}
		rest := slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return id == docID })
		n, err := s.liveDocuments(ctx, rest)
		return n == 0, err
	}
	for _, id := range ownershipIDs {
		o, err := s.R.Property.Ownership(ctx, id)
		if err != nil {
			return false, err
		}
		if last, err := check(o.State, o.DocumentIDs); last || err != nil {
			return last, err
		}
	}
	for _, id := range poaIDs {
		p, err := s.R.Property.POA(ctx, id)
		if err != nil {
			return false, err
		}
		if last, err := check(p.State, p.DocumentIDs); last || err != nil {
			return last, err
		}
	}
	return false, nil
}

var errLastOfVerified = &ValidationError{Fields: map[string]string{"document": "last_of_verified"}}

// SetLinks sets which records of its premise a live document backs. Linking keeps the records' state; unlinking
// the only document of a verified record is refused. Attaching the papers to someone else's record needs the
// admin's attestation (attestationDocID), as uploading them does.
func (s *PropertyService) SetLinks(ctx context.Context, docID int64, ownershipIDs, poaIDs []int64, attestationDocID int64, a Actor) (Document, error) {
	if err := s.require(ctx); err != nil {
		return Document{}, err
	}
	var out Document
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.R.Property.Document(ctx, docID)
		if err != nil {
			return err
		}
		if d.Deleted() {
			return &ValidationError{Fields: map[string]string{"document": "deleted"}}
		}
		if err := s.checkRecordsOf(ctx, d.PremiseID, ownershipIDs, poaIDs); err != nil {
			return err
		}
		gone := func(have, want []int64) []int64 {
			var out []int64
			for _, id := range have {
				if !slices.Contains(want, id) {
					out = append(out, id)
				}
			}
			return out
		}
		dropO, dropP := gone(d.OwnershipIDs, ownershipIDs), gone(d.POAIDs, poaIDs)
		addO, addP := gone(ownershipIDs, d.OwnershipIDs), gone(poaIDs, d.POAIDs)
		if last, err := s.lastOfVerified(ctx, docID, dropO, dropP); err != nil {
			return err
		} else if last {
			return errLastOfVerified
		}
		for _, id := range dropO {
			if err := s.R.Property.Unlink(ctx, docID, &id, nil); err != nil {
				return err
			}
		}
		for _, id := range dropP {
			if err := s.R.Property.Unlink(ctx, docID, nil, &id); err != nil {
				return err
			}
		}
		for _, id := range addO {
			if err := s.R.Property.Link(ctx, docID, &id, nil); err != nil {
				return err
			}
		}
		for _, id := range addP {
			if err := s.R.Property.Link(ctx, docID, nil, &id); err != nil {
				return err
			}
		}
		if len(addO)+len(addP) > 0 {
			if err := s.audit(ctx, a, ActDocumentLinked, DocumentTarget(docID), map[string]any{"premise": d.PremiseID,
				"ownerships": nonNil(addO), "poas": nonNil(addP)}); err != nil {
				return err
			}
		}
		if err := s.attestLinks(ctx, []int64{docID}, addO, addP, attestationDocID, a); err != nil {
			return err
		}
		if len(dropO)+len(dropP) > 0 {
			if err := s.audit(ctx, a, ActDocumentUnlinked, DocumentTarget(docID), map[string]any{"premise": d.PremiseID,
				"ownerships": nonNil(dropO), "poas": nonNil(dropP)}); err != nil {
				return err
			}
		}
		out, err = s.R.Property.Document(ctx, docID)
		return err
	})
	return out, err
}

// DeleteDocument removes a document's file (and its S3 copy) for a reason; the row stays as the fact that it
// existed, with who deleted it, when and why. The only document of a verified record cannot be deleted.
func (s *PropertyService) DeleteDocument(ctx context.Context, id int64, reason string, a Actor) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	r, err := checkReason(reason)
	if err != nil {
		return err
	}
	var d Document
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if d, err = s.R.Property.Document(ctx, id); err != nil {
			return err
		}
		if d.Deleted() {
			return ErrNotFound
		}
		if last, err := s.lastOfVerified(ctx, id, d.OwnershipIDs, d.POAIDs); err != nil {
			return err
		} else if last {
			return errLastOfVerified
		}
		if err := s.R.Property.MarkDocumentDeleted(ctx, id, a.UserID, s.Now(), r); err != nil {
			return err
		}
		details := documentDetails(d)
		details["reason"], details["ownerships"], details["poas"] = r, d.OwnershipIDs, d.POAIDs
		if d.BackedUpAt != nil {
			details["backup"] = d.BackupDest + ":" + d.BackupName
		}
		if s.RemoveBackup != nil && d.BackedUpAt != nil {
			if err := s.RemoveBackup(ctx, d); err != nil {
				details["backupRemoveError"] = err.Error()
			}
		}
		return s.audit(ctx, a, ActDocumentDeleted, DocumentTarget(id), details)
	})
	if err != nil {
		return err
	}
	return s.Store.Remove(d.StoredName)
}

// OpenDocument returns a live document and its file, and writes who opened it to the audit log.
func (s *PropertyService) OpenDocument(ctx context.Context, id int64, a Actor) (Document, io.ReadCloser, error) {
	if err := s.require(ctx); err != nil {
		return Document{}, nil, err
	}
	d, err := s.R.Property.Document(ctx, id)
	if err != nil {
		return Document{}, nil, err
	}
	if d.Deleted() {
		return Document{}, nil, ErrNotFound
	}
	f, err := s.Store.Open(d.StoredName)
	if err != nil {
		return Document{}, nil, err
	}
	details := map[string]any{"premise": d.PremiseID, "kind": d.Kind, "fileName": d.FileName}
	if err := s.audit(ctx, a, ActDocumentViewed, DocumentTarget(d.ID), details); err != nil {
		_ = f.Close()
		return Document{}, nil, err
	}
	return d, f, nil
}

// forgetDocuments deletes the scans of a person's own records (their ownerships, the powers of
// attorney they are the representative in) after their consent to checking papers ended. A scan
// linked to anyone else's record stays. The records stay: the register keeps what was checked.
func (s *PropertyService) forgetDocuments(ctx context.Context, userID int64, _ string) error {
	mine := map[string]bool{}
	premises := map[int64]bool{}
	own, err := s.R.Property.OwnershipsByUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, o := range own {
		mine["o"+strconv.FormatInt(o.ID, 10)], premises[o.PremiseID] = true, true
	}
	poas, err := s.R.Property.POAsByRep(ctx, userID)
	if err != nil {
		return err
	}
	for _, p := range poas {
		mine["p"+strconv.FormatInt(p.ID, 10)], premises[p.PremiseID] = true, true
	}
	const reason = "privacy: consent ended"
	for premise := range premises {
		docs, err := s.R.Property.DocumentsByPremise(ctx, premise)
		if err != nil {
			return err
		}
		for _, d := range docs {
			if d.Deleted() || len(d.OwnershipIDs)+len(d.POAIDs) == 0 {
				continue
			}
			only := true
			for _, id := range d.OwnershipIDs {
				only = only && mine["o"+strconv.FormatInt(id, 10)]
			}
			for _, id := range d.POAIDs {
				only = only && mine["p"+strconv.FormatInt(id, 10)]
			}
			if !only {
				continue
			}
			if err := s.R.Property.MarkDocumentDeleted(ctx, d.ID, nil, s.Now(), reason); err != nil {
				return err
			}
			details := documentDetails(d)
			details["reason"] = reason
			if s.RemoveBackup != nil && d.BackedUpAt != nil {
				if err := s.RemoveBackup(ctx, d); err != nil {
					details["backupRemoveError"] = err.Error()
				}
			}
			if err := s.audit(ctx, Actor{}, ActDocumentDeleted, DocumentTarget(d.ID), details); err != nil {
				return err
			}
			if s.Store != nil {
				_ = s.Store.Remove(d.StoredName)
			}
		}
	}
	return nil
}
