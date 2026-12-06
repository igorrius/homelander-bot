package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

func TestPrivacySweepWaitsForTheRetention(t *testing.T) {
	e := newPrivacyEnv(t)
	// Money: anonymize at once (P0D). Papers: delete after 30 days.
	e.give(e.required("t.money").Document, domain.ViaWeb)
	e.give(e.required("t.papers").Document, domain.ViaWeb)
	if _, err := e.svc.Withdraw(ctx, e.user, "t.money", domain.ViaWeb, domain.Actor{UserID: &e.user}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Withdraw(ctx, e.user, "t.papers", domain.ViaWeb, domain.Actor{UserID: &e.user}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.withdrawn, []string{"t.money:1:anonymize"}) {
		t.Fatalf("handled at once = %v", e.withdrawn)
	}
	e.clock.Advance(29 * 24 * time.Hour)
	if n, err := e.svc.Sweep(ctx); n != 0 || err != nil {
		t.Fatalf("sweep before the retention = %d, %v", n, err)
	}
	e.clock.Advance(48 * time.Hour)
	if n, err := e.svc.Sweep(ctx); n != 1 || err != nil {
		t.Fatalf("sweep after the retention = %d, %v", n, err)
	}
	if !slices.Equal(e.withdrawn, []string{"t.money:1:anonymize", "t.papers:1:delete"}) {
		t.Errorf("handled = %v", e.withdrawn)
	}
	if n, _ := e.svc.Sweep(ctx); n != 0 {
		t.Errorf("handled again: %d", n)
	}
}

func TestPrivacySweepSkipsAConsentGivenAgain(t *testing.T) {
	e := newPrivacyEnv(t)
	e.give(e.required("t.papers").Document, domain.ViaWeb)
	if _, err := e.svc.Withdraw(ctx, e.user, "t.papers", domain.ViaWeb, domain.Actor{UserID: &e.user}); err != nil {
		t.Fatal(err)
	}
	e.give(e.required("t.papers").Document, domain.ViaWeb)
	e.clock.Advance(40 * 24 * time.Hour)
	if n, err := e.svc.Sweep(ctx); n != 0 || err != nil || len(e.withdrawn) != 0 {
		t.Errorf("sweep after consent was given again = %d, %v, %v", n, err, e.withdrawn)
	}
}

func TestPrivacyConsentsExpire(t *testing.T) {
	e := newPrivacyEnv(t)
	admin := domain.Actor{UserID: &e.user}
	if err := e.svc.Fill(ctx, "ua", admin); err != nil {
		t.Fatal(err)
	}
	v, _ := e.svc.Admin(ctx, "uk")
	rules := v.Draft.Rules
	r := rules.Categories[privacy.CategoryFinance]
	r.Expires = "P1Y"
	rules.Categories[privacy.CategoryFinance] = r
	if err := e.svc.SaveDraft(ctx, domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: privacy.ControllerPerson, Name: "Admin", Contact: "a@b.c"}, Rules: rules}, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishDraft(ctx, false, admin); err != nil {
		t.Fatal(err)
	}
	e.give(e.required("t.money").Document, domain.ViaWeb)
	e.clock.Advance(366 * 24 * time.Hour)
	if _, err := e.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	last, _ := e.r.Privacy.LastEvent(ctx, e.user, "t.money")
	if last.Action != domain.ConsentExpired || !slices.Equal(e.withdrawn, []string{"t.money:1:anonymize"}) {
		t.Errorf("last = %s, handled %v", last.Action, e.withdrawn)
	}
	if cr := e.required("t.money"); cr.Renewal {
		t.Errorf("an expired consent counts as a renewal: %+v", cr)
	}
}
