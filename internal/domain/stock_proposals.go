package domain

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposal kinds of the housing stock.
const (
	ProposalStockApply          = "stock.apply"
	ProposalStockPremiseDelete  = "stock.premise_delete"
	ProposalStockEntranceDelete = "stock.entrance_delete"
)

// StockApplyPayload asks to apply rules to a house.
type StockApplyPayload struct {
	HouseID int64         `json:"house_id"`
	Rules   []PremiseRule `json:"rules"`
}

// StockPremiseDeletePayload asks to delete a premise.
type StockPremiseDeletePayload struct {
	PremiseID int64 `json:"premise_id"`
}

// StockEntranceDeletePayload asks to delete an entrance.
type StockEntranceDeletePayload struct {
	EntranceID int64 `json:"entrance_id"`
}

// StockPlanSummary is an Apply plan in short: numbers as ranges ("470–607").
type StockPlanSummary struct {
	Create       []string       `json:"create"`
	Update       []string       `json:"update"`
	Remove       []string       `json:"remove"`
	Kept         []string       `json:"kept"`
	CreateCount  int            `json:"createCount"`
	UpdateCount  int            `json:"updateCount"`
	RemoveCount  int            `json:"removeCount"`
	KeptCount    int            `json:"keptCount"`
	NewEntrances []int          `json:"newEntrances"`
	ByType       map[string]int `json:"byType"`
	// ByEntrance is the numbers each entrance gets ("0" = none), as ranges.
	ByEntrance map[string][]string `json:"byEntrance"`
}

// StockApplyPreview is what a stock.apply proposal would do.
type StockApplyPreview struct {
	HouseID int64  `json:"houseId"`
	House   string `json:"house"`
	Rules   int    `json:"rules"`
	StockPlanSummary
}

// StockDeletePreview is what deleting a premise or an entrance would remove.
type StockDeletePreview struct {
	HouseID  int64  `json:"houseId"`
	House    string `json:"house"`
	Premise  string `json:"premise,omitempty"`
	Type     string `json:"type,omitempty"`
	Floor    *int   `json:"floor,omitempty"`
	Entrance int    `json:"entrance,omitempty"`
	Name     string `json:"name,omitempty"`
}

// splitNumber splits "П-12" into "П-" and 12; ok is false when the number
// does not end in digits after its prefix ("12А").
func splitNumber(n string) (string, int, bool) {
	i := strings.LastIndexFunc(n, func(r rune) bool { return !unicode.IsDigit(r) }) + 1
	if i == len(n) {
		return n, 0, false
	}
	v, err := strconv.Atoi(n[i:])
	return n[:i], v, err == nil
}

// NumberRanges compresses premise numbers into ranges in natural order:
// 470, 471, 472, П-1, П-2, 12А → "470–472", "П-1–П-2", "12А".
func NumberRanges(numbers []string) []string {
	sorted := append([]string(nil), numbers...)
	slices.SortFunc(sorted, func(a, b string) int { return strings.Compare(PremiseSortKey(a), PremiseSortKey(b)) })
	out := []string{}
	for i := 0; i < len(sorted); {
		pre, v, ok := splitNumber(sorted[i])
		j := i + 1
		for ok && j < len(sorted) {
			p2, v2, ok2 := splitNumber(sorted[j])
			if !ok2 || p2 != pre || v2 != v+(j-i) {
				break
			}
			j++
		}
		if j-i == 1 {
			out = append(out, sorted[i])
		} else {
			out = append(out, sorted[i]+"–"+sorted[j-1])
		}
		i = j
	}
	return out
}

// SummarizePlan shortens an Apply plan; byEntrance and byType describe the
// premises the house has after it.
func SummarizePlan(plan ApplyPlan, generated []Premise) StockPlanSummary {
	numbers := func(ps []Premise) []string {
		out := make([]string, len(ps))
		for i, p := range ps {
			out[i] = p.Number
		}
		return out
	}
	upd := make([]string, len(plan.Update))
	for i, c := range plan.Update {
		upd[i] = c.After.Number
	}
	kept := make([]string, len(plan.Kept))
	for i, k := range plan.Kept {
		kept[i] = k.Premise.Number
	}
	s := StockPlanSummary{Create: NumberRanges(numbers(plan.Create)), Update: NumberRanges(upd), Remove: NumberRanges(numbers(plan.Remove)),
		Kept: NumberRanges(kept), CreateCount: len(plan.Create), UpdateCount: len(plan.Update), RemoveCount: len(plan.Remove),
		KeptCount: len(plan.Kept), NewEntrances: plan.NewEntrances, ByType: map[string]int{}, ByEntrance: map[string][]string{}}
	if s.NewEntrances == nil {
		s.NewEntrances = []int{}
	}
	byEntrance := map[string][]string{}
	for _, p := range generated {
		s.ByType[string(p.Type)]++
		k := strconv.Itoa(p.EntranceNumber)
		byEntrance[k] = append(byEntrance[k], p.Number)
	}
	for k, ns := range byEntrance {
		s.ByEntrance[k] = NumberRanges(ns)
	}
	return s
}

// PlanRules runs Apply as a dry run and summarizes it with what the rules make.
func (s *StockService) PlanRules(ctx context.Context, houseID int64, rules []PremiseRule) (ApplyPlan, StockPlanSummary, error) {
	plan, err := s.Apply(ctx, houseID, rules, true, Actor{})
	if err != nil {
		return plan, StockPlanSummary{}, err
	}
	skips, err := s.R.Premises.Skips(ctx, houseID)
	if err != nil {
		return plan, StockPlanSummary{}, err
	}
	generated, err := GenerateStock(rules, skips)
	return plan, SummarizePlan(plan, generated), err
}

// StockProposalKinds are the proposals of the housing stock.
func StockProposalKinds(s *StockService, tr *i18n.Bundle) map[string]ProposalKind {
	t := func(lang, id string, data map[string]any) string {
		if tr == nil {
			return id
		}
		return tr.T(lang, id, data, nil)
	}
	houseOf := func(ctx context.Context, id int64) (string, error) {
		if id == 0 {
			return "", nil
		}
		h, err := s.R.Houses.Get(ctx, id)
		return h.Name, err
	}
	return map[string]ProposalKind{
		ProposalStockApply: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in StockApplyPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				name, err := houseOf(ctx, in.HouseID)
				if err != nil {
					return nil, "", err
				}
				_, sum, err := s.PlanRules(ctx, in.HouseID, in.Rules)
				if err != nil {
					return nil, "", err
				}
				p := StockApplyPreview{HouseID: in.HouseID, House: name, Rules: len(in.Rules), StockPlanSummary: sum}
				return p, t(lang, "proposal.summary.stock_apply", map[string]any{"house": name, "create": sum.CreateCount,
					"update": sum.UpdateCount, "remove": sum.RemoveCount}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in StockApplyPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				plan, err := s.Apply(ctx, in.HouseID, in.Rules, false, a)
				return map[string]any{"house_id": in.HouseID, "created": len(plan.Create), "updated": len(plan.Update),
					"removed": len(plan.Remove), "kept": len(plan.Kept), "new_entrances": plan.NewEntrances}, err
			},
		},
		ProposalStockPremiseDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in StockPremiseDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				p, err := s.R.Premises.Get(ctx, in.PremiseID)
				if err != nil {
					return nil, "", err
				}
				used, err := s.R.Premises.InUse(ctx, []int64{p.ID})
				if err != nil {
					return nil, "", err
				}
				if used[p.ID] {
					return nil, "", &ValidationError{Fields: map[string]string{"premise": "in_use"}}
				}
				name, err := houseOf(ctx, p.HouseID)
				if err != nil {
					return nil, "", err
				}
				return StockDeletePreview{HouseID: p.HouseID, House: name, Premise: p.Number, Type: string(p.Type), Floor: p.Floor,
						Entrance: p.EntranceNumber},
					t(lang, "proposal.summary.stock_premise_delete", map[string]any{"number": p.Number, "house": name}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in StockPremiseDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				return map[string]any{"premise_id": in.PremiseID, "deleted": true}, s.DeletePremise(ctx, in.PremiseID, a)
			},
		},
		ProposalStockEntranceDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in StockEntranceDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				e, err := s.R.Entrances.Get(ctx, in.EntranceID)
				if err != nil {
					return nil, "", err
				}
				if e.Premises > 0 {
					return nil, "", &ValidationError{Fields: map[string]string{"entrance": "in_use"}}
				}
				name, err := houseOf(ctx, e.HouseID)
				if err != nil {
					return nil, "", err
				}
				return StockDeletePreview{HouseID: e.HouseID, House: name, Entrance: e.Number, Name: e.Name},
					t(lang, "proposal.summary.stock_entrance_delete", map[string]any{"number": e.Number, "house": name}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in StockEntranceDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				return map[string]any{"entrance_id": in.EntranceID, "deleted": true}, s.DeleteEntrance(ctx, in.EntranceID, a)
			},
		},
	}
}

// MergeKinds joins the proposal kinds of several services.
func MergeKinds(sets ...map[string]ProposalKind) map[string]ProposalKind {
	out := map[string]ProposalKind{}
	for _, s := range sets {
		maps.Copy(out, s)
	}
	return out
}
