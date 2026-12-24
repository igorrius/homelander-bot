package domain_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (e *expEnv) estimateOn() {
	e.t.Helper()
	on := true
	_, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{EstimateOn: &on}, e.admin, act(e.admin))
	e.must(err)
}

func (e *expEnv) line(what string, qty, price int64) domain.EstimateLine {
	e.t.Helper()
	ls, err := e.svc.SaveEstimate(ctx, e.pr.ID, []domain.EstimateLineInput{{What: what, Qty: qty, Unit: "pcs", Price: price}}, nil, e.money, act(e.money))
	e.must(err)
	return ls[0]
}

func estField(err error, name string) string {
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		return ""
	}
	return ve.Fields[name]
}

func TestEstimatePermissions(t *testing.T) {
	e := newExpEnv(t)
	in := []domain.EstimateLineInput{{What: "Battery", Qty: 1000, Price: 900000}}
	if _, err := e.svc.SaveEstimate(ctx, e.pr.ID, in, nil, e.admin, act(e.admin)); !errors.Is(err, domain.ErrEstimateOff) {
		t.Fatalf("estimate off: %v", err)
	}
	e.estimateOn()
	for _, u := range []domain.User{e.money, e.lead, e.admin} {
		if _, err := e.svc.SaveEstimate(ctx, e.pr.ID, in, nil, u, act(u)); err != nil {
			t.Fatalf("%s: %v", u.FirstName, err)
		}
	}
	for _, u := range []domain.User{e.work, e.resident, e.outsider} {
		if _, err := e.svc.SaveEstimate(ctx, e.pr.ID, in, nil, u, act(u)); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s may not write the estimate: %v", u.FirstName, err)
		}
	}
	e.must(e.svc.AddEstimateFiles(ctx, e.pr.ID, []domain.UploadFile{receipt}, e.money, act(e.money)))
	if _, err := e.svc.Estimate(ctx, e.pr.ID, e.resident); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("hidden from residents: %v", err)
	}
	on := true
	_, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{ShowEstimate: &on}, e.admin, act(e.admin))
	e.must(err)
	got, err := e.svc.Estimate(ctx, e.pr.ID, e.resident)
	e.must(err)
	if len(got.Lines) != 3 || got.Full || len(got.Files) != 0 {
		t.Fatalf("a resident sees the lines and no files: %+v", got)
	}
	mine, err := e.svc.Estimate(ctx, e.pr.ID, e.money)
	e.must(err)
	if len(mine.Files) != 1 || !mine.Full {
		t.Fatalf("the team sees the files: %+v", mine)
	}
	if _, err := e.svc.EstimateHistory(ctx, e.pr.ID, e.resident); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("history for a resident: %v", err)
	}
	fid := mine.Files[0].ID
	if err := e.svc.DeleteClosingFile(ctx, e.pr.ID, fid, "", e.work, act(e.work)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the Work tick may not delete a quote: %v", err)
	}
	e.must(e.svc.DeleteClosingFile(ctx, e.pr.ID, fid, "", e.money, act(e.money)))
}

func TestEstimatePlanFactAndHistory(t *testing.T) {
	e := newExpEnv(t)
	e.estimateOn()
	cable := e.line("Cable", 12500, 3333) // 12.5 × 33.33 = 416.625
	if cable.Sum() != 41663 {
		t.Fatalf("sum = %d", cable.Sum())
	}
	x, err := e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{What: "Cable", Amount: 50000, LineID: &cable.ID}, e.money, act(e.money))
	e.must(err)
	e.mustAdd(e.money, "Taxi", 7000)
	est := func() domain.ProjectEstimate {
		t.Helper()
		got, err := e.svc.Estimate(ctx, e.pr.ID, e.money)
		e.must(err)
		return got
	}
	if got := est().Lines; len(got) != 1 || got[0].Spent != 50000 {
		t.Fatalf("lines = %+v", got)
	}
	// An edit that does not name the line keeps it; 0 takes the expense out of the estimate.
	edit := domain.ExpenseInput{StageID: x.StageID, What: "Cable 3x2.5", Amount: 40000, Day: x.Day}
	x, err = e.svc.EditExpense(ctx, e.pr.ID, x.ID, edit, "typo", e.money, act(e.money))
	e.must(err)
	if x.LineID == nil || est().Lines[0].Spent != 40000 {
		t.Fatalf("line lost: %+v", x)
	}
	var none int64
	edit.LineID = &none
	x, err = e.svc.EditExpense(ctx, e.pr.ID, x.ID, edit, "not ours", e.money, act(e.money))
	e.must(err)
	if x.LineID != nil || est().Lines[0].Spent != 0 {
		t.Fatalf("still tied: %+v", x)
	}
	edit.LineID = &cable.ID
	_, err = e.svc.EditExpense(ctx, e.pr.ID, x.ID, edit, "back", e.money, act(e.money))
	e.must(err)
	var csv bytes.Buffer
	e.must(e.svc.ExportEstimateXLSX(ctx, e.pr.ID, "en", &csv, e.money, act(e.money)))
	zr, err := zip.NewReader(bytes.NewReader(csv.Bytes()), int64(csv.Len()))
	e.must(err)
	f, err := zr.Open("xl/worksheets/sheet1.xml")
	e.must(err)
	sheet, err := io.ReadAll(f)
	e.must(err)
	for _, want := range []string{"<v>12.5</v>", "<v>33.33</v>", "<v>416.63</v>", "<v>400.00</v>", "Outside the estimate", "<v>70.00</v>", "<v>470.00</v>"} {
		if !strings.Contains(string(sheet), want) {
			t.Errorf("xlsx lacks %s: %s", want, sheet)
		}
	}
	// A deleted line's expense counts as outside the estimate; the line stays in the history.
	_, err = e.svc.SaveEstimate(ctx, e.pr.ID, nil, []int64{cable.ID}, e.money, act(e.money))
	e.must(err)
	if got := est().Lines; len(got) != 0 {
		t.Fatalf("lines = %+v", got)
	}
	evs, err := e.svc.EstimateHistory(ctx, e.pr.ID, e.money)
	e.must(err)
	if len(evs) != 2 || evs[0].Action != "deleted" || evs[1].Snapshot.Qty != 12500 {
		t.Fatalf("history = %+v", evs)
	}
	if n := len(e.audits(domain.ActEstimateLineDeleted)); n != 1 {
		t.Fatalf("audits = %d", n)
	}
	// A deleted line takes no new expenses.
	if _, err := e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{What: "Late", Amount: 100, LineID: &cable.ID}, e.money, act(e.money)); estField(err, "estimateLineId") != "invalid" {
		t.Fatalf("deleted line: %v", err)
	}
}

func TestEstimateValidation(t *testing.T) {
	e := newExpEnv(t)
	e.estimateOn()
	save := func(remove []int64, in ...domain.EstimateLineInput) error {
		_, err := e.svc.SaveEstimate(ctx, e.pr.ID, in, remove, e.money, act(e.money))
		return err
	}
	if err := save(nil, domain.EstimateLineInput{Price: -1}); estField(err, "what") != "required" || estField(err, "qty") != "required" {
		t.Fatalf("empty: %v", err)
	}
	if err := save(nil, domain.EstimateLineInput{What: "A", Qty: 1000}, domain.EstimateLineInput{What: "B", Qty: 1_000_000_000, Price: 1 << 62}); estField(err, "lines.1.price") != "out_of_range" {
		t.Fatalf("huge: %v", err)
	}
	if err := save(nil, domain.EstimateLineInput{What: "A", Qty: 1000, StageID: 999}); estField(err, "stageId") != "invalid" {
		t.Fatalf("stage: %v", err)
	}
	if err := save(nil, domain.EstimateLineInput{ID: 999, What: "A", Qty: 1000}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown line: %v", err)
	}
	big := domain.EstimateLineInput{What: "A", Qty: 1000, Price: 1_000_000_000_000}
	if err := save(nil, big, big); estField(err, "lines") != "total_too_large" {
		t.Fatalf("total: %v", err)
	}
	got, err := e.svc.Estimate(ctx, e.pr.ID, e.money)
	e.must(err)
	if len(got.Lines) != 0 {
		t.Fatalf("a refused save left lines: %+v", got.Lines)
	}
}

// TestEstimateTarget: a target that follows the estimate is always its total; switched off, or with the estimate
// switched off, it stays the same number as the stage's own.
func TestEstimateTarget(t *testing.T) {
	e := newExpEnv(t)
	e.estimateOn()
	yes, no := true, false
	follow := func(on *bool) {
		t.Helper()
		_, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{Collection: &domain.StageInput{TargetFromEstimate: on}}, e.admin, act(e.admin))
		e.must(err)
	}
	target := func() int64 {
		t.Helper()
		st := e.view(e.admin).Stages[0]
		if st.Target == nil {
			return -1
		}
		return *st.Target
	}
	follow(&yes)
	if target() != -1 {
		t.Fatalf("an empty estimate gives no target: %d", target())
	}
	e.line("Battery", 2000, 45050)
	l := e.line("Cable", 1500, 333)
	if want := 90100 + l.Sum(); target() != want {
		t.Fatalf("target = %d, want %d", target(), want)
	}
	// A typed target is ignored while it follows.
	typed := int64(5)
	_, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{Collection: &domain.StageInput{Target: &typed}}, e.admin, act(e.admin))
	e.must(err)
	if target() != 90100+l.Sum() {
		t.Fatalf("typed over: %d", target())
	}
	follow(&no)
	e.line("More", 1000, 100)
	if target() != 90100+l.Sum() {
		t.Fatalf("own target = %d", target())
	}
	follow(&yes)
	_, err = e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{EstimateOn: &no}, e.admin, act(e.admin))
	e.must(err)
	if st := e.view(e.admin).Stages[0]; st.TargetFromEstimate || target() != 90200+l.Sum() {
		t.Fatalf("after switching off: %+v", st)
	}
	_, err = e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{Collection: &domain.StageInput{TargetFromEstimate: &yes}}, e.admin, act(e.admin))
	if estField(err, "targetFromEstimate") != "estimate_off" {
		t.Fatalf("follow while off: %v", err)
	}
}

func TestEstimateStages(t *testing.T) {
	e := newExpEnv(t)
	e.estimateOn()
	l := e.line("Battery", 1000, 100)
	stage := func(title string) domain.ProjectStage {
		t.Helper()
		st, err := e.svc.AddStage(ctx, e.pr.ID, domain.StageInput{Title: &title}, e.admin, act(e.admin))
		e.must(err)
		return st
	}
	first, second := stage("One"), stage("Two")
	if l.StageID != first.ID {
		t.Fatalf("the first stage takes over the lines: %d, %d", l.StageID, first.ID)
	}
	if err := e.svc.DeleteStage(ctx, e.pr.ID, first.ID, e.admin, act(e.admin)); estField(err, "stage") == "" {
		t.Fatalf("a stage with lines was deleted: %v", err)
	}
	// A line of another stage takes no expense of this one; one with expenses does not move.
	if _, err := e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{StageID: second.ID, What: "X", Amount: 5, LineID: &l.ID}, e.money, act(e.money)); estField(err, "estimateLineId") != "invalid" {
		t.Fatalf("other stage's line: %v", err)
	}
	x, err := e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{StageID: first.ID, What: "X", Amount: 5, LineID: &l.ID}, e.money, act(e.money))
	e.must(err)
	move := []domain.EstimateLineInput{{ID: l.ID, StageID: second.ID, What: l.What, Qty: l.Qty, Price: l.Price}}
	if _, err := e.svc.SaveEstimate(ctx, e.pr.ID, move, nil, e.money, act(e.money)); estField(err, "stageId") != "line_has_expenses" {
		t.Fatalf("moved with expenses: %v", err)
	}
	// Moving the expense to another stage takes it off the line.
	x, err = e.svc.EditExpense(ctx, e.pr.ID, x.ID, domain.ExpenseInput{StageID: second.ID, What: "X", Amount: 5, Day: x.Day}, "stage", e.money, act(e.money))
	e.must(err)
	if x.LineID != nil {
		t.Fatalf("line kept across stages: %+v", x)
	}
	_, err = e.svc.SaveEstimate(ctx, e.pr.ID, move, nil, e.money, act(e.money))
	e.must(err)
}
