package sqlite_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func TestContributionsRoundTrip(t *testing.T) {
	c := newCatalog(t)
	db := c.premises.DB
	pr, cr := sqlite.Projects{DB: db}, sqlite.Contributions{DB: db}
	a := c.house(t, "A", 1, 4)
	b := c.house(t, "B", 1, 2)
	u := mkUser(t, c.users, "+380500000201", "Money", "One")
	p := domain.Project{Title: "Cameras", Status: domain.ProjectExecution, Scope: domain.ScopeHouses, HouseIDs: []int64{a.ID},
		PremiseTypes: []domain.PremiseType{domain.PremiseApartment}, CreatedAt: t0, UpdatedAt: t0}
	if err := pr.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	st1 := domain.ProjectStage{ProjectID: p.ID, Position: 0, Title: "One", Status: domain.ProjectIdea, CreatedAt: t0, UpdatedAt: t0}
	st2 := domain.ProjectStage{ProjectID: p.ID, Position: 1, Title: "Two", Status: domain.ProjectIdea, CreatedAt: t0, UpdatedAt: t0}
	for _, s := range []*domain.ProjectStage{&st1, &st2} {
		if err := pr.CreateStage(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	a1, a2, a3, a4, b1 := c.apt(t, a, 1), c.apt(t, a, 2), c.apt(t, a, 3), c.apt(t, a, 4), c.apt(t, b, 1)
	mk := func(stage int64, premise *int64, other string, amount int64, state domain.ContributionState) domain.Contribution {
		t.Helper()
		x := domain.Contribution{ProjectID: p.ID, StageID: stage, PremiseID: premise, OtherName: other, Amount: amount, Day: "2026-12-01",
			Way: domain.PayCash, State: state, Origin: domain.OriginTeam, CreatedBy: &u.ID, CreatedAt: t0, UpdatedAt: t0}
		if err := cr.Create(ctx, &x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	// Exactly one of premise and other source.
	bad := domain.Contribution{ProjectID: p.ID, StageID: st1.ID, Amount: 1, Day: "2026-12-01", Way: domain.PayJar, State: domain.ContribPending,
		Origin: domain.OriginResident, CreatedAt: t0, UpdatedAt: t0}
	if err := cr.Create(ctx, &bad); err == nil {
		t.Error("a contribution without a source was stored")
	}
	bad.PremiseID, bad.OtherName = &a1.ID, "Sponsor"
	if err := cr.Create(ctx, &bad); err == nil {
		t.Error("a contribution with two sources was stored")
	}

	first := mk(st1.ID, &a1.ID, "", 50000, domain.ContribConfirmed)
	mk(st1.ID, &a1.ID, "", 10000, domain.ContribConfirmed)
	mk(st2.ID, &a2.ID, "", 30000, domain.ContribConfirmed)
	mk(st2.ID, &b1.ID, "", 7000, domain.ContribConfirmed) // outside the scope
	mk(st2.ID, nil, "Sponsor", 100000, domain.ContribConfirmed)
	mk(st2.ID, nil, "Sponsor", 20000, domain.ContribConfirmed)
	mk(st1.ID, nil, "State programme", 5000, domain.ContribConfirmed)
	pend := mk(st2.ID, &a2.ID, "", 999, domain.ContribPending)
	mk(st2.ID, &a2.ID, "", 1234, domain.ContribPending)
	mk(st1.ID, &a3.ID, "", 5555, domain.ContribRejected)
	withdrawn := mk(st1.ID, &a4.ID, "", 4444, domain.ContribWithdrawn)

	got, err := cr.Get(ctx, first.ID)
	if err != nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("Get = %+v, %v\nwant %+v", got, err, first)
	}
	now := t0.Add(time.Hour)
	pend.State, pend.Reason, pend.ConfirmedBy, pend.DecidedAt, pend.UpdatedAt, pend.UpdatedBy = domain.ContribRejected, "No such payment", &u.ID, &now, now, &u.ID
	pend.Note = "note"
	if err := cr.Update(ctx, &pend); err != nil {
		t.Fatal(err)
	}
	if got, _ := cr.Get(ctx, pend.ID); !reflect.DeepEqual(got, pend) {
		t.Fatalf("after Update = %+v\nwant %+v", got, pend)
	}

	sums, err := cr.Sums(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]domain.StageSums{
		st1.ID: {Collected: 65000, OtherSources: 5000},
		st2.ID: {Collected: 157000, OtherSources: 120000, Pending: 1234, PendingCount: 1},
	}
	if !reflect.DeepEqual(sums, want) {
		t.Errorf("Sums = %+v\nwant %+v", sums, want)
	}
	others, _ := cr.OtherSources(ctx, p.ID)
	if !reflect.DeepEqual(others, []domain.OtherSourceSum{{StageID: st2.ID, Name: "Sponsor", Amount: 120000}, {StageID: st1.ID, Name: "State programme", Amount: 5000}}) {
		t.Errorf("OtherSources = %+v", others)
	}
	q := domain.ScopeOf(p)
	per, total, err := cr.Contributed(ctx, p.ID, q)
	if err != nil || total != 2 || !reflect.DeepEqual(per, map[int64]int{st1.ID: 1, st2.ID: 1}) {
		t.Errorf("Contributed = %v %d %v (outside premises, other sources, pending and rejected do not count)", per, total, err)
	}
	among, _ := cr.CountedAmong(ctx, q, []int64{b1.ID, a2.ID, a1.ID})
	if !reflect.DeepEqual(among, []int64{a2.ID, a1.ID}) {
		t.Errorf("CountedAmong = %v", among)
	}
	totals, _ := cr.PremiseTotals(ctx, p.ID, []int64{a1.ID, b1.ID, a2.ID, a3.ID})
	if !reflect.DeepEqual(totals, map[int64]int64{a1.ID: 60000, b1.ID: 7000, a2.ID: 30000}) {
		t.Errorf("PremiseTotals = %v", totals)
	}
	if who, _ := cr.Contributors(ctx, p.ID); !reflect.DeepEqual(who, []int64{a1.ID, a2.ID, b1.ID}) {
		t.Errorf("Contributors = %v", who)
	}
	// The project report's reads: the premises in scope, each premise's money per stage (other sources left out).
	if ids, err := cr.CountedPremises(ctx, q); err != nil || !reflect.DeepEqual(ids, []int64{a1.ID, a2.ID, a3.ID, a4.ID}) {
		t.Errorf("CountedPremises = %v, %v", ids, err)
	}
	wantMoney := []domain.PremiseStageMoney{
		{PremiseID: a1.ID, StageID: st1.ID, Confirmed: 60000},
		{PremiseID: a2.ID, StageID: st2.ID, Confirmed: 30000, Pending: 1234},
		{PremiseID: b1.ID, StageID: st2.ID, Confirmed: 7000},
	}
	if pm, err := cr.PremiseMoney(ctx, p.ID); err != nil || !reflect.DeepEqual(pm, wantMoney) {
		t.Errorf("PremiseMoney = %+v, %v\nwant %+v", pm, err, wantMoney)
	}

	// Areas: two of the four counted flats have one.
	for i, area := range []int64{4550, 6000} {
		pm := c.apt(t, a, i+1)
		pm.AreaTotal = &area
		if err := c.premises.Update(ctx, &pm); err != nil {
			t.Fatal(err)
		}
	}
	if n, sum, err := cr.CountedAreas(ctx, q); err != nil || n != 2 || sum != 10550 {
		t.Errorf("CountedAreas = %d %d %v", n, sum, err)
	}

	// Listing and the queue's order.
	list, n, _ := cr.List(ctx, domain.ContributionFilter{ProjectID: p.ID, States: []domain.ContributionState{domain.ContribPending}, OldestFirst: true})
	if n != 1 || list[0].Amount != 1234 {
		t.Errorf("pending = %+v %d", list, n)
	}
	if list, n, _ = cr.List(ctx, domain.ContributionFilter{ProjectIDs: []int64{}}); n != 0 || len(list) != 0 {
		t.Errorf("no projects = %d", n)
	}
	if list, _, _ = cr.List(ctx, domain.ContributionFilter{StageID: st1.ID, Limit: 2}); len(list) != 2 || list[0].ID != withdrawn.ID {
		t.Errorf("newest first = %+v", list)
	}

	// History.
	ev := domain.ContributionEvent{ContributionID: first.ID, At: t0, By: &u.ID, Action: "recorded", Snapshot: first.Snapshot()}
	if err := cr.AddEvent(ctx, &ev); err != nil {
		t.Fatal(err)
	}
	ev2 := domain.ContributionEvent{ContributionID: first.ID, At: now, Action: "updated", Snapshot: first.Snapshot(), Reason: "typo"}
	if err := cr.AddEvent(ctx, &ev2); err != nil {
		t.Fatal(err)
	}
	if evs, _ := cr.Events(ctx, first.ID); !reflect.DeepEqual(evs, []domain.ContributionEvent{ev, ev2}) {
		t.Errorf("Events = %+v", evs)
	}

	// Stages in use: withdrawn ones do not count.
	empty := domain.ProjectStage{ProjectID: p.ID, Position: 2, Title: "Three", Status: domain.ProjectIdea, CreatedAt: t0, UpdatedAt: t0}
	if err := pr.CreateStage(ctx, &empty); err != nil {
		t.Fatal(err)
	}
	mk(empty.ID, &a1.ID, "", 1, domain.ContribWithdrawn)
	if used, _ := cr.StageInUse(ctx, empty.ID); used {
		t.Error("a stage with only a withdrawn contribution is in use")
	}
	if used, _ := cr.StageInUse(ctx, st1.ID); !used {
		t.Error("stage one is not in use")
	}

	// A premise with contributions is in use; it cannot be deleted.
	if in, _ := c.premises.InUse(ctx, []int64{a1.ID, c.apt(t, b, 2).ID}); !in[a1.ID] || len(in) != 1 {
		t.Errorf("InUse = %v", in)
	}
	if err := c.premises.Delete(ctx, b1.ID); err == nil {
		t.Error("a premise with a contribution was deleted")
	}

	// Bot messages and reason waits.
	m := domain.ContributionMessage{ContributionID: first.ID, Messenger: "telegram", To: domain.Destination{ChatID: "77"}, MessageID: "5",
		UserID: &u.ID, CreatedAt: t0}
	if err := cr.AddMessage(ctx, m); err != nil {
		t.Fatal(err)
	}
	if ms, _ := cr.Messages(ctx, first.ID); !reflect.DeepEqual(ms, []domain.ContributionMessage{m}) {
		t.Errorf("Messages = %+v", ms)
	}
	w := domain.ReasonWait{Messenger: "telegram", ExternalID: "77", ContributionID: first.ID, ChatID: "77", MessageID: "5", Until: now}
	if err := cr.SetWait(ctx, w); err != nil {
		t.Fatal(err)
	}
	w.ContributionID = pend.ID
	if err := cr.SetWait(ctx, w); err != nil {
		t.Fatal(err)
	}
	if got, err := cr.Wait(ctx, "telegram", "77", t0); err != nil || !reflect.DeepEqual(got, w) {
		t.Errorf("Wait = %+v %v", got, err)
	}
	if _, err := cr.Wait(ctx, "telegram", "77", now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("an expired wait: %v", err)
	}
	if err := cr.DropWait(ctx, "telegram", "77"); err != nil {
		t.Fatal(err)
	}
	if _, err := cr.Wait(ctx, "telegram", "77", t0); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a dropped wait: %v", err)
	}

	// The project takes its contributions along.
	if err := pr.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := cr.Get(ctx, first.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("contribution left: %v", err)
	}
}
