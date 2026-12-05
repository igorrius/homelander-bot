package domain

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"
)

// PenaltyStatsKey is the module's data table of monthly penalty counts.
const PenaltyStatsKey = "penalties.stats"

const penaltyStatsDescription = "Penalties that took effect, per month (UTC), kind and cited rule: the rules page's " +
	"slug and the item number, empty when none was cited. No people. Penalties annulled on appeal are not counted. " +
	"Kept by the penalties module; the last 24 months."

var penaltyStatsColumns = []DataColumn{
	{Name: "month", Label: "Month", Type: DataText},
	{Name: "kind", Label: "Kind", Type: DataText},
	{Name: "rules", Label: "Rules page", Type: DataText},
	{Name: "rule", Label: "Rule", Type: DataText},
	{Name: "count", Label: "Count", Type: DataNumber},
}

const penaltyStatsMonths = 24

// penaltyStatsCap is the most rows the table keeps (the data table limit).
var penaltyStatsCap = maxDataRows

// TookEffect reports whether a penalty did something to the person: it is
// not a /ban still waiting for the admin, and in some chat it was not
// cancelled or refused by the messenger.
func TookEffect(p Penalty, rows []PenaltyChat) bool {
	if p.ConfirmBy != nil {
		return false
	}
	return slices.ContainsFunc(rows, func(r PenaltyChat) bool {
		switch r.State {
		case PenaltyActive, PenaltyExpired, PenaltyLifted, PenaltyLiftedInTelegram, PenaltyReplaced, PenaltyDone:
			return true
		}
		return false
	})
}

// Counted reports whether a penalty counts in the history numbers: it took
// effect and was not annulled on appeal.
func Counted(p Penalty, rows []PenaltyChat) bool { return p.AnnulledAt == nil && TookEffect(p, rows) }

// ensureStats creates penalties.stats when it is missing and fills it.
func (s *PenaltyService) ensureStats(ctx context.Context) error {
	if s.Data == nil {
		return nil
	}
	if _, err := s.Data.EnsureOwnedTable(ctx, PenaltiesCode, PenaltyStatsKey, penaltyStatsDescription,
		slices.Clone(penaltyStatsColumns), VisAdmins); err != nil {
		return err
	}
	return s.RefreshStats(ctx)
}

type statsKey struct{ month, kind, rules, rule string }

// RefreshStats rewrites penalties.stats from the penalties; a no-op without
// a data service or while the table does not exist.
func (s *PenaltyService) RefreshStats(ctx context.Context) error {
	if s.Data == nil {
		return nil
	}
	now := s.Now().UTC()
	from := time.Date(now.Year(), now.Month()-penaltyStatsMonths+1, 1, 0, 0, 0, 0, time.UTC)
	ps, _, err := s.R.Penalties.List(ctx, PenaltyFilter{CreatedFrom: from})
	if err != nil {
		return err
	}
	counts := map[statsKey]int{}
	slugs := map[int64]string{}
	for _, p := range ps {
		rows, err := s.R.Penalties.Chats(ctx, p.ID)
		if err != nil {
			return err
		}
		if !Counted(p, rows) {
			continue
		}
		k := statsKey{month: p.CreatedAt.UTC().Format("2006-01"), kind: string(p.Kind)}
		anchors := []string{""}
		if p.RulesPageID != nil {
			slug, ok := slugs[*p.RulesPageID]
			if !ok {
				pg, err := s.R.SimplePages.GetPage(ctx, *p.RulesPageID)
				if err != nil && !errors.Is(err, ErrNotFound) {
					return err
				}
				slug, slugs[*p.RulesPageID] = pg.Slug, pg.Slug
			}
			k.rules = slug
			if a := p.RuleAnchors(); len(a) > 0 {
				anchors = a
			}
		}
		// A penalty citing several items counts once under each of them.
		for _, a := range anchors {
			k.rule = a
			counts[k]++
		}
	}
	keys := make([]statsKey, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b statsKey) int {
		return cmp.Or(cmp.Compare(b.month, a.month), cmp.Compare(a.kind, b.kind), cmp.Compare(a.rules, b.rules),
			cmp.Compare(a.rule, b.rule))
	})
	// Over the cap, whole months go, the oldest first.
	for len(keys) > penaltyStatsCap {
		last := keys[len(keys)-1].month
		keys = slices.DeleteFunc(keys, func(k statsKey) bool { return k.month == last })
	}
	rows := make([]DataRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, DataRow{Cells: map[string]json.RawMessage{
			"month": jsonString(k.month), "kind": jsonString(k.kind), "rules": jsonString(k.rules),
			"rule": jsonString(k.rule), "count": json.RawMessage(strconv.Itoa(counts[k])),
		}})
	}
	err = s.Data.ReplaceOwnedRows(ctx, PenaltiesCode, PenaltyStatsKey, rows)
	if errors.Is(err, ErrNotFound) {
		return nil // the module was never on with a data service; Ensure creates it
	}
	return err
}
