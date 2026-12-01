package domain_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (e *env) stock() *domain.StockService {
	s := &domain.StockService{R: e.r, Now: e.clock.Now, Data: e.data}
	e.must(s.Ensure(ctx))
	return s
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func apartments(from, to, perFloor, start int) domain.PremiseRule {
	return domain.PremiseRule{FloorFrom: from, FloorTo: to, PerFloor: perFloor, Type: domain.PremiseApartment, Start: start}
}

func countOrigin(ps []domain.Premise, o domain.PremiseOrigin) int {
	n := 0
	for _, p := range ps {
		if p.Origin == o {
			n++
		}
	}
	return n
}

func TestApplyDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	plan, err := s.Apply(ctx, e.house.ID, []domain.PremiseRule{apartments(1, 3, 4, 1)}, true, actor(adm))
	if err != nil || len(plan.Create) != 2 || len(plan.Update) != 10 || len(plan.Remove) != 0 {
		t.Fatalf("plan = %d/%d/%d, %v", len(plan.Create), len(plan.Update), len(plan.Remove), err)
	}
	v, _ := s.HouseStock(ctx, e.house.ID)
	if len(v.Rules) != 0 || len(v.Premises) != 10 || countOrigin(v.Premises, domain.OriginMigrated) != 10 || e.auditCount(domain.ActPremisesRulesApplied) != 0 {
		t.Errorf("dry run wrote: %+v", v)
	}
}

func TestApplyCreatesAndAudits(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	rules := []domain.PremiseRule{
		{FloorFrom: -1, FloorTo: -1, PerFloor: 3, Type: domain.PremiseParking, Prefix: "П-", Start: 1},
		apartments(1, 3, 4, 1),
	}
	plan, err := s.Apply(ctx, e.house.ID, rules, false, actor(adm))
	if err != nil || len(plan.Create) != 5 || len(plan.Update) != 10 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	v, _ := s.HouseStock(ctx, e.house.ID)
	if len(v.Rules) != 2 || len(v.Premises) != 15 || countOrigin(v.Premises, domain.OriginRule) != 15 {
		t.Fatalf("stock = %d rules, %d premises", len(v.Rules), len(v.Premises))
	}
	if p := v.Premises[0]; p.Number != "П-1" || *p.Floor != -1 || p.RuleID == nil || *p.RuleID != v.Rules[0].ID {
		t.Errorf("first premise = %+v", p)
	}
	if e.auditCount(domain.ActPremisesRulesApplied) != 1 {
		t.Error("no audit entry")
	}
	// The same rules again change nothing.
	again, err := s.Apply(ctx, e.house.ID, v.Rules, false, actor(adm))
	if err != nil || len(again.Create)+len(again.Update)+len(again.Remove) != 0 {
		t.Errorf("second apply = %+v, %v", again, err)
	}
}

func TestApplyRemovesMigratedLeftovers(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	h := e.mkHouse("Section 3", 470, 1000)
	u := e.mkUser("+380500000001")
	_, err := e.users.AddResidency(ctx, u.ID, domain.Residency{PremiseID: e.apt(h, 900), StatusID: e.owner.ID}, actor(adm))
	e.must(err)
	thousand := e.apt(h, 1000)
	_, err = s.UpdatePremise(ctx, thousand, domain.PremiseInput{Floor: ptr(26)}, actor(adm)) // becomes manual
	e.must(err)
	plan, err := s.Apply(ctx, h.ID, []domain.PremiseRule{apartments(3, 21, 6, 470)}, false, actor(adm)) // floors 3–21 × 6 = 470..583
	if err != nil {
		t.Fatal(err)
	}
	// Migrated 470..1000 (531); rules make 470..583 (114): 114 updated, 1000 is manual,
	// 900 has a resident, the rest (531 − 114 − 2 = 415) are removed.
	if len(plan.Update) != 114 || len(plan.Create) != 0 || len(plan.Remove) != 415 || len(plan.Kept) != 1 || plan.Kept[0].Premise.Number != "900" {
		t.Fatalf("plan = %d updated, %d created, %d removed, kept %+v", len(plan.Update), len(plan.Create), len(plan.Remove), plan.Kept)
	}
	v, _ := s.HouseStock(ctx, h.ID)
	if len(v.Premises) != 116 {
		t.Errorf("premises left = %d", len(v.Premises))
	}
}

func TestEditMakesManual(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	_, err := s.Apply(ctx, e.house.ID, []domain.PremiseRule{apartments(1, 2, 5, 1)}, false, actor(adm))
	e.must(err)
	id := e.apt(e.house, 3)
	p, err := s.UpdatePremise(ctx, id, domain.PremiseInput{Notes: ptr("facing the street")}, actor(adm))
	if err != nil || p.Origin != domain.OriginRule {
		t.Fatalf("notes only: %+v, %v", p, err)
	}
	p, err = s.UpdatePremise(ctx, id, domain.PremiseInput{Type: ptr(domain.PremiseNonresidential)}, actor(adm))
	if err != nil || p.Origin != domain.OriginManual || p.RuleID != nil {
		t.Fatalf("type change: %+v, %v", p, err)
	}
	_, err = s.UpdatePremise(ctx, id, domain.PremiseInput{Number: ptr("4")}, actor(adm))
	wantFields(t, err, map[string]string{"number": "taken"})
	_, err = s.UpdatePremise(ctx, id, domain.PremiseInput{Floor: ptr(201)}, actor(adm))
	wantFields(t, err, map[string]string{"floor": "out_of_range"})
	_, err = s.CreatePremise(ctx, domain.PremiseInput{HouseID: &e.house.ID, Number: ptr(" "), Type: ptr(domain.PremiseApartment)}, actor(adm))
	wantFields(t, err, map[string]string{"number": "required"})
	_, err = s.CreatePremise(ctx, domain.PremiseInput{Number: ptr("K-1"), Type: ptr(domain.PremiseType("garage"))}, actor(adm))
	wantFields(t, err, map[string]string{"type": "invalid"})
	c, err := s.CreatePremise(ctx, domain.PremiseInput{Number: ptr("K-1"), Type: ptr(domain.PremiseTechnical)}, actor(adm))
	if err != nil || c.HouseID != 0 || c.Origin != domain.OriginManual {
		t.Errorf("community premise = %+v, %v", c, err)
	}
	// Apply keeps the hand-edited premise and lists it.
	plan, err := s.Apply(ctx, e.house.ID, []domain.PremiseRule{apartments(1, 2, 5, 1)}, true, actor(adm))
	if err != nil || len(plan.Kept) != 1 || plan.Kept[0].Reason != domain.KeptManual {
		t.Errorf("kept = %+v, %v", plan.Kept, err)
	}
	if e.auditCount(domain.ActPremiseUpdated) != 2 || e.auditCount(domain.ActPremiseCreated) != 1 {
		t.Error("audit entries missing")
	}
}

func TestDeletePremiseInUse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	e.must(e.users.Apply(ctx, e.application("+380500000001"), public)) // apartment 3
	err := s.DeletePremise(ctx, e.apt(e.house, 3), actor(adm))
	wantFields(t, err, map[string]string{"premise": "in_use"})
	e.must(s.DeletePremise(ctx, e.apt(e.house, 4), actor(adm)))
	if e.auditCount(domain.ActPremiseDeleted) != 1 {
		t.Error("no audit entry")
	}
}

func TestDeleteRulePremiseRemembersSkip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	rules := []domain.PremiseRule{apartments(1, 2, 5, 1)}
	_, err := s.Apply(ctx, e.house.ID, rules, false, actor(adm))
	e.must(err)
	e.must(s.DeletePremise(ctx, e.apt(e.house, 7), actor(adm)))
	v, _ := s.HouseStock(ctx, e.house.ID)
	plan, err := s.Apply(ctx, e.house.ID, v.Rules, false, actor(adm))
	if err != nil || len(plan.Create) != 0 {
		t.Errorf("apply after removing 7 recreated %+v, %v", plan.Create, err)
	}
}

func TestSearchCapsAndTypes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	h := e.mkHouse("Big", 500, 530)
	e.mkPremise(h.ID, "5Т", domain.PremiseTechnical, nil)
	e.mkPremise(0, "5П", domain.PremiseParking, ptr(-1))
	hits, err := s.Search(ctx, "5", domain.RegistrationTypes, 50)
	if err != nil || len(hits) != 20 {
		t.Fatalf("hits = %d, %v", len(hits), err)
	}
	if hits[0].Premise.Number != "5" || hits[0].HouseName != e.house.Name {
		t.Errorf("exact match first: %+v", hits[0])
	}
	for _, x := range hits {
		if x.Premise.Type == domain.PremiseTechnical {
			t.Errorf("technical premise offered: %+v", x)
		}
	}
	if hits, _ := s.Search(ctx, "5п", domain.RegistrationTypes, 20); len(hits) != 1 || hits[0].HouseName != "" {
		t.Errorf("community parking = %+v", hits)
	}
	if hits, _ := s.Search(ctx, " ", domain.RegistrationTypes, 20); len(hits) != 0 {
		t.Errorf("empty query = %+v", hits)
	}
	h.Archived = true
	e.must(e.r.Houses.Update(ctx, &h))
	if hits, _ := s.Search(ctx, "52", domain.RegistrationTypes, 20); len(hits) != 0 {
		t.Errorf("archived house premises = %+v", hits)
	}
}

func TestPremisesStatsItem(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	_, err := s.CreatePremise(ctx, domain.PremiseInput{Number: ptr("K-1"), Type: ptr(domain.PremiseTechnical)}, actor(adm))
	e.must(err)
	it, err := e.r.Data.GetByKey(ctx, domain.PremisesStatsKey)
	if err != nil || it.Visibility != domain.VisPublic || it.Owner != domain.StockOwner {
		t.Fatalf("item = %+v, %v", it, err)
	}
	for _, c := range it.Columns {
		if c.Name == "number" || c.Name == "residents" || c.Name == "occupied" {
			t.Errorf("column %s exposes premises", c.Name)
		}
	}
	rows, _ := e.r.Data.Rows(ctx, it.ID)
	if len(rows) != 3 {
		t.Fatalf("rows = %d", len(rows))
	}
	cell := func(r domain.DataRow, k string) string { return string(r.Cells[k]) }
	if cell(rows[0], "house") != strconv.Quote(e.house.Name) || cell(rows[0], "apartment") != "10" ||
		cell(rows[1], "scope") != `"community"` || cell(rows[1], "technical") != "1" ||
		cell(rows[2], "scope") != `"total"` || cell(rows[2], "total") != "11" {
		raw, _ := json.Marshal(rows)
		t.Errorf("rows = %s", raw)
	}
}
