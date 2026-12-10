package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// What installed modules read of the housing stock (#313): houses, entrances and premises, as the MCP stock tools
// show them, with nobody in them (manifest "stock": {"read": true}). The same permission adds to a button event the
// premises of the person who pressed it: "the caller lives here", never who else does.

// Limits of stock.premises.
const (
	moduleStockDefault = 100
	moduleStockMax     = 1000
)

// ModuleStock says what a module may read of the housing stock (#313).
type ModuleStock struct {
	// Read lets it call stock.houses, stock.premise and stock.premises, and adds the caller's premises to its
	// button events.
	Read bool `json:"read,omitempty"`
}

// ModulePremise is a premise as a module sees it: where it is and what it is, never who lives there.
type ModulePremise struct {
	ID             int64    `json:"id"`
	House          int64    `json:"house"` // 0 = a premise of the whole community
	HouseName      string   `json:"house_name"`
	Entrance       *int64   `json:"entrance"` // the entrance's id; null = none
	EntranceNumber int      `json:"entrance_number"`
	EntranceName   string   `json:"entrance_name"`
	Floor          *int     `json:"floor"`
	Number         string   `json:"number"`
	Type           string   `json:"type"`
	Label          string   `json:"label"` // as people say it ("Apt 45"), in the asked or the site's language
	AreaTotal      *float64 `json:"area_total"`
	AreaLiving     *float64 `json:"area_living"`
	Rooms          *int     `json:"rooms"`
}

// ModuleHouse is a house as a module sees it, with its entrances.
type ModuleHouse struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	Address   string           `json:"address"`
	Kind      string           `json:"kind"`
	Entrances []ModuleEntrance `json:"entrances"`
}

// ModuleEntrance is an entrance as a module sees it.
type ModuleEntrance struct {
	ID     int64  `json:"id"`
	Number int    `json:"number"`
	Name   string `json:"name"`
}

// CallerPremise is a premise where the person who pressed a module's button lives: its id and the code of their
// residency status there (a checked power of attorney makes it the owner's).
type CallerPremise struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

func (run *moduleRun) stockAllowed() error {
	if !run.mod.Manifest.Stock.Read {
		return modrt.Refuse("forbidden", "the manifest does not let the module read the housing stock (stock.read)")
	}
	return nil
}

// stockLocale is the language of labels: the one asked for, else the site's.
func (run *moduleRun) stockLocale(ctx context.Context, loc string) string {
	if moduleLocaleRe.MatchString(loc) {
		return loc
	}
	if run.rt.DefaultLocale != nil {
		return run.rt.DefaultLocale(ctx)
	}
	return ""
}

// modulePremises turns premises into what a module sees, naming their houses once.
func (run *moduleRun) modulePremises(ctx context.Context, ps []Premise, loc string) ([]ModulePremise, error) {
	names := map[int64]string{}
	out := make([]ModulePremise, 0, len(ps))
	for _, p := range ps {
		name, seen := names[p.HouseID]
		if !seen {
			var err error
			name, err = houseName(ctx, run.rt.R, run.rt.I18n, loc, p.HouseID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			names[p.HouseID] = name
		}
		out = append(out, ModulePremise{ID: p.ID, House: p.HouseID, HouseName: name, Entrance: p.EntranceID,
			EntranceNumber: p.EntranceNumber, EntranceName: p.EntranceName, Floor: p.Floor, Number: p.Number,
			Type: string(p.Type), Label: PremiseLabel(run.rt.I18n, loc, p.Type, p.Number),
			AreaTotal: squareMetres(p.AreaTotal), AreaLiving: squareMetres(p.AreaLiving), Rooms: p.Rooms})
	}
	return out, nil
}

// squareMetres turns hundredths of m² into m².
func squareMetres(v *int64) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v) / 100
	return &f
}

// stockHouses is stock.houses(): the community's houses (not archived) with their entrances.
func (run *moduleRun) stockHouses(ctx context.Context) (json.RawMessage, error) {
	if err := run.stockAllowed(); err != nil {
		return nil, err
	}
	hs, err := run.rt.R.Houses.List(ctx, false)
	if err != nil {
		return nil, err
	}
	ents, err := run.rt.R.Entrances.All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ModuleHouse, 0, len(hs))
	for _, h := range hs {
		mh := ModuleHouse{ID: h.ID, Name: h.Name, Address: h.Address, Kind: string(h.Kind), Entrances: []ModuleEntrance{}}
		for _, e := range ents {
			if e.HouseID == h.ID {
				mh.Entrances = append(mh.Entrances, ModuleEntrance{ID: e.ID, Number: e.Number, Name: e.Name})
			}
		}
		out = append(out, mh)
	}
	return ok(out)
}

// stockPremise is stock.premise(id, locale?): one premise, or null when there is none.
func (run *moduleRun) stockPremise(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.stockAllowed(); err != nil {
		return nil, err
	}
	var (
		id  int64
		loc string
	)
	if err := arg(args, 0, &id); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &loc); err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, modrt.Refuse("invalid", "stock.premise takes a premise id")
	}
	p, err := run.rt.R.Premises.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return null, nil
	}
	if err != nil {
		return nil, err
	}
	out, err := run.modulePremises(ctx, []Premise{p}, run.stockLocale(ctx, loc))
	if err != nil {
		return nil, err
	}
	return ok(out[0])
}

// stockFilter is what stock.premises takes.
type stockFilter struct {
	House    *int64 `json:"house"`    // 0 = the community's own premises
	Entrance *int64 `json:"entrance"` // an entrance id; 0 = premises without one
	Type     string `json:"type"`
	Floor    *int   `json:"floor"`
	Number   string `json:"number"` // exactly this number (case and spaces ignored)
	Offset   int    `json:"offset"`
	Locale   string `json:"locale"`
}

// stockPremises is stock.premises(filter?, limit?): {premises, total}, in the stock's order; premises of archived
// houses are left out.
func (run *moduleRun) stockPremises(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.stockAllowed(); err != nil {
		return nil, err
	}
	var (
		f     stockFilter
		limit int
	)
	if err := arg(args, 0, &f); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &limit); err != nil {
		return nil, err
	}
	switch {
	case limit == 0:
		limit = moduleStockDefault
	case limit < 0 || limit > moduleStockMax:
		return nil, modrt.Refuse("invalid", "limit is 1 to %d", moduleStockMax)
	}
	if f.Offset < 0 {
		return nil, modrt.Refuse("invalid", "offset is 0 or more")
	}
	pf := PremiseFilter{HouseID: f.House, EntranceID: f.Entrance, Floor: f.Floor, ActiveHouses: true}
	if f.Type != "" {
		t := PremiseType(f.Type)
		if !slices.Contains(PremiseTypes, t) {
			return nil, modrt.Refuse("invalid", "type is one of %s", strings.Join(premiseTypeNames(), ", "))
		}
		pf.Type = &t
	}
	var (
		ps    []Premise
		total int
		err   error
	)
	if num := strings.TrimSpace(f.Number); num != "" {
		// The stock's search matches the start of a number: keep the exact ones.
		pf.Query = num
		all, _, err := run.rt.R.Premises.List(ctx, pf)
		if err != nil {
			return nil, err
		}
		for _, p := range all {
			if strings.EqualFold(strings.ReplaceAll(p.Number, " ", ""), strings.ReplaceAll(num, " ", "")) {
				ps = append(ps, p)
			}
		}
		total = len(ps)
		ps = ps[min(f.Offset, len(ps)):]
		ps = ps[:min(limit, len(ps))]
	} else {
		pf.Limit, pf.Offset = limit, f.Offset
		if ps, total, err = run.rt.R.Premises.List(ctx, pf); err != nil {
			return nil, err
		}
	}
	out, err := run.modulePremises(ctx, ps, run.stockLocale(ctx, f.Locale))
	if err != nil {
		return nil, err
	}
	return ok(map[string]any{"premises": out, "total": total})
}

func premiseTypeNames() []string {
	out := make([]string, len(PremiseTypes))
	for i, t := range PremiseTypes {
		out[i] = string(t)
	}
	return out
}

// callerPremises are the premises of an active user, with their residency status codes, for a button event of a
// module that reads the stock. Nobody (or no user) has none.
func (r *ModuleRuntime) callerPremises(ctx context.Context, userID int64) ([]CallerPremise, error) {
	out := []CallerPremise{}
	if userID == 0 {
		return out, nil
	}
	u, err := r.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if u.Status != StatusActive {
		return out, nil
	}
	rs, err := r.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if rs, err = WithProxyRights(ctx, r.R, r.Now(), rs); err != nil {
		return nil, err
	}
	codes := map[int64]string{}
	code := func(id int64) (string, error) {
		if c, ok := codes[id]; ok {
			return c, nil
		}
		s, err := r.R.Statuses.Get(ctx, id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return "", err
		}
		codes[id] = s.Code
		return s.Code, nil
	}
	for _, x := range rs {
		id := x.StatusID
		if x.ProxyStatusID != 0 {
			id = x.ProxyStatusID
		}
		c, err := code(id)
		if err != nil {
			return nil, err
		}
		out = append(out, CallerPremise{ID: x.PremiseID, Status: c})
	}
	return out, nil
}
