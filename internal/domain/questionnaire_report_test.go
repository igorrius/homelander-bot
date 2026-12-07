package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestQuestionnaireReport(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	q.withMessages()
	he := q.entranceHouse("E", 2, 2, 2) // entrance 1: flats 1..4; entrance 2: flats 5..8
	a := q.resident("+380501000001", he, 1, q.owner)
	b := q.resident("+380501000002", he, 5, q.owner)
	for i, n := range []int{2, 3, 6, 7} {
		q.resident("+38050100001"+string(rune('0'+i)), he, n, q.owner)
	}
	draft := q.create(func(in *domain.QuestionnaireInput) { in.HouseIDs = ptr([]int64{he.ID}) })
	if _, err := q.qs.Report(ctx, draft, domain.ReportOpen, "en"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("draft report: %v", err)
	}
	x := q.publish(func(in *domain.QuestionnaireInput) { in.HouseIDs = ptr([]int64{he.ID}) })
	_, err := q.qs.Respond(ctx, x.ID, a.ID, domain.ResponseInput{Unit: q.unit(he, 1), Submit: true, Via: "cabinet",
		Answers: map[string]domain.QAnswer{"phone": {Text: "+380501234567"}, "windows": {Choices: []string{"yes"}},
			"covered": {Choices: []string{"no"}}, "comment": {Text: "secret text"}}})
	q.must(err)
	_, err = q.qs.Respond(ctx, x.ID, b.ID, domain.ResponseInput{Unit: q.unit(he, 5),
		Answers: map[string]domain.QAnswer{"windows": {Choices: []string{"no"}}}})
	q.must(err)

	open, err := q.qs.Report(ctx, x, domain.ReportOpen, "en")
	q.must(err)
	if open.Kind != domain.ReportQuestionnaire || len(open.KPIs) != 1 || open.KPIs[0].Value.V != 1 || open.KPIs[0].Of.V != 6 {
		t.Fatalf("open kpis = %+v", open.KPIs)
	}
	if open.Bars != nil || open.Grids != nil || open.Table != nil || len(open.Donut.Parts) != 2 {
		t.Fatalf("open level shows answers or premises: %+v", open)
	}
	if open.Ranking == nil || len(open.Ranking.Rows) != 2 || open.Ranking.Rows[0].Done != 1 || open.Ranking.Rows[0].Of != 3 {
		t.Fatalf("open ranking = %+v", open.Ranking)
	}

	closed, err := q.qs.Report(ctx, x, domain.ReportClosed, "en")
	q.must(err)
	if len(closed.Grids) != 1 || closed.Grids[0].Premises() != 6 || closed.Table == nil || len(closed.Table.Rows) != 6 {
		t.Fatalf("closed grid/table = %+v / %+v", closed.Grids, closed.Table)
	}
	if len(closed.Donut.Parts) != 3 || closed.Donut.Parts[1].Value != 1 {
		t.Fatalf("closed donut = %+v", closed.Donut)
	}
	if len(closed.Bars) == 0 || closed.Bars[0].Title != "Are the windows damaged?" || closed.Bars[0].Rows[0].Value != 1 || closed.Bars[0].Rows[0].Of != 1 {
		t.Fatalf("closed bars = %+v", closed.Bars)
	}
	// A report is about premises: no texts, phones or names at any level.
	for _, r := range []domain.Report{open, closed} {
		s := strings.Join(reportTexts(r), "|")
		for _, bad := range []string{"secret text", "380501234567"} {
			if strings.Contains(s, bad) {
				t.Fatalf("%s level has %q: %s", r.Level, bad, s)
			}
		}
	}

	// Residents see the answers only once it closed with results shown.
	shown := q.publish(func(in *domain.QuestionnaireInput) { in.HouseIDs = ptr([]int64{he.ID}); in.ResultsVisible = ptr(true) })
	if r, _ := q.qs.Report(ctx, shown, domain.ReportOpen, "en"); r.Bars != nil {
		t.Fatal("answers shown while it runs")
	}
	for _, id := range []int64{x.ID, shown.ID} {
		q.must(q.qs.Close(ctx, id, q.a))
	}
	x, err = q.qs.Get(ctx, x.ID)
	q.must(err)
	if r, _ := q.qs.Report(ctx, x, domain.ReportOpen, "en"); r.Bars != nil {
		t.Fatal("answers shown without results on")
	}
	shown, err = q.qs.Get(ctx, shown.ID)
	q.must(err)
	if r, _ := q.qs.Report(ctx, shown, domain.ReportOpen, "en"); r.Bars == nil {
		t.Fatal("answers hidden from residents with results on")
	}
}

// reportTexts are every text of a report.
func reportTexts(r domain.Report) []string {
	out := []string{r.Title, r.Subtitle}
	out = append(out, r.Notes...)
	for _, b := range r.Bars {
		out = append(out, b.Title)
		for _, x := range b.Rows {
			out = append(out, x.Label, x.Note, x.Text)
		}
	}
	if r.Ranking != nil {
		for _, x := range r.Ranking.Rows {
			out = append(out, x.Section)
		}
	}
	if r.Table != nil {
		for _, row := range r.Table.Rows {
			for _, c := range row {
				out = append(out, c.Text)
			}
		}
	}
	return out
}
