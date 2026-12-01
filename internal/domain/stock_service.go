package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The housing stock's audit actions.
const (
	ActPremiseCreated       = "premise.created"
	ActPremiseUpdated       = "premise.updated"
	ActPremiseDeleted       = "premise.deleted"
	ActPremisesRulesApplied = "premises.rules_applied"
)

// PremiseTarget is the audit target of a premise.
func PremiseTarget(id int64) string { return "premise:" + strconv.FormatInt(id, 10) }

// StockOwner is the data owner of the housing stock's own items. The stock is
// core, not a module: it cannot be turned off.
const StockOwner = "core:premises"

// PremisesStatsKey is the public data item with premise counts by type.
const PremisesStatsKey = "premises.stats"

const premisesStatsDescription = "Premises by type per house and in total (counts only). Kept by the housing stock."

var premisesStatsColumns = []DataColumn{
	{Name: "scope", Label: "Row", Type: DataText}, // house, community or total
	{Name: "house", Label: "House", Type: DataText},
	{Name: "apartment", Label: "Apartments", Type: DataNumber},
	{Name: "nonresidential", Label: "Non-residential", Type: DataNumber},
	{Name: "technical", Label: "Technical", Type: DataNumber},
	{Name: "parking", Label: "Parking places", Type: DataNumber},
	{Name: "storage", Label: "Storage rooms", Type: DataNumber},
	{Name: "total", Label: "Total", Type: DataNumber},
}

// StockService keeps the housing stock: premises, the rules that make them,
// and the public counts.
type StockService struct {
	R    Repos
	Now  Clock
	Data *DataService
}

// StockView is one house's stock for the floor grid (House nil = community premises).
type StockView struct {
	House    *House
	Rules    []PremiseRule
	Premises []Premise
}

// PremiseInput is a premise's fields; nil ones stay as they are. HouseID nil
// or 0 makes a community premise (on create only).
type PremiseInput struct {
	HouseID *int64
	Floor   *int
	// ClearFloor sets the floor to none.
	ClearFloor bool
	Number     *string
	Type       *PremiseType
	Notes      *string
}

// PremiseHit is a premise found by the registration search.
type PremiseHit struct {
	Premise   Premise
	HouseName string
}

func (s *StockService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

// Ensure creates the public counts item when missing and fills it.
func (s *StockService) Ensure(ctx context.Context) error {
	if s.Data == nil {
		return nil
	}
	if _, err := s.Data.EnsureOwnedTable(ctx, StockOwner, PremisesStatsKey, premisesStatsDescription,
		slices.Clone(premisesStatsColumns), VisPublic); err != nil {
		return err
	}
	return s.Refresh(ctx)
}

// Refresh rewrites the public counts: one row per active house, one for the
// community premises when there are any, and the total.
func (s *StockService) Refresh(ctx context.Context) error {
	if s.Data == nil {
		return nil
	}
	houses, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return err
	}
	counts, err := s.R.Premises.CountByHouse(ctx)
	if err != nil {
		return err
	}
	total := map[PremiseType]int{}
	row := func(scope, house string, c map[PremiseType]int) DataRow {
		cells := map[string]json.RawMessage{"scope": jsonString(scope), "house": jsonString(house)}
		sum := 0
		for _, t := range PremiseTypes {
			cells[string(t)] = json.RawMessage(strconv.Itoa(c[t]))
			sum += c[t]
		}
		cells["total"] = json.RawMessage(strconv.Itoa(sum))
		return DataRow{Cells: cells}
	}
	var rows []DataRow
	add := func(c map[PremiseType]int) {
		for t, n := range c {
			total[t] += n
		}
	}
	for _, h := range houses {
		rows = append(rows, row("house", h.Name, counts[h.ID]))
		add(counts[h.ID])
	}
	if len(counts[0]) > 0 {
		rows = append(rows, row("community", "", counts[0]))
		add(counts[0])
	}
	rows = append(rows, row("total", "", total))
	return s.Data.ReplaceOwnedRows(ctx, StockOwner, PremisesStatsKey, rows)
}

// HouseStock returns a house's rules and premises (houseID 0: community premises, no rules).
func (s *StockService) HouseStock(ctx context.Context, houseID int64) (StockView, error) {
	v := StockView{Rules: []PremiseRule{}}
	if houseID != 0 {
		h, err := s.R.Houses.Get(ctx, houseID)
		if err != nil {
			return v, err
		}
		v.House = &h
		if v.Rules, err = s.R.Premises.Rules(ctx, houseID); err != nil {
			return v, err
		}
	}
	var err error
	v.Premises, err = s.R.Premises.ByHouse(ctx, houseID)
	return v, err
}

// Apply compares what the rules make with the house's premises and, unless
// dryRun, saves the rules and makes the difference in one transaction with
// one audit entry. The returned plan is what was (or would be) done.
func (s *StockService) Apply(ctx context.Context, houseID int64, rules []PremiseRule, dryRun bool, a Actor) (ApplyPlan, error) {
	var plan ApplyPlan
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.Houses.Get(ctx, houseID); err != nil {
			return err
		}
		old, err := s.R.Premises.Rules(ctx, houseID)
		if err != nil {
			return err
		}
		for i := range rules {
			rules[i].HouseID = houseID
			rules[i].Prefix = strings.TrimSpace(rules[i].Prefix)
			// An id that is not one of this house's rules makes a new rule.
			if !slices.ContainsFunc(old, func(o PremiseRule) bool { return o.ID == rules[i].ID }) {
				rules[i].ID = 0
			}
		}
		skips, err := s.R.Premises.Skips(ctx, houseID)
		if err != nil {
			return err
		}
		if _, err := GenerateStock(rules, skips); err != nil {
			return err
		}
		current, err := s.R.Premises.ByHouse(ctx, houseID)
		if err != nil {
			return err
		}
		ids := make([]int64, len(current))
		for i, p := range current {
			ids[i] = p.ID
		}
		inUse, err := s.R.Premises.InUse(ctx, ids)
		if err != nil {
			return err
		}
		if dryRun {
			generated, _ := GenerateStock(rules, skips)
			plan = PlanApply(generated, current, inUse)
			return nil
		}
		saved, err := s.R.Premises.SaveRules(ctx, houseID, rules)
		if err != nil {
			return err
		}
		generated, err := GenerateStock(saved, skips)
		if err != nil {
			return err
		}
		plan = PlanApply(generated, current, inUse)
		now := s.Now()
		for _, p := range plan.Remove {
			if err := s.R.Premises.Delete(ctx, p.ID); err != nil {
				return err
			}
		}
		for i, c := range plan.Update {
			c.After.UpdatedBy, c.After.UpdatedAt = a.UserID, now
			if err := s.R.Premises.Update(ctx, &c.After); err != nil {
				return err
			}
			plan.Update[i] = c
		}
		for i := range plan.Create {
			p := &plan.Create[i]
			p.HouseID, p.CreatedBy, p.UpdatedBy, p.CreatedAt, p.UpdatedAt = houseID, a.UserID, a.UserID, now, now
			if err := s.R.Premises.Create(ctx, p); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, a, ActPremisesRulesApplied, HouseTarget(houseID), map[string]any{"rules": len(saved),
			"created": len(plan.Create), "updated": len(plan.Update), "removed": len(plan.Remove), "kept": len(plan.Kept)}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return plan, err
}

// checkPremise validates and cleans p's fields.
func (s *StockService) checkPremise(ctx context.Context, p *Premise) error {
	v := validation{}
	var problem string
	if p.Number, problem = cleanNumber(p.Number); problem != "" {
		v.add("number", problem)
	}
	if !validFloor(p.Floor) {
		v.add("floor", "out_of_range")
	}
	if !p.Type.Valid() {
		v.add("type", "invalid")
	}
	p.Notes = strings.TrimSpace(p.Notes)
	if utf8.RuneCountInString(p.Notes) > maxPremiseNotes {
		v.add("notes", "too_long")
	}
	if p.HouseID != 0 {
		if _, err := s.R.Houses.Get(ctx, p.HouseID); errors.Is(err, ErrNotFound) {
			v.add("houseId", "invalid")
		} else if err != nil {
			return err
		}
	}
	p.SortKey = PremiseSortKey(p.Number)
	return v.err()
}

func takenNumber(err error) error {
	if errors.Is(err, ErrConflict) {
		return &ValidationError{Fields: map[string]string{"number": "taken"}}
	}
	return err
}

func premiseDetails(p Premise) map[string]any {
	d := map[string]any{"number": p.Number, "type": string(p.Type), "origin": string(p.Origin)}
	if p.HouseID != 0 {
		d["houseId"] = p.HouseID
	}
	if p.Floor != nil {
		d["floor"] = *p.Floor
	}
	if p.Notes != "" {
		d["notes"] = p.Notes
	}
	return d
}

// CreatePremise adds a premise by hand.
func (s *StockService) CreatePremise(ctx context.Context, in PremiseInput, a Actor) (Premise, error) {
	now := s.Now()
	p := Premise{Origin: OriginManual, CreatedBy: a.UserID, UpdatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
	if in.HouseID != nil {
		p.HouseID = *in.HouseID
	}
	if in.Number != nil {
		p.Number = *in.Number
	}
	if in.Type != nil {
		p.Type = *in.Type
	}
	if in.Notes != nil {
		p.Notes = *in.Notes
	}
	if !in.ClearFloor {
		p.Floor = in.Floor
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.checkPremise(ctx, &p); err != nil {
			return err
		}
		if err := s.R.Premises.Create(ctx, &p); err != nil {
			return takenNumber(err)
		}
		if err := s.audit(ctx, a, ActPremiseCreated, PremiseTarget(p.ID), premiseDetails(p)); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return p, err
}

// UpdatePremise changes a premise. Changing the number, type or floor of a
// rule-made or migrated premise makes it a hand-made one that Apply leaves alone.
func (s *StockService) UpdatePremise(ctx context.Context, id int64, in PremiseInput, a Actor) (Premise, error) {
	var p Premise
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.R.Premises.Get(ctx, id)
		if err != nil {
			return err
		}
		p = old
		if in.Number != nil {
			p.Number = *in.Number
		}
		if in.Type != nil {
			p.Type = *in.Type
		}
		if in.Notes != nil {
			p.Notes = *in.Notes
		}
		switch {
		case in.ClearFloor:
			p.Floor = nil
		case in.Floor != nil:
			p.Floor = in.Floor
		}
		if err := s.checkPremise(ctx, &p); err != nil {
			return err
		}
		if p.Number != old.Number || p.Type != old.Type || !equalIntPtr(p.Floor, old.Floor) {
			p.Origin, p.RuleID = OriginManual, nil
		}
		p.UpdatedBy, p.UpdatedAt = a.UserID, s.Now()
		if err := s.R.Premises.Update(ctx, &p); err != nil {
			return takenNumber(err)
		}
		if err := s.audit(ctx, a, ActPremiseUpdated, PremiseTarget(id),
			map[string]any{"before": premiseDetails(old), "after": premiseDetails(p)}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return p, err
}

// DeletePremise removes a premise that nobody lives in and nobody voted for
// ("premise: in_use" otherwise). A rule-made premise's number is remembered so
// the next Apply does not make it again.
func (s *StockService) DeletePremise(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Premises.Get(ctx, id)
		if err != nil {
			return err
		}
		used, err := s.R.Premises.InUse(ctx, []int64{id})
		if err != nil {
			return err
		}
		if used[id] {
			return &ValidationError{Fields: map[string]string{"premise": "in_use"}}
		}
		if p.Origin == OriginRule && p.RuleID != nil {
			if err := s.R.Premises.AddSkip(ctx, *p.RuleID, p.Number); err != nil {
				return err
			}
		}
		if err := s.R.Premises.Delete(ctx, id); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActPremiseDeleted, PremiseTarget(id), premiseDetails(p)); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
}

// Premise returns a premise with the people registered in it.
func (s *StockService) Premise(ctx context.Context, id int64) (Premise, []PremiseResident, error) {
	p, err := s.R.Premises.Get(ctx, id)
	if err != nil {
		return p, nil, err
	}
	rs, err := s.R.Premises.Residents(ctx, id)
	return p, rs, err
}

// List returns a page of premises and the number of all matches.
func (s *StockService) List(ctx context.Context, f PremiseFilter) ([]Premise, int, error) {
	return s.R.Premises.List(ctx, f)
}

// Search finds premises whose number starts with q, exact matches first: at
// most limit (≤ 20) of the given types in houses that are not archived. An
// empty q finds nothing.
func (s *StockService) Search(ctx context.Context, q string, types []PremiseType, limit int) ([]PremiseHit, error) {
	q = strings.TrimSpace(q)
	if q == "" || utf8.RuneCountInString(q) > maxPremiseNumber {
		return []PremiseHit{}, nil
	}
	if limit <= 0 || limit > maxPremiseSearch {
		limit = maxPremiseSearch
	}
	ps, _, err := s.R.Premises.List(ctx, PremiseFilter{Query: q, Types: types, ActiveHouses: true, Limit: limit})
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	out := make([]PremiseHit, 0, len(ps))
	for _, p := range ps {
		if _, ok := names[p.HouseID]; !ok && p.HouseID != 0 {
			h, err := s.R.Houses.Get(ctx, p.HouseID)
			if err != nil {
				return nil, err
			}
			names[p.HouseID] = h.Name
		}
		out = append(out, PremiseHit{Premise: p, HouseName: names[p.HouseID]})
	}
	return out, nil
}

// PremisesByID returns the premises with these ids that exist.
func (s *StockService) PremisesByID(ctx context.Context, ids []int64) (map[int64]Premise, error) {
	return s.R.Premises.GetMany(ctx, ids)
}

// Counts returns premise counts by type per house (0 = community premises).
func (s *StockService) Counts(ctx context.Context) (map[int64]map[PremiseType]int, error) {
	return s.R.Premises.CountByHouse(ctx)
}

// TopFloors returns each house's highest premise floor.
func (s *StockService) TopFloors(ctx context.Context) (map[int64]int, error) {
	return s.R.Premises.MaxFloor(ctx)
}
