package domain_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

// withPrivacy turns on the Ukrainian pack's rules for the money env's project service.
func (m *moneyEnv) withPrivacy() *domain.PrivacyService {
	m.t.Helper()
	packs, err := privacy.Builtin()
	m.must(err)
	modules := &domain.ModuleService{R: m.r, Now: m.clock.Now, Defs: []domain.ModuleDef{on(m.svc.Def())}}
	p := &domain.PrivacyService{R: m.r, Now: m.clock.Now, Modules: modules, I18n: m.svc.I18n, Packs: packs, DefaultPack: "ua",
		Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://example.com",
		DefaultLocale: func(context.Context) string { return "uk" }, Notifier: m.svc.Notifier}
	m.must(p.Ensure(ctx))
	m.svc.Privacy = p
	return p
}

func (m *moneyEnv) consent(p *domain.PrivacyService, u domain.User, purpose string) {
	m.t.Helper()
	err := p.Require(ctx, u.ID, purpose, "uk")
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) {
		m.t.Fatalf("Require(%s) = %v", purpose, err)
	}
	_, err = p.Give(ctx, domain.GiveInput{Purpose: purpose, UserID: &u.ID, DocumentID: cr.Document.ID, Via: domain.ViaWeb}, act(u))
	m.must(err)
}

func TestContributingNeedsConsent(t *testing.T) {
	m := newMoneyEnv(t)
	p := m.withPrivacy()
	_, err := m.submit(m.resident, 50000)
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) || cr.Purpose != domain.PurposeContributions {
		t.Fatalf("submit without consent = %v", err)
	}
	m.consent(p, m.resident, domain.PurposeContributions)
	if _, err := m.submit(m.resident, 50000); err != nil {
		t.Fatalf("submit after consent: %v", err)
	}
	// The team records without anyone's consent: it is their own book-keeping.
	if _, err := m.record(m.money, domain.ContributionInput{PremiseID: ptr(m.apt(m.house, 2)), Amount: 1000}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCollectionListsOnlyThoseWhoAgreed(t *testing.T) {
	m := newMoneyEnv(t)
	p := m.withPrivacy()
	yes := true
	_, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{ShowContributors: &yes}, m.lead, act(m.lead))
	m.must(err)
	for _, n := range []int{1, 2} {
		_, err := m.record(m.money, domain.ContributionInput{PremiseID: ptr(m.apt(m.house, n)), Amount: 1000})
		m.must(err)
	}
	if got := m.view(m.two).Money.Contributors; len(got) != 0 {
		t.Fatalf("listed without consent: %v", got)
	}
	m.consent(p, m.two, domain.PurposeOpenCollectionListing)
	if got := m.view(m.resident).Money.Contributors; !slices.Equal(got, []int64{m.apt(m.house, 2)}) {
		t.Errorf("listed = %v, want flat 2 only", got)
	}
	if got := m.view(m.money).Money.Contributors; len(got) != 2 {
		t.Errorf("the team sees %v, want both", got)
	}
	_, err = p.Withdraw(ctx, m.two.ID, domain.PurposeOpenCollectionListing, domain.ViaWeb, act(m.two))
	m.must(err)
	if got := m.view(m.resident).Money.Contributors; len(got) != 0 {
		t.Errorf("listed after withdrawal: %v", got)
	}
}

func TestTeamNamesNeedConsent(t *testing.T) {
	m := newMoneyEnv(t)
	p := m.withPrivacy()
	d := m.view(m.resident)
	if len(d.Team) != 3 || !d.TeamHidden[m.work.ID] {
		t.Fatalf("hidden = %v", d.TeamHidden)
	}
	m.consent(p, m.work, domain.PurposeTeamListing)
	if d := m.view(m.resident); d.TeamHidden[m.work.ID] || !d.TeamHidden[m.lead.ID] {
		t.Errorf("hidden after consent = %v", d.TeamHidden)
	}
	if d := m.view(m.lead); d.TeamHidden != nil {
		t.Errorf("the team sees hidden names: %v", d.TeamHidden)
	}
	// A new member with the bot is asked there.
	m.team(m.pr.ID, domain.TeamMember{UserID: m.money.ID, Perms: domain.ProjectPerms{Money: true}},
		domain.TeamMember{UserID: m.work.ID, Perms: domain.ProjectPerms{Work: true}},
		domain.TeamMember{UserID: m.lead.ID, Perms: domain.ProjectPerms{Manage: true}},
		domain.TeamMember{UserID: m.resident.ID, Perms: domain.ProjectPerms{Work: true}})
	items, err := m.r.Outbox.ListByOriginPrefix(ctx, "privacy:"+domain.PurposeTeamListing)
	m.must(err)
	if len(items) != 1 || items[0].To.ChatID != "9021" {
		t.Errorf("asked = %+v", items)
	}
}

func TestWithdrawingMoneyConsentAnonymizesContributions(t *testing.T) {
	m := newMoneyEnv(t)
	p := m.withPrivacy()
	m.consent(p, m.resident, domain.PurposeContributions)
	in := domain.ContributionInput{Amount: 50000, Way: domain.PayJar, Note: "from Iryna, card 4444"}
	c, err := m.svc.Submit(ctx, m.pr.ID, in, m.resident, act(m.resident))
	m.must(err)
	_, err = m.svc.Confirm(ctx, m.pr.ID, c.ID, m.money, act(m.money))
	m.must(err)
	_, err = p.Withdraw(ctx, m.resident.ID, domain.PurposeContributions, domain.ViaWeb, act(m.resident))
	m.must(err)
	got, err := m.r.Contributions.Get(ctx, c.ID)
	m.must(err)
	if got.CreatedBy != nil || got.Note != "" || got.Amount != 50000 || got.State != domain.ContribConfirmed || got.ConfirmedBy == nil {
		t.Errorf("after withdrawal = %+v", got)
	}
	_, hist, err := m.svc.ContributionHistory(ctx, m.pr.ID, c.ID, m.money)
	m.must(err)
	for _, h := range hist {
		if h.Snapshot.Note != "" || (h.By != nil && *h.By == m.resident.ID) {
			t.Errorf("history keeps the person: %+v", h)
		}
	}
}
