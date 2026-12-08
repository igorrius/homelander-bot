package mcpserver

import (
	"context"
	_ "embed"
	"math"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

//go:embed stock_guide.md
var stockGuide string

const stockGuideURI = "homelander://guide/stock"

type (
	entranceOut struct {
		ID       int64  `json:"id"`
		Number   int    `json:"number"`
		Name     string `json:"name,omitempty" jsonschema:"empty: shown as \"Entrance <number>\""`
		Premises int    `json:"premises"`
		Floors   *int   `json:"floors,omitempty" jsonschema:"the highest floor of its premises (counted, not set)"`
	}
	houseOut struct {
		ID        int64          `json:"id"`
		Name      string         `json:"name"`
		Address   string         `json:"address"`
		Kind      string         `json:"kind" jsonschema:"residential (people live there, offered at registration) or other (a separate non-residential building)"`
		Floors    *int           `json:"floors,omitempty" jsonschema:"the highest floor of its premises (counted, not set)"`
		Latitude  *float64       `json:"latitude,omitempty"`
		Longitude *float64       `json:"longitude,omitempty"`
		Archived  bool           `json:"archived"`
		Entrances []entranceOut  `json:"entrances"`
		Counts    map[string]int `json:"counts" jsonschema:"premises by type"`
		AreaTotal float64        `json:"area_total" jsonschema:"total area of its premises, m²"`
		WithArea  int            `json:"with_area" jsonschema:"premises whose total area is known"`
		Rules     int            `json:"rules" jsonschema:"number of saved rules"`
	}
	overviewOut struct {
		Houses []houseOut `json:"houses"`
		// Community premises belong to no house.
		Community map[string]int `json:"community" jsonschema:"premises of the whole community (no house), by type"`
	}
	exceptionIO struct {
		Entrance int `json:"entrance" jsonschema:"entrance number; 0 when the rule has no entrances"`
		Floor    int `json:"floor"`
		Count    int `json:"count" jsonschema:"premises on that floor of that entrance instead of per_floor; 0 = none"`
	}
	ruleIO struct {
		ID           int64         `json:"id,omitempty" jsonschema:"a saved rule's id, to keep the link to the premises it made; omit for a new rule"`
		FloorFrom    int           `json:"floor_from" jsonschema:"lowest floor; negative below ground, 0 a ground floor"`
		FloorTo      int           `json:"floor_to"`
		PerFloor     int           `json:"per_floor" jsonschema:"premises per floor, 1..100"`
		Type         string        `json:"type" jsonschema:"apartment, nonresidential, technical, parking or storage"`
		Prefix       string        `json:"prefix,omitempty" jsonschema:"text before the number, e.g. П- for parking; up to 8 characters"`
		Start        int           `json:"start" jsonschema:"the first number"`
		EntranceFrom int           `json:"entrance_from,omitempty" jsonschema:"first entrance; 0 (with entrance_to 0) = the rule has no entrances"`
		EntranceTo   int           `json:"entrance_to,omitempty"`
		Exceptions   []exceptionIO `json:"exceptions,omitempty"`
	}
	premiseOut struct {
		ID         int64    `json:"id"`
		Number     string   `json:"number"`
		Type       string   `json:"type"`
		Floor      *int     `json:"floor,omitempty"`
		Entrance   int      `json:"entrance,omitempty" jsonschema:"entrance number; absent = none"`
		AreaTotal  *float64 `json:"area_total,omitempty" jsonschema:"m²"`
		AreaLiving *float64 `json:"area_living,omitempty" jsonschema:"m²"`
		Rooms      *int     `json:"rooms,omitempty"`
		Notes      string   `json:"notes,omitempty"`
		Origin     string   `json:"origin" jsonschema:"rule (made by a rule; Apply keeps it in line), manual (added or edited by hand; Apply never touches it) or migrated"`
	}
	houseGetIn struct {
		HouseID int64 `json:"house_id" jsonschema:"a house id; 0 = the community premises that belong to no house"`
	}
	houseGetOut struct {
		House    *houseOut    `json:"house,omitempty"`
		Rules    []ruleIO     `json:"rules"`
		Premises []premiseOut `json:"premises"`
	}
	houseSaveIn struct {
		ID        int64    `json:"id,omitempty" jsonschema:"omit to create a house"`
		Name      *string  `json:"name,omitempty" jsonschema:"required for a new house"`
		Address   *string  `json:"address,omitempty"`
		Kind      *string  `json:"kind,omitempty" jsonschema:"residential (default) or other"`
		Latitude  *float64 `json:"latitude,omitempty"`
		Longitude *float64 `json:"longitude,omitempty"`
		Archived  *bool    `json:"archived,omitempty" jsonschema:"an archived house is hidden from registration"`
	}
	entranceRenameIn struct {
		EntranceID int64  `json:"entrance_id"`
		Name       string `json:"name" jsonschema:"up to 40 characters; empty shows \"Entrance <number>\""`
	}
	premiseSaveIn struct {
		ID         int64    `json:"id,omitempty" jsonschema:"omit to create a premise"`
		HouseID    *int64   `json:"house_id,omitempty" jsonschema:"for a new premise; 0 or omitted = a premise of the whole community"`
		Number     *string  `json:"number,omitempty" jsonschema:"required for a new premise; unique in its house"`
		Type       *string  `json:"type,omitempty" jsonschema:"required for a new premise"`
		Floor      *int     `json:"floor,omitempty"`
		Entrance   *int     `json:"entrance,omitempty" jsonschema:"the entrance's number in the premise's house; 0 = none"`
		AreaTotal  *float64 `json:"area_total,omitempty" jsonschema:"m², up to two decimals"`
		AreaLiving *float64 `json:"area_living,omitempty" jsonschema:"m², not more than the total"`
		Rooms      *int     `json:"rooms,omitempty"`
		Notes      *string  `json:"notes,omitempty"`
		Clear      []string `json:"clear,omitempty" jsonschema:"fields to set to not known: floor, area_total, area_living, rooms"`
	}
	importIn struct {
		CSV    string `json:"csv" jsonschema:"the file's text: a header line, then one premise per line (see stock_guide, section Import)"`
		DryRun *bool  `json:"dry_run,omitempty" jsonschema:"default true: only say what each line would do"`
	}
	importLineOut struct {
		Line    int               `json:"line"`
		House   string            `json:"house,omitempty"`
		Number  string            `json:"number"`
		Outcome string            `json:"outcome" jsonschema:"create, update, unchanged or error (skipped)"`
		Errors  map[string]string `json:"errors,omitempty"`
		Changed []string          `json:"changed,omitempty"`
	}
	importOut struct {
		DryRun       bool            `json:"dry_run"`
		Created      int             `json:"created"`
		Updated      int             `json:"updated"`
		Unchanged    int             `json:"unchanged"`
		Skipped      int             `json:"skipped"`
		NewEntrances []string        `json:"new_entrances,omitempty"`
		Lines        []importLineOut `json:"lines" jsonschema:"lines that create, update or have errors (unchanged ones are left out)"`
	}
	rulesIn struct {
		HouseID int64    `json:"house_id"`
		Rules   []ruleIO `json:"rules" jsonschema:"the house's full rule list, at most 20; a saved rule left out is dropped"`
		Note    string   `json:"note,omitempty" jsonschema:"why, for the admin, when applying becomes a proposal (up to 500 characters)"`
	}
	rulesPlanOut struct {
		domain.StockPlanSummary
		Applied  bool         `json:"applied" jsonschema:"true when the rules were applied"`
		Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when the plan removes premises: an admin applies it"`
	}
	premiseDeleteIn struct {
		PremiseID int64  `json:"premise_id"`
		Note      string `json:"note,omitempty"`
	}
	entranceDeleteIn struct {
		EntranceID int64  `json:"entrance_id"`
		Note       string `json:"note,omitempty"`
	}
)

func m2(v *int64) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v) / 100
	return &f
}

func hundredths(v *float64) *int64 {
	if v == nil {
		return nil
	}
	n := int64(math.Round(*v * 100))
	return &n
}

func toRules(in []ruleIO) []domain.PremiseRule {
	out := make([]domain.PremiseRule, len(in))
	for i, r := range in {
		ex := make([]domain.RuleException, len(r.Exceptions))
		for j, e := range r.Exceptions {
			ex[j] = domain.RuleException{Entrance: e.Entrance, Floor: e.Floor, Count: e.Count}
		}
		out[i] = domain.PremiseRule{ID: r.ID, FloorFrom: r.FloorFrom, FloorTo: r.FloorTo, PerFloor: r.PerFloor, Type: domain.PremiseType(r.Type),
			Prefix: r.Prefix, Start: r.Start, SortOrder: i, EntranceFrom: r.EntranceFrom, EntranceTo: r.EntranceTo, Exceptions: ex}
	}
	return out
}

func fromRules(in []domain.PremiseRule) []ruleIO {
	out := make([]ruleIO, len(in))
	for i, r := range in {
		ex := make([]exceptionIO, len(r.Exceptions))
		for j, e := range r.Exceptions {
			ex[j] = exceptionIO{e.Entrance, e.Floor, e.Count}
		}
		out[i] = ruleIO{ID: r.ID, FloorFrom: r.FloorFrom, FloorTo: r.FloorTo, PerFloor: r.PerFloor, Type: string(r.Type), Prefix: r.Prefix,
			Start: r.Start, EntranceFrom: r.EntranceFrom, EntranceTo: r.EntranceTo, Exceptions: ex}
	}
	return out
}

func toPremise(p domain.Premise) premiseOut {
	return premiseOut{ID: p.ID, Number: p.Number, Type: string(p.Type), Floor: p.Floor, Entrance: p.EntranceNumber, AreaTotal: m2(p.AreaTotal),
		AreaLiving: m2(p.AreaLiving), Rooms: p.Rooms, Notes: p.Notes, Origin: string(p.Origin)}
}

func toHouse(h domain.House) houseOut {
	return houseOut{ID: h.ID, Name: h.Name, Address: h.Address, Kind: string(h.Kind), Latitude: h.Latitude,
		Longitude: h.Longitude, Archived: h.Archived, Entrances: []entranceOut{}, Counts: map[string]int{}}
}

// floorsOf is the top floor under id, when it is a real storey (1 or more).
func floorsOf(top map[int64]int, id int64) *int {
	if f, ok := top[id]; ok && f > 0 {
		return &f
	}
	return nil
}

func toEntrance(e domain.Entrance) entranceOut {
	return entranceOut{ID: e.ID, Number: e.Number, Name: e.Name, Premises: e.Premises}
}

// entranceID finds the id of entrance number n of a house (0: none).
func (t tools) entranceID(ctx context.Context, houseID int64, n int) (*int64, error) {
	v, err := t.d.Stock.HouseStock(ctx, houseID)
	if err != nil {
		return nil, err
	}
	for _, e := range v.Entrances {
		if e.Number == n {
			return &e.ID, nil
		}
	}
	return nil, inputError("house %d has no entrance %d; stock_rules_apply or stock_import creates entrances", houseID, n)
}

func (t tools) addStock(s *mcp.Server) {
	d := t.d
	s.AddResource(&mcp.Resource{URI: stockGuideURI, Name: "stock-guide", Title: "How the housing stock is set up", MIMEType: "text/markdown"},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: stockGuideURI, MIMEType: "text/markdown", Text: stockGuide}}}, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "stock_guide", Description: "How the housing stock works: houses, entrances, floors, rules with exceptions, and how to set them up from photos, floor plans or tables. Read it before changing the stock."},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: stockGuide}}}, nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "stock_overview", Description: "Every house (archived too) with its entrances, premise counts by type, total area and number of saved rules, plus the community premises that belong to no house. No people: nobody's residence, ownership or votes."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (overviewOut, error) {
			houses, err := d.Catalog.Houses(ctx, true)
			if err != nil {
				return overviewOut{}, err
			}
			counts, err := d.Stock.Counts(ctx)
			if err != nil {
				return overviewOut{}, err
			}
			entrances, err := d.Stock.Entrances(ctx)
			if err != nil {
				return overviewOut{}, err
			}
			areas, _, err := d.Stock.Areas(ctx)
			if err != nil {
				return overviewOut{}, err
			}
			topHouse, err := d.Stock.TopFloors(ctx)
			if err != nil {
				return overviewOut{}, err
			}
			topEntrance, err := d.Stock.TopEntranceFloors(ctx)
			if err != nil {
				return overviewOut{}, err
			}
			out := overviewOut{Houses: make([]houseOut, 0, len(houses)), Community: map[string]int{}}
			for typ, n := range counts[0] {
				out.Community[string(typ)] = n
			}
			for _, h := range houses {
				o := toHouse(h)
				o.Floors = floorsOf(topHouse, h.ID)
				for typ, n := range counts[h.ID] {
					o.Counts[string(typ)] = n
				}
				for _, e := range entrances {
					if e.HouseID == h.ID {
						eo := toEntrance(e)
						eo.Floors = floorsOf(topEntrance, e.ID)
						o.Entrances = append(o.Entrances, eo)
					}
				}
				for _, a := range areas {
					if a.HouseID == h.ID {
						o.AreaTotal, o.WithArea = float64(a.Total)/100, a.WithArea
					}
				}
				v, err := d.Stock.HouseStock(ctx, h.ID)
				if err != nil {
					return overviewOut{}, err
				}
				o.Rules = len(v.Rules)
				out.Houses = append(out.Houses, o)
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_house_get", Description: "One house's stock: the house, its entrances, its saved rules (with exceptions) and every premise with number, type, floor, entrance, areas, rooms, notes and origin. house_id 0 gives the community premises. No people."},
		handler(t, func(ctx context.Context, _ domain.Actor, in houseGetIn) (houseGetOut, error) {
			v, err := d.Stock.HouseStock(ctx, in.HouseID)
			if err != nil {
				return houseGetOut{}, err
			}
			out := houseGetOut{Rules: fromRules(v.Rules), Premises: make([]premiseOut, 0, len(v.Premises))}
			if v.House != nil {
				h := toHouse(*v.House)
				house, byEntrance := map[int64]int{}, map[int64]int{}
				for _, p := range v.Premises {
					h.Counts[string(p.Type)]++
					if p.Floor == nil {
						continue
					}
					if f, ok := house[0]; !ok || *p.Floor > f {
						house[0] = *p.Floor
					}
					if p.EntranceID != nil {
						if f, ok := byEntrance[*p.EntranceID]; !ok || *p.Floor > f {
							byEntrance[*p.EntranceID] = *p.Floor
						}
					}
				}
				h.Floors = floorsOf(house, 0)
				for _, e := range v.Entrances {
					eo := toEntrance(e)
					eo.Floors = floorsOf(byEntrance, e.ID)
					h.Entrances = append(h.Entrances, eo)
				}
				h.Rules = len(v.Rules)
				out.House = &h
			}
			for _, p := range v.Premises {
				out.Premises = append(out.Premises, toPremise(p))
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_house_save", Description: "Create a house (omit id; name required) or change one: only the fields given change. A house is one building or one section of a big one."},
		handler(t, func(ctx context.Context, a domain.Actor, in houseSaveIn) (houseOut, error) {
			var h domain.House
			if in.ID != 0 {
				cur, err := d.Stock.HouseStock(ctx, in.ID)
				if err != nil {
					return houseOut{}, err
				}
				h = *cur.House
			}
			if in.Name != nil {
				h.Name = *in.Name
			}
			if in.Address != nil {
				h.Address = *in.Address
			}
			if in.Kind != nil {
				h.Kind = domain.HouseKind(*in.Kind)
			}
			if in.Latitude != nil {
				h.Latitude = in.Latitude
			}
			if in.Longitude != nil {
				h.Longitude = in.Longitude
			}
			if in.Archived != nil {
				h.Archived = *in.Archived
			}
			var err error
			if in.ID == 0 {
				h, err = d.Catalog.CreateHouse(ctx, h, a)
			} else {
				h, err = d.Catalog.UpdateHouse(ctx, h, a)
			}
			return toHouse(h), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_entrance_rename", Description: "Name an entrance (e.g. \"Section A\"); an empty name shows \"Entrance <number>\". Entrances themselves are made by stock_rules_apply or stock_import."},
		handler(t, func(ctx context.Context, a domain.Actor, in entranceRenameIn) (entranceOut, error) {
			e, err := d.Stock.RenameEntrance(ctx, in.EntranceID, in.Name, a)
			return toEntrance(e), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_premise_save", Description: "Create one premise (omit id) or change one: only the fields given change. Changing the number, type, floor or entrance of a rule-made premise makes it hand-made (Apply leaves it alone from then on); areas, rooms and notes do not. For many premises or areas prefer stock_import."},
		handler(t, func(ctx context.Context, a domain.Actor, in premiseSaveIn) (premiseOut, error) {
			pi := domain.PremiseInput{HouseID: in.HouseID, Floor: in.Floor, Number: in.Number, Notes: in.Notes, Rooms: in.Rooms,
				AreaTotal: hundredths(in.AreaTotal), AreaLiving: hundredths(in.AreaLiving)}
			if in.Type != nil {
				typ := domain.PremiseType(*in.Type)
				pi.Type = &typ
			}
			for _, c := range in.Clear {
				switch c {
				case "floor":
					pi.ClearFloor = true
				case "area_total":
					pi.ClearAreaTotal = true
				case "area_living":
					pi.ClearAreaLiving = true
				case "rooms":
					pi.ClearRooms = true
				default:
					return premiseOut{}, inputError("clear takes floor, area_total, area_living or rooms, not %q", c)
				}
			}
			house := int64(0)
			if in.HouseID != nil {
				house = *in.HouseID
			}
			if in.ID != 0 {
				cur, _, err := d.Stock.Premise(ctx, in.ID)
				if err != nil {
					return premiseOut{}, err
				}
				house = cur.HouseID
			}
			if in.Entrance != nil {
				if *in.Entrance == 0 {
					pi.ClearEntrance = true
				} else {
					id, err := t.entranceID(ctx, house, *in.Entrance)
					if err != nil {
						return premiseOut{}, err
					}
					pi.EntranceID = id
				}
			}
			var p domain.Premise
			var err error
			if in.ID == 0 {
				p, err = d.Stock.CreatePremise(ctx, pi, a)
			} else {
				p, err = d.Stock.UpdatePremise(ctx, in.ID, pi, a)
			}
			if err != nil {
				return premiseOut{}, err
			}
			p, _, err = d.Stock.Premise(ctx, p.ID)
			return toPremise(p), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_import", Description: "Create and update premises from CSV text in the panel's import format (house, entrance, number, floor, type, area_total, area_living, rooms, notes). dry_run is true by default: it says what each line would do and changes nothing; call again with dry_run false to apply. An import never removes premises or clears values; lines with errors are skipped. At most 5000 lines."},
		handler(t, func(ctx context.Context, a domain.Actor, in importIn) (importOut, error) {
			dry := in.DryRun == nil || *in.DryRun
			r, err := d.Stock.Import(ctx, []byte(in.CSV), dry, a)
			if err != nil {
				return importOut{}, err
			}
			out := importOut{DryRun: r.DryRun, Created: r.Created, Updated: r.Updated, Unchanged: r.Unchanged, Skipped: r.Skipped,
				Lines: []importLineOut{}}
			for _, e := range r.NewEntrances {
				out.NewEntrances = append(out.NewEntrances, e.HouseName+" · "+strconv.Itoa(e.Number))
			}
			for _, l := range r.Lines {
				if l.Outcome == domain.ImportUnchanged {
					continue
				}
				out.Lines = append(out.Lines, importLineOut{Line: l.Line, House: l.HouseName, Number: l.Number, Outcome: string(l.Outcome),
					Errors: l.Errors, Changed: l.Changed})
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_rules_preview", Description: "Say what applying these rules to a house would do, changing nothing: numbers to create, update and remove (as ranges such as 470–607), premises kept as they are, entrances to create, counts by type and the numbers each entrance gets. Compare numbers by entrance with the doors before applying."},
		handler(t, func(ctx context.Context, _ domain.Actor, in rulesIn) (domain.StockPlanSummary, error) {
			_, sum, err := d.Stock.PlanRules(ctx, in.HouseID, toRules(in.Rules))
			return sum, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_rules_apply", Description: "Save a house's rules and make its premises from them. If the plan removes no premise, it is applied at once (applied: true). If it removes premises, nothing changes yet: it becomes a proposal an admin applies in the panel; give them the admin_url. Premises edited by hand or in use are never touched."},
		handler(t, func(ctx context.Context, a domain.Actor, in rulesIn) (rulesPlanOut, error) {
			plan, sum, err := d.Stock.PlanRules(ctx, in.HouseID, toRules(in.Rules))
			if err != nil {
				return rulesPlanOut{}, err
			}
			out := rulesPlanOut{StockPlanSummary: sum}
			if len(plan.Remove) > 0 {
				p, err := t.propose(ctx, domain.ProposalStockApply, domain.HouseTarget(in.HouseID),
					domain.StockApplyPayload{HouseID: in.HouseID, Rules: toRules(in.Rules)}, in.Note, a)
				out.Proposal = &p
				return out, err
			}
			if _, err := d.Stock.Apply(ctx, in.HouseID, toRules(in.Rules), false, a); err != nil {
				return rulesPlanOut{}, err
			}
			out.Applied = true
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_premise_delete", Description: "Ask to delete a premise. Nothing is deleted yet: an admin applies or rejects the proposal in the panel. A premise with residents, votes or property records cannot be deleted at all."},
		handler(t, func(ctx context.Context, a domain.Actor, in premiseDeleteIn) (proposedOut, error) {
			p, err := t.propose(ctx, domain.ProposalStockPremiseDelete, domain.PremiseTarget(in.PremiseID),
				domain.StockPremiseDeletePayload{PremiseID: in.PremiseID}, in.Note, a)
			return proposedOut{Proposal: p}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "stock_entrance_delete", Description: "Ask to delete an entrance that has no premises. Nothing is deleted yet: an admin applies or rejects the proposal in the panel."},
		handler(t, func(ctx context.Context, a domain.Actor, in entranceDeleteIn) (proposedOut, error) {
			p, err := t.propose(ctx, domain.ProposalStockEntranceDelete, domain.EntranceTarget(in.EntranceID),
				domain.StockEntranceDeletePayload{EntranceID: in.EntranceID}, in.Note, a)
			return proposedOut{Proposal: p}, err
		}))
}
