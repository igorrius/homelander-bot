package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type spot struct {
	entrance, floor int
	number          string
}

func spots(ps []domain.Premise) map[string]spot {
	out := map[string]spot{}
	for _, p := range ps {
		out[p.Number] = spot{p.EntranceNumber, *p.Floor, p.Number}
	}
	return out
}

// fourEntrances is a five-storey house with four entrances of two flats a floor.
func fourEntrances(exceptions ...domain.RuleException) domain.PremiseRule {
	return domain.PremiseRule{ID: 1, FloorFrom: 1, FloorTo: 5, PerFloor: 2, Type: domain.PremiseApartment, Start: 1,
		EntranceFrom: 1, EntranceTo: 4, Exceptions: exceptions}
}

func TestGenerateEntrancesContinue(t *testing.T) {
	t.Parallel()
	ps, err := domain.GenerateStock([]domain.PremiseRule{fourEntrances()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := spots(ps)
	for n, want := range map[string]spot{"1": {1, 1, "1"}, "10": {1, 5, "10"}, "11": {2, 1, "11"}, "12": {2, 1, "12"},
		"13": {2, 2, "13"}, "31": {4, 1, "31"}, "40": {4, 5, "40"}} {
		if got[n] != want {
			t.Errorf("%s at %+v, want %+v", n, got[n], want)
		}
	}
	if len(ps) != 40 || ps[10].Number != "11" {
		t.Errorf("%d premises, 11th %s", len(ps), ps[10].Number)
	}
}

func TestGenerateExceptionShifts(t *testing.T) {
	t.Parallel()
	ps, err := domain.GenerateStock([]domain.PremiseRule{fourEntrances(domain.RuleException{Entrance: 2, Floor: 1, Count: 1})}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := spots(ps)
	for n, want := range map[string]spot{"11": {2, 1, "11"}, "12": {2, 2, "12"}, "19": {2, 5, "19"}, "20": {3, 1, "20"}, "39": {4, 5, "39"}} {
		if got[n] != want {
			t.Errorf("%s at %+v, want %+v", n, got[n], want)
		}
	}
	if len(ps) != 39 {
		t.Errorf("%d premises, want 39", len(ps))
	}
}

func TestGenerateExceptionZeroWithoutEntrances(t *testing.T) {
	t.Parallel()
	rule := domain.PremiseRule{FloorFrom: 1, FloorTo: 3, PerFloor: 4, Type: domain.PremiseApartment, Start: 1,
		Exceptions: []domain.RuleException{{Floor: 1, Count: 0}}}
	ps, err := domain.GenerateStock([]domain.PremiseRule{rule}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := spots(ps)
	if len(ps) != 8 || got["1"] != (spot{0, 2, "1"}) || got["8"] != (spot{0, 3, "8"}) {
		t.Errorf("premises %v", got)
	}
}

func TestGenerateExceptionChecks(t *testing.T) {
	t.Parallel()
	plain := domain.PremiseRule{FloorFrom: 1, FloorTo: 3, PerFloor: 4, Type: domain.PremiseApartment, Start: 1}
	with := func(r domain.PremiseRule, es ...domain.RuleException) domain.PremiseRule {
		r.Exceptions = es
		return r
	}
	backwards := fourEntrances()
	backwards.EntranceFrom, backwards.EntranceTo = 3, 2
	half := plain
	half.EntranceTo = 2
	tooMany := fourEntrances()
	tooMany.EntranceTo = domain.MaxEntrance + 1
	for name, c := range map[string]struct {
		rule domain.PremiseRule
		code string
	}{
		"floor outside":          {with(fourEntrances(), domain.RuleException{Entrance: 1, Floor: 6, Count: 1}), "out_of_range"},
		"floor below the rule":   {with(plain, domain.RuleException{Floor: 0, Count: 1}), "out_of_range"},
		"entrance outside":       {with(fourEntrances(), domain.RuleException{Entrance: 5, Floor: 1, Count: 1}), "out_of_range"},
		"entrance without range": {with(plain, domain.RuleException{Entrance: 1, Floor: 1, Count: 1}), "out_of_range"},
		"count":                  {with(plain, domain.RuleException{Floor: 1, Count: 101}), "out_of_range"},
		"negative count":         {with(plain, domain.RuleException{Floor: 1, Count: -1}), "out_of_range"},
		"twice": {with(fourEntrances(), domain.RuleException{Entrance: 2, Floor: 1, Count: 1},
			domain.RuleException{Entrance: 2, Floor: 1, Count: 0}), "duplicate"},
		"backwards":  {backwards, "out_of_range"},
		"half range": {half, "out_of_range"},
		"50 at most": {tooMany, "out_of_range"},
	} {
		_, err := domain.GenerateStock([]domain.PremiseRule{c.rule}, nil)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields["rules"] != c.code {
			t.Errorf("%s: %v, want rules: %s", name, err, c.code)
		}
	}
}

func TestPlanApplyEntrance(t *testing.T) {
	t.Parallel()
	gen, err := domain.GenerateStock([]domain.PremiseRule{fourEntrances()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	five := gen[4] // entrance 1, floor 3
	migrated := domain.Premise{ID: 5, Number: "5", Type: domain.PremiseApartment, Origin: domain.OriginMigrated}
	plan := domain.PlanApply(gen[4:5], []domain.Premise{migrated}, nil)
	if len(plan.Update) != 1 || plan.Update[0].After.EntranceNumber != 1 || *plan.Update[0].After.Floor != 3 ||
		plan.Update[0].After.Origin != domain.OriginRule {
		t.Fatalf("plan %+v", plan)
	}
	placed := five
	placed.ID, placed.EntranceID = 5, ptr(int64(9))
	if plan := domain.PlanApply(gen[4:5], []domain.Premise{placed}, nil); len(plan.Update) != 0 {
		t.Errorf("an unchanged premise is updated: %+v", plan.Update)
	}
	moved := placed
	moved.EntranceNumber = 2
	if plan := domain.PlanApply(gen[4:5], []domain.Premise{moved}, nil); len(plan.Update) != 1 || plan.Update[0].After.EntranceNumber != 1 {
		t.Errorf("entrance change not planned: %+v", plan.Update)
	}
}

// A house on a slope: the last entrance has a ground floor 0 with three flats
// below its first floor, and numbering goes on through it.
func TestGenerateGroundFloorZero(t *testing.T) {
	t.Parallel()
	r := domain.PremiseRule{FloorFrom: 0, FloorTo: 2, PerFloor: 2, Type: domain.PremiseApartment, Start: 26,
		EntranceFrom: 4, EntranceTo: 4, Exceptions: []domain.RuleException{{Entrance: 4, Floor: 0, Count: 3}}}
	ps, err := domain.GenerateStock([]domain.PremiseRule{r}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []placed{{0, "26"}, {0, "27"}, {0, "28"}, {1, "29"}, {1, "30"}, {2, "31"}, {2, "32"}}
	if got := layout(ps); !slices.Equal(got, want) {
		t.Errorf("layout = %v, want %v", got, want)
	}
}

// A bad rule or exception names its place, 1-based, so the panel can mark the row.
func TestGenerateNamesTheBadRow(t *testing.T) {
	t.Parallel()
	good := domain.PremiseRule{FloorFrom: 1, FloorTo: 3, PerFloor: 2, Type: domain.PremiseApartment, Start: 1}
	badRule := good
	badRule.Start, badRule.PerFloor = 100, 0
	badException := domain.PremiseRule{FloorFrom: 1, FloorTo: 3, PerFloor: 2, Type: domain.PremiseApartment, Start: 200,
		Exceptions: []domain.RuleException{{Floor: 1, Count: 1}, {Floor: 7, Count: 1}}}
	for name, c := range map[string]struct {
		rules           []domain.PremiseRule
		rule, exception string
	}{
		"rule":      {[]domain.PremiseRule{good, badRule}, "2", ""},
		"exception": {[]domain.PremiseRule{good, badException}, "2", "2"},
	} {
		_, err := domain.GenerateStock(c.rules, nil)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Details["rule"] != c.rule || ve.Details["exception"] != c.exception {
			t.Errorf("%s: %v (details %v), want rule %s exception %q", name, err, ve, c.rule, c.exception)
		}
	}
}
