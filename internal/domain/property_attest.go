package domain

import (
	"context"
	"errors"
	"strconv"
)

// attestTarget is a record whose papers an admin hands over for someone else: ref is "ownership:<id>",
// "poa:<id>" or, for papers not linked to a record, "document:<id>" (filled in once the document exists);
// subject is the person the papers are about when they have an account, nil otherwise.
type attestTarget struct {
	ref     string
	subject *int64
}

// attestTargets returns the records, among ownershipIDs and poaIDs, whose papers the actor hands over for
// someone else, so that they must attest they may. uploader is who gave the papers (the actor for a new
// upload). Not someone else's papers:
//   - an ownership of the actor themselves, or of the person who uploaded the papers;
//   - a power of attorney whose representative uploaded the papers themselves (they attested then).
//
// A power of attorney of the actor themselves still needs it: its papers carry the grantor's data.
func (s *PropertyService) attestTargets(ctx context.Context, ownershipIDs, poaIDs []int64, uploader *int64, a Actor) ([]attestTarget, error) {
	same := func(x, y *int64) bool { return x != nil && y != nil && *x == *y }
	var out []attestTarget
	for _, id := range ownershipIDs {
		o, err := s.R.Property.Ownership(ctx, id)
		if err != nil {
			return nil, err
		}
		owner, err := s.R.Property.Owner(ctx, o.OwnerID)
		if err != nil {
			return nil, err
		}
		if same(owner.UserID, a.UserID) || same(owner.UserID, uploader) {
			continue
		}
		out = append(out, attestTarget{ref: "ownership:" + strconv.FormatInt(id, 10), subject: owner.UserID})
	}
	for _, id := range poaIDs {
		p, err := s.R.Property.POA(ctx, id)
		if err != nil {
			return nil, err
		}
		if same(p.RepUserID, uploader) && !same(p.RepUserID, a.UserID) {
			continue
		}
		out = append(out, attestTarget{ref: "poa:" + strconv.FormatInt(id, 10), subject: p.RepUserID})
	}
	return out, nil
}

// needAttestation refuses with "attestation: required" when there are targets, no attestation was given and the
// rules have an attestation text for checking property papers.
func (s *PropertyService) needAttestation(ctx context.Context, targets []attestTarget, docID int64) error {
	if s.Privacy == nil || len(targets) == 0 || docID != 0 {
		return nil
	}
	if _, err := s.Privacy.Text(ctx, DocAttestation, PurposePropertyVerification, ""); err == nil {
		return &ValidationError{Fields: map[string]string{"attestation": "required"}}
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// attest records the actor's attestation for each target. The event is the person's when they have an account,
// so they see it among their data and consents, with the admin as the one who confirmed; otherwise the admin's.
func (s *PropertyService) attest(ctx context.Context, targets []attestTarget, docID int64, a Actor) error {
	if s.Privacy == nil || docID == 0 {
		return nil
	}
	for _, t := range targets {
		subject := t.subject
		if subject == nil {
			subject = a.UserID
		}
		if subject == nil {
			return &ValidationError{Fields: map[string]string{"attestation": "invalid"}}
		}
		_, err := s.Privacy.Attest(ctx, AttestInput{Purpose: PurposePropertyVerification, UserID: *subject, DocumentID: docID,
			Target: t.ref, Via: ViaWeb}, a)
		var ve *ValidationError
		if errors.As(err, &ve) {
			code := ve.Fields["document"]
			if code == "" {
				code = "invalid"
			}
			return &ValidationError{Fields: map[string]string{"attestation": code}}
		} else if err != nil {
			return err
		}
	}
	return nil
}

// attestLinks checks and records the actor's attestation for attaching the documents docIDs to records: the
// papers of each document are someone else's unless their uploader or the actor is the record's person (see
// attestTargets).
func (s *PropertyService) attestLinks(ctx context.Context, docIDs, ownershipIDs, poaIDs []int64, attestationDocID int64, a Actor) error {
	if s.Privacy == nil || len(docIDs) == 0 || len(ownershipIDs)+len(poaIDs) == 0 {
		return nil
	}
	var targets []attestTarget
	seen := map[string]bool{}
	for _, id := range docIDs {
		d, err := s.R.Property.Document(ctx, id)
		if err != nil {
			return err
		}
		ts, err := s.attestTargets(ctx, ownershipIDs, poaIDs, d.UploadedBy, a)
		if err != nil {
			return err
		}
		for _, t := range ts {
			if !seen[t.ref] {
				seen[t.ref] = true
				targets = append(targets, t)
			}
		}
	}
	if err := s.needAttestation(ctx, targets, attestationDocID); err != nil {
		return err
	}
	return s.attest(ctx, targets, attestationDocID, a)
}
