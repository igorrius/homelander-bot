package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// projectsListRows caps projects.list: the newest published projects shown on the site.
const projectsListRows = 100

var projectsColumns = []DataColumn{
	{Name: "id", Label: "ID", Type: DataNumber},
	{Name: "title", Label: "Title", Type: DataText},
	{Name: "summary", Label: "Summary", Type: DataText},
	{Name: "description", Label: "Description", Type: DataText},
	{Name: "status", Label: "Status", Type: DataText},
	{Name: "scope", Label: "Scope", Type: DataText},
	{Name: "cover", Label: "Cover", Type: DataImage},
	{Name: "planned_start", Label: "Planned start", Type: DataText},
	{Name: "planned_end", Label: "Planned end", Type: DataText},
	{Name: "actual_end", Label: "Finished on", Type: DataText},
	{Name: "currency", Label: "Currency", Type: DataText},
	{Name: "target", Label: "Target", Type: DataNumber},
	{Name: "collected", Label: "Collected", Type: DataNumber},
	{Name: "other_sources", Label: "Of which other sources", Type: DataNumber},
	{Name: "spent", Label: "Spent", Type: DataNumber},
	{Name: "contributed", Label: "Premises contributed", Type: DataNumber},
	{Name: "counted", Label: "Premises counted", Type: DataNumber},
	{Name: "stages", Label: "Stages", Type: DataText},
	{Name: "pay_ways", Label: "Ways to pay", Type: DataText},
	{Name: "page", Label: "Page", Type: DataText},
	{Name: "updated_at", Label: "Updated at", Type: DataText},
}

const projectsListDescription = "Published projects with their status, stages, money totals (in currency units) and ways to pay. " +
	"stages and pay_ways are JSON lists. No people and no premises. Kept by the projects module."

func (s *ProjectService) ensure(ctx context.Context) error {
	// Totals are public by the owner's decision (§10): the item starts public; admins may change it.
	if _, err := s.Data.EnsureOwnedTable(ctx, ProjectsOwner, ProjectsListKey, projectsListDescription, slices.Clone(projectsColumns), VisPublic); err != nil {
		return err
	}
	return s.Refresh(ctx)
}

// Amount turns minor units into currency units for the data space: 25050 → 250.5.
func amountNumber(minor int64) json.RawMessage {
	return json.RawMessage(strconv.FormatFloat(float64(minor)/100, 'f', -1, 64))
}

// ScopeText says who a project is for in words: the community, house names, or
// "house · entrance" pairs.
func (s *ProjectService) ScopeText(ctx context.Context, loc string, p Project) (string, error) {
	switch p.Scope {
	case ScopeHouses:
		names := []string{}
		for _, id := range p.HouseIDs {
			h, err := s.R.Houses.Get(ctx, id)
			if errors.Is(err, ErrNotFound) {
				continue
			} else if err != nil {
				return "", err
			}
			names = append(names, h.Name)
		}
		return strings.Join(names, ", "), nil
	case ScopeEntrances:
		names := []string{}
		for _, id := range p.EntranceIDs {
			e, err := s.R.Entrances.Get(ctx, id)
			if errors.Is(err, ErrNotFound) {
				continue
			} else if err != nil {
				return "", err
			}
			h, err := s.R.Houses.Get(ctx, e.HouseID)
			if err != nil {
				return "", err
			}
			names = append(names, h.Name+" · "+EntranceLabel(s.I18n, loc, e.Number, e.Name))
		}
		return strings.Join(names, ", "), nil
	}
	if s.I18n == nil {
		return string(ScopeCommunity), nil
	}
	return s.I18n.T(loc, "projects.scope.community", nil, nil), nil
}

// Refresh rewrites projects.list: one row per published project shown on the site, newest
// first. Only what §6 allows the public: no team, no premises, no people, no pending money.
func (s *ProjectService) Refresh(ctx context.Context) error {
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil || !on {
		return err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	yes := true
	list, _, err := s.R.Projects.List(ctx, ProjectFilter{Published: &yes})
	if err != nil {
		return err
	}
	loc := s.locale(ctx)
	rows := []DataRow{}
	for _, p := range list {
		if !p.ShowOnSite {
			continue
		}
		if len(rows) == projectsListRows {
			break
		}
		d, err := s.detail(ctx, p, ProjectAccess{})
		if err != nil {
			return err
		}
		scope, err := s.ScopeText(ctx, loc, p)
		if err != nil {
			return err
		}
		type stageRow struct {
			Title       string          `json:"title"`
			Status      ProjectStatus   `json:"status"`
			Target      json.RawMessage `json:"target"`
			Collected   json.RawMessage `json:"collected"`
			Spent       json.RawMessage `json:"spent"`
			Contributed int             `json:"contributed"`
		}
		var target int64
		hasTarget := false
		stages := []stageRow{}
		for _, st := range d.Stages {
			if st.Target != nil {
				target += *st.Target
				hasTarget = true
			}
			if st.Hidden {
				continue
			}
			sm := d.Money.Stages[st.ID]
			r := stageRow{Title: st.Title, Status: st.Status, Target: json.RawMessage("null"), Collected: amountNumber(sm.Collected),
				Spent: amountNumber(0), Contributed: sm.Contributed}
			if st.Target != nil {
				r.Target = amountNumber(*st.Target)
			}
			stages = append(stages, r)
		}
		stagesJSON, err := json.Marshal(stages)
		if err != nil {
			return err
		}
		ways := p.PayWays
		if ways == nil {
			ways = []PayWay{}
		}
		waysJSON, err := json.Marshal(ways)
		if err != nil {
			return err
		}
		page := p.SitePage
		if page == "" {
			page = "/projects/" + strconv.FormatInt(p.ID, 10)
		}
		cells := map[string]json.RawMessage{
			"id":            json.RawMessage(strconv.FormatInt(p.ID, 10)),
			"title":         jsonString(p.Title),
			"summary":       jsonString(p.Summary),
			"description":   jsonString(p.Description),
			"status":        jsonString(string(p.Status)),
			"scope":         jsonString(scope),
			"currency":      jsonString(set.Currency),
			"collected":     amountNumber(d.Money.Totals.Collected),
			"other_sources": amountNumber(d.Money.Totals.OtherSources),
			"spent":         amountNumber(0),
			"contributed":   json.RawMessage(strconv.Itoa(d.Money.Totals.Contributed)),
			"counted":       json.RawMessage(strconv.Itoa(d.Counted)),
			"stages":        jsonString(string(stagesJSON)),
			"pay_ways":      jsonString(string(waysJSON)),
			"page":          jsonString(page),
			"updated_at":    jsonString(p.UpdatedAt.UTC().Format(time.RFC3339)),
		}
		if p.CoverAssetID != nil {
			cells["cover"] = json.RawMessage(strconv.FormatInt(*p.CoverAssetID, 10))
		}
		for name, day := range map[string]string{"planned_start": p.PlannedStart, "planned_end": p.PlannedEnd, "actual_end": p.ActualEnd} {
			if day != "" {
				cells[name] = jsonString(day)
			}
		}
		if hasTarget {
			cells["target"] = amountNumber(target)
		}
		rows = append(rows, DataRow{Cells: cells})
	}
	return s.Data.ReplaceOwnedRows(ctx, ProjectsOwner, ProjectsListKey, rows)
}
