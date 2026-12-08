package domain

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// HouseKind says whether people live in a house.
type HouseKind string

// House kinds.
const (
	HouseResidential HouseKind = "residential" // a section or a house with flats, offered at registration
	HouseOther       HouseKind = "other"       // a separate non-residential building: parking, boiler house
)

// PremiseType is what a premise is.
type PremiseType string

// Premise types.
const (
	PremiseApartment      PremiseType = "apartment"
	PremiseNonresidential PremiseType = "nonresidential"
	PremiseTechnical      PremiseType = "technical"
	PremiseParking        PremiseType = "parking"
	PremiseStorage        PremiseType = "storage"
)

// PremiseTypes lists every premise type in display order.
var PremiseTypes = []PremiseType{PremiseApartment, PremiseNonresidential, PremiseTechnical, PremiseParking, PremiseStorage}

// RegistrationTypes are the premise types a person can register in (not technical rooms).
var RegistrationTypes = []PremiseType{PremiseApartment, PremiseNonresidential, PremiseParking, PremiseStorage}

// DefaultVotingTypes are the premise types that vote in a "one apartment, one vote" poll by default.
var DefaultVotingTypes = []PremiseType{PremiseApartment, PremiseNonresidential}

// Valid reports whether t is a known premise type.
func (t PremiseType) Valid() bool { return slices.Contains(PremiseTypes, t) }

// PremiseOrigin says how a premise came to be.
type PremiseOrigin string

// Premise origins.
const (
	OriginRule     PremiseOrigin = "rule"     // made by a rule and not touched by hand since
	OriginManual   PremiseOrigin = "manual"   // added or edited by hand; Apply never touches it
	OriginMigrated PremiseOrigin = "migrated" // made from an apartment range by the upgrade
)

// Premise is one apartment, shop, parking place, storage or technical room.
type Premise struct {
	ID int64
	// HouseID is the premise's house; 0 = it belongs to the whole community.
	HouseID int64
	Floor   *int // 0 is a ground or basement floor; nil = not known (migrated)
	// EntranceID is the premise's entrance (one of its house's); nil = none.
	EntranceID *int64
	// EntranceNumber and EntranceName are read with the premise; the generator
	// and the import plan with EntranceNumber alone (0 = none).
	EntranceNumber int
	EntranceName   string
	Number         string
	Type           PremiseType
	SortKey        string
	Notes          string
	// AreaTotal and AreaLiving are in hundredths of m² (4550 = 45,50 m²); nil = not known.
	AreaTotal  *int64
	AreaLiving *int64
	Rooms      *int // nil = not known
	Origin     PremiseOrigin
	RuleID     *int64 // the rule that made it, while Origin is rule
	CreatedBy  *int64
	UpdatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Residents is how many people are registered in it (read-only, filled by reads).
	Residents int
}

// PremiseRule makes a house's premises: floors FloorFrom..FloorTo (0 included),
// PerFloor premises each, numbered Prefix + Start, Start+1, … floor by floor
// upwards. With entrances (EntranceFrom..EntranceTo, 0 = none) it numbers
// entrance by entrance, each bottom to top, continuing between them. An
// exception makes Count premises instead of PerFloor on one entrance and floor.
type PremiseRule struct {
	ID           int64
	HouseID      int64
	FloorFrom    int
	FloorTo      int
	PerFloor     int
	Type         PremiseType
	Prefix       string
	Start        int
	SortOrder    int
	EntranceFrom int
	EntranceTo   int
	Exceptions   []RuleException
}

// RuleException is "entrance · floor · Count premises" of a rule (Entrance 0
// when the rule has no entrances; Count may be 0).
type RuleException struct {
	Entrance int
	Floor    int
	Count    int
}

// Limits of the stock.
const (
	MaxFloor          = 200
	maxPerFloor       = 100
	maxRules          = 20
	maxExceptions     = 200
	maxRulePrefix     = 8
	maxStockPerHouse  = 5000
	maxPremiseNumber  = 16
	maxPremiseNotes   = 500
	maxPremiseSearch  = 20
	maxPremiseNumbers = 1_000_000_000
)

// PremiseSortKey orders premise numbers naturally: the text before the first
// run of digits, the digits zero-padded to ten places, then the rest.
// "512" → "0000000512", "Н-3" → "Н-0000000003".
func PremiseSortKey(number string) string {
	start := strings.IndexFunc(number, unicode.IsDigit)
	if start < 0 {
		return number
	}
	end := start
	for end < len(number) && number[end] >= '0' && number[end] <= '9' {
		end++
	}
	digits := strings.TrimLeft(number[start:end], "0")
	if len(digits) > 10 {
		return number
	}
	return number[:start] + strings.Repeat("0", 10-len(digits)) + digits + number[end:]
}

// cleanNumber trims a premise number and reports a problem with it, if any.
func cleanNumber(n string) (string, string) {
	n = strings.TrimSpace(n)
	switch {
	case n == "":
		return n, "required"
	case utf8.RuneCountInString(n) > maxPremiseNumber:
		return n, "too_long"
	}
	return n, ""
}

func validFloor(f *int) bool { return f == nil || (*f >= -MaxFloor && *f <= MaxFloor) }

func checkRule(r PremiseRule) bool {
	entrances := (r.EntranceFrom == 0 && r.EntranceTo == 0) ||
		(r.EntranceFrom >= 1 && r.EntranceFrom <= r.EntranceTo && r.EntranceTo <= MaxEntrance)
	return entrances && r.Type.Valid() && r.PerFloor >= 1 && r.PerFloor <= maxPerFloor && r.FloorFrom <= r.FloorTo &&
		r.FloorFrom >= -MaxFloor && r.FloorTo <= MaxFloor &&
		r.Start >= 0 && r.Start < maxPremiseNumbers && utf8.RuneCountInString(r.Prefix) <= maxRulePrefix &&
		len(r.Exceptions) <= maxExceptions
}

type place struct{ entrance, floor int }

// ruleExceptions returns a rule's exceptions by entrance and floor, or the
// problem with one and its index: "out_of_range" for one outside the rule's
// entrances and floors, "duplicate" for two on one place.
func ruleExceptions(r PremiseRule) (map[place]int, string, int) {
	out := make(map[place]int, len(r.Exceptions))
	for i, e := range r.Exceptions {
		inEntrances := (e.Entrance == 0 && r.EntranceFrom == 0) || (r.EntranceFrom != 0 && e.Entrance >= r.EntranceFrom && e.Entrance <= r.EntranceTo)
		if !inEntrances || e.Floor < r.FloorFrom || e.Floor > r.FloorTo || e.Count < 0 || e.Count > maxPerFloor {
			return nil, "out_of_range", i
		}
		k := place{e.Entrance, e.Floor}
		if _, dup := out[k]; dup {
			return nil, "duplicate", i
		}
		out[k] = e.Count
	}
	return out, "", 0
}

// ruleError is a problem with rule i (0-based) and, when exception >= 0, with
// that exception of it; the details name both 1-based for the panel.
func ruleError(code string, i, exception int) error {
	d := map[string]string{"rule": strconv.Itoa(i + 1)}
	if exception >= 0 {
		d["exception"] = strconv.Itoa(exception + 1)
	}
	return &ValidationError{Fields: map[string]string{"rules": code}, Details: d}
}

// RuleEntrances returns the entrance numbers a rule numbers through: none
// for a rule without entrances.
func RuleEntrances(r PremiseRule) []int {
	if r.EntranceFrom == 0 {
		return nil
	}
	out := make([]int, 0, r.EntranceTo-r.EntranceFrom+1)
	for e := r.EntranceFrom; e <= r.EntranceTo; e++ {
		out = append(out, e)
	}
	return out
}

// GenerateStock returns the premises the rules make, in rule order, without
// the numbers each rule had removed (skips, by rule id). A rule numbers its
// entrances one after another (each bottom to top), or the floors alone when
// it has none; an exception sets how many premises one entrance's floor has.
// A rule or exception out of bounds is "rules: out_of_range", two exceptions
// for one place "rules: duplicate", with the rule (and exception) in the
// details, 1-based; two rules making one number is "rules: overlap" with that
// number in the details.
func GenerateStock(rules []PremiseRule, skips map[int64][]string) ([]Premise, error) {
	if len(rules) > maxRules {
		return nil, &ValidationError{Fields: map[string]string{"rules": "too_many"}}
	}
	var out []Premise
	seen := map[string]bool{}
	for i, r := range rules {
		r.Prefix = strings.TrimSpace(r.Prefix)
		if !checkRule(r) {
			return nil, ruleError("out_of_range", i, -1)
		}
		exceptions, problem, bad := ruleExceptions(r)
		if problem != "" {
			return nil, ruleError(problem, i, bad)
		}
		entrances := RuleEntrances(r)
		if entrances == nil {
			entrances = []int{0}
		}
		n := r.Start
		for _, e := range entrances {
			for f := r.FloorFrom; f <= r.FloorTo; f++ {
				count, ok := exceptions[place{e, f}]
				if !ok {
					count = r.PerFloor
				}
				for range count {
					number := r.Prefix + strconv.Itoa(n)
					n++
					if r.ID != 0 && slices.Contains(skips[r.ID], number) {
						continue
					}
					if seen[number] {
						return nil, &ValidationError{Fields: map[string]string{"rules": "overlap"}, Details: map[string]string{"number": number}}
					}
					seen[number] = true
					p := Premise{HouseID: r.HouseID, Floor: ptrTo(f), EntranceNumber: e, Number: number, Type: r.Type,
						SortKey: PremiseSortKey(number), Origin: OriginRule}
					if r.ID != 0 {
						p.RuleID = ptrTo(r.ID)
					}
					out = append(out, p)
					if len(out) > maxStockPerHouse {
						return nil, &ValidationError{Fields: map[string]string{"rules": "too_many"}}
					}
				}
			}
		}
	}
	return out, nil
}

// Why Apply keeps a premise.
const (
	KeptManual = "manual" // edited by hand: Apply never touches it
	KeptInUse  = "in_use" // has residents or ballots: it cannot be removed
)

// PremiseChange is a premise Apply changes.
type PremiseChange struct {
	Before Premise
	After  Premise
}

// KeptPremise is a premise Apply leaves alone, and why.
type KeptPremise struct {
	Premise Premise
	Reason  string
}

// ApplyPlan is what applying a house's rules does to its premises.
type ApplyPlan struct {
	Create []Premise
	Update []PremiseChange
	Remove []Premise
	Kept   []KeptPremise
	// NewEntrances are the entrance numbers the rules mention that the house does not have yet.
	NewEntrances []int
}

func sameRule(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// PlanApply compares the generated premises with the current ones by number.
// Only rule-made and migrated premises are matched: a generated number that
// exists as a manual premise is kept as it is; a matched premise takes the
// rule's floor, entrance and type and becomes rule-made; rule-made and migrated premises
// the rules no longer make are removed, unless in use.
func PlanApply(generated, current []Premise, inUse map[int64]bool) ApplyPlan {
	var plan ApplyPlan
	byNumber := make(map[string]Premise, len(current))
	for _, p := range current {
		byNumber[p.Number] = p
	}
	made := make(map[string]bool, len(generated))
	for _, g := range generated {
		made[g.Number] = true
		cur, ok := byNumber[g.Number]
		switch {
		case !ok:
			plan.Create = append(plan.Create, g)
		case cur.Origin == OriginManual:
			plan.Kept = append(plan.Kept, KeptPremise{cur, KeptManual})
		case cur.Origin != OriginRule || cur.Type != g.Type || !equalIntPtr(cur.Floor, g.Floor) || !sameRule(cur.RuleID, g.RuleID) ||
			cur.EntranceNumber != g.EntranceNumber:
			after := cur
			after.Floor, after.Type, after.Origin, after.RuleID, after.SortKey = g.Floor, g.Type, OriginRule, g.RuleID, g.SortKey
			if after.EntranceNumber != g.EntranceNumber {
				// The service resolves the number to the house's entrance when writing.
				after.EntranceID, after.EntranceNumber, after.EntranceName = nil, g.EntranceNumber, ""
			}
			plan.Update = append(plan.Update, PremiseChange{cur, after})
		}
	}
	for _, p := range current {
		if made[p.Number] || p.Origin == OriginManual {
			continue
		}
		if inUse[p.ID] {
			plan.Kept = append(plan.Kept, KeptPremise{p, KeptInUse})
		} else {
			plan.Remove = append(plan.Remove, p)
		}
	}
	return plan
}

// PremiseFilter selects premises for the list.
type PremiseFilter struct {
	// HouseID limits to one house; a pointer to 0 means community premises.
	HouseID  *int64
	Floor    *int
	Type     *PremiseType
	Types    []PremiseType
	Occupied *bool
	// HasArea: true keeps premises with a total area, false those without.
	HasArea *bool
	// EntranceID limits to one entrance; a pointer to 0 means premises without one.
	EntranceID *int64
	// Query matches numbers that start with it.
	Query string
	// ActiveHouses skips premises of archived houses.
	ActiveHouses bool
	// Ownership keeps premises whose ownership on OwnershipDay ("YYYY-MM-DD") sums up so (property module).
	Ownership    *OwnershipState
	OwnershipDay string
	Limit        int
	Offset       int
}

// AreaStats sums the areas of one house's premises (hundredths of m²).
type AreaStats struct {
	Premises int // all premises
	WithArea int // those with a total area
	Total    int64
	Living   int64
	// Apartments counts apartments; ApartmentArea sums the total area of those that have one.
	Apartments         int
	ApartmentsWithArea int
	ApartmentArea      int64
}

// ApartmentAverage is the average total area of the apartments whose area is known, rounded; 0 when none.
func (a AreaStats) ApartmentAverage() int64 {
	if a.ApartmentsWithArea == 0 {
		return 0
	}
	n := int64(a.ApartmentsWithArea)
	return (a.ApartmentArea + n/2) / n
}

// Add sums b into a.
func (a *AreaStats) Add(b AreaStats) {
	a.Premises += b.Premises
	a.WithArea += b.WithArea
	a.Total += b.Total
	a.Living += b.Living
	a.Apartments += b.Apartments
	a.ApartmentsWithArea += b.ApartmentsWithArea
	a.ApartmentArea += b.ApartmentArea
}

// PremiseResident is a user registered in a premise.
type PremiseResident struct {
	User      User
	Residency Residency
}

// PremiseRepo stores premises and the rules that make them.
type PremiseRepo interface {
	Create(ctx context.Context, p *Premise) error
	Update(ctx context.Context, p *Premise) error
	Delete(ctx context.Context, id int64) error
	Get(ctx context.Context, id int64) (Premise, error)
	// ByHouse returns a house's premises (0 = community ones) with resident counts.
	ByHouse(ctx context.Context, houseID int64) ([]Premise, error)
	// List returns a page of premises with resident counts, and their number.
	List(ctx context.Context, f PremiseFilter) ([]Premise, int, error)
	GetMany(ctx context.Context, ids []int64) (map[int64]Premise, error)
	// InUse says which of the premises have residents, ballots or ballot history, property records or contributions.
	InUse(ctx context.Context, ids []int64) (map[int64]bool, error)
	Residents(ctx context.Context, premiseID int64) ([]PremiseResident, error)
	// PendingApplications counts, per premise, the residents whose application waits for approval (the premises
	// with none are left out).
	PendingApplications(ctx context.Context) (map[int64]int, error)
	// CountedPeople counts the residents registered in the premises of the active houses and the community's, as
	// house statistics count them (each person once).
	CountedPeople(ctx context.Context) (int, error)
	Rules(ctx context.Context, houseID int64) ([]PremiseRule, error)
	// SaveRules makes the house's rules exactly these: rules with an id are
	// updated, without one inserted, missing ones deleted. Returns them with ids.
	SaveRules(ctx context.Context, houseID int64, rules []PremiseRule) ([]PremiseRule, error)
	// Skips returns the removed numbers of the house's rules, by rule id.
	Skips(ctx context.Context, houseID int64) (map[int64][]string, error)
	AddSkip(ctx context.Context, ruleID int64, number string) error
	// CountByHouse counts premises by type for every house (0 = community).
	CountByHouse(ctx context.Context) (map[int64]map[PremiseType]int, error)
	// MaxFloor returns the highest floor of each house's premises.
	MaxFloor(ctx context.Context) (map[int64]int, error)
	// MaxFloorByEntrance returns the highest floor of each entrance's premises.
	MaxFloorByEntrance(ctx context.Context) (map[int64]int, error)
	// AreaByHouse sums areas per house (0 = community premises).
	AreaByHouse(ctx context.Context) (map[int64]AreaStats, error)
	// LegacyUnit maps a poll unit key from before the upgrade ("h<house>a<n>") to its premise.
	LegacyUnit(ctx context.Context, key string) (int64, error)
}

// PremiseLabel is a premise as people say it: "кв. 512", "м/м П-14".
func PremiseLabel(t Translator, loc string, typ PremiseType, number string) string {
	if t == nil {
		return number
	}
	return t.T(loc, "premise.label."+string(typ), map[string]any{"Number": number}, nil)
}

// houseName is a house's name, or the translated "Common" for community premises (house 0).
func houseName(ctx context.Context, r Repos, t Translator, loc string, houseID int64) (string, error) {
	if houseID == 0 {
		if t == nil {
			return "", nil
		}
		return t.T(loc, "premise.common", nil, nil), nil
	}
	h, err := r.Houses.Get(ctx, houseID)
	return h.Name, err
}
