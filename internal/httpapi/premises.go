package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func registerPremises(h handlerCtx, routes map[string]http.HandlerFunc) {
	routes["GET /api/v1/admin/stock/{house}"] = h.houseStock
	routes["POST /api/v1/admin/houses/{id}/premises/apply"] = h.applyRules
	routes["GET /api/v1/admin/premises"] = h.listPremises
	routes["POST /api/v1/admin/premises"] = h.createPremise
	routes["GET /api/v1/admin/premises/{id}"] = h.getPremise
	routes["PATCH /api/v1/admin/premises/{id}"] = h.patchPremise
	routes["DELETE /api/v1/admin/premises/{id}"] = h.deletePremise
}

type premiseDTO struct {
	ID        int64                `json:"id"`
	HouseID   *int64               `json:"houseId"` // null: a community premise
	HouseName string               `json:"houseName"`
	Floor     *int                 `json:"floor"`
	Number    string               `json:"number"`
	Type      domain.PremiseType   `json:"type"`
	Notes     string               `json:"notes"`
	Origin    domain.PremiseOrigin `json:"origin"`
	RuleID    *int64               `json:"ruleId"`
	Residents int                  `json:"residents"`
	CreatedAt time.Time            `json:"createdAt"`
	UpdatedAt time.Time            `json:"updatedAt"`
}

func (n *namer) premise(p domain.Premise) premiseDTO {
	return premiseDTO{ID: p.ID, HouseID: houseRef(p.HouseID), HouseName: n.houses[p.HouseID].Name, Floor: p.Floor, Number: p.Number,
		Type: p.Type, Notes: p.Notes, Origin: p.Origin, RuleID: p.RuleID, Residents: p.Residents, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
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
}

func toRules(rs []domain.PremiseRule) []ruleDTO {
	out := make([]ruleDTO, 0, len(rs))
	for _, x := range rs {
		out = append(out, ruleDTO{x.ID, x.FloorFrom, x.FloorTo, x.PerFloor, x.Type, x.Prefix, x.Start})
	}
	return out
}

// premiseHitDTO is what the registration search shows: no occupancy, ever.
type premiseHitDTO struct {
	ID        int64              `json:"id"`
	HouseID   *int64             `json:"houseId"`
	HouseName string             `json:"houseName"`
	Number    string             `json:"number"`
	Type      domain.PremiseType `json:"type"`
}

func premiseHits(hs []domain.PremiseHit) []premiseHitDTO {
	out := make([]premiseHitDTO, 0, len(hs))
	for _, x := range hs {
		out = append(out, premiseHitDTO{x.Premise.ID, houseRef(x.Premise.HouseID), x.HouseName, x.Premise.Number, x.Premise.Type})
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
	WriteJSON(w, http.StatusOK, map[string]any{"house": house, "rules": toRules(v.Rules), "premises": n.premiseList(v.Premises)})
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
		rules = append(rules, domain.PremiseRule{ID: x.ID, FloorFrom: x.FloorFrom, FloorTo: x.FloorTo, PerFloor: x.PerFloor,
			Type: x.Type, Prefix: x.Prefix, Start: x.Start})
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
	WriteJSON(w, http.StatusOK, map[string]any{"dryRun": in.DryRun, "create": n.premiseList(plan.Create), "update": updates,
		"remove": n.premiseList(plan.Remove), "kept": keeps})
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
	if raw := q.Get("type"); raw != "" {
		t := domain.PremiseType(raw)
		if t.Valid() {
			f.Type = &t
		} else {
			v["type"] = "invalid"
		}
	}
	f.Occupied = queryBool(r, "occupied", v)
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

// premiseIn is a premise's fields; a missing one stays, "floor": null clears the floor.
type premiseIn struct {
	HouseID *int64              `json:"houseId"`
	Floor   json.RawMessage     `json:"floor"`
	Number  *string             `json:"number"`
	Type    *domain.PremiseType `json:"type"`
	Notes   *string             `json:"notes"`
}

func (in premiseIn) input() (domain.PremiseInput, error) {
	out := domain.PremiseInput{HouseID: in.HouseID, Number: in.Number, Type: in.Type, Notes: in.Notes}
	switch string(in.Floor) {
	case "":
	case "null":
		out.ClearFloor = true
	default:
		var f int
		if err := json.Unmarshal(in.Floor, &f); err != nil {
			return out, &domain.ValidationError{Fields: map[string]string{"floor": "invalid"}}
		}
		out.Floor = &f
	}
	return out, nil
}

func (h handlerCtx) writePremise(w http.ResponseWriter, r *http.Request, id int64, status int) {
	p, residents, err := h.api.Stock.Premise(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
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
