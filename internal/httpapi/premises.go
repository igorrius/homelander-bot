package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func registerPremises(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/stock/{house}"] = adminRoute{domain.PermStaff, h.houseStock}
	routes["POST /api/v1/admin/houses/{id}/premises/apply"] = adminRoute{domain.PermStockManage, h.applyRules}
	routes["GET /api/v1/admin/stock/areas"] = adminRoute{domain.PermStaff, h.stockAreas}
	routes["GET /api/v1/admin/premises"] = adminRoute{domain.PermStaff, h.listPremises}
	routes["GET /api/v1/admin/premises/export.csv"] = adminRoute{domain.PermStockManage, h.exportPremises}
	routes["POST /api/v1/admin/premises/import"] = adminRoute{domain.PermStockManage, h.importPremises}
	routes["POST /api/v1/admin/premises"] = adminRoute{domain.PermStockManage, h.createPremise}
	routes["GET /api/v1/admin/premises/{id}"] = adminRoute{domain.PermStaff, h.getPremise}
	routes["PATCH /api/v1/admin/premises/{id}"] = adminRoute{domain.PermStockManage, h.patchPremise}
	routes["DELETE /api/v1/admin/premises/{id}"] = adminRoute{domain.PermStockManage, h.deletePremise}
	routes["GET /api/v1/admin/entrances"] = adminRoute{domain.PermStaff, h.listEntrances}
	routes["PATCH /api/v1/admin/entrances/{id}"] = adminRoute{domain.PermStockManage, h.renameEntrance}
	routes["DELETE /api/v1/admin/entrances/{id}"] = adminRoute{domain.PermStockManage, h.deleteEntrance}
}

type premiseDTO struct {
	ID        int64  `json:"id"`
	HouseID   *int64 `json:"houseId"` // null: a community premise
	HouseName string `json:"houseName"`
	Floor     *int   `json:"floor"`
	// EntranceID is the premise's entrance (null: none), with its number and name ("" = "Entrance N").
	EntranceID     *int64             `json:"entranceId"`
	EntranceNumber *int               `json:"entranceNumber"`
	EntranceName   string             `json:"entranceName"`
	Number         string             `json:"number"`
	Type           domain.PremiseType `json:"type"`
	Notes          string             `json:"notes"`
	// AreaTotal and AreaLiving are hundredths of m² (4550 = 45,50 m²); null = not known.
	AreaTotal  *int64               `json:"areaTotal"`
	AreaLiving *int64               `json:"areaLiving"`
	Rooms      *int                 `json:"rooms"`
	Origin     domain.PremiseOrigin `json:"origin"`
	RuleID     *int64               `json:"ruleId"`
	Residents  int                  `json:"residents"`
	CreatedAt  time.Time            `json:"createdAt"`
	UpdatedAt  time.Time            `json:"updatedAt"`
}

func (n *namer) premise(p domain.Premise) premiseDTO {
	return premiseDTO{ID: p.ID, HouseID: houseRef(p.HouseID), HouseName: n.houses[p.HouseID].Name, Floor: p.Floor,
		EntranceID: p.EntranceID, EntranceNumber: entranceRef(p.EntranceNumber), EntranceName: p.EntranceName, Number: p.Number,
		Type: p.Type, Notes: p.Notes, AreaTotal: p.AreaTotal, AreaLiving: p.AreaLiving, Rooms: p.Rooms, Origin: p.Origin, RuleID: p.RuleID, Residents: p.Residents, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func (n *namer) premiseList(ps []domain.Premise) []premiseDTO {
	out := make([]premiseDTO, 0, len(ps))
	for _, p := range ps {
		out = append(out, n.premise(p))
	}
	return out
}

type ruleDTO struct {
	ID        int64              `json:"id"`
	FloorFrom int                `json:"floorFrom"`
	FloorTo   int                `json:"floorTo"`
	PerFloor  int                `json:"perFloor"`
	Type      domain.PremiseType `json:"type"`
	Prefix    string             `json:"prefix"`
	Start     int                `json:"start"`
	// EntranceFrom and EntranceTo are the entrances the rule numbers through (null: none).
	EntranceFrom *int           `json:"entranceFrom"`
	EntranceTo   *int           `json:"entranceTo"`
	Exceptions   []exceptionDTO `json:"exceptions"`
}

// exceptionDTO is "entrance · floor · count premises" of a rule (entrance null without entrances).
type exceptionDTO struct {
	Entrance *int `json:"entrance"`
	Floor    int  `json:"floor"`
	Count    int  `json:"count"`
}

// entranceRef is an entrance number for JSON: null for 0 (none).
func entranceRef(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func entranceNumber(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func toRules(rs []domain.PremiseRule) []ruleDTO {
	out := make([]ruleDTO, 0, len(rs))
	for _, x := range rs {
		d := ruleDTO{x.ID, x.FloorFrom, x.FloorTo, x.PerFloor, x.Type, x.Prefix, x.Start, entranceRef(x.EntranceFrom),
			entranceRef(x.EntranceTo), make([]exceptionDTO, 0, len(x.Exceptions))}
		for _, e := range x.Exceptions {
			d.Exceptions = append(d.Exceptions, exceptionDTO{entranceRef(e.Entrance), e.Floor, e.Count})
		}
		out = append(out, d)
	}
	return out
}

func (x ruleDTO) rule() domain.PremiseRule {
	r := domain.PremiseRule{ID: x.ID, FloorFrom: x.FloorFrom, FloorTo: x.FloorTo, PerFloor: x.PerFloor, Type: x.Type, Prefix: x.Prefix,
		Start: x.Start, EntranceFrom: entranceNumber(x.EntranceFrom), EntranceTo: entranceNumber(x.EntranceTo)}
	for _, e := range x.Exceptions {
		r.Exceptions = append(r.Exceptions, domain.RuleException{Entrance: entranceNumber(e.Entrance), Floor: e.Floor, Count: e.Count})
	}
	return r
}

type entranceDTO struct {
	ID        int64  `json:"id"`
	HouseID   int64  `json:"houseId"`
	HouseName string `json:"houseName,omitempty"`
	Number    int    `json:"number"`
	Name      string `json:"name"`
	Premises  int    `json:"premises"`
}

func toEntrances(es []domain.Entrance, n *namer) []entranceDTO {
	out := make([]entranceDTO, 0, len(es))
	for _, e := range es {
		d := entranceDTO{ID: e.ID, HouseID: e.HouseID, Number: e.Number, Name: e.Name, Premises: e.Premises}
		if n != nil {
			d.HouseName = n.houses[e.HouseID].Name
		}
		out = append(out, d)
	}
	return out
}

// premiseHitDTO is what the registration search shows: no occupancy, ever.
type premiseHitDTO struct {
	ID             int64              `json:"id"`
	HouseID        *int64             `json:"houseId"`
	HouseName      string             `json:"houseName"`
	EntranceNumber *int               `json:"entranceNumber"`
	EntranceName   string             `json:"entranceName"`
	Number         string             `json:"number"`
	Type           domain.PremiseType `json:"type"`
}

func premiseHits(hs []domain.PremiseHit) []premiseHitDTO {
	out := make([]premiseHitDTO, 0, len(hs))
	for _, x := range hs {
		out = append(out, premiseHitDTO{x.Premise.ID, houseRef(x.Premise.HouseID), x.HouseName, entranceRef(x.Premise.EntranceNumber),
			x.Premise.EntranceName, x.Premise.Number, x.Premise.Type})
	}
	return out
}

// houseStock returns one house's rules and premises ({house} = an id or "common").
func (h handlerCtx) houseStock(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.PathValue("house") != "common" {
		var err error
		if id, err = pathID(r, "house"); err != nil {
			h.fail(w, err)
			return
		}
	}
	v, err := h.api.Stock.HouseStock(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	var house *houseDTO
	if v.House != nil {
		d := toHouse(*v.House)
		house = &d
	}
	WriteJSON(w, http.StatusOK, map[string]any{"house": house, "rules": toRules(v.Rules), "premises": n.premiseList(v.Premises),
		"entrances": toEntrances(v.Entrances, nil)})
}

func (h handlerCtx) applyRules(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Rules  []ruleDTO `json:"rules"`
		DryRun bool      `json:"dryRun"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	rules := make([]domain.PremiseRule, 0, len(in.Rules))
	for _, x := range in.Rules {
		rules = append(rules, x.rule())
	}
	plan, err := h.api.Stock.Apply(r.Context(), id, rules, in.DryRun, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	type change struct {
		Before premiseDTO `json:"before"`
		After  premiseDTO `json:"after"`
	}
	type kept struct {
		Premise premiseDTO `json:"premise"`
		Reason  string     `json:"reason"`
	}
	updates := make([]change, 0, len(plan.Update))
	for _, c := range plan.Update {
		updates = append(updates, change{n.premise(c.Before), n.premise(c.After)})
	}
	keeps := make([]kept, 0, len(plan.Kept))
	for _, k := range plan.Kept {
		keeps = append(keeps, kept{n.premise(k.Premise), k.Reason})
	}
	newEntrances := plan.NewEntrances
	if newEntrances == nil {
		newEntrances = []int{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"dryRun": in.DryRun, "create": n.premiseList(plan.Create), "update": updates,
		"remove": n.premiseList(plan.Remove), "kept": keeps, "newEntrances": newEntrances})
}

func (h handlerCtx) listPremises(w http.ResponseWriter, r *http.Request) {
	q, v := r.URL.Query(), validationFields{}
	f := domain.PremiseFilter{Query: q.Get("q")}
	f.Limit, f.Offset = page(r)
	switch raw := q.Get("house"); raw {
	case "":
	case "common":
		f.HouseID = new(int64)
	default:
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			f.HouseID = &id
		} else {
			v["house"] = "invalid"
		}
	}
	if raw := q.Get("floor"); raw != "" {
		if fl, err := strconv.Atoi(raw); err == nil {
			f.Floor = &fl
		} else {
			v["floor"] = "invalid"
		}
	}
	switch raw := q.Get("entrance"); raw {
	case "":
	case "none":
		f.EntranceID = new(int64)
	default:
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			f.EntranceID = &id
		} else {
			v["entrance"] = "invalid"
		}
	}
	if raw := q.Get("type"); raw != "" {
		t := domain.PremiseType(raw)
		if t.Valid() {
			f.Type = &t
		} else {
			v["type"] = "invalid"
		}
	}
	f.Occupied = queryBool(r, "occupied", v)
	switch q.Get("area") {
	case "":
	case "known":
		f.HasArea = new(bool)
		*f.HasArea = true
	case "missing":
		f.HasArea = new(bool)
	default:
		v["area"] = "invalid"
	}
	if raw := q.Get("ownership"); raw != "" {
		st := domain.OwnershipState(raw)
		if st.Valid() && h.api.Property != nil {
			f.Ownership, f.OwnershipDay = &st, h.api.Property.Today()
		} else {
			v["ownership"] = "invalid"
		}
	}
	if err := v.err(); err != nil {
		h.fail(w, err)
		return
	}
	ps, total, err := h.api.Stock.List(r.Context(), f)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": n.premiseList(ps), "total": total})
}

// premiseIn is a premise's fields; a missing one stays, null clears floor, areas and rooms.
type premiseIn struct {
	HouseID    *int64              `json:"houseId"`
	Floor      json.RawMessage     `json:"floor"`
	EntranceID json.RawMessage     `json:"entranceId"`
	Number     *string             `json:"number"`
	Type       *domain.PremiseType `json:"type"`
	Notes      *string             `json:"notes"`
	AreaTotal  json.RawMessage     `json:"areaTotal"`
	AreaLiving json.RawMessage     `json:"areaLiving"`
	Rooms      json.RawMessage     `json:"rooms"`
}

// nullable reads an optional integer field: absent (nil, false), null (nil,
// true) or a whole number; anything else is reported on the field.
func nullable[T int | int64](raw json.RawMessage, field string, v validationFields) (*T, bool) {
	switch string(raw) {
	case "":
		return nil, false
	case "null":
		return nil, true
	}
	var n T
	if err := json.Unmarshal(raw, &n); err != nil {
		v[field] = "invalid"
		return nil, false
	}
	return &n, false
}

func (in premiseIn) input() (domain.PremiseInput, error) {
	out := domain.PremiseInput{HouseID: in.HouseID, Number: in.Number, Type: in.Type, Notes: in.Notes}
	v := validationFields{}
	out.Floor, out.ClearFloor = nullable[int](in.Floor, "floor", v)
	out.EntranceID, out.ClearEntrance = nullable[int64](in.EntranceID, "entranceId", v)
	out.AreaTotal, out.ClearAreaTotal = nullable[int64](in.AreaTotal, "areaTotal", v)
	out.AreaLiving, out.ClearAreaLiving = nullable[int64](in.AreaLiving, "areaLiving", v)
	out.Rooms, out.ClearRooms = nullable[int](in.Rooms, "rooms", v)
	return out, v.err()
}

func (h handlerCtx) writePremise(w http.ResponseWriter, r *http.Request, id int64, status int) {
	p, residents, err := h.api.Stock.Premise(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	// Who lives there (names, phones, roles, status) is the people list's: without people.view the card has the
	// premise only, with an empty residents list (the panel reads it as an array).
	if viewer, _ := CurrentUser(r); !viewer.Can(domain.PermPeopleView) {
		residents = nil
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		User      userDTO      `json:"user"`
		Residency residencyDTO `json:"residency"`
	}
	out := make([]item, 0, len(residents))
	for _, pr := range residents {
		u, err := h.adminUser(r.Context(), n, pr.User)
		if err != nil {
			h.fail(w, err)
			return
		}
		out = append(out, item{u, n.residencies([]domain.Residency{pr.Residency})[0]})
	}
	WriteJSON(w, status, map[string]any{"premise": n.premise(p), "residents": out})
}

func (h handlerCtx) getPremise(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePremise(w, r, id, http.StatusOK)
}

func (h handlerCtx) createPremise(w http.ResponseWriter, r *http.Request) {
	var in premiseIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	pi, err := in.input()
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Stock.CreatePremise(r.Context(), pi, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePremise(w, r, p.ID, http.StatusCreated)
}

func (h handlerCtx) patchPremise(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in premiseIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	pi, err := in.input()
	if err != nil {
		h.fail(w, err)
		return
	}
	pi.HouseID = nil // a premise stays in its house
	if _, err := h.api.Stock.UpdatePremise(r.Context(), id, pi, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writePremise(w, r, id, http.StatusOK)
}

func (h handlerCtx) deletePremise(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Stock.DeletePremise(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type areaDTO struct {
	HouseID            *int64 `json:"houseId,omitempty"`
	HouseName          string `json:"houseName,omitempty"`
	Premises           int    `json:"premises"`
	WithArea           int    `json:"withArea"`
	AreaTotal          int64  `json:"areaTotal"`
	AreaLiving         int64  `json:"areaLiving"`
	Apartments         int    `json:"apartments"`
	ApartmentsWithArea int    `json:"apartmentsWithArea"`
	ApartmentAverage   int64  `json:"apartmentAverage"`
}

func toArea(a domain.AreaStats) areaDTO {
	return areaDTO{Premises: a.Premises, WithArea: a.WithArea, AreaTotal: a.Total, AreaLiving: a.Living, Apartments: a.Apartments,
		ApartmentsWithArea: a.ApartmentsWithArea, ApartmentAverage: a.ApartmentAverage()}
}

// stockAreas returns area statistics per house and in total (areas in hundredths of m²).
func (h handlerCtx) stockAreas(w http.ResponseWriter, r *http.Request) {
	houses, total, err := h.api.Stock.Areas(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	type row struct {
		HouseID   *int64 `json:"houseId"`
		HouseName string `json:"houseName"`
		areaDTO
	}
	out := make([]row, 0, len(houses))
	for _, x := range houses {
		out = append(out, row{houseRef(x.HouseID), x.HouseName, toArea(x.AreaStats)})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"houses": out, "total": toArea(total)})
}

// exportPremises downloads the stock (or one house's premises: ?house=<id>|common)
// as a CSV file in ?lang (uk: semicolons and a decimal comma).
func (h handlerCtx) exportPremises(w http.ResponseWriter, r *http.Request) {
	var house *int64
	switch raw := r.URL.Query().Get("house"); raw {
	case "":
	case "common":
		house = new(int64)
	default:
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"house": "invalid"}})
			return
		}
		house = &id
	}
	var buf bytes.Buffer
	if err := h.api.Stock.Export(r.Context(), &buf, r.URL.Query().Get("lang"), house); err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="premises.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

type importLineDTO struct {
	Line      int                  `json:"line"`
	HouseID   *int64               `json:"houseId"`
	HouseName string               `json:"houseName"`
	Number    string               `json:"number"`
	Outcome   domain.ImportOutcome `json:"outcome"`
	Errors    map[string]string    `json:"errors"`
	Before    *premiseDTO          `json:"before"`
	After     premiseDTO           `json:"after"`
	Changed   []string             `json:"changed"`
}

// importPremises reads a CSV file (multipart field "file"): ?dryRun=true only
// plans; otherwise the valid lines are written in one go.
func (h handlerCtx) importPremises(w http.ResponseWriter, r *http.Request) {
	dryRun := r.URL.Query().Get("dryRun") == "true"
	data, ok := h.readUpload(w, r, "file")
	if !ok {
		return
	}
	res, err := h.api.Stock.Import(r.Context(), data, dryRun, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	lines := make([]importLineDTO, 0, len(res.Lines))
	for _, l := range res.Lines {
		d := importLineDTO{Line: l.Line, HouseID: houseRef(l.HouseID), HouseName: l.HouseName, Number: l.Number, Outcome: l.Outcome,
			Errors: l.Errors, After: n.premise(l.After), Changed: l.Changed}
		if l.Errors["house"] != "" {
			d.HouseID = nil
		}
		if d.Changed == nil {
			d.Changed = []string{}
		}
		if l.Before != nil {
			b := n.premise(*l.Before)
			d.Before = &b
		}
		lines = append(lines, d)
	}
	type newEntrance struct {
		HouseID   int64  `json:"houseId"`
		HouseName string `json:"houseName"`
		Number    int    `json:"number"`
	}
	entrances := make([]newEntrance, 0, len(res.NewEntrances))
	for _, x := range res.NewEntrances {
		entrances = append(entrances, newEntrance{x.HouseID, n.houses[x.HouseID].Name, x.Number})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"dryRun": res.DryRun, "created": res.Created, "updated": res.Updated,
		"unchanged": res.Unchanged, "skipped": res.Skipped, "lines": lines, "newEntrances": entrances})
}

// listEntrances returns every entrance of every house, for filters and polls.
func (h handlerCtx) listEntrances(w http.ResponseWriter, r *http.Request) {
	es, err := h.api.Stock.Entrances(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toEntrances(es, n))
}

func (h handlerCtx) renameEntrance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	e, err := h.api.Stock.RenameEntrance(r.Context(), id, in.Name, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toEntrances([]domain.Entrance{e}, nil)[0])
}

func (h handlerCtx) deleteEntrance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Stock.DeleteEntrance(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
