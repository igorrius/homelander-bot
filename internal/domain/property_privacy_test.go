package domain_test

import (
	"context"
	"errors"
	"os"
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
	kept := p.upload(1, pngBytes, other.ID) // another scan: the resident's own copy is refused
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

func TestAdminUploadForSomeoneElseNeedsAttestation(t *testing.T) {
	p := newProp(t)
	ps := p.withPrivacy()
	att, err := ps.Text(ctx, domain.DocAttestation, domain.PurposePropertyVerification, "en")
	p.must(err)
	person := p.resident("+447700900001", "Alex", "Sample", 1)
	o := p.own(1, "Alex Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err = p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{UserID: &person.ID}, p.a)
	p.must(err)
	in := domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocExtract, FileName: "x.pdf", Data: pdfBytes, OwnershipIDs: []int64{o.ID}}

	if _, err := p.s.Upload(ctx, in, p.a); !field(err, "attestation", "required") {
		t.Fatalf("without attestation = %v", err)
	}
	if entries, _ := os.ReadDir(p.dir); len(entries) != 0 {
		t.Errorf("written: %v", entries)
	}
	consent, _ := ps.Text(ctx, domain.DocConsent, domain.PurposePropertyVerification, "en")
	in.AttestationDocumentID = consent.ID
	if _, err := p.s.Upload(ctx, in, p.a); !field(err, "attestation", "invalid") {
		t.Fatalf("with a consent text = %v", err)
	}
	if entries, _ := os.ReadDir(p.dir); len(entries) != 0 {
		t.Errorf("written on a refused attestation: %v", entries)
	}
	in.AttestationDocumentID = att.ID
	if _, err := p.s.Upload(ctx, in, p.a); err != nil {
		t.Fatal(err)
	}
	// The person sees it among their data and consents, with the admin as the one who confirmed.
	events, _ := ps.History(ctx, person.ID)
	if len(events) != 1 || events[0].Action != domain.ConsentAttested || events[0].Target != "ownership:"+itoa(o.ID) ||
		events[0].ByUser == nil || *events[0].ByUser != p.adm.ID || *events[0].DocumentID != att.ID {
		t.Fatalf("person's log = %+v", events)
	}
	// It is not their consent: they still have to give it themselves.
	if err := ps.Require(ctx, person.ID, domain.PurposePropertyVerification, "en"); err == nil {
		t.Error("the admin's attestation counted as the person's consent")
	}

	// Papers of nobody yet, and of an owner without an account, are the admin's own attestation.
	stranger := p.own(2, "Kim Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	d, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 2), Kind: domain.DocOther, Data: pdfBytes, AttestationDocumentID: att.ID}, p.a)
	p.must(err)
	if _, err := p.s.SetLinks(ctx, d.ID, []int64{stranger.ID}, nil, 0, p.a); !field(err, "attestation", "required") {
		t.Fatalf("attach without attestation = %v", err)
	}
	if _, err := p.s.SetLinks(ctx, d.ID, []int64{stranger.ID}, nil, att.ID, p.a); err != nil {
		t.Fatal(err)
	}
	mine, _ := ps.History(ctx, p.adm.ID)
	if len(mine) != 2 || mine[0].Target != "document:"+itoa(d.ID) || mine[1].Target != "ownership:"+itoa(stranger.ID) || mine[1].ByUser != nil {
		t.Errorf("admin's log = %+v", mine)
	}
	// A new record made with the scan attached asks the same.
	rec := domain.OwnershipInput{PremiseID: p.apt(p.house, 2), NewOwner: &domain.OwnerInput{Name: ptrOf("Sam Sample")},
		Share: &domain.Share{Num: 1, Den: 2}, ValidFrom: ptrOf("2021-01-01"), DocumentIDs: []int64{d.ID}}
	if _, err := p.s.CreateOwnership(ctx, rec, p.a); !field(err, "attestation", "required") {
		t.Fatalf("create with papers, no attestation = %v", err)
	}
	rec.AttestationDocumentID = att.ID
	if _, err := p.s.CreateOwnership(ctx, rec, p.a); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUploadOwnPapersNeedsNoAttestation(t *testing.T) {
	p := newProp(t)
	p.withPrivacy()
	o := p.own(1, "Admin Sample", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{UserID: &p.adm.ID}, p.a)
	p.must(err)
	if _, err := p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(p.house, 1), Kind: domain.DocExtract, Data: pdfBytes,
		OwnershipIDs: []int64{o.ID}}, p.a); err != nil {
		t.Errorf("own ownership = %v", err)
	}
}

func TestAttachResidentsOwnPapersNeedsNoAttestation(t *testing.T) {
	p := newProp(t)
	ps := p.withPrivacy()
	u := p.resident("+447700900002", "Alex", "Sample", 1)
	var cr *domain.ConsentRequiredError
	if err := ps.Require(ctx, u.ID, domain.PurposePropertyVerification, "en"); !errors.As(err, &cr) {
		t.Fatal(err)
	}
	_, err := ps.Give(ctx, domain.GiveInput{Purpose: cr.Purpose, UserID: &u.ID, DocumentID: cr.Document.ID, Via: domain.ViaWeb}, actor(u))
	p.must(err)
	rec, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 2}, pdfBytes), actor(u))
	p.must(err)
	// The admin enters a second record of the same person and attaches the scan the person sent.
	again, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, 1), OwnerID: &rec.Ownership.OwnerID,
		Share: &domain.Share{Num: 1, Den: 2}, ValidFrom: ptrOf("2022-01-01")}, p.a)
	p.must(err)
	if _, err := p.s.SetLinks(ctx, rec.Documents[0].ID, []int64{rec.Ownership.ID, again.ID}, nil, 0, p.a); err != nil {
		t.Errorf("attach the person's own scan = %v", err)
	}
}
