package domain_test

import (
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// byNumber finds a premise of a house's stock by its number.
func byNumber(t *testing.T, v domain.StockView, n string) domain.Premise {
	t.Helper()
	for _, p := range v.Premises {
		if p.Number == n {
			return p
		}
	}
	t.Fatalf("no premise %s", n)
	return domain.Premise{}
}

// withException is the four-entrance rule with one flat on floor 1 of entrance 2: 39 flats.
func withException() domain.PremiseRule {
	return domain.PremiseRule{FloorFrom: 1, FloorTo: 5, PerFloor: 2, Type: domain.PremiseApartment, Start: 1, EntranceFrom: 1, EntranceTo: 4,
		Exceptions: []domain.RuleException{{Entrance: 2, Floor: 1, Count: 1}}}
}

func TestApplyCreatesEntrances(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	h := e.mkHouse("Five storeys", 1, 0)
	plan, err := s.Apply(ctx, h.ID, []domain.PremiseRule{withException()}, true, actor(adm))
	if err != nil || !slices.Equal(plan.NewEntrances, []int{1, 2, 3, 4}) || len(plan.Create) != 39 {
		t.Fatalf("dry run = %v new entrances, %d created, %v", plan.NewEntrances, len(plan.Create), err)
	}
	if es, _ := e.r.Entrances.ByHouse(ctx, h.ID); len(es) != 0 {
		t.Fatalf("dry run made entrances %+v", es)
	}
	plan, err = s.Apply(ctx, h.ID, []domain.PremiseRule{withException()}, false, actor(adm))
	e.must(err)
	v, _ := s.HouseStock(ctx, h.ID)
	if len(v.Entrances) != 4 || v.Entrances[3].Number != 4 || v.Entrances[2].Premises != 10 {
		t.Fatalf("entrances = %+v", v.Entrances)
	}
	if p := byNumber(t, v, "20"); p.EntranceNumber != 3 || *p.Floor != 1 || p.EntranceID == nil || *p.EntranceID != v.Entrances[2].ID {
		t.Errorf("premise 20 = %+v", p)
	}
	if len(v.Rules) != 1 || len(v.Rules[0].Exceptions) != 1 || v.Rules[0].EntranceTo != 4 {
		t.Errorf("rules = %+v", v.Rules)
	}
	again, err := s.Apply(ctx, h.ID, v.Rules, false, actor(adm))
	if err != nil || len(again.Create)+len(again.Update)+len(again.Remove)+len(again.NewEntrances) != 0 {
		t.Errorf("second apply = %+v, %v", again, err)
	}
	if e.auditCount(domain.ActPremisesRulesApplied) != 2 {
		t.Error("audit entries missing")
	}
}

// A house migrated from an apartment range (40 flats, no floors) gets its entrances and floors from
// one rule and one exception: its premises are updated in place, so residents stay.
func TestApplyMigratedHouseGetsEntrances(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	h := e.mkHouse("Migrated", 1, 40)
	for i, n := range []int{17, 40} {
		u := e.mkUser("+38050000000" + string(rune('1'+i)))
		_, err := e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: e.apt(h, n), StatusID: e.owner.ID}, actor(adm))
		e.must(err)
	}
	seventeen := e.apt(h, 17)
	plan, err := s.Apply(ctx, h.ID, []domain.PremiseRule{withException()}, false, actor(adm))
	if err != nil || len(plan.Create) != 0 || len(plan.Update) != 39 || len(plan.Remove) != 0 || len(plan.Kept) != 1 ||
		plan.Kept[0].Premise.Number != "40" || plan.Kept[0].Reason != domain.KeptInUse {
		t.Fatalf("plan = %d created, %d updated, %d removed, kept %+v, %v", len(plan.Create), len(plan.Update), len(plan.Remove), plan.Kept, err)
	}
	v, _ := s.HouseStock(ctx, h.ID)
	p := byNumber(t, v, "17")
	if p.ID != seventeen || p.EntranceNumber != 2 || *p.Floor != 4 || p.Origin != domain.OriginRule || p.Residents != 1 {
		t.Errorf("premise 17 = %+v", p)
	}
}

func TestApplyShrinkKeepsEntrances(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	h := e.mkHouse("Five storeys", 1, 0)
	_, err := s.Apply(ctx, h.ID, []domain.PremiseRule{withException()}, false, actor(adm))
	e.must(err)
	small := withException()
	small.EntranceTo = 2
	plan, err := s.Apply(ctx, h.ID, []domain.PremiseRule{small}, false, actor(adm))
	if err != nil || len(plan.Remove) != 20 || len(plan.Update) != 0 {
		t.Fatalf("plan = %d removed, %d updated, %v", len(plan.Remove), len(plan.Update), err)
	}
	v, _ := s.HouseStock(ctx, h.ID)
	if len(v.Entrances) != 4 || v.Entrances[3].Premises != 0 {
		t.Fatalf("entrances = %+v", v.Entrances)
	}
	wantFields(t, s.DeleteEntrance(ctx, v.Entrances[0].ID, actor(adm)), map[string]string{"entrance": "in_use"})
	e.must(s.DeleteEntrance(ctx, v.Entrances[3].ID, actor(adm)))
	if e.auditCount(domain.ActEntranceDeleted) != 1 {
		t.Error("no audit entry for the deletion")
	}
	// A rule without entrances takes the premises out of them.
	plain := small
	plain.EntranceFrom, plain.EntranceTo, plain.Exceptions = 0, 0, nil
	plan, err = s.Apply(ctx, h.ID, []domain.PremiseRule{plain}, false, actor(adm))
	if err != nil || len(plan.Update) != 10 {
		t.Fatalf("plan without entrances = %d updated, %v", len(plan.Update), err)
	}
	v, _ = s.HouseStock(ctx, h.ID)
	if p := byNumber(t, v, "1"); p.EntranceID != nil || p.EntranceNumber != 0 {
		t.Errorf("premise 1 still in an entrance: %+v", p)
	}
}

func TestPremiseEntranceChecks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	h := e.mkHouse("Five storeys", 1, 0)
	_, err := s.Apply(ctx, h.ID, []domain.PremiseRule{withException()}, false, actor(adm))
	e.must(err)
	other := e.mkHouse("Other", 1, 0)
	_, err = s.Apply(ctx, other.ID, []domain.PremiseRule{withException()}, false, actor(adm))
	e.must(err)
	mine, _ := e.r.Entrances.ByHouse(ctx, h.ID)
	theirs, _ := e.r.Entrances.ByHouse(ctx, other.ID)
	v, _ := s.HouseStock(ctx, h.ID)
	five := byNumber(t, v, "5")
	_, err = s.UpdatePremise(ctx, five.ID, domain.PremiseInput{EntranceID: &theirs[0].ID}, actor(adm))
	wantFields(t, err, map[string]string{"entranceId": "invalid"})
	_, err = s.CreatePremise(ctx, domain.PremiseInput{Number: ptr("K-1"), Type: ptr(domain.PremiseTechnical), EntranceID: &mine[0].ID}, actor(adm))
	wantFields(t, err, map[string]string{"entranceId": "invalid"})
	p, err := s.UpdatePremise(ctx, five.ID, domain.PremiseInput{Notes: ptr("corner")}, actor(adm))
	if err != nil || p.Origin != domain.OriginRule {
		t.Fatalf("notes only: %+v, %v", p, err)
	}
	p, err = s.UpdatePremise(ctx, five.ID, domain.PremiseInput{EntranceID: &mine[1].ID}, actor(adm))
	if err != nil || p.Origin != domain.OriginManual || p.RuleID != nil || p.EntranceNumber != 2 {
		t.Fatalf("entrance change: %+v, %v", p, err)
	}
	p, err = s.UpdatePremise(ctx, five.ID, domain.PremiseInput{ClearEntrance: true}, actor(adm))
	if err != nil || p.EntranceID != nil {
		t.Fatalf("entrance cleared: %+v, %v", p, err)
	}
	c, err := s.CreatePremise(ctx, domain.PremiseInput{HouseID: &h.ID, Number: ptr("Н-1"), Type: ptr(domain.PremiseNonresidential),
		Floor: ptr(1), EntranceID: &mine[2].ID}, actor(adm))
	if err != nil || c.EntranceNumber != 3 {
		t.Fatalf("created in entrance 3: %+v, %v", c, err)
	}
	renamed, err := s.RenameEntrance(ctx, mine[2].ID, "  Секція В ", actor(adm))
	if err != nil || renamed.Name != "Секція В" {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if got, _, _ := s.Premise(ctx, c.ID); got.EntranceName != "Секція В" {
		t.Errorf("premise after the rename = %+v", got)
	}
	_, err = s.RenameEntrance(ctx, mine[2].ID, "А дуже довга назва секції, яка не влазить нікуди", actor(adm))
	wantFields(t, err, map[string]string{"name": "too_long"})
	if e.auditCount(domain.ActEntranceUpdated) != 1 {
		t.Error("no audit entry for the rename")
	}
	all, _ := s.Entrances(ctx)
	if len(all) != 8 {
		t.Errorf("all entrances = %d", len(all))
	}
}

func TestHouseStatsByEntrance(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	h := e.mkHouse("Five storeys", 1, 0)
	_, err := s.Apply(ctx, h.ID, []domain.PremiseRule{withException()}, false, actor(adm))
	e.must(err)
	u := e.mkUser("+380500000001")
	v, _ := s.HouseStock(ctx, h.ID)
	_, err = e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: byNumber(t, v, "12").ID, StatusID: e.owner.ID}, actor(adm))
	e.must(err)
	st, err := e.r.Houses.Stats(ctx, h.ID)
	if err != nil || len(st.ByEntrance) != 4 {
		t.Fatalf("stats = %+v, %v", st, err)
	}
	two := st.ByEntrance[1]
	if two.Entrance.Number != 2 || two.Premises != 9 || two.Apartments != (domain.TypeCount{Total: 9, WithResidents: 1}) {
		t.Errorf("entrance 2 = %+v", two)
	}
	if st, _ := e.r.Houses.Stats(ctx, e.house.ID); len(st.ByEntrance) != 0 {
		t.Errorf("a house without entrances: %+v", st.ByEntrance)
	}
}
