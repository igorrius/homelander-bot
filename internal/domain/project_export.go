package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CSV of a project (§11): contributions and expenses for the Money and Project team and admins, UTF-8 with a BOM,
// separators as the stock CSV (Ukrainian: semicolons and a decimal comma), audited.

// Project export kinds.
const (
	ExportContributions = "contributions"
	ExportExpenses      = "expenses"
)

var projectCSVHeaders = map[string]map[string][]string{
	ExportContributions: {
		"en": {"Collection", "Source", "Premise", "Amount", "Way", "Date", "State", "Recorded by", "Confirmed by", "Note", "Reason"},
		"uk": {"Збір", "Джерело", "Приміщення", "Сума", "Спосіб", "Дата", "Стан", "Записав(-ла)", "Підтвердив(-ла)", "Примітка", "Причина"},
	},
	ExportExpenses: {
		"en": {"Stage", "What", "Amount", "Date", "Files", "Recorded by", "State", "Reason", "Estimate line"},
		"uk": {"Етап", "Що", "Сума", "Дата", "Файли", "Записав(-ла)", "Стан", "Причина", "Рядок кошторису"},
	},
}

var projectCSVWords = map[string]map[string]string{
	"en": {
		"project": "The project", "premise": "Premise", "jar": "Jar", "account": "Bank account", "cash": "Cash", "other": "Other",
		"pending": "Pending", "confirmed": "Confirmed", "rejected": "Rejected", "cancelled": "Cancelled", "withdrawn": "Withdrawn",
		"live": "Counted", "deleted": "Deleted",
	},
	"uk": {
		"project": "Проєкт", "premise": "Приміщення", "jar": "Банка", "account": "Рахунок", "cash": "Готівка", "other": "Інше",
		"pending": "Очікує", "confirmed": "Підтверджено", "rejected": "Відхилено", "cancelled": "Скасовано", "withdrawn": "Відкликано",
		"live": "Враховано", "deleted": "Видалено",
	},
}

// csvMoney writes minor units with two decimals in the language's separator: 125050 → "1250.50" / "1250,50".
func csvMoney(minor int64, lang string) string {
	s := fmt.Sprintf("%d.%02d", minor/100, minor%100)
	if lang == "uk" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// ExportCSV writes a project's contributions or expenses as CSV in lang and audits it. The Money or Project tick,
// or an admin; contributions need the collection on, expenses the Expenses part.
func (s *ProjectService) ExportCSV(ctx context.Context, id int64, kind, lang string, w io.Writer, u User, a Actor) error {
	lang = csvLang(lang)
	p, _, err := s.authorize(ctx, id, u, OpMoneyView)
	if err != nil {
		return err
	}
	var rows [][]string
	switch kind {
	case ExportContributions:
		if err := moneyOn(p); err != nil {
			return err
		}
		rows, err = s.contributionRows(ctx, p, lang)
	case ExportExpenses:
		if err := expensesOn(p); err != nil {
			return err
		}
		rows, err = s.expenseRows(ctx, p, lang)
	default:
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := s.audit(ctx, a, ActProjectExported, p.ID, map[string]any{"kind": kind, "lang": lang, "rows": len(rows)}); err != nil {
		return err
	}
	cw, err := NewCSV(w, lang)
	if err != nil {
		return err
	}
	if err := cw.Write(projectCSVHeaders[kind][lang]); err != nil {
		return err
	}
	for _, r := range rows {
		for i := range r {
			r[i] = cell(r[i]) // notes, names and reasons are typed by people
		}
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// csvNames names users once each.
type csvNames map[int64]string

func (n csvNames) of(ctx context.Context, r Repos, id *int64) string {
	if id == nil {
		return ""
	}
	if name, ok := n[*id]; ok {
		return name
	}
	name := ""
	if u, err := r.Users.Get(ctx, *id); err == nil {
		name = strings.TrimSpace(u.FirstName + " " + u.LastName)
	}
	n[*id] = name
	return name
}

func stageNames(stages []ProjectStage, project string) map[int64]string {
	out := map[int64]string{}
	for _, st := range stages {
		out[st.ID] = st.Title
		if st.Hidden {
			out[st.ID] = project
		}
	}
	return out
}

func (s *ProjectService) contributionRows(ctx context.Context, p Project, lang string) ([][]string, error) {
	words := projectCSVWords[lang]
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	list, _, err := s.R.Contributions.List(ctx, ContributionFilter{ProjectID: p.ID, OldestFirst: true,
		States: []ContributionState{ContribPending, ContribConfirmed, ContribRejected, ContribCancelled}})
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, c := range list {
		if c.PremiseID != nil {
			ids = append(ids, *c.PremiseID)
		}
	}
	premises, err := s.R.Premises.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	houses := map[int64]string{}
	premiseText := func(id int64) (string, error) {
		pm, ok := premises[id]
		if !ok {
			return "", nil
		}
		h, ok := houses[pm.HouseID]
		if !ok {
			var err error
			if h, err = houseName(ctx, s.R, s.I18n, lang, pm.HouseID); err != nil && !errors.Is(err, ErrNotFound) {
				return "", err
			}
			houses[pm.HouseID] = h
		}
		label := PremiseLabel(s.I18n, lang, pm.Type, pm.Number)
		if h == "" {
			return label, nil
		}
		return h + " · " + label, nil
	}
	names, titles := csvNames{}, stageNames(stages, words["project"])
	rows := make([][]string, 0, len(list))
	for _, c := range list {
		source, premise := c.OtherName, ""
		if c.PremiseID != nil {
			source = words["premise"]
			if premise, err = premiseText(*c.PremiseID); err != nil {
				return nil, err
			}
		}
		rows = append(rows, []string{titles[c.StageID], source, premise, csvMoney(c.Amount, lang), words[string(c.Way)], c.Day,
			words[string(c.State)], names.of(ctx, s.R, c.CreatedBy), names.of(ctx, s.R, c.ConfirmedBy), c.Note, c.Reason})
	}
	return rows, nil
}

func (s *ProjectService) expenseRows(ctx context.Context, p Project, lang string) ([][]string, error) {
	words := projectCSVWords[lang]
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	list, err := s.R.Expenses.List(ctx, p.ID, true)
	if err != nil {
		return nil, err
	}
	byExpense, _, err := s.projectFiles(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	lines := map[int64]string{}
	if p.EstimateOn {
		est, err := s.R.Estimates.List(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range est {
			lines[l.ID] = l.What
		}
	}
	names, titles := csvNames{}, stageNames(stages, words["project"])
	rows := make([][]string, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- { // oldest first, like a ledger
		e := list[i]
		files := []string{}
		for _, f := range byExpense[e.ID] {
			files = append(files, f.FileName)
		}
		line := ""
		if e.LineID != nil {
			line = lines[*e.LineID]
		}
		rows = append(rows, []string{titles[e.StageID], e.What, csvMoney(e.Amount, lang), e.Day, strings.Join(files, ", "),
			names.of(ctx, s.R, e.CreatedBy), words[string(e.State)], e.Reason, line})
	}
	return rows, nil
}
