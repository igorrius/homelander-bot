package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type pollEnv struct {
	*chatEnv
	modules  *domain.ModuleService
	polls    *domain.PollService
	a        domain.Actor
	houseB   domain.House
	tenant   domain.ResidencyStatus
	reg      domain.ResidencyStatus
	statuses []int64 // all three
}

func newPollEnv(t *testing.T) *pollEnv {
	t.Helper()
	c := newChatEnv(t)
	p := &pollEnv{chatEnv: c, a: actor(c.admin)}
	p.modules = &domain.ModuleService{R: c.r, Now: c.clock.Now}
	n := c.notifier()
	p.polls = &domain.PollService{R: c.r, Now: c.clock.Now, Modules: p.modules, Data: c.data, Notifier: n, I18n: n.I18n,
		DefaultLocale: n.DefaultLocale, PublicURL: "https://home.example", BotURL: func() string { return "https://t.me/test_bot" }}
	p.modules.Defs = []domain.ModuleDef{on(p.polls.Def())}
	c.data.Modules = p.modules
	c.must(p.modules.EnsureAll(ctx))
	sts, err := c.r.Statuses.List(ctx, false)
	c.must(err)
	for _, s := range sts {
		p.statuses = append(p.statuses, s.ID)
		switch s.Code {
		case "tenant":
			p.tenant = s
		case "registered":
			p.reg = s
		}
	}
	p.houseB = c.mkHouse("2", 1, 20)
	return p
}

// resident makes an active resident living in the flats given as house, apartment, status.
func (p *pollEnv) resident(phone string, flats ...any) domain.User {
	p.t.Helper()
	u := p.mkUser(phone, func(u *domain.User) { u.FirstName = "Olena" + phone[len(phone)-2:] })
	for i := 0; i < len(flats); i += 3 {
		r := domain.Residency{UserID: u.ID, PremiseID: p.apt(flats[i].(domain.House), flats[i+1].(int)),
			StatusID: flats[i+2].(domain.ResidencyStatus).ID, CreatedAt: p.clock.t}
		p.must(p.r.Residencies.Create(ctx, &r))
	}
	return p.get(u.ID) // loaded again: Resident comes from the residencies
}

func (p *pollEnv) input(mod ...func(*domain.PollInput)) domain.PollInput {
	in := domain.PollInput{Question: ptr("Cameras in the yard?"), StatusIDs: ptr(append([]int64(nil), p.statuses...)),
		EndsAt: ptr(p.clock.t.Add(72 * time.Hour))}
	for _, m := range mod {
		m(&in)
	}
	return in
}

func (p *pollEnv) open(mod ...func(*domain.PollInput)) domain.Poll {
	p.t.Helper()
	d, err := p.polls.Create(ctx, p.input(mod...), p.a)
	p.must(err)
	p.must(p.polls.Publish(ctx, d.ID, p.a))
	got, err := p.r.Polls.Get(ctx, d.ID)
	p.must(err)
	return got
}

func TestPollDraftValidation(t *testing.T) {
	p := newPollEnv(t)
	_, err := p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.Question = ptr("  ") }), p.a)
	fieldErr(t, err, "question", "required")
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.Question = ptr(strings.Repeat("я", 301)) }), p.a)
	fieldErr(t, err, "question", "too_long")
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.Standard, in.Options = ptr(false), ptr([]string{"one"}) }), p.a)
	fieldErr(t, err, "options", "out_of_range")
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) {
		in.Standard, in.Options = ptr(false), ptr([]string{"a", strings.Repeat("b", 101)})
	}), p.a)
	fieldErr(t, err, "options", "too_long")
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.StatusIDs = ptr([]int64{}) }), p.a)
	fieldErr(t, err, "statusIds", "required")
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.HouseIDs = ptr([]int64{999}) }), p.a)
	fieldErr(t, err, "houseIds", "invalid")
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.Multiple, in.RuleOption = ptr(true), ptr(0) }), p.a)
	fieldErr(t, err, "ruleOption", "out_of_range")
	d, err := p.polls.Create(ctx, p.input(), p.a)
	if err != nil || d.State != domain.PollDraft || !d.Standard || len(d.Options) != 2 || d.Options[0].Text != "for" ||
		d.Count != domain.CountApartment || !d.ShowOnSite || p.auditCount(domain.ActPollCreated) != 1 {
		t.Fatalf("draft = %+v, %v", d, err)
	}
	p.clock.Advance(80 * time.Hour)
	fieldErr(t, p.polls.Publish(ctx, d.ID, p.a), "endsAt", "past")
}

func TestOpenVoteApartmentOnly(t *testing.T) {
	p := newPollEnv(t)
	_, err := p.polls.Create(ctx, p.input(func(in *domain.PollInput) {
		in.Count, in.OpenVote = ptr(domain.CountPerson), ptr(true)
	}), p.a)
	fieldErr(t, err, "openVote", "out_of_range")
}

func TestPollPublishLimitAndFreeze(t *testing.T) {
	p := newPollEnv(t)
	d, err := p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.EndsAt = ptr(p.clock.t.Add(91 * 24 * time.Hour)) }), p.a)
	p.must(err)
	fieldErr(t, p.polls.Publish(ctx, d.ID, p.a), "endsAt", "out_of_range")
	o := p.open()
	_, err = p.polls.Update(ctx, o.ID, domain.PollInput{Standard: ptr(false), Options: ptr([]string{"x", "y"})}, p.a)
	fieldErr(t, err, "options", "frozen")
	_, err = p.polls.Update(ctx, o.ID, domain.PollInput{LiveResults: ptr(true)}, p.a)
	p.must(err)
	_, err = p.polls.Update(ctx, o.ID, domain.PollInput{LiveResults: ptr(false)}, p.a)
	fieldErr(t, err, "liveResults", "frozen")
	_, err = p.polls.Update(ctx, o.ID, domain.PollInput{EndsAt: ptr(o.EndsAt.Add(-time.Hour))}, p.a)
	fieldErr(t, err, "endsAt", "out_of_range")
	got, err := p.polls.Update(ctx, o.ID, domain.PollInput{EndsAt: ptr(o.EndsAt.Add(24 * time.Hour)), Description: ptr("Two cameras")}, p.a)
	if err != nil || !got.EndsAt.Equal(o.EndsAt.Add(24*time.Hour)) || got.Description != "Two cameras" || p.auditCount(domain.ActPollExtended) != 1 {
		t.Fatalf("extend = %+v, %v", got, err)
	}
	if err := p.polls.Delete(ctx, o.ID, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("delete open = %v", err)
	}
}

func TestEligibleByHouseAndStatus(t *testing.T) {
	p := newPollEnv(t)
	owner := p.resident("+380501000001", p.house, 5, p.owner)
	tenant := p.resident("+380501000002", p.house, 6, p.tenant)
	other := p.resident("+380501000003", p.houseB, 7, p.owner)
	off := p.resident("+380501000004", p.house, 8, p.owner)
	off.Status = domain.StatusDisabled
	p.must(p.r.Users.Update(ctx, &off))
	o := p.open(func(in *domain.PollInput) {
		in.HouseIDs, in.StatusIDs = ptr([]int64{p.house.ID}), ptr([]int64{p.owner.ID})
	})
	for _, c := range []struct {
		u    domain.User
		want int
	}{{owner, 1}, {tenant, 0}, {other, 0}, {off, 0}} {
		units, err := p.polls.Eligible(ctx, o, c.u.ID)
		if err != nil || len(units) != c.want {
			t.Errorf("%s: units %+v, %v", c.u.Phone, units, err)
		}
	}
	if n, _ := p.polls.EligibleUnits(ctx, o); n != 1 {
		t.Fatalf("eligible units = %d", n)
	}
}

func TestCastApartmentMode(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	b := p.resident("+380501000002", p.house, 5, p.reg)
	o := p.open()
	unit := p.unit(p.house, 5)
	r, err := p.polls.Cast(ctx, o.ID, a.ID, unit, 1, 0, "telegram")
	if err != nil || !r.Changed || r.Ballot.Version != 1 || r.Conflict != nil {
		t.Fatalf("first = %+v, %v", r, err)
	}
	r, err = p.polls.Cast(ctx, o.ID, b.ID, unit, 2, 0, "telegram")
	if err != nil || r.Changed || r.Conflict == nil || r.Conflict.Mask != 1 || r.Conflict.CastBy != a.ID {
		t.Fatalf("second without seeing = %+v, %v", r, err)
	}
	r, err = p.polls.Cast(ctx, o.ID, b.ID, unit, 2, 1, "cabinet")
	if err != nil || !r.Changed || r.Ballot.Version != 2 || r.Ballot.CastBy != b.ID {
		t.Fatalf("change = %+v, %v", r, err)
	}
	h, _ := p.r.Polls.Changes(ctx, o.ID, unit.Key())
	if len(h) != 2 || h[1].From != 1 || h[1].To != 2 || h[1].Via != "cabinet" {
		t.Fatalf("history = %+v", h)
	}
	if p.auditCount(domain.ActPollVoteCast) != 1 || p.auditCount(domain.ActPollVoteChanged) != 1 {
		t.Fatal("audit rows missing")
	}
	if got, _ := p.r.Polls.Get(ctx, o.ID); !got.Dirty {
		t.Fatal("poll not marked dirty")
	}
}

func TestCastSameMaskNoop(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	o := p.open()
	unit := p.unit(p.house, 5)
	_, err := p.polls.Cast(ctx, o.ID, a.ID, unit, 1, 0, "telegram")
	p.must(err)
	r, err := p.polls.Cast(ctx, o.ID, a.ID, unit, 1, 1, "telegram")
	if err != nil || r.Changed || r.Ballot.Version != 1 || p.auditCount(domain.ActPollVoteCast)+p.auditCount(domain.ActPollVoteChanged) != 1 {
		t.Fatalf("same = %+v, %v", r, err)
	}
}

func TestCastPersonModeAndTwoFlats(t *testing.T) {
	p := newPollEnv(t)
	u := p.resident("+380501000001", p.house, 5, p.owner, p.houseB, 7, p.owner)
	per := p.open(func(in *domain.PollInput) { in.Count = ptr(domain.CountPerson) })
	units, _ := p.polls.Eligible(ctx, per, u.ID)
	if len(units) != 1 || units[0] != (domain.PollUnit{UserID: u.ID}) {
		t.Fatalf("person units = %+v", units)
	}
	apt := p.open()
	units, _ = p.polls.Eligible(ctx, apt, u.ID)
	if len(units) != 2 {
		t.Fatalf("apartment units = %+v", units)
	}
	for _, unit := range units {
		if _, err := p.polls.Cast(ctx, apt.ID, u.ID, unit, 1, 0, "telegram"); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := p.r.Polls.Ballots(ctx, apt.ID); len(b) != 2 {
		t.Fatalf("ballots = %+v", b)
	}
	mine, err := p.polls.MyBallots(ctx, apt.ID, u.ID)
	if err != nil || len(mine) != 2 || mine[0].Ballot == nil || mine[0].HouseName != "1" || mine[0].CastByName == "" {
		t.Fatalf("MyBallots = %+v, %v", mine, err)
	}
}

func TestCastClosedOrModuleOff(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	o := p.open()
	unit := p.unit(p.house, 5)
	_, err := p.modules.SetEnabled(ctx, domain.PollsCode, false, p.a)
	p.must(err)
	if _, err := p.polls.Cast(ctx, o.ID, a.ID, unit, 1, 0, "telegram"); !errors.Is(err, domain.ErrModuleOff) {
		t.Fatalf("off = %v", err)
	}
	_, err = p.modules.SetEnabled(ctx, domain.PollsCode, true, p.a)
	p.must(err)
	p.must(p.polls.Close(ctx, o.ID, p.a))
	if _, err := p.polls.Cast(ctx, o.ID, a.ID, unit, 1, 0, "telegram"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("closed = %v", err)
	}
	if b, _ := p.r.Polls.Ballots(ctx, o.ID); len(b) != 0 {
		t.Fatal("a ballot was written")
	}
}

func TestCastMultipleMaxChoices(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	o := p.open(func(in *domain.PollInput) {
		in.Standard, in.Options, in.Multiple, in.MaxChoices = ptr(false), ptr([]string{"Sat", "Sun", "Mon"}), ptr(true), ptr(2)
	})
	unit := p.unit(p.house, 5)
	for _, bad := range []uint16{0, 0b111, 0b1000} {
		_, err := p.polls.Cast(ctx, o.ID, a.ID, unit, bad, 0, "telegram")
		fieldErr(t, err, "options", "invalid")
	}
	if _, err := p.polls.Cast(ctx, o.ID, a.ID, unit, 0b101, 0, "telegram"); err != nil {
		t.Fatal(err)
	}
	single := p.open()
	_, err := p.polls.Cast(ctx, single.ID, a.ID, unit, 0b11, 0, "telegram")
	fieldErr(t, err, "options", "invalid")
}

func TestEligibilityAtVoteTime(t *testing.T) {
	p := newPollEnv(t)
	o := p.open()
	late := p.resident("+380501000009", p.house, 9, p.owner)
	unit := p.unit(p.house, 9)
	if _, err := p.polls.Cast(ctx, o.ID, late.ID, unit, 1, 0, "telegram"); err != nil {
		t.Fatalf("late resident = %v", err)
	}
	rs, _ := p.r.Residencies.ListByUser(ctx, late.ID)
	p.must(p.r.Residencies.Delete(ctx, rs[0].ID))
	if _, err := p.polls.Cast(ctx, o.ID, late.ID, unit, 2, 1, "telegram"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("moved out = %v", err)
	}
	if b, _ := p.r.Polls.Ballots(ctx, o.ID); len(b) != 1 || b[0].Mask != 1 {
		t.Fatalf("ballots = %+v", b)
	}
}

func TestTallyRules(t *testing.T) {
	p := newPollEnv(t)
	var us []domain.User
	for i, phone := range []string{"+380501000001", "+380501000002", "+380501000003", "+380501000004"} {
		us = append(us, p.resident(phone, p.house, i+1, p.owner))
	}
	vote := func(o domain.Poll, i int, mask uint16) {
		_, err := p.polls.Cast(ctx, o.ID, us[i].ID, p.unit(p.house, i+1), mask, 0, "telegram")
		p.must(err)
	}
	of := p.open(func(in *domain.PollInput) { in.RuleOption, in.RulePercent = ptr(0), ptr(50) })
	vote(of, 0, 1)
	vote(of, 1, 1)
	vote(of, 2, 2)
	r, err := p.polls.Tally(ctx, of)
	if err != nil || r.Cast != 3 || r.Eligible != 4 || r.Counts[0] != 2 || r.Counts[1] != 1 || r.Passed == nil || !*r.Passed {
		t.Fatalf("2 of 4 eligible at 50%% = %+v, %v", r, err)
	}
	cast := p.open(func(in *domain.PollInput) {
		in.RuleOption, in.RulePercent, in.RuleBase = ptr(0), ptr(67), ptr(domain.RuleOfCast)
	})
	vote(cast, 0, 1)
	vote(cast, 1, 1)
	vote(cast, 2, 2)
	if r, _ := p.polls.Tally(ctx, cast); r.Passed == nil || *r.Passed {
		t.Fatalf("2 of 3 cast at 67%% = %+v", r)
	}
	if r, _ := p.polls.Tally(ctx, p.open()); r.Passed != nil {
		t.Fatal("no rule, but a decision")
	}
}

func TestPollsListRows(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	o := p.open()
	_, err := p.polls.Cast(ctx, o.ID, a.ID, p.unit(p.house, 5), 1, 0, "telegram")
	p.must(err)
	p.open(func(in *domain.PollInput) { in.ShowOnSite = ptr(false) })
	p.must(p.polls.Refresh(ctx))
	rows := p.pollRows()
	if len(rows) != 1 || rows[0]["question"] != "Cameras in the yard?" || rows[0]["voted"] != float64(1) || rows[0]["results"] != nil {
		t.Fatalf("open rows = %+v", rows)
	}
	p.must(p.polls.Close(ctx, o.ID, p.a))
	rows = p.pollRows()
	raw, _ := json.Marshal(rows)
	if rows[0]["state"] != "closed" || rows[0]["results"] == nil || strings.Contains(string(raw), "Olena") || strings.Contains(string(raw), "h1a5") {
		t.Fatalf("closed rows = %s", raw)
	}
}

func (p *pollEnv) pollRows() []map[string]any {
	p.t.Helper()
	v, err := p.data.Get(ctx, domain.PollsListKey)
	p.must(err)
	out := []map[string]any{}
	for _, r := range v.Rows {
		m := map[string]any{}
		for k, c := range r.Cells {
			var x any
			p.must(json.Unmarshal(c, &x))
			m[k] = x
		}
		out = append(out, m)
	}
	return out
}

func TestConcurrentCast(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	b := p.resident("+380501000002", p.house, 5, p.owner)
	o := p.open()
	unit := p.unit(p.house, 5)
	var wg sync.WaitGroup
	results := make([]domain.CastResult, 2)
	errs := make([]error, 2)
	for i, u := range []domain.User{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = p.polls.Cast(ctx, o.ID, u.ID, unit, uint16(i+1), 0, "telegram")
		}()
	}
	wg.Wait()
	changed, conflicts := 0, 0
	for i := range results {
		if errs[i] != nil {
			t.Fatalf("cast %d: %v", i, errs[i])
		}
		if results[i].Changed {
			changed++
		}
		if results[i].Conflict != nil {
			conflicts++
		}
	}
	if changed != 1 || conflicts != 1 {
		t.Fatalf("results = %+v", results)
	}
}

func TestCastAfterEndsAtBeforeTick(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501000001", p.house, 5, p.owner)
	o := p.open()
	p.clock.Advance(73 * time.Hour) // past ends_at, the timer has not closed it yet
	_, err := p.polls.Cast(ctx, o.ID, a.ID, p.unit(p.house, 5), 1, 0, "telegram")
	if !errors.Is(err, domain.ErrPollClosed) {
		t.Fatalf("late vote = %v", err)
	}
}

func TestOpenPollEditableAfterItsLabelIsDeleted(t *testing.T) {
	p := newPollEnv(t)
	l := p.mkLabel("residents")
	o := p.open(func(in *domain.PollInput) { in.LabelIDs = ptr([]int64{l.ID}) })
	p.must(p.r.Labels.Delete(ctx, l.ID))
	got, err := p.polls.Update(ctx, o.ID, domain.PollInput{Description: ptr("New details"), EndsAt: ptr(o.EndsAt.Add(time.Hour))}, p.a)
	if err != nil || got.Description != "New details" {
		t.Fatalf("update = %+v, %v", got, err)
	}
	_, err = p.polls.Update(ctx, o.ID, domain.PollInput{Description: ptr(strings.Repeat("я", 2001))}, p.a)
	fieldErr(t, err, "description", "too_long")
}

// countingResidencies counts per-person residency reads.
type countingResidencies struct {
	domain.ResidencyRepo
	byUser *int
}

func (c countingResidencies) ListByUser(ctx context.Context, userID int64) ([]domain.Residency, error) {
	*c.byUser++
	return c.ResidencyRepo.ListByUser(ctx, userID)
}

func TestTurnoutReadsResidenciesOnce(t *testing.T) {
	p := newPollEnv(t)
	for i, phone := range []string{"+380501000001", "+380501000002", "+380501000003"} {
		p.resident(phone, p.house, i+1, p.owner)
	}
	o := p.open()
	n := 0
	p.polls.R.Residencies = countingResidencies{ResidencyRepo: p.r.Residencies, byUser: &n}
	got, err := p.polls.EligibleUnits(ctx, o)
	if err != nil || got != 3 {
		t.Fatalf("eligible = %d, %v", got, err)
	}
	if n != 0 {
		t.Fatalf("read residencies person by person: %d times", n)
	}
}

func TestEligibleByPremiseType(t *testing.T) {
	p := newPollEnv(t)
	park := p.mkPremise(p.house.ID, "П-1", domain.PremiseParking, ptr(-1))
	shop := p.mkPremise(p.house.ID, "Н-1", domain.PremiseNonresidential, ptr(1))
	u := p.resident("+380501000001", p.house, 5, p.owner)
	for _, id := range []int64{park.ID, shop.ID} {
		p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: id, StatusID: p.owner.ID}))
	}
	o := p.open()
	units, err := p.polls.Eligible(ctx, o, u.ID)
	if err != nil || len(units) != 2 || units[0] != p.unit(p.house, 5) || units[1].PremiseID != shop.ID {
		t.Fatalf("default types: %+v, %v", units, err)
	}
	withParking := p.open(func(in *domain.PollInput) {
		in.PremiseTypes = ptr([]domain.PremiseType{domain.PremiseParking, domain.PremiseApartment})
	})
	if withParking.PremiseTypes[0] != domain.PremiseApartment {
		t.Errorf("types are kept in their order: %v", withParking.PremiseTypes)
	}
	units, _ = p.polls.Eligible(ctx, withParking, u.ID)
	if len(units) != 2 || units[1].PremiseID != park.ID {
		t.Errorf("apartment + parking: %+v", units)
	}
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.PremiseTypes = ptr([]domain.PremiseType{}) }), p.a)
	wantFields(t, err, map[string]string{"premiseTypes": "required"})
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.PremiseTypes = ptr([]domain.PremiseType{"garage"}) }), p.a)
	wantFields(t, err, map[string]string{"premiseTypes": "invalid"})
	person := p.open(func(in *domain.PollInput) { in.Count = ptr(domain.CountPerson) })
	if units, _ := p.polls.Eligible(ctx, person, u.ID); len(units) != 1 || units[0].UserID != u.ID {
		t.Errorf("person mode: %+v", units)
	}
}

func TestEligibleCommunityPremiseOnlyWithoutHouseFilter(t *testing.T) {
	p := newPollEnv(t)
	hall := p.mkPremise(0, "Н-К", domain.PremiseNonresidential, ptr(1))
	u := p.resident("+380501000001")
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: hall.ID, StatusID: p.owner.ID}))
	all := p.open()
	if units, _ := p.polls.Eligible(ctx, all, u.ID); len(units) != 1 || units[0].PremiseID != hall.ID {
		t.Errorf("poll of the whole community: %+v", units)
	}
	houseOnly := p.open(func(in *domain.PollInput) { in.HouseIDs = ptr([]int64{p.house.ID}) })
	if units, _ := p.polls.Eligible(ctx, houseOnly, u.ID); len(units) != 0 {
		t.Errorf("poll of one house: %+v", units)
	}
	turnout, err := p.polls.TurnoutByHouse(ctx, all)
	if err != nil || len(turnout) != 1 || turnout[0].HouseID != 0 || turnout[0].Eligible != 1 {
		t.Errorf("turnout = %+v, %v", turnout, err)
	}
}

// A poll may be limited to entrances next to houses: residents of the chosen houses and of the
// chosen entrances vote (a union), except that a house with some of its entrances chosen counts only
// through them; without either, everyone does.
func TestEligibleEntrances(t *testing.T) {
	p := newPollEnv(t)
	e2 := domain.Entrance{HouseID: p.houseB.ID, Number: 2}
	p.must(p.r.Entrances.Create(ctx, &e2))
	inside := p.r.Premises
	flat, err := inside.Get(ctx, p.apt(p.houseB, 7))
	p.must(err)
	flat.EntranceID = &e2.ID
	p.must(inside.Update(ctx, &flat))
	inEntrance := p.resident("+380501000001", p.houseB, 7, p.owner)
	elsewhere := p.resident("+380501000002", p.houseB, 8, p.owner)
	inHouseA := p.resident("+380501000003", p.house, 5, p.owner)
	votes := func(o domain.Poll, u domain.User) bool {
		t.Helper()
		units, err := p.polls.Eligible(ctx, o, u.ID)
		p.must(err)
		return len(units) > 0
	}
	only := p.open(func(in *domain.PollInput) { in.EntranceIDs = ptr([]int64{e2.ID}) })
	if !votes(only, inEntrance) || votes(only, elsewhere) || votes(only, inHouseA) {
		t.Error("a poll of one entrance")
	}
	union := p.open(func(in *domain.PollInput) {
		in.HouseIDs, in.EntranceIDs = ptr([]int64{p.house.ID}), ptr([]int64{e2.ID})
	})
	if !votes(union, inEntrance) || votes(union, elsewhere) || !votes(union, inHouseA) {
		t.Error("house A and entrance 2 of house B")
	}
	if all := p.open(); !votes(all, elsewhere) || !votes(all, inEntrance) {
		t.Error("a poll of everyone")
	}
	// A house with some of its own entrances chosen means just those entrances, not the whole house.
	narrowed := p.open(func(in *domain.PollInput) {
		in.HouseIDs, in.EntranceIDs = ptr([]int64{p.house.ID, p.houseB.ID}), ptr([]int64{e2.ID})
	})
	if !votes(narrowed, inEntrance) || votes(narrowed, elsewhere) || !votes(narrowed, inHouseA) {
		t.Error("house A, house B and entrance 2 of house B")
	}
	if len(narrowed.HouseIDs) != 1 || narrowed.HouseIDs[0] != p.house.ID {
		t.Errorf("houses = %v, want only house A", narrowed.HouseIDs)
	}
	if only.EntranceIDs[0] != e2.ID {
		t.Errorf("entrances not kept: %+v", only.EntranceIDs)
	}
	_, err = p.polls.Create(ctx, p.input(func(in *domain.PollInput) { in.EntranceIDs = ptr([]int64{999}) }), p.a)
	wantFields(t, err, map[string]string{"entranceIds": "invalid"})
}

// moveOut ends every residency of u.
func (p *pollEnv) moveOut(u domain.User) {
	p.t.Helper()
	rs, err := p.r.Residencies.ListByUser(ctx, u.ID)
	p.must(err)
	for _, r := range rs {
		p.must(p.r.Residencies.Delete(ctx, r.ID))
	}
}

func TestPollCloseKeepsEligible(t *testing.T) {
	p := newPollEnv(t)
	a := p.resident("+380501110001", p.house, 1, p.tenant)
	p.resident("+380501110002", p.house, 2, p.tenant)
	poll := p.open()
	if _, kept, err := p.polls.EligibleAt(ctx, poll); err != nil || kept {
		t.Fatalf("open poll kept = %v %v", kept, err)
	}
	p.must(p.polls.Close(ctx, poll.ID, p.a))
	// People move after the closing: the poll still knows who could vote.
	p.moveOut(a)
	p.resident("+380501110003", p.house, 3, p.tenant)
	closed, err := p.polls.Get(ctx, poll.ID)
	p.must(err)
	units, kept, err := p.polls.EligibleAt(ctx, closed)
	p.must(err)
	want := []domain.EligibleUnit{{Unit: p.unit(p.house, 1), PremiseID: p.apt(p.house, 1)}, {Unit: p.unit(p.house, 2), PremiseID: p.apt(p.house, 2)}}
	if !kept || !sameUnits(units, want) || closed.Result.Eligible != 2 {
		t.Fatalf("kept = %v %v, eligible %d", kept, units, closed.Result.Eligible)
	}

	// Person mode: the unit is the person, counted in their first flat in scope.
	two := p.resident("+380501110004", p.houseB, 5, p.tenant, p.house, 4, p.tenant)
	person := p.open(func(in *domain.PollInput) { in.Count = ptr(domain.CountPerson) })
	p.must(p.polls.Close(ctx, person.ID, p.a))
	person, _ = p.polls.Get(ctx, person.ID)
	units, kept, err = p.polls.EligibleAt(ctx, person)
	p.must(err)
	var got *domain.EligibleUnit
	for i, u := range units {
		if u.Unit.UserID == two.ID {
			got = &units[i]
		}
	}
	if !kept || got == nil || got.PremiseID != p.apt(p.house, 4) {
		t.Fatalf("person = %v %+v", kept, units)
	}
}

func sameUnits(a, b []domain.EligibleUnit) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[domain.EligibleUnit]bool{}
	for _, u := range a {
		seen[u] = true
	}
	for _, u := range b {
		if !seen[u] {
			return false
		}
	}
	return true
}

// TestPollEligibilityNeedsResidencyOnly: an active person with a residency of a status the poll allows votes, and
// answers a questionnaire; there is no flag to set (roles spec §5.3). A role without a residency gives neither: staff
// read the cabinet, they don't vote or answer as residents (owner, Q6). A residency of a status the poll leaves out
// and a closed account give no vote either, as before.
func TestPollEligibilityNeedsResidencyOnly(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	poll := q.open(func(in *domain.PollInput) { in.StatusIDs = ptr([]int64{q.owner.ID}) })
	olena := q.resident("+380501000001", q.house, 5, q.owner)
	tenant := q.resident("+380501000002", q.house, 6, q.tenant)
	staff := q.mkUser("+380501000003", admin, func(u *domain.User) { u.FirstName = "Staff" })
	gone := q.resident("+380501000004", q.house, 7, q.owner)
	gone.Status = domain.StatusDisabled
	q.must(q.r.Users.Update(ctx, &gone))
	if !olena.Resident() || staff.Resident() || !staff.HasRole() {
		t.Fatalf("resident %v, staff resident %v, staff role %v", olena.Resident(), staff.Resident(), staff.HasRole())
	}
	for _, tc := range []struct {
		who  string
		u    domain.User
		want []domain.PollUnit
	}{
		{"resident with an allowed status", olena, []domain.PollUnit{q.unit(q.house, 5)}},
		{"resident with a status the poll leaves out", tenant, nil},
		{"Administrator living nowhere", staff, nil},
		{"closed account", gone, nil},
	} {
		got, err := q.polls.Eligible(ctx, poll, tc.u.ID)
		q.must(err)
		if len(got) != len(tc.want) || (len(got) == 1 && got[0] != tc.want[0]) {
			t.Errorf("%s: eligible %+v, want %+v", tc.who, got, tc.want)
		}
	}
	voters, err := q.polls.Voters(ctx, poll)
	q.must(err)
	if len(voters) != 1 || len(voters[olena.ID]) != 1 {
		t.Errorf("voters = %+v", voters)
	}
	if n, err := q.polls.EligibleUnits(ctx, poll); err != nil || n != 1 {
		t.Errorf("eligible units = %d, %v", n, err)
	}
	if _, err := q.polls.Cast(ctx, poll.ID, staff.ID, q.unit(q.house, 5), 1, 0, "cabinet"); err == nil {
		t.Error("a role without a residency voted")
	}

	// A questionnaire of every status: both residents answer, the Administrator does not.
	x := q.publish()
	for _, tc := range []struct {
		who string
		u   domain.User
		n   int
	}{{"owner", olena, 1}, {"tenant", tenant, 1}, {"Administrator living nowhere", staff, 0}, {"closed account", gone, 0}} {
		units, err := q.qs.Units(ctx, x, tc.u.ID)
		q.must(err)
		if len(units) != tc.n {
			t.Errorf("questionnaire, %s: units %+v", tc.who, units)
		}
	}
	aud, err := q.qs.Audience(ctx, x)
	q.must(err)
	if len(aud) != 2 {
		t.Errorf("questionnaire audience = %+v", aud)
	}
}

// TestManagerWhoLives (roles review focus 2): a resident who holds a role with feed.publish votes once for their
// premise as every resident does and reads the residents' data; the role gives feed.publish and nothing else, so
// polls.manage is refused and the poll's report in the bot is the residents' open level, not the closed one.
func TestManagerWhoLives(t *testing.T) {
	t.Parallel()
	c := newCardEnv(t)
	poll := c.poll()
	editor := c.mkRole("editor", domain.PermFeedPublish)
	m := c.voter("+380501000010", "9510", 7, c.owner)
	c.must(c.r.Roles.Assign(ctx, m.ID, editor.ID, nil, nil))
	m = c.get(m.ID)

	units, err := c.polls.Eligible(ctx, poll, m.ID)
	c.must(err)
	if len(units) != 1 || units[0] != c.unit(c.house, 7) {
		t.Fatalf("units = %+v", units)
	}
	if _, err := c.polls.Cast(ctx, poll.ID, m.ID, units[0], 1, 0, "cabinet"); err != nil {
		t.Fatalf("vote: %v", err)
	}
	if voters, err := c.polls.Voters(ctx, poll); err != nil || len(voters[m.ID]) != 1 {
		t.Fatalf("voters = %+v, %v", voters, err)
	}
	if !domain.CanReadResidents(m) {
		t.Error("a resident manager can't read the residents' data")
	}
	if !m.Can(domain.PermFeedPublish) || m.Can(domain.PermPollsManage) || m.Can(domain.PermPollsResultsView) {
		t.Errorf("perms = %v", m.Perms)
	}
	before := len(c.filesTo("9510"))
	c.pressReport("9510", "rep:f:poll:"+strconv.FormatInt(poll.ID, 10))
	files := c.filesTo("9510")
	if len(files) != before+1 || !strings.Contains(files[len(files)-1].Name, "-report-open") {
		t.Fatalf("bot report for the manager: %+v", files)
	}
}
