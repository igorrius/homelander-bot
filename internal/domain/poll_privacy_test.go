package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

// An open vote shows the flat's answer to the neighbours: when the rules want consent to that, the
// voter gives it before the vote counts. A secret poll asks nothing.
func TestOpenVoteAsksConsentWhenTheRulesWantIt(t *testing.T) {
	p := newPollEnv(t)
	packs, err := privacy.Builtin()
	p.must(err)
	pr := &domain.PrivacyService{R: p.r, Now: p.clock.Now, Modules: p.modules, I18n: p.polls.I18n, Packs: packs, DefaultPack: "ua",
		Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://home.example",
		DefaultLocale: func(context.Context) string { return "uk" }}
	p.must(pr.Ensure(ctx))
	p.polls.Privacy = pr
	voter := p.resident("+380501000001", p.house, 5, p.owner)
	unit := p.unit(p.house, 5)

	// The Ukrainian pack only tells about an open vote: nothing to agree to.
	open := p.open(func(in *domain.PollInput) { in.OpenVote = ptr(true) })
	if _, err := p.polls.Cast(ctx, open.ID, voter.ID, unit, 1, 0, "cabinet"); err != nil {
		t.Fatalf("open vote under the pack: %v", err)
	}

	// This community asks consent for it.
	p.must(pr.Fill(ctx, "ua", p.a))
	v, err := pr.Admin(ctx, "uk")
	p.must(err)
	rules := v.Draft.Rules
	rules.Overrides = map[string]privacy.Rule{domain.PurposeOpenVote: {Basis: privacy.BasisConsent, Ask: privacy.AskFirstUse}}
	p.must(pr.SaveDraft(ctx, domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: privacy.ControllerOrganization, Name: "ОСББ", Contact: "a@example.org"}, Rules: rules}, p.a))
	for _, loc := range []string{"uk", "en"} {
		p.must(pr.SaveDraftText(ctx, domain.DocConsent, domain.PurposeOpenVote, loc, "Згода показувати відповідь квартири.", p.a))
	}
	_, err = pr.PublishDraft(ctx, true, p.a)
	p.must(err)

	other := p.resident("+380501000002", p.house, 6, p.owner)
	unit6 := p.unit(p.house, 6)
	_, err = p.polls.Cast(ctx, open.ID, other.ID, unit6, 1, 0, "cabinet")
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) || cr.Purpose != domain.PurposeOpenVote {
		t.Fatalf("open vote without consent = %v", err)
	}
	if b, _ := p.polls.MyBallots(ctx, open.ID, other.ID); len(b) != 1 || b[0].Ballot != nil {
		t.Fatalf("a ballot was kept: %+v", b)
	}
	secret := p.open()
	if _, err := p.polls.Cast(ctx, secret.ID, other.ID, unit6, 1, 0, "cabinet"); err != nil {
		t.Fatalf("secret poll: %v", err)
	}
	_, err = pr.Give(ctx, domain.GiveInput{Purpose: domain.PurposeOpenVote, UserID: &other.ID, DocumentID: cr.Document.ID, Via: domain.ViaWeb}, act(other))
	p.must(err)
	if _, err := p.polls.Cast(ctx, open.ID, other.ID, unit6, 1, 0, "cabinet"); err != nil {
		t.Fatalf("open vote after consent: %v", err)
	}
}
