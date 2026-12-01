package sqlite_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func (c catalog) entrances() sqlite.Entrances { return sqlite.Entrances{DB: c.premises.DB} }

func (c catalog) entrance(t *testing.T, house int64, number int, name string) domain.Entrance {
	t.Helper()
	e := domain.Entrance{HouseID: house, Number: number, Name: name, SortOrder: number}
	if err := c.entrances().Create(ctx, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEntrancesCRUD(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 0)
	other := c.house(t, "B", 1, 0)
	e2 := c.entrance(t, h.ID, 2, "")
	e1 := c.entrance(t, h.ID, 1, "Секція А")
	c.entrance(t, other.ID, 1, "")
	dup := domain.Entrance{HouseID: h.ID, Number: 2}
	if err := c.entrances().Create(ctx, &dup); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate number: %v", err)
	}
	p := c.premise(t, h.ID, "5", domain.PremiseApartment, ptr(1))
	p.EntranceID = &e2.ID
	if err := c.premises.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	got, err := c.entrances().ByHouse(ctx, h.ID)
	if err != nil || len(got) != 2 || got[0].ID != e1.ID || got[1].Premises != 1 || got[0].Premises != 0 || got[0].Name != "Секція А" {
		t.Fatalf("ByHouse = %+v, %v", got, err)
	}
	all, _ := c.entrances().All(ctx)
	if len(all) != 3 {
		t.Errorf("All = %+v", all)
	}
	e1.Name = "Секція Б"
	if err := c.entrances().Update(ctx, &e1); err != nil {
		t.Fatal(err)
	}
	if again, _ := c.entrances().Get(ctx, e1.ID); again.Name != "Секція Б" || again.Number != 1 || again.HouseID != h.ID {
		t.Errorf("Get after rename = %+v", again)
	}
	if err := c.entrances().Delete(ctx, e1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.entrances().Get(ctx, e1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	if err := c.entrances().Delete(ctx, e2.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("delete an entrance with premises: %v", err)
	}
}

func TestPremiseEntranceRoundTrip(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 0)
	e := c.entrance(t, h.ID, 2, "Секція А")
	p := domain.Premise{HouseID: h.ID, Number: "11", Type: domain.PremiseApartment, Floor: ptr(1), SortKey: "11",
		Origin: domain.OriginRule, EntranceID: &e.ID}
	if err := c.premises.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	c.premise(t, h.ID, "12", domain.PremiseApartment, ptr(1))
	got, err := c.premises.Get(ctx, p.ID)
	if err != nil || got.EntranceID == nil || *got.EntranceID != e.ID || got.EntranceNumber != 2 || got.EntranceName != "Секція А" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	in, n, _ := c.premises.List(ctx, domain.PremiseFilter{EntranceID: &e.ID})
	if n != 1 || in[0].Number != "11" || in[0].EntranceNumber != 2 {
		t.Errorf("List by entrance = %+v (%d)", in, n)
	}
	none, n, _ := c.premises.List(ctx, domain.PremiseFilter{EntranceID: new(int64)})
	if n != 1 || none[0].Number != "12" || none[0].EntranceID != nil {
		t.Errorf("List without entrance = %+v (%d)", none, n)
	}
	owner := c.status(t, "owner")
	u := mkUser(t, c.users, "+380500000001", "A", "A")
	r := domain.Residency{UserID: u.ID, PremiseID: p.ID, StatusID: owner.ID}
	if err := c.res.Create(ctx, &r); err != nil {
		t.Fatal(err)
	}
	rs, _ := c.res.ListByUser(ctx, u.ID)
	if len(rs) != 1 || rs[0].EntranceID != e.ID || rs[0].EntranceNumber != 2 || rs[0].EntranceName != "Секція А" {
		t.Errorf("residency = %+v", rs)
	}
}

func TestRulesWithExceptions(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 0)
	rule := domain.PremiseRule{FloorFrom: 1, FloorTo: 5, PerFloor: 2, Type: domain.PremiseApartment, Start: 1, EntranceFrom: 1, EntranceTo: 4,
		Exceptions: []domain.RuleException{{Entrance: 2, Floor: 1, Count: 1}, {Entrance: 4, Floor: 5, Count: 0}}}
	plain := domain.PremiseRule{FloorFrom: -1, FloorTo: -1, PerFloor: 3, Type: domain.PremiseStorage, Prefix: "К-", Start: 1,
		Exceptions: []domain.RuleException{{Floor: -1, Count: 1}}}
	saved, err := c.premises.SaveRules(ctx, h.ID, []domain.PremiseRule{rule, plain})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := c.premises.Rules(ctx, h.ID)
	if len(got) != 2 || got[0].EntranceFrom != 1 || got[0].EntranceTo != 4 || !slices.Equal(got[0].Exceptions, rule.Exceptions) ||
		got[1].EntranceFrom != 0 || !slices.Equal(got[1].Exceptions, plain.Exceptions) {
		t.Fatalf("Rules = %+v", got)
	}
	saved[0].Exceptions, saved[0].EntranceTo = nil, 2
	if _, err := c.premises.SaveRules(ctx, h.ID, saved[:1]); err != nil {
		t.Fatal(err)
	}
	got, _ = c.premises.Rules(ctx, h.ID)
	if len(got) != 1 || len(got[0].Exceptions) != 0 || got[0].Exceptions == nil || got[0].EntranceTo != 2 {
		t.Errorf("Rules after the second save = %+v", got)
	}
}

// The premises list reads a house entrance by entrance, each bottom to top,
// as the grid does: through-numbered flats come out in number order.
func TestPremiseListOrderByEntrance(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 0)
	e1, e2 := c.entrance(t, h.ID, 1, ""), c.entrance(t, h.ID, 2, "")
	add := func(number string, floor int, e *domain.Entrance) {
		t.Helper()
		p := domain.Premise{HouseID: h.ID, Number: number, Type: domain.PremiseApartment, Floor: ptr(floor),
			SortKey: domain.PremiseSortKey(number), Origin: domain.OriginRule}
		if e != nil {
			p.EntranceID = &e.ID
		}
		if err := c.premises.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	add("7", 2, &e2)
	add("1", 1, &e1)
	add("Т-1", 1, nil)
	add("5", 1, &e2)
	add("4", 2, &e1)
	add("2", 1, &e1)
	add("6", 2, &e2)
	add("3", 2, &e1)
	got, _, err := c.premises.List(ctx, domain.PremiseFilter{HouseID: &h.ID})
	if err != nil {
		t.Fatal(err)
	}
	var nums []string
	for _, p := range got {
		nums = append(nums, p.Number)
	}
	if want := []string{"1", "2", "3", "4", "5", "6", "7", "Т-1"}; !slices.Equal(nums, want) {
		t.Errorf("order = %v, want %v", nums, want)
	}
}
