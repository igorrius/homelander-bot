package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

type proposalEnv struct {
	*env
	svc   *domain.ProposalService
	admin domain.User
	other domain.User
	agent domain.Actor
}

func newProposalEnv(t *testing.T) *proposalEnv {
	t.Helper()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	locale := func(ctxT) string { return "en" }
	p := &proposalEnv{env: e}
	p.svc = &domain.ProposalService{R: e.r, Now: e.clock.Now, Kinds: domain.DataProposalKinds(e.data, tr),
		Notifier: &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: locale}, I18n: tr, DefaultLocale: locale,
		PublicURL: "https://home.example"}
	p.admin = e.mkUser("+380500000099", admin, func(u *domain.User) { u.IsMCP = true })
	e.link(p.admin, "9001")
	p.other = e.mkUser("+380500000098", admin)
	p.agent = domain.Actor{UserID: &p.admin.ID, Via: domain.ViaMCP, Client: "Claude"}
	vis := domain.VisAdmins
	desc := "Board members"
	if _, err := e.data.Create(ctx, domain.DataInput{Key: "board", Kind: domain.DataValue, Description: &desc, Visibility: &vis,
		ValueType: ptrTo(domain.DataText), Value: json.RawMessage(`"Ann, Bob"`)}, actor(p.admin)); err != nil {
		t.Fatal(err)
	}
	return p
}

func ptrTo[T any](v T) *T { return &v }

func (p *proposalEnv) visibility(key string) domain.Visibility {
	p.t.Helper()
	v, err := p.data.Get(ctx, key)
	if err != nil {
		p.t.Fatal(err)
	}
	return v.Item.Visibility
}

func TestVisibilityWidens(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		from, to domain.Visibility
		want     bool
	}{
		{domain.VisAdmins, domain.VisResidents, true}, {domain.VisAdmins, domain.VisPublic, true}, {domain.VisResidents, domain.VisPublic, true},
		{domain.VisPublic, domain.VisAdmins, false}, {domain.VisResidents, domain.VisAdmins, false}, {domain.VisPublic, domain.VisPublic, false},
	} {
		if got := domain.VisibilityWidens(c.from, c.to); got != c.want {
			t.Errorf("%s → %s = %v", c.from, c.to, got)
		}
	}
}

func TestProposalApply(t *testing.T) {
	t.Parallel()
	p := newProposalEnv(t)
	pr, err := p.svc.Propose(ctx, domain.ProposalDataVisibility, "data:board",
		domain.DataVisibilityPayload{Key: "board", Visibility: domain.VisPublic}, "for the home page", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Status != domain.ProposalPending || pr.Summary != "make the data item «board» visible to everyone, including guests" ||
		pr.UserID != p.admin.ID || pr.Client != "Claude" || pr.Note != "for the home page" {
		t.Fatalf("proposal = %+v", pr)
	}
	var prev domain.DataProposalPreview
	if err := json.Unmarshal(pr.Preview, &prev); err != nil || prev.From != domain.VisAdmins || prev.To != domain.VisPublic || prev.Description != "Board members" {
		t.Fatalf("preview = %s, %v", pr.Preview, err)
	}
	// Nothing changes until an admin applies it.
	if v := p.visibility("board"); v != domain.VisAdmins {
		t.Fatalf("visibility before apply = %s", v)
	}
	// The admin behind the agent gets a bot message with a link.
	items, err := p.r.Outbox.ListByOrigin(ctx, "proposal:"+itoa(pr.ID))
	if err != nil || len(items) != 1 || !strings.Contains(items[0].Msg.Text, "Claude") || !items[0].Msg.HTML ||
		len(items[0].Msg.Buttons) != 1 || items[0].Msg.Buttons[0].URL != "https://home.example/admin/proposals/"+itoa(pr.ID) {
		t.Fatalf("notice = %+v, %v", items, err)
	}

	// Another admin applies it, having seen this preview.
	got, err := p.svc.Apply(ctx, pr.ID, domain.PreviewHash(pr.Preview), actor(p.other))
	if err != nil || got.Status != domain.ProposalApplied || got.DecidedBy == nil || *got.DecidedBy != p.other.ID {
		t.Fatalf("Apply = %+v, %v", got, err)
	}
	if v := p.visibility("board"); v != domain.VisPublic {
		t.Errorf("visibility after apply = %s", v)
	}
	if p.auditCount(domain.ActProposalCreated) != 1 || p.auditCount(domain.ActProposalApplied) != 1 {
		t.Error("proposal not audited")
	}
	// A decided proposal cannot be decided again.
	if _, err := p.svc.Apply(ctx, pr.ID, domain.PreviewHash(got.Preview), actor(p.other)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("apply twice = %v", err)
	}
	if _, err := p.svc.Reject(ctx, pr.ID, "", actor(p.other)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("reject applied = %v", err)
	}
}

func TestProposalChangedMeanwhile(t *testing.T) {
	t.Parallel()
	p := newProposalEnv(t)
	pr, err := p.svc.Propose(ctx, domain.ProposalDataVisibility, "data:board",
		domain.DataVisibilityPayload{Key: "board", Visibility: domain.VisPublic}, "", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	// Someone widens it to residents in the panel: the proposal would now do something else.
	res := domain.VisResidents
	if _, err := p.data.Patch(ctx, "board", domain.DataInput{Visibility: &res}, actor(p.other)); err != nil {
		t.Fatal(err)
	}
	got, err := p.svc.Apply(ctx, pr.ID, domain.PreviewHash(pr.Preview), actor(p.other))
	if !errors.Is(err, domain.ErrProposalChanged) || got.Status != domain.ProposalPending {
		t.Fatalf("Apply after a change = %+v, %v", got.Status, err)
	}
	if v := p.visibility("board"); v != domain.VisResidents {
		t.Errorf("a changed proposal was applied: %s", v)
	}
	// With the new preview seen, it applies.
	if got, err := p.svc.Apply(ctx, pr.ID, domain.PreviewHash(got.Preview), actor(p.other)); err != nil || got.Status != domain.ProposalApplied {
		t.Fatalf("Apply on the new preview = %+v, %v", got.Status, err)
	}
}

func TestProposalDeleteRejectSupersedeExpire(t *testing.T) {
	t.Parallel()
	p := newProposalEnv(t)
	first, err := p.svc.Propose(ctx, domain.ProposalDataDelete, "data:board", domain.DataDeletePayload{Key: "board"}, "", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.svc.Propose(ctx, domain.ProposalDataDelete, "data:board", domain.DataDeletePayload{Key: "board"}, "again", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := p.svc.Get(ctx, first.ID); got.Status != domain.ProposalSuperseded {
		t.Errorf("first = %s", got.Status)
	}
	got, err := p.svc.Reject(ctx, second.ID, "keep it", actor(p.other))
	if err != nil || got.Status != domain.ProposalRejected || got.Comment != "keep it" {
		t.Fatalf("Reject = %+v, %v", got, err)
	}
	if _, err := p.data.Get(ctx, "board"); err != nil {
		t.Error("a rejected delete deleted the item")
	}

	// A proposal on an item that is gone fails when an admin opens it.
	third, err := p.svc.Propose(ctx, domain.ProposalDataDelete, "data:board", domain.DataDeletePayload{Key: "board"}, "", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.data.Delete(ctx, "board", actor(p.other)); err != nil {
		t.Fatal(err)
	}
	if got, err := p.svc.Apply(ctx, third.ID, domain.PreviewHash(third.Preview), actor(p.other)); !errors.Is(err, domain.ErrConflict) ||
		got.Status != domain.ProposalFailed || !strings.Contains(string(got.Result), "not_found") {
		t.Errorf("Apply on a gone item = %+v %s, %v", got.Status, got.Result, err)
	}
	// Proposing on an item that does not exist is refused at once.
	if _, err := p.svc.Propose(ctx, domain.ProposalDataDelete, "data:nope", domain.DataDeletePayload{Key: "nope"}, "", p.agent); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("propose on a missing item = %v", err)
	}

	// Pending proposals expire after 14 days.
	vis := domain.VisAdmins
	if _, err := p.data.Create(ctx, domain.DataInput{Key: "x", Kind: domain.DataValue, Visibility: &vis, ValueType: ptrTo(domain.DataText),
		Value: json.RawMessage(`"x"`)}, actor(p.admin)); err != nil {
		t.Fatal(err)
	}
	old, err := p.svc.Propose(ctx, domain.ProposalDataDelete, "data:x", domain.DataDeletePayload{Key: "x"}, "", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := p.svc.PendingCount(ctx); n != 1 {
		t.Errorf("pending = %d", n)
	}
	p.clock.Advance(domain.ProposalTTL + time.Hour)
	if n, _ := p.svc.PendingCount(ctx); n != 0 {
		t.Errorf("pending after 15 days = %d", n)
	}
	if got, _ := p.svc.Get(ctx, old.ID); got.Status != domain.ProposalExpired {
		t.Errorf("old = %s", got.Status)
	}
}

// TestProposalDecidedByKindPermission: only a holder of the kind's permission applies or rejects (R11). A proposal
// of another kind is not found, as GetFor answers, decided or not (not shown as a conflict); the pending count
// counts only the kinds the viewer decides.
func TestProposalDecidedByKindPermission(t *testing.T) {
	t.Parallel()
	p := newProposalEnv(t)
	pr, err := p.svc.Propose(ctx, domain.ProposalDataVisibility, "data:board",
		domain.DataVisibilityPayload{Key: "board", Visibility: domain.VisPublic}, "", p.agent)
	if err != nil {
		t.Fatal(err)
	}
	p.mkRole("modules", domain.PermModulesManage)
	p.mkRole("data", domain.PermDataManage)
	mods := p.mkUser("+380500000011", holding("modules"))
	data := p.mkUser("+380500000012", holding("data"))
	hash := domain.PreviewHash(pr.Preview)
	if n, err := p.svc.PendingCountFor(ctx, mods); err != nil || n != 0 {
		t.Errorf("modules pending = %d, %v", n, err)
	}
	if n, err := p.svc.PendingCountFor(ctx, data); err != nil || n != 1 {
		t.Errorf("data pending = %d, %v", n, err)
	}
	if n, err := p.svc.PendingCountFor(ctx, p.other); err != nil || n != 1 {
		t.Errorf("administrator pending = %d, %v", n, err)
	}
	if got, err := p.svc.Apply(ctx, pr.ID, hash, actor(mods)); !errors.Is(err, domain.ErrNotFound) || got.ID != 0 {
		t.Errorf("modules apply = %+v, %v", got, err)
	}
	if _, err := p.svc.Reject(ctx, pr.ID, "", actor(mods)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("modules reject = %v", err)
	}
	if _, err := p.svc.Apply(ctx, pr.ID, hash, domain.Actor{}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("apply without a user = %v", err)
	}
	if v := p.visibility("board"); v != domain.VisAdmins {
		t.Fatalf("visibility after refusals = %s", v)
	}
	if _, err := p.svc.GetFor(ctx, pr.ID, mods); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("modules get = %v", err)
	}
	if list, total, err := p.svc.ListFor(ctx, domain.ProposalFilter{}, mods); err != nil || total != 0 || len(list) != 0 {
		t.Errorf("modules list = %v %d %v", list, total, err)
	}
	if list, total, err := p.svc.ListFor(ctx, domain.ProposalFilter{}, data); err != nil || total != 1 || len(list) != 1 {
		t.Errorf("data list = %v %d %v", list, total, err)
	}
	if got, err := p.svc.Apply(ctx, pr.ID, hash, actor(data)); err != nil || got.Status != domain.ProposalApplied {
		t.Fatalf("data apply = %+v, %v", got, err)
	}
	if _, err := p.svc.Reject(ctx, pr.ID, "", actor(mods)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("modules reject of an applied one = %v", err)
	}
	if list, total, err := p.svc.ListFor(ctx, domain.ProposalFilter{}, p.other); err != nil || total != 1 || len(list) != 1 {
		t.Errorf("administrator list = %v %d %v", list, total, err)
	}
}
