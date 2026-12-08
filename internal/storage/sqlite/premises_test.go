package sqlite_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestPremiseCRUDAndUniqueness(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "1", 1, 3)
	p := c.premise(t, h.ID, "Н-1", domain.PremiseNonresidential, ptr(1))
	got, err := c.premises.Get(ctx, p.ID)
	if err != nil || got.Number != "Н-1" || got.HouseID != h.ID || *got.Floor != 1 || got.Origin != domain.OriginManual {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	dup := domain.Premise{HouseID: h.ID, Number: "2", Type: domain.PremiseApartment, SortKey: "2", Origin: domain.OriginManual}
	if err := c.premises.Create(ctx, &dup); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate in house: %v", err)
	}
	c.premise(t, 0, "K-1", domain.PremiseTechnical, nil)
	common := domain.Premise{Number: "K-1", Type: domain.PremiseTechnical, SortKey: "K", Origin: domain.OriginManual}
	if err := c.premises.Create(ctx, &common); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate community number: %v", err)
	}
	other := c.house(t, "2", 1, 1) // "1" again, in another house: fine
	if c.apt(t, other, 1).ID == c.apt(t, h, 1).ID {
		t.Error("same premise in two houses")
	}
	got.Number, got.Floor = "Н-2", nil
	if err := c.premises.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if again, _ := c.premises.Get(ctx, p.ID); again.Number != "Н-2" || again.Floor != nil {
		t.Errorf("after update %+v", again)
	}
	if err := c.premises.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.premises.Get(ctx, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	ps, _ := c.premises.ByHouse(ctx, 0)
	if len(ps) != 1 || ps[0].Number != "K-1" {
		t.Errorf("community premises = %+v", ps)
	}
}

func TestPremiseListFilters(t *testing.T) {
	c := newCatalog(t)
	a := c.house(t, "A", 1, 12)
	b := c.house(t, "B", 100, 101)
	c.premise(t, a.ID, "П-1", domain.PremiseParking, ptr(-1))
	c.premise(t, 0, "K-1", domain.PremiseTechnical, nil)
	owner := c.status(t, "owner")
	c.live(t, mkUser(t, c.users, "+380500000001", "A", "A"), a, 12, owner)
	check := func(name string, f domain.PremiseFilter, wantTotal int, want ...string) {
		t.Helper()
		got, total, err := c.premises.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var nums []string
		for _, p := range got {
			nums = append(nums, p.Number)
		}
		if total != wantTotal || (want != nil && !slices.Equal(nums, want)) {
			t.Errorf("%s: %v (total %d), want %v (total %d)", name, nums, total, want, wantTotal)
		}
	}
	check("all", domain.PremiseFilter{}, 16)
	check("house B", domain.PremiseFilter{HouseID: &b.ID}, 2, "100", "101")
	check("community", domain.PremiseFilter{HouseID: ptr(int64(0))}, 1, "K-1")
	check("parking", domain.PremiseFilter{Type: ptr(domain.PremiseParking)}, 1, "П-1")
	check("floor -1", domain.PremiseFilter{Floor: ptr(-1)}, 1, "П-1")
	check("number prefix", domain.PremiseFilter{Query: "1", HouseID: &a.ID}, 4, "1", "10", "11", "12")
	check("lower-case cyrillic", domain.PremiseFilter{Query: "п-"}, 1, "П-1")
	check("occupied", domain.PremiseFilter{Occupied: ptr(true)}, 1, "12")
	check("empty", domain.PremiseFilter{Occupied: ptr(false)}, 15)
	check("types", domain.PremiseFilter{Types: []domain.PremiseType{domain.PremiseParking, domain.PremiseTechnical}}, 2)
	check("page", domain.PremiseFilter{HouseID: &a.ID, Limit: 2, Offset: 1}, 13, "1", "2")
	got, _, _ := c.premises.List(ctx, domain.PremiseFilter{HouseID: &a.ID, Query: "12"})
	if len(got) != 1 || got[0].Residents != 1 {
		t.Errorf("resident count = %+v", got)
	}
}

func TestPremiseInUse(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 3)
	c.live(t, mkUser(t, c.users, "+380500000001", "A", "A"), h, 1, c.status(t, "owner"))
	p2, p3 := c.apt(t, h, 2), c.apt(t, h, 3)
	db := c.premises.DB
	if _, err := db.Exec(`INSERT INTO polls (id, question, count_mode, ends_at, state, created_at, updated_at)
		VALUES (1, 'Q', 'apartment', 'x', 'open', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO poll_ballots (poll_id, unit, mask, via, version, cast_at) VALUES (1, ?, 1, 'cabinet', 1, 'x')`,
		domain.PollUnit{PremiseID: p2.ID}.Key()); err != nil {
		t.Fatal(err)
	}
	used, err := c.premises.InUse(ctx, []int64{c.apt(t, h, 1).ID, p2.ID, p3.ID})
	if err != nil || !used[c.apt(t, h, 1).ID] || !used[p2.ID] || used[p3.ID] {
		t.Errorf("InUse = %v, %v", used, err)
	}
}

func TestPremiseRulesAndSkips(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 1)
	rules, err := c.premises.SaveRules(ctx, h.ID, []domain.PremiseRule{
		{FloorFrom: 1, FloorTo: 2, PerFloor: 2, Type: domain.PremiseApartment, Start: 1},
		{FloorFrom: -1, FloorTo: -1, PerFloor: 4, Type: domain.PremiseParking, Prefix: "П-", Start: 1},
	})
	if err != nil || len(rules) != 2 || rules[0].ID == 0 || rules[1].SortOrder != 1 {
		t.Fatalf("SaveRules = %+v, %v", rules, err)
	}
	if err := c.premises.AddSkip(ctx, rules[1].ID, "П-2"); err != nil {
		t.Fatal(err)
	}
	if err := c.premises.AddSkip(ctx, rules[0].ID, "3"); err != nil {
		t.Fatal(err)
	}
	rules[1].PerFloor = 6
	again, err := c.premises.SaveRules(ctx, h.ID, []domain.PremiseRule{rules[1]})
	if err != nil || len(again) != 1 || again[0].ID != rules[1].ID || again[0].SortOrder != 0 {
		t.Fatalf("second SaveRules = %+v, %v", again, err)
	}
	stored, _ := c.premises.Rules(ctx, h.ID)
	if len(stored) != 1 || stored[0].PerFloor != 6 {
		t.Errorf("Rules = %+v", stored)
	}
	skips, _ := c.premises.Skips(ctx, h.ID)
	if len(skips) != 1 || !slices.Equal(skips[rules[1].ID], []string{"П-2"}) {
		t.Errorf("Skips = %v (the deleted rule's skips go with it)", skips)
	}
}

func TestPremiseCountsAndFloors(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 2)
	c.premise(t, h.ID, "П-1", domain.PremiseParking, ptr(-2))
	c.premise(t, h.ID, "1000", domain.PremiseApartment, ptr(26))
	c.premise(t, 0, "K-1", domain.PremiseTechnical, nil)
	counts, err := c.premises.CountByHouse(ctx)
	if err != nil || counts[h.ID][domain.PremiseApartment] != 3 || counts[h.ID][domain.PremiseParking] != 1 || counts[0][domain.PremiseTechnical] != 1 {
		t.Errorf("CountByHouse = %v, %v", counts, err)
	}
	floors, err := c.premises.MaxFloor(ctx)
	if err != nil || floors[h.ID] != 26 || len(floors) != 1 {
		t.Errorf("MaxFloor = %v, %v", floors, err)
	}
	// Sections of one house differ in height: each entrance counts its own.
	low, tall := c.entrance(t, h.ID, 1, ""), c.entrance(t, h.ID, 2, "")
	for _, x := range []struct {
		number string
		floor  int
		ent    int64
	}{{"L1", 3, low.ID}, {"L2", 20, low.ID}, {"T1", 27, tall.ID}} {
		p := c.premise(t, h.ID, x.number, domain.PremiseApartment, ptr(x.floor))
		p.EntranceID = &x.ent
		if err := c.premises.Update(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	byEntrance, err := c.premises.MaxFloorByEntrance(ctx)
	if err != nil || byEntrance[low.ID] != 20 || byEntrance[tall.ID] != 27 || len(byEntrance) != 2 {
		t.Errorf("MaxFloorByEntrance = %v, %v", byEntrance, err)
	}
	if _, err := c.premises.LegacyUnit(ctx, "h1a1"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("LegacyUnit on a fresh database: %v", err)
	}
}

func TestPremiseAreasRoundTrip(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 1)
	p := c.apt(t, h, 1)
	p.AreaTotal, p.AreaLiving, p.Rooms = ptr64(4550), ptr64(3800), ptr(2)
	if err := c.premises.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	got, err := c.premises.Get(ctx, p.ID)
	if err != nil || got.AreaTotal == nil || *got.AreaTotal != 4550 || *got.AreaLiving != 3800 || *got.Rooms != 2 {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	made := domain.Premise{HouseID: h.ID, Number: "2", Type: domain.PremiseApartment, SortKey: "2", Origin: domain.OriginManual,
		AreaTotal: ptr64(6200), Rooms: ptr(0)}
	if err := c.premises.Create(ctx, &made); err != nil {
		t.Fatal(err)
	}
	if again, _ := c.premises.Get(ctx, made.ID); *again.AreaTotal != 6200 || again.AreaLiving != nil || *again.Rooms != 0 {
		t.Errorf("created %+v", again)
	}
	got.AreaTotal, got.AreaLiving, got.Rooms = nil, nil, nil
	if err := c.premises.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if again, _ := c.premises.Get(ctx, p.ID); again.AreaTotal != nil || again.AreaLiving != nil || again.Rooms != nil {
		t.Errorf("after clearing %+v", again)
	}
}

func TestListHasArea(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 3)
	p := c.apt(t, h, 2)
	p.AreaTotal = ptr64(4550)
	if err := c.premises.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		has  bool
		want []string
	}{{true, []string{"2"}}, {false, []string{"1", "3"}}} {
		ps, total, err := c.premises.List(ctx, domain.PremiseFilter{HasArea: &tc.has})
		var got []string
		for _, x := range ps {
			got = append(got, x.Number)
		}
		if err != nil || total != len(tc.want) || !slices.Equal(got, tc.want) {
			t.Errorf("HasArea=%v: %v (%d), %v", tc.has, got, total, err)
		}
	}
}

func TestAreaByHouse(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 2)
	for n, area := range map[int]int64{1: 4550, 2: 6200} {
		p := c.apt(t, h, n)
		p.AreaTotal, p.AreaLiving = ptr64(area), ptr64(area/2)
		if err := c.premises.Update(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	c.premise(t, h.ID, "П-1", domain.PremiseParking, ptr(-1))
	shop := c.premise(t, h.ID, "Н-1", domain.PremiseNonresidential, ptr(1))
	shop.AreaTotal = ptr64(10000)
	if err := c.premises.Update(ctx, &shop); err != nil {
		t.Fatal(err)
	}
	boiler := c.premise(t, 0, "K-1", domain.PremiseTechnical, nil)
	boiler.AreaTotal = ptr64(2000)
	if err := c.premises.Update(ctx, &boiler); err != nil {
		t.Fatal(err)
	}
	got, err := c.premises.AreaByHouse(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.AreaStats{Premises: 4, WithArea: 3, Total: 20750, Living: 5375, Apartments: 2, ApartmentsWithArea: 2, ApartmentArea: 10750}
	if got[h.ID] != want {
		t.Errorf("house = %+v, want %+v", got[h.ID], want)
	}
	if got[h.ID].ApartmentAverage() != 5375 {
		t.Errorf("average = %d", got[h.ID].ApartmentAverage())
	}
	if got[0].Total != 2000 || got[0].Premises != 1 {
		t.Errorf("community = %+v", got[0])
	}
}

func ptr64(v int64) *int64 { return &v }
