package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

// moneyEnv is a published community project with an open collection (target 1 000, equal suggestion) over
// house 1's ten flats, a team (money, work, lead) and residents of flats 1 (two flatmates) and 2.
type moneyEnv struct {
	*projEnv
	pr                      domain.Project
	money, work, lead       domain.User
	resident, flatmate, two domain.User
	outsider                domain.User
}

func newMoneyEnv(t *testing.T) *moneyEnv {
	t.Helper()
	p := newProjEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	p.must(err)
	p.svc.I18n, p.svc.PublicURL = tr, "https://example.com"
	p.svc.DefaultLocale = func(context.Context) string { return "uk" }
	p.svc.Notifier = &domain.Notifier{R: p.r, Now: p.clock.Now, I18n: tr, DefaultLocale: p.svc.DefaultLocale}
	p.svc.Limits = ratelimit.New(p.clock.Now)
	m := &moneyEnv{projEnv: p}
	m.pr = p.create("Cameras", func(in *domain.ProjectInput) {
		in.Collection = nil
	})
	target, open, equal, on := int64(100000), true, domain.SuggestEqual, true
	if _, err := p.svc.Update(ctx, m.pr.ID, domain.ProjectInput{CollectionOn: &on, Collection: &domain.StageInput{Target: &target, CollectionOpen: &open, Suggest: &equal}},
		p.admin, act(p.admin)); err != nil {
		t.Fatal(err)
	}
	m.money = p.mkUser("+380500000011", func(u *domain.User) { u.FirstName, u.IsResident = "Olena", false })
	// Work and the outsider live in a parking space: residents, but of no counted home.
	garage := p.mkPremise(p.house.ID, "P-9", domain.PremiseParking, nil).ID
	m.work = p.mkResident("+380500000012", garage, func(u *domain.User) { u.FirstName = "Petro" })
	m.lead = p.mkUser("+380500000013", func(u *domain.User) { u.FirstName, u.IsResident = "Lead", false })
	p.link(m.money, "9011")
	m.team(m.pr.ID, domain.TeamMember{UserID: m.money.ID, Perms: domain.ProjectPerms{Money: true}},
		domain.TeamMember{UserID: m.work.ID, Perms: domain.ProjectPerms{Work: true}},
		domain.TeamMember{UserID: m.lead.ID, Perms: domain.ProjectPerms{Manage: true}})
	m.publish(m.pr.ID)
	m.resident = m.live("+380500000021", "Iryna", 1)
	m.flatmate = m.live("+380500000022", "Taras", 1)
	m.two = m.live("+380500000023", "Oksana", 2)
	m.outsider = p.mkResident("+380500000031", garage, func(u *domain.User) { u.FirstName = "Out" }) // a resident of no counted premise
	p.link(m.work, "9012")
	p.link(m.resident, "9021")
	return m
}

func (m *moneyEnv) live(phone, first string, flats ...int) domain.User {
	m.t.Helper()
	u := m.mkUser(phone, func(u *domain.User) { u.FirstName = first })
	for _, n := range flats {
		u = m.withResidency(u, m.apt(m.house, n))
	}
	return u
}

func (m *moneyEnv) submit(u domain.User, amount int64, premise ...int64) (domain.Contribution, error) {
	in := domain.ContributionInput{Amount: amount, Way: domain.PayJar}
	if len(premise) > 0 {
		in.PremiseID = &premise[0]
	}
	return m.svc.Submit(ctx, m.pr.ID, in, u, act(u))
}

func (m *moneyEnv) record(u domain.User, in domain.ContributionInput) (domain.Contribution, error) {
	if in.Way == "" {
		in.Way = domain.PayCash
	}
	return m.svc.Record(ctx, m.pr.ID, in, u, act(u))
}

func (m *moneyEnv) view(u domain.User) domain.ProjectDetail {
	m.t.Helper()
	d, err := m.svc.Get(ctx, m.pr.ID, u)
	m.must(err)
	return d
}

// outboxTo returns the messages queued for a chat, oldest first.
func (m *moneyEnv) outboxTo(chat string) []domain.OutboxItem {
	m.t.Helper()
	items, err := m.r.Outbox.ListByOriginPrefix(ctx, "contribution:")
	m.must(err)
	var out []domain.OutboxItem
	for _, it := range items {
		if it.To.ChatID == chat {
			out = append(out, it)
		}
	}
	return out
}

func TestContributionFlow(t *testing.T) {
	m := newMoneyEnv(t)
	flat1 := m.apt(m.house, 1)

	// A resident with one counted premise needs no premise picker.
	c, err := m.submit(m.resident, 50000)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != domain.ContribPending || *c.PremiseID != flat1 || c.Day != "2026-11-27" || c.Origin != domain.OriginResident {
		t.Fatalf("submitted = %+v", c)
	}
	// The Money member gets it with Confirm / Reject; nobody else in the team does.
	msgs := m.outboxTo("9011")
	if len(msgs) != 1 || !strings.Contains(msgs[0].Msg.Text, "Cameras") || !strings.Contains(msgs[0].Msg.Text, "500") ||
		!strings.Contains(msgs[0].Msg.Text, "Iryna") || msgs[0].Msg.Keyboard[0][0].Data != "prc:c:"+itoa(c.ID) {
		t.Fatalf("team message = %+v", msgs)
	}
	if len(m.outboxTo("9012")) != 0 {
		t.Error("a Work member got the contribution")
	}
	// The outbox sent it: it is recorded so a decision edits it.
	m.must(m.svc.ContributionSent(ctx, msgs[0], domain.SentMessage{ID: "501"}))

	// Pending counts nowhere public; the team sees it.
	if d := m.view(m.resident); d.Money.Totals.Collected != 0 || d.Money.Totals.Pending != 0 {
		t.Errorf("resident totals = %+v", d.Money.Totals)
	}
	if d := m.view(m.money); d.Money.Totals.Pending != 50000 || d.Money.Totals.PendingCount != 1 {
		t.Errorf("money totals = %+v", d.Money.Totals)
	}

	if _, err := m.svc.Confirm(ctx, m.pr.ID, c.ID, m.money, act(m.money)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.svc.Confirm(ctx, m.pr.ID, c.ID, m.money, act(m.money)); !errors.Is(err, domain.ErrNotPending) {
		t.Errorf("confirm twice: %v", err)
	}
	// The team's message becomes the outcome without buttons; the resident gets the result.
	msgs = m.outboxTo("9011")
	if len(msgs) != 2 || msgs[1].Msg.Edit != "501" || len(msgs[1].Msg.Keyboard) != 0 || !strings.Contains(msgs[1].Msg.Text, "Olena") {
		t.Errorf("team edit = %+v", msgs)
	}
	res := m.outboxTo("9021")
	if len(res) != 1 || !strings.Contains(res[0].Msg.Text, "підтверджено") || !strings.Contains(res[0].Msg.Text, "500") {
		t.Errorf("resident result = %+v", res)
	}

	// The team records a neighbour from outside the community's counted types and a sponsor.
	parking := m.mkPremise(m.house.ID, "P-1", domain.PremiseParking, nil)
	if _, err := m.record(m.money, domain.ContributionInput{PremiseID: &parking.ID, Amount: 20000}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.record(m.money, domain.ContributionInput{OtherName: "  Shop   on the corner ", Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	d := m.view(m.two)
	tot := d.Money.Totals
	if tot.Collected != 170000 || tot.OtherSources != 100000 || tot.Contributed != 1 || d.Counted != 10 ||
		len(tot.Others) != 1 || tot.Others[0].Name != "Shop on the corner" {
		t.Errorf("totals = %+v counted %d", tot, d.Counted)
	}
	// projects.list carries the public numbers only.
	rows := m.listRows()
	if len(rows) != 1 || string(rows[0]["collected"]) != "1700" || string(rows[0]["other_sources"]) != "1000" ||
		string(rows[0]["contributed"]) != "1" {
		t.Errorf("projects.list = %v", rows)
	}
	raw, _ := json.Marshal(rows)
	for _, bad := range []string{"Iryna", "Olena", "Shop", "pending", "P-1"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("projects.list has %q: %s", bad, raw)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestContributionRules(t *testing.T) {
	m := newMoneyEnv(t)
	flat1, flat2 := m.apt(m.house, 1), m.apt(m.house, 2)
	// Only residents of a counted premise, only their own.
	if _, err := m.submit(m.outsider, 100); err == nil {
		t.Error("a resident without a premise contributed")
	}
	if _, err := m.submit(m.money, 100, flat1); !errors.Is(err, domain.ErrResidentsOnly) {
		t.Errorf("a non-resident team member: %v", err)
	}
	var ve *domain.ValidationError
	if _, err := m.submit(m.resident, 100, flat2); !errors.As(err, &ve) || ve.Fields["premiseId"] != "not_yours" {
		t.Errorf("someone else's flat: %v", err)
	}
	for _, in := range []domain.ContributionInput{{Amount: 0, Way: domain.PayJar}, {Amount: 100, Way: "card"},
		{Amount: 100, Way: domain.PayJar, Day: "2026-11-28"}, {Amount: 100, Way: domain.PayJar, Note: strings.Repeat("x", 301)}} {
		if _, err := m.svc.Submit(ctx, m.pr.ID, in, m.resident, act(m.resident)); !errors.As(err, &ve) {
			t.Errorf("Submit(%+v) = %v", in, err)
		}
	}
	// Several homes: the premise is asked for.
	both := m.live("+380500000041", "Two homes", 3, 4)
	if _, err := m.submit(both, 100); !errors.As(err, &ve) || ve.Fields["premiseId"] != "required" {
		t.Errorf("two homes without a premise: %v", err)
	}
	if _, err := m.submit(both, 100, m.apt(m.house, 4)); err != nil {
		t.Fatal(err)
	}
	// Up to five pending per person.
	for i := 0; i < 4; i++ {
		if _, err := m.submit(both, 100, m.apt(m.house, 3)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.submit(both, 100, m.apt(m.house, 3)); !errors.As(err, &ve) || ve.Fields["contribution"] != "too_many_pending" {
		t.Errorf("sixth pending: %v", err)
	}

	// Withdraw: only the submitter, only while pending.
	c, err := m.submit(m.resident, 1000)
	m.must(err)
	if err := m.svc.Withdraw(ctx, m.pr.ID, c.ID, m.flatmate, act(m.flatmate)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a flatmate withdrew: %v", err)
	}
	m.must(m.svc.Withdraw(ctx, m.pr.ID, c.ID, m.resident, act(m.resident)))
	if _, err := m.svc.Confirm(ctx, m.pr.ID, c.ID, m.money, act(m.money)); !errors.Is(err, domain.ErrNotPending) {
		t.Errorf("confirm a withdrawn one: %v", err)
	}
	if err := m.svc.Withdraw(ctx, m.pr.ID, c.ID, m.resident, act(m.resident)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("withdraw twice: %v", err)
	}

	// Reject needs a reason; rejected is final.
	c, err = m.submit(m.resident, 2000)
	m.must(err)
	if _, err := m.svc.Reject(ctx, m.pr.ID, c.ID, " ", m.money, act(m.money)); !errors.As(err, &ve) {
		t.Errorf("reject without a reason: %v", err)
	}
	if c, err = m.svc.Reject(ctx, m.pr.ID, c.ID, "No such payment", m.money, act(m.money)); err != nil || c.State != domain.ContribRejected {
		t.Fatalf("reject = %+v %v", c, err)
	}
	if _, err := m.svc.CancelContribution(ctx, m.pr.ID, c.ID, "x", m.money, act(m.money)); !errors.Is(err, domain.ErrNotConfirmed) {
		t.Errorf("cancel a rejected one: %v", err)
	}

	// Edit and cancel a confirmed one, with a reason, keeping every version.
	rec, err := m.record(m.money, domain.ContributionInput{PremiseID: &flat2, Amount: 30000, Note: "cash to Olena"})
	m.must(err)
	if _, err := m.svc.EditContribution(ctx, m.pr.ID, rec.ID, domain.ContributionInput{PremiseID: &flat2, Amount: 35000, Way: domain.PayCash}, "",
		m.money, act(m.money)); !errors.As(err, &ve) || ve.Fields["reason"] == "" {
		t.Errorf("edit without a reason: %v", err)
	}
	if rec, err = m.svc.EditContribution(ctx, m.pr.ID, rec.ID, domain.ContributionInput{PremiseID: &flat2, Amount: 35000, Way: domain.PayCash},
		"Counted twice", m.money, act(m.money)); err != nil || rec.Amount != 35000 || rec.Note != "" {
		t.Fatalf("edit = %+v %v", rec, err)
	}
	if rec, err = m.svc.CancelContribution(ctx, m.pr.ID, rec.ID, "Returned the money", m.money, act(m.money)); err != nil || rec.State != domain.ContribCancelled {
		t.Fatalf("cancel = %+v %v", rec, err)
	}
	_, evs, err := m.svc.ContributionHistory(ctx, m.pr.ID, rec.ID, m.lead)
	m.must(err)
	if len(evs) != 3 || evs[0].Action != "recorded" || evs[0].Snapshot.Amount != 30000 || evs[1].Action != "updated" ||
		evs[1].Reason != "Counted twice" || evs[2].Snapshot.State != domain.ContribCancelled {
		t.Errorf("history = %+v", evs)
	}
	for _, a := range []string{domain.ActContribSubmitted, domain.ActContribWithdrawn, domain.ActContribRejected, domain.ActContribRecorded,
		domain.ActContribUpdated, domain.ActContribCancelled} {
		if m.auditCount(a) == 0 {
			t.Errorf("no audit %s", a)
		}
	}
	if d := m.view(m.lead); d.Money.Totals.Collected != 0 {
		t.Errorf("cancelled still counts: %+v", d.Money.Totals)
	}
}

func TestContributionPermissions(t *testing.T) {
	m := newMoneyEnv(t)
	flat2 := m.apt(m.house, 2)
	other := m.create("Barrier")
	otherLead := m.mkResident("+380500000051", m.apt(m.house, 5))
	m.team(other.ID, domain.TeamMember{UserID: otherLead.ID, Perms: domain.ProjectPerms{Money: true, Work: true, Manage: true}})
	pending, err := m.submit(m.two, 700)
	m.must(err)
	for _, tc := range []struct {
		name         string
		u            domain.User
		record, view error
	}{
		{"admin", m.admin, nil, nil},
		{"money", m.money, nil, nil},
		{"lead (Project)", m.lead, domain.ErrForbidden, nil},
		{"work", m.work, domain.ErrForbidden, domain.ErrForbidden},
		{"resident", m.resident, domain.ErrForbidden, domain.ErrForbidden},
		{"another project's lead (a resident)", otherLead, domain.ErrForbidden, domain.ErrForbidden},
	} {
		_, err := m.record(tc.u, domain.ContributionInput{PremiseID: &flat2, Amount: 100})
		if !errors.Is(err, tc.record) { // errors.Is(nil, nil) is true
			t.Errorf("%s record: %v, want %v", tc.name, err, tc.record)
		}
		_, err = m.svc.Confirm(ctx, m.pr.ID, pending.ID, tc.u, act(tc.u))
		if tc.record != nil && !errors.Is(err, tc.record) {
			t.Errorf("%s confirm: %v, want %v", tc.name, err, tc.record)
		}
		_, _, err = m.svc.Contributions(ctx, m.pr.ID, domain.ContributionFilter{}, tc.u)
		if !errors.Is(err, tc.view) {
			t.Errorf("%s list: %v, want %v", tc.name, err, tc.view)
		}
	}
	// A finished project is read-only for the team; the list stays readable.
	done := domain.ProjectDone
	_, err = m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{Status: &done}, m.admin, act(m.admin))
	m.must(err)
	if _, err := m.record(m.money, domain.ContributionInput{PremiseID: &flat2, Amount: 100}); !errors.Is(err, domain.ErrProjectFinished) {
		t.Errorf("record in a finished project: %v", err)
	}
	if _, _, err := m.svc.Contributions(ctx, m.pr.ID, domain.ContributionFilter{}, m.money); err != nil {
		t.Errorf("list of a finished project: %v", err)
	}
	if _, err := m.submit(m.two, 100); !errors.Is(err, domain.ErrProjectFinished) {
		t.Errorf("contribute to a finished project: %v", err)
	}
}

func TestContributionVisibility(t *testing.T) {
	m := newMoneyEnv(t)
	flat1 := m.apt(m.house, 1)
	mine, err := m.submit(m.resident, 40000)
	m.must(err)
	_, err = m.submit(m.flatmate, 9900) // a flatmate's pending one
	m.must(err)
	_, err = m.record(m.money, domain.ContributionInput{PremiseID: &flat1, Amount: 25000})
	m.must(err)
	_, err = m.record(m.money, domain.ContributionInput{PremiseID: ptr(m.apt(m.house, 5)), Amount: 10000})
	m.must(err)

	d := m.view(m.resident)
	mm := d.Money
	if mm.SeesMoney || mm.Totals.Pending != 0 || mm.Contributors != nil {
		t.Errorf("a resident sees team money: %+v", mm)
	}
	if len(mm.Premises) != 1 || mm.Premises[0].Contributed != 25000 || !mm.Premises[0].Counted || *mm.Premises[0].Suggested != 10000 {
		t.Errorf("resident premises = %+v", mm.Premises)
	}
	if len(mm.Submissions) != 1 || mm.Submissions[0].ID != mine.ID || !mm.CanContribute {
		t.Errorf("resident submissions = %+v (not the flatmate's)", mm.Submissions)
	}
	// Work-only sees what residents see.
	if w := m.view(m.work).Money; w.SeesMoney || w.Totals.Pending != 0 || w.Contributors != nil || w.TeamSuggested != nil {
		t.Errorf("work sees %+v", w)
	}
	// The Project tick and Money see the money.
	for _, u := range []domain.User{m.lead, m.money, m.admin} {
		if v := m.view(u).Money; !v.SeesMoney || v.Totals.Pending != 49900 || len(v.Contributors) != 2 || *v.TeamSuggested != 10000 {
			t.Errorf("%s sees %+v", u.FirstName, v)
		}
	}
	// Open collection: residents see which premises gave.
	yes := true
	_, err = m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{ShowContributors: &yes}, m.lead, act(m.lead))
	m.must(err)
	if v := m.view(m.two).Money; len(v.Contributors) != 2 || v.Totals.Pending != 0 {
		t.Errorf("open collection = %+v", v)
	}
	// A closed collection: no button, no suggestion.
	no := false
	_, err = m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{Collection: &domain.StageInput{CollectionOpen: &no}}, m.lead, act(m.lead))
	m.must(err)
	if v := m.view(m.resident).Money; v.CanContribute || v.Open != nil || v.Premises[0].Suggested != nil {
		t.Errorf("closed collection = %+v", v)
	}
	if _, err := m.submit(m.resident, 100); err == nil {
		t.Error("contributed to a closed collection")
	}
	// The pending one may still be confirmed.
	if _, err := m.svc.Confirm(ctx, m.pr.ID, mine.ID, m.money, act(m.money)); err != nil {
		t.Errorf("confirm after closing: %v", err)
	}
}

func TestSuggestedAmounts(t *testing.T) {
	for _, tc := range []struct {
		target  int64
		counted int
		want    int64
	}{{100000, 10, 10000}, {100000, 3, 33400}, {100050, 1, 100100}, {1_000_000_000_000, 7, 142857142900}} {
		if got := domain.SuggestEqualShare(&tc.target, tc.counted); got == nil || *got != tc.want {
			t.Errorf("equal(%d, %d) = %v, want %d", tc.target, tc.counted, got, tc.want)
		}
	}
	if domain.SuggestEqualShare(nil, 10) != nil || domain.SuggestEqualShare(ptr(int64(100)), 0) != nil {
		t.Error("equal without a target or premises")
	}
	area := func(target, a, total, want int64) {
		t.Helper()
		got := domain.SuggestAreaShare(&target, &a, total)
		if got == nil || *got != want {
			t.Errorf("area(%d, %d, %d) = %v, want %d", target, a, total, got, want)
		}
	}
	area(2500000, 4550, 182000, 62500) // 25 000 × 45.5 / 1820 = 625
	area(100000, 3333, 10000, 33400)   // 333.3 → 334
	area(1_000_000_000_000, 10_000_000, 10_000_001, 999_999_900_100)
	if domain.SuggestAreaShare(ptr(int64(100)), nil, 100) != nil {
		t.Error("a premise without area got a suggestion")
	}

	// By area in a project: premises without an area get none, the team sees how many.
	m := newMoneyEnv(t)
	for n, a := range map[int]int64{1: 6000, 2: 4000} {
		pm, err := m.r.Premises.Get(ctx, m.apt(m.house, n))
		m.must(err)
		pm.AreaTotal = ptr(a)
		m.must(m.r.Premises.Update(ctx, &pm))
	}
	byArea := domain.SuggestArea
	_, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{Collection: &domain.StageInput{Suggest: &byArea}}, m.lead, act(m.lead))
	m.must(err)
	if v := m.view(m.resident).Money; *v.Premises[0].Suggested != 60000 {
		t.Errorf("flat 1 by area = %v", *v.Premises[0].Suggested)
	}
	three := m.live("+380500000061", "No area", 3)
	if v := m.view(three).Money; v.Premises[0].Suggested != nil || !v.CanContribute {
		t.Errorf("no area = %+v", v.Premises[0])
	}
	if v := m.view(m.money).Money; v.AreaMissing != 8 || v.TeamSuggested != nil {
		t.Errorf("team: %d without area", v.AreaMissing)
	}
	if v := m.view(m.resident).Money; v.AreaMissing != 0 {
		t.Error("a resident sees the area warning")
	}
}

func TestContributionDeleteRules(t *testing.T) {
	m := newMoneyEnv(t)
	flat1 := m.apt(m.house, 1)
	c, err := m.record(m.money, domain.ContributionInput{PremiseID: &flat1, Amount: 100})
	m.must(err)
	if err := m.svc.Delete(ctx, m.pr.ID, "test", m.admin, act(m.admin)); !errors.Is(err, domain.ErrProjectHasMoney) {
		t.Errorf("delete with money: %v", err)
	}
	// A stage with contributions stays, unless it is the last.
	no := false
	_, err = m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{Collection: &domain.StageInput{CollectionOpen: &no}}, m.admin, act(m.admin))
	m.must(err)
	first, err := m.svc.AddStage(ctx, m.pr.ID, domain.StageInput{Title: ptr("One")}, m.admin, act(m.admin))
	m.must(err)
	if first.ID != c.StageID {
		t.Fatalf("the first stage did not take over the hidden one")
	}
	second, err := m.svc.AddStage(ctx, m.pr.ID, domain.StageInput{Title: ptr("Two")}, m.admin, act(m.admin))
	m.must(err)
	var ve *domain.ValidationError
	if err := m.svc.DeleteStage(ctx, m.pr.ID, first.ID, m.admin, act(m.admin)); !errors.As(err, &ve) || ve.Fields["stage"] != "has_contributions" {
		t.Errorf("delete a stage with money: %v", err)
	}
	m.must(m.svc.DeleteStage(ctx, m.pr.ID, second.ID, m.admin, act(m.admin)))
	m.must(m.svc.DeleteStage(ctx, m.pr.ID, first.ID, m.admin, act(m.admin)))
	if d := m.view(m.admin); d.Money.Totals.Collected != 100 || d.HiddenStage() == nil {
		t.Errorf("the last stage kept its money as the hidden one: %+v", d.Money.Totals)
	}
	// Cancelled: the project may go.
	_, err = m.svc.CancelContribution(ctx, m.pr.ID, c.ID, "mistake", m.money, act(m.money))
	m.must(err)
	m.must(m.svc.Delete(ctx, m.pr.ID, "test", m.admin, act(m.admin)))
}

func TestContributionBot(t *testing.T) {
	m := newMoneyEnv(t)
	c, err := m.submit(m.resident, 50000)
	m.must(err)
	press := func(chat, op string, id int64) domain.ButtonReply {
		t.Helper()
		r, err := m.svc.OnButton(ctx, "telegram", chat, "501", "prc:"+op+":"+itoa(id))
		m.must(err)
		return r
	}
	// Someone without the Money tick.
	if r := press("9012", "c", c.ID); !r.Keep || r.Toast == "" {
		t.Errorf("work press = %+v", r)
	}
	// Reject asks for a reason; Back restores the buttons.
	r := press("9011", "r", c.ID)
	if !strings.Contains(r.Text, "причину") || r.Keyboard[0][0].Data != "prc:x:"+itoa(c.ID) {
		t.Errorf("reject press = %+v", r)
	}
	if r = press("9011", "x", c.ID); len(r.Keyboard) == 0 || r.Keyboard[0][0].Data != "prc:c:"+itoa(c.ID) {
		t.Errorf("back = %+v", r)
	}
	if taken, err := m.svc.OnText(ctx, "telegram", "9011", "not a reason"); taken || err != nil {
		t.Errorf("text after Back taken = %v %v", taken, err)
	}
	press("9011", "r", c.ID)
	if taken, err := m.svc.OnText(ctx, "telegram", "9011", "/cabinet"); taken || err != nil {
		t.Errorf("a command taken = %v %v", taken, err)
	}
	if taken, err := m.svc.OnText(ctx, "telegram", "9011", "No such payment in the jar"); !taken || err != nil {
		t.Fatalf("reason taken = %v %v", taken, err)
	}
	got, _ := m.r.Contributions.Get(ctx, c.ID)
	if got.State != domain.ContribRejected || got.Reason != "No such payment in the jar" || *got.UpdatedBy != m.money.ID {
		t.Errorf("after the reason = %+v", got)
	}
	if res := m.outboxTo("9021"); len(res) != 1 || !strings.Contains(res[0].Msg.Text, "No such payment in the jar") {
		t.Errorf("resident result = %+v", res)
	}
	// A late press shows the outcome: no Confirm / Reject any more, only the way back to the project.
	if r = press("9011", "c", c.ID); btn(r.Keyboard, "Підтвердити") != "" || btn(r.Keyboard, "Відхилити") != "" ||
		btn(r.Keyboard, "До проєкту") == "" || !strings.Contains(r.Text, "Відхилив") {
		t.Errorf("stale press = %+v", r)
	}
	// Confirm from the bot.
	c2, err := m.submit(m.resident, 1000)
	m.must(err)
	if r = press("9011", "c", c2.ID); !strings.Contains(r.Text, "Підтвердив") {
		t.Errorf("confirm press = %+v", r)
	}
	if got, _ = m.r.Contributions.Get(ctx, c2.ID); got.State != domain.ContribConfirmed {
		t.Errorf("not confirmed: %+v", got)
	}
	// A project without Money members notifies the admins, with a link to the admin panel's To confirm; the
	// team's messages link to the cabinet's (owner, 2026-12-03).
	queueLink := func(it domain.OutboxItem) string {
		kb := it.Msg.Keyboard
		if len(kb) < 2 {
			return ""
		}
		return kb[1][0].URL
	}
	if team := m.outboxTo("9011"); len(team) == 0 || queueLink(team[0]) != "https://example.com/my/projects?tab=queue" {
		t.Errorf("team link = %+v", team)
	}
	m.team(m.pr.ID, domain.TeamMember{UserID: m.work.ID, Perms: domain.ProjectPerms{Work: true}})
	m.link(m.admin, "9001")
	_, err = m.submit(m.resident, 300)
	m.must(err)
	if got := m.outboxTo("9001"); len(got) != 1 || queueLink(got[0]) != "https://example.com/admin/modules/projects?tab=queue" {
		t.Errorf("the admin's message = %+v", got)
	}
}

func TestFormatMoney(t *testing.T) {
	for _, tc := range []struct {
		loc, cur string
		minor    int64
		want     string
	}{
		{"uk", "UAH", 1250050, "12 500,50 ₴"},
		{"en", "UAH", 1250000, "12,500 ₴"},
		{"en", "USD", 5, "0.05 $"},
		{"uk", "CHF", 100000000, "1 000 000 CHF"},
	} {
		if got := domain.FormatMoney(tc.loc, tc.cur, tc.minor); got != tc.want {
			t.Errorf("FormatMoney(%s, %s, %d) = %q, want %q", tc.loc, tc.cur, tc.minor, got, tc.want)
		}
	}
}

func TestContributionQueue(t *testing.T) {
	m := newMoneyEnv(t)
	c, err := m.submit(m.resident, 500)
	m.must(err)
	ids := func(u domain.User) []int64 {
		t.Helper()
		q, err := m.svc.Queue(ctx, u)
		m.must(err)
		out := []int64{}
		for _, it := range q {
			out = append(out, it.ID)
		}
		return out
	}
	// With a Money member the queue is theirs; the admin confirms from the project's page if needed.
	if got := ids(m.money); len(got) != 1 || got[0] != c.ID {
		t.Errorf("money queue = %v", got)
	}
	if got := ids(m.admin); len(got) != 0 {
		t.Errorf("admin queue with a Money member = %v", got)
	}
	if can, _ := m.svc.CanConfirm(ctx, m.admin); !can {
		t.Error("an admin cannot confirm")
	}
	if can, _ := m.svc.CanConfirm(ctx, m.work); can {
		t.Error("a Work member can confirm")
	}
	if _, err := m.svc.Confirm(ctx, m.pr.ID, c.ID, m.admin, act(m.admin)); err != nil {
		t.Errorf("admin confirm from the page: %v", err)
	}
	// In the cabinet an admin is a resident: no queue, nothing to confirm without a tick.
	if can, _ := m.svc.CanConfirm(ctx, domain.CabinetUser(m.admin)); can {
		t.Error("an admin confirms in the cabinet")
	}
	// A blocked Money member does not count: the admins get the project's pending ones.
	c2, err := m.submit(m.resident, 600)
	m.must(err)
	m.money.Status = domain.StatusDisabled
	m.must(m.r.Users.Update(ctx, &m.money))
	if got := ids(m.admin); len(got) != 1 || got[0] != c2.ID {
		t.Errorf("admin queue without an active Money member = %v", got)
	}
	// An admin with the Money tick finds the project in the cabinet's queue, not in the admin panel's.
	m.team(m.pr.ID, domain.TeamMember{UserID: m.admin.ID, Perms: domain.ProjectPerms{Money: true}})
	if got := ids(domain.CabinetUser(m.admin)); len(got) != 1 || got[0] != c2.ID {
		t.Errorf("admin's cabinet queue with the Money tick = %v", got)
	}
	if got := ids(m.admin); len(got) != 0 {
		t.Errorf("admin panel queue with the admin as the Money member = %v", got)
	}
	// A Money member confirms their own "I contributed" (owner's decision: allowed, audited).
	both := m.mkResident("+380500000071", m.apt(m.house, 7), func(u *domain.User) { u.FirstName = "Both" })
	m.team(m.pr.ID, domain.TeamMember{UserID: both.ID, Perms: domain.ProjectPerms{Money: true}})
	own, err := m.submit(both, 700)
	m.must(err)
	if _, err := m.svc.Confirm(ctx, m.pr.ID, own.ID, both, act(both)); err != nil {
		t.Errorf("confirm one's own: %v", err)
	}
}

// A confirmed "I contributed" the team cancels later: the resident is told, with the reason; a contribution the
// team recorded itself has no one to tell.
func TestContributionCancelTellsTheResident(t *testing.T) {
	m := newMoneyEnv(t)
	c, err := m.submit(m.resident, 50000)
	m.must(err)
	_, err = m.svc.Confirm(ctx, m.pr.ID, c.ID, m.money, act(m.money))
	m.must(err)
	before := len(m.outboxTo("9021"))
	_, err = m.svc.CancelContribution(ctx, m.pr.ID, c.ID, "Counted twice", m.money, act(m.money))
	m.must(err)
	msgs := m.outboxTo("9021")
	if len(msgs) != before+1 {
		t.Fatalf("resident messages = %+v", msgs)
	}
	last := msgs[len(msgs)-1].Msg
	if !strings.Contains(last.Text, "скасовано") || !strings.Contains(last.Text, "Counted twice") || !strings.Contains(last.Text, "500") ||
		len(last.Buttons) != 1 || last.Buttons[0].URL != "https://example.com/my/projects/"+itoa(m.pr.ID) {
		t.Fatalf("cancel message = %+v", last)
	}
	flat := m.apt(m.house, 2)
	rec, err := m.record(m.money, domain.ContributionInput{PremiseID: &flat, Amount: 100})
	m.must(err)
	all, err := m.r.Outbox.ListByOriginPrefix(ctx, "contribution:")
	m.must(err)
	_, err = m.svc.CancelContribution(ctx, m.pr.ID, rec.ID, "Wrong flat", m.money, act(m.money))
	m.must(err)
	after, err := m.r.Outbox.ListByOriginPrefix(ctx, "contribution:")
	m.must(err)
	if len(after) != len(all) {
		t.Errorf("a recorded contribution's cancel sent %+v", after[len(all):])
	}
}
