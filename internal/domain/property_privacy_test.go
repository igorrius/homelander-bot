package domain_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/locales"
)

func (p *propEnv) withPrivacy() *domain.PrivacyService {
	p.t.Helper()
	packs, err := privacy.Builtin()
	p.must(err)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	p.must(err)
	ps := &domain.PrivacyService{R: p.r, Now: p.clock.Now, Modules: p.mods, I18n: tr, Packs: packs, DefaultPack: "ua",
		Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://example.com",
		DefaultLocale: func(context.Context) string { return "uk" }}
	p.must(ps.Ensure(ctx))
	p.s.Privacy = ps
	return ps
}

func TestPropertySubmissionNeedsConsentAndAttestation(t *testing.T) {
	p := newProp(t)
	ps := p.withPrivacy()
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	_, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u))
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) || cr.Purpose != domain.PurposePropertyVerification {
		t.Fatalf("submit without consent = %v", err)
	}
	_, err = ps.Give(ctx, domain.GiveInput{Purpose: cr.Purpose, UserID: &u.ID, DocumentID: cr.Document.ID, Via: domain.ViaWeb}, actor(u))
	p.must(err)
	if _, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u)); err != nil {
		t.Fatalf("submit after consent: %v", err)
	}

	poa := domain.SubmissionInput{PremiseID: p.apt(p.house, 1), Kind: domain.SubmitPOA, Grantor: "Ivan Sample", Scope: "Voting",
		ValidFrom: ptrOf("2025-01-01"), Files: files(pdfBytes)}
	var ve *domain.ValidationError
	if _, err := p.s.Submit(ctx, u.ID, poa, actor(u)); !errors.As(err, &ve) || ve.Fields["attestation"] != "required" {
		t.Fatalf("poa without attestation = %v", err)
	}
	consent, _ := ps.Text(ctx, domain.DocConsent, domain.PurposePropertyVerification, "uk")
	poa.AttestationDocumentID = consent.ID // a consent text, not the attestation
	if _, err := p.s.Submit(ctx, u.ID, poa, actor(u)); !errors.As(err, &ve) || ve.Fields["attestation"] != "invalid" {
		t.Fatalf("poa with the wrong text = %v", err)
	}
	att, err := ps.Text(ctx, domain.DocAttestation, domain.PurposePropertyVerification, "uk")
	p.must(err)
	poa.AttestationDocumentID = att.ID
	rec, err := p.s.Submit(ctx, u.ID, poa, actor(u))
	p.must(err)
	events, _ := ps.History(ctx, u.ID)
	last := events[len(events)-1]
	if last.Action != domain.ConsentAttested || last.Target != "poa:"+itoa(rec.POA.ID) || *last.DocumentID != att.ID {
		t.Errorf("attestation = %+v", last)
	}
}

func TestEndedConsentDeletesThePersonsScans(t *testing.T) {
	p := newProp(t)
	ps := p.withPrivacy()
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	err := ps.Require(ctx, u.ID, domain.PurposePropertyVerification, "uk")
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) {
		t.Fatal(err)
	}
	_, err = ps.Give(ctx, domain.GiveInput{Purpose: cr.Purpose, UserID: &u.ID, DocumentID: cr.Document.ID, Via: domain.ViaWeb}, actor(u))
	p.must(err)
	rec, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u))
	p.must(err)
	// Someone else's record on the same flat keeps its scan.
	other := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 2}, "2010-01-01")
	kept := p.upload(1, pdfBytes, other.ID)
	_, err = p.s.VerifyOwnership(ctx, rec.Ownership.ID, p.a)
	p.must(err)

	_, err = ps.Withdraw(ctx, u.ID, domain.PurposePropertyVerification, domain.ViaWeb, actor(u))
	p.must(err)
	if d, _ := p.r.Property.Document(ctx, rec.Documents[0].ID); d.Deleted() {
		t.Fatal("deleted before the retention")
	}
	p.clock.Advance(31 * 24 * time.Hour)
	if n, err := ps.Sweep(ctx); n != 1 || err != nil {
		t.Fatalf("sweep = %d, %v", n, err)
	}
	if d, _ := p.r.Property.Document(ctx, rec.Documents[0].ID); !d.Deleted() || d.DeleteReason == "" {
		t.Errorf("the person's scan = %+v", d)
	}
	if d, _ := p.r.Property.Document(ctx, kept.ID); d.Deleted() {
		t.Error("deleted another owner's scan")
	}
	if o, _ := p.r.Property.Ownership(ctx, rec.Ownership.ID); o.State != domain.StateVerified {
		t.Errorf("the record changed: %+v", o)
	}
}
