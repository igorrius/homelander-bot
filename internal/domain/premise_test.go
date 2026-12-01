package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestPremiseSortKey(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"512": "0000000512", "12а": "0000000012а", "Н-3": "Н-0000000003", "П": "П", "007": "0000000007",
	} {
		if got := domain.PremiseSortKey(in); got != want {
			t.Errorf("PremiseSortKey(%q) = %q, want %q", in, got, want)
		}
	}
	if !(domain.PremiseSortKey("9") < domain.PremiseSortKey("10")) || !(domain.PremiseSortKey("12") < domain.PremiseSortKey("12а")) {
		t.Error("numbers do not sort numerically")
	}
}

type placed struct {
	floor  int
	number string
}

func layout(ps []domain.Premise) []placed {
	out := make([]placed, 0, len(ps))
	for _, p := range ps {
		f := 0
		if p.Floor != nil {
			f = *p.Floor
		}
		out = append(out, placed{f, p.Number})
	}
	return out
}

func TestGenerateStockContinuesAcrossFloors(t *testing.T) {
	t.Parallel()
	ps, err := domain.GenerateStock([]domain.PremiseRule{{ID: 7, FloorFrom: 3, FloorTo: 4, PerFloor: 6, Type: domain.PremiseApartment, Start: 470}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := layout(ps)
	if len(got) != 12 || got[0] != (placed{3, "470"}) || got[5] != (placed{3, "475"}) || got[6] != (placed{4, "476"}) || got[11] != (placed{4, "481"}) {
		t.Errorf("layout = %v", got)
	}
	for _, p := range ps {
		if p.Origin != domain.OriginRule || p.RuleID == nil || *p.RuleID != 7 || p.Type != domain.PremiseApartment || p.SortKey != domain.PremiseSortKey(p.Number) {
			t.Fatalf("premise %+v", p)
		}
	}
}

func TestGenerateStockSkipsFloorZeroAndSkips(t *testing.T) {
	t.Parallel()
	rules := []domain.PremiseRule{{ID: 1, FloorFrom: -2, FloorTo: 1, PerFloor: 2, Type: domain.PremiseParking, Prefix: "П-", Start: 1}}
	ps, err := domain.GenerateStock(rules, map[int64][]string{1: {"П-3"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []placed{{-2, "П-1"}, {-2, "П-2"}, {-1, "П-4"}, {1, "П-5"}, {1, "П-6"}}
	if got := layout(ps); !slices.Equal(got, want) {
		t.Errorf("layout = %v, want %v", got, want)
	}
}

func TestGenerateStockRejectsBadRules(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]domain.PremiseRule{
		"per floor":  {FloorFrom: 1, FloorTo: 2, PerFloor: 0, Type: domain.PremiseApartment, Start: 1},
		"floors":     {FloorFrom: 3, FloorTo: 2, PerFloor: 1, Type: domain.PremiseApartment, Start: 1},
		"type":       {FloorFrom: 1, FloorTo: 2, PerFloor: 1, Type: "garage", Start: 1},
		"zero floor": {FloorFrom: 0, FloorTo: 0, PerFloor: 1, Type: domain.PremiseApartment, Start: 1},
		"too high":   {FloorFrom: 1, FloorTo: 201, PerFloor: 1, Type: domain.PremiseApartment, Start: 1},
	} {
		var ve *domain.ValidationError
		if _, err := domain.GenerateStock([]domain.PremiseRule{r}, nil); !errors.As(err, &ve) || ve.Fields["rules"] != "out_of_range" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestPlanApplyOverlap(t *testing.T) {
	t.Parallel()
	_, err := domain.GenerateStock([]domain.PremiseRule{
		{ID: 1, FloorFrom: 1, FloorTo: 1, PerFloor: 5, Type: domain.PremiseApartment, Start: 1},
		{ID: 2, FloorFrom: 2, FloorTo: 2, PerFloor: 5, Type: domain.PremiseApartment, Start: 5},
	}, nil)
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["rules"] != "overlap" || ve.Details["number"] != "5" {
		t.Fatalf("err = %v (%+v)", err, ve)
	}
}

func premise(id int64, number string, floor *int, origin domain.PremiseOrigin) domain.Premise {
	return domain.Premise{ID: id, HouseID: 1, Number: number, Floor: floor, Type: domain.PremiseApartment, Origin: origin,
		SortKey: domain.PremiseSortKey(number)}
}

func numbers(ps []domain.Premise) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.Number)
	}
	slices.Sort(out)
	return out
}

func TestPlanApplyDiff(t *testing.T) {
	t.Parallel()
	gen, err := domain.GenerateStock([]domain.PremiseRule{{ID: 3, FloorFrom: 3, FloorTo: 4, PerFloor: 6, Type: domain.PremiseApartment, Start: 470}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cur := []domain.Premise{
		premise(1, "470", nil, domain.OriginMigrated),
		premise(2, "900", nil, domain.OriginMigrated),
		premise(3, "1000", ptr(26), domain.OriginManual),
		premise(4, "471", ptr(3), domain.OriginManual),
	}
	for i, n := range []string{"472", "473", "474", "475", "476", "477", "478", "479", "480"} {
		p := premise(int64(10+i), n, ptr(3), domain.OriginRule)
		p.RuleID = ptr(int64(3))
		if i >= 4 {
			p.Floor = ptr(4)
		}
		cur = append(cur, p)
	}
	plan := domain.PlanApply(gen, cur, nil)
	if got := numbers(plan.Create); !slices.Equal(got, []string{"481"}) {
		t.Errorf("create = %v", got)
	}
	if len(plan.Update) != 1 || plan.Update[0].Before.Number != "470" || plan.Update[0].After.Origin != domain.OriginRule ||
		*plan.Update[0].After.Floor != 3 || plan.Update[0].After.ID != 1 || *plan.Update[0].After.RuleID != 3 {
		t.Errorf("update = %+v", plan.Update)
	}
	if got := numbers(plan.Remove); !slices.Equal(got, []string{"900"}) {
		t.Errorf("remove = %v", got)
	}
	if len(plan.Kept) != 1 || plan.Kept[0].Premise.Number != "471" || plan.Kept[0].Reason != domain.KeptManual {
		t.Errorf("kept = %+v", plan.Kept)
	}
}

func TestPlanApplyKeepsInUse(t *testing.T) {
	t.Parallel()
	cur := []domain.Premise{premise(1, "5", nil, domain.OriginMigrated), premise(2, "6", nil, domain.OriginMigrated)}
	plan := domain.PlanApply(nil, cur, map[int64]bool{2: true})
	if got := numbers(plan.Remove); !slices.Equal(got, []string{"5"}) {
		t.Errorf("remove = %v", got)
	}
	if len(plan.Kept) != 1 || plan.Kept[0].Premise.ID != 2 || plan.Kept[0].Reason != domain.KeptInUse {
		t.Errorf("kept = %+v", plan.Kept)
	}
}
