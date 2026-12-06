package domain_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

// expEnv is moneyEnv with expenses on and a file store.
type expEnv struct {
	*moneyEnv
	store *docstore.Dir
}

func newExpEnv(t *testing.T) *expEnv {
	t.Helper()
	m := newMoneyEnv(t)
	e := &expEnv{moneyEnv: m, store: docstore.New(t.TempDir())}
	m.svc.Store = e.store
	on := true
	if _, err := m.svc.Update(ctx, m.pr.ID, domain.ProjectInput{ExpensesOn: &on}, m.admin, act(m.admin)); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *expEnv) add(u domain.User, what string, amount int64, files ...domain.UploadFile) (domain.Expense, error) {
	return e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{What: what, Amount: amount, Files: files}, u, act(u))
}

func (e *expEnv) mustAdd(u domain.User, what string, amount int64, files ...domain.UploadFile) domain.Expense {
	e.t.Helper()
	x, err := e.add(u, what, amount, files...)
	e.must(err)
	return x
}

func (e *expEnv) setShow(on bool) {
	e.t.Helper()
	if _, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{ShowExpenses: &on}, e.admin, act(e.admin)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *expEnv) audits(action string) []domain.AuditEntry {
	e.t.Helper()
	list, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Limit: 500})
	e.must(err)
	out := []domain.AuditEntry{}
	for _, a := range list {
		if a.Action == action {
			out = append(out, a)
		}
	}
	return out
}

var receipt = domain.UploadFile{Name: "receipt.pdf", Data: pdfBytes}
var photo = domain.UploadFile{Name: `C:\photos\done.png`, Data: pngBytes}

func TestExpensePermissionsPerTick(t *testing.T) {
	e := newExpEnv(t)
	for _, u := range []domain.User{e.money, e.lead, e.admin} {
		if _, err := e.add(u, "Cable", 1000); err != nil {
			t.Fatalf("%s: %v", u.FirstName, err)
		}
	}
	for _, u := range []domain.User{e.work, e.resident, e.outsider} {
		if _, err := e.add(u, "Cable", 1000); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s may not add expenses: %v", u.FirstName, err)
		}
	}
	// In the cabinet an admin outside the team is a resident.
	if _, err := e.add(domain.CabinetUser(e.admin), "Cable", 1000); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("admin in the cabinet: %v", err)
	}
	// A finished project: the team may not, an admin may.
	done := domain.ProjectDone
	if _, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{Status: &done}, e.admin, act(e.admin)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.add(e.money, "Late", 100); !errors.Is(err, domain.ErrProjectFinished) {
		t.Fatalf("finished: %v", err)
	}
	if _, err := e.add(e.admin, "Late", 100); err != nil {
		t.Fatal(err)
	}
}

func TestExpensesOffAndValidation(t *testing.T) {
	e := newExpEnv(t)
	off := false
	if _, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{ExpensesOn: &off}, e.admin, act(e.admin)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.add(e.money, "Cable", 100); !errors.Is(err, domain.ErrExpensesOff) {
		t.Fatalf("off: %v", err)
	}
	if d := e.view(e.admin); d.SpentTotal != 0 || len(d.Spent) != 0 {
		t.Fatalf("spent while off: %+v", d.Spent)
	}
	on := true
	if _, err := e.svc.Update(ctx, e.pr.ID, domain.ProjectInput{ExpensesOn: &on}, e.admin, act(e.admin)); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{What: " ", Amount: 0, Day: "2999-01-01", StageID: 999,
		Files: []domain.UploadFile{{Name: "x.txt", Data: []byte("hello")}}}, e.money, act(e.money))
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["what"] == "" || ve.Fields["amount"] == "" || ve.Fields["day"] != "future" ||
		ve.Fields["stageId"] != "invalid" || ve.Fields["files"] != "type" {
		t.Fatalf("validation: %v", err)
	}
	six := []domain.UploadFile{receipt, receipt, receipt, receipt, receipt, receipt}
	if _, err := e.add(e.money, "Too many", 100, six...); !errors.As(err, &ve) || ve.Fields["files"] != "too_many" {
		t.Fatalf("six files: %v", err)
	}
}

func TestExpenseSpentHistoryAndDelete(t *testing.T) {
	e := newExpEnv(t)
	x := e.mustAdd(e.money, "Camera", 250000, receipt, photo)
	if len(x.Files) != 2 || x.Files[1].FileName != "done.png" || !e.store.Exists(x.Files[0].StoredName) {
		t.Fatalf("files: %+v", x.Files)
	}
	e.mustAdd(e.lead, "Cable", 50000)
	d := e.view(e.admin)
	if d.SpentTotal != 300000 || d.Spent[d.Stages[0].ID] != 300000 {
		t.Fatalf("spent: %d %v", d.SpentTotal, d.Spent)
	}
	row := e.listRows()[0]
	if string(row["spent"]) != "3000" {
		t.Fatalf("projects.list spent = %s", row["spent"])
	}
	// projects.list gets the total only: no lines, no files.
	for k := range row {
		if strings.Contains(k, "expense") && k != "expenses" {
			t.Fatalf("projects.list has %s", k)
		}
	}

	// An edit needs a reason, keeps the version before and may swap receipts.
	in := domain.ExpenseInput{What: "Camera, 2 pcs", Amount: 260000, RemoveFiles: []int64{x.Files[0].ID}, Files: []domain.UploadFile{receipt}}
	if _, err := e.svc.EditExpense(ctx, e.pr.ID, x.ID, in, " ", e.money, act(e.money)); err == nil {
		t.Fatal("an edit without a reason")
	}
	gone := x.Files[0]
	x2, err := e.svc.EditExpense(ctx, e.pr.ID, x.ID, in, "price changed", e.money, act(e.money))
	e.must(err)
	if x2.Amount != 260000 || len(x2.Files) != 2 || e.store.Exists(gone.StoredName) {
		t.Fatalf("edited: %+v", x2)
	}
	_, evs, err := e.svc.ExpenseHistory(ctx, e.pr.ID, x.ID, e.lead)
	e.must(err)
	if len(evs) != 2 || evs[0].Action != "created" || evs[1].Action != "updated" || evs[1].Reason != "price changed" ||
		evs[0].Snapshot.Amount != 250000 || len(evs[1].Snapshot.FileIDs) != 2 {
		t.Fatalf("history: %+v", evs)
	}
	if a := e.audits(domain.ActProjectFileDeleted); len(a) != 1 || a[0].Details["reason"] != "price changed" {
		t.Fatalf("file_deleted audit: %+v", a)
	}
	if _, _, err := e.svc.ExpenseHistory(ctx, e.pr.ID, x.ID, e.work); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("work sees history: %v", err)
	}

	// Delete is soft, needs a reason and stops counting.
	if _, err := e.svc.DeleteExpense(ctx, e.pr.ID, x.ID, "", e.money, act(e.money)); err == nil {
		t.Fatal("delete without a reason")
	}
	_, err = e.svc.DeleteExpense(ctx, e.pr.ID, x.ID, "paid twice", e.money, act(e.money))
	e.must(err)
	if d := e.view(e.admin); d.SpentTotal != 50000 {
		t.Fatalf("spent after delete: %d", d.SpentTotal)
	}
	if _, err := e.svc.EditExpense(ctx, e.pr.ID, x.ID, in, "again", e.money, act(e.money)); !errors.Is(err, domain.ErrExpenseDeleted) {
		t.Fatalf("edit deleted: %v", err)
	}
	full, err := e.svc.Expenses(ctx, e.pr.ID, e.money)
	e.must(err)
	if !full.Full || len(full.Items) != 2 || full.Items[1].State != domain.ExpenseDeleted || full.Items[1].Reason != "paid twice" {
		t.Fatalf("team list: %+v", full)
	}
	for _, a := range []string{domain.ActExpenseCreated, domain.ActExpenseUpdated, domain.ActExpenseDeleted, domain.ActProjectFileAdded} {
		if len(e.audits(a)) == 0 {
			t.Fatalf("no %s", a)
		}
	}
}

func TestExpenseLinesVisibility(t *testing.T) {
	e := newExpEnv(t)
	x := e.mustAdd(e.money, "Camera", 100000, receipt)
	gone := e.mustAdd(e.money, "Wrong", 100, receipt)
	_, err := e.svc.DeleteExpense(ctx, e.pr.ID, gone.ID, "typo", e.money, act(e.money))
	e.must(err)
	// Show expense lines off: residents and Work see the total only.
	for _, u := range []domain.User{e.resident, e.work, domain.CabinetUser(e.admin)} {
		if _, err := e.svc.Expenses(ctx, e.pr.ID, u); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s sees lines: %v", u.FirstName, err)
		}
		if _, _, err := e.svc.OpenProjectFile(ctx, e.pr.ID, x.Files[0].ID, u); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s opens a receipt: %v", u.FirstName, err)
		}
		if d := e.view(u); d.SpentTotal != 100000 {
			t.Fatalf("%s spent = %d", u.FirstName, d.SpentTotal)
		}
	}
	for _, u := range []domain.User{e.money, e.lead, e.admin} {
		f, r, err := e.svc.OpenProjectFile(ctx, e.pr.ID, gone.Files[0].ID, u)
		e.must(err)
		data, _ := io.ReadAll(r)
		_ = r.Close()
		if f.ContentType != "application/pdf" || !bytes.Equal(data, pdfBytes) {
			t.Fatalf("%s file: %+v", u.FirstName, f)
		}
	}
	e.setShow(true)
	for _, u := range []domain.User{e.resident, e.work} {
		list, err := e.svc.Expenses(ctx, e.pr.ID, u)
		e.must(err)
		if list.Full || len(list.Items) != 1 || list.Items[0].ID != x.ID || len(list.Items[0].Files) != 1 {
			t.Fatalf("%s lines: %+v", u.FirstName, list)
		}
		if _, _, err := e.svc.OpenProjectFile(ctx, e.pr.ID, x.Files[0].ID, u); err != nil {
			t.Fatalf("%s receipt: %v", u.FirstName, err)
		}
		if _, _, err := e.svc.OpenProjectFile(ctx, e.pr.ID, gone.Files[0].ID, u); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s opens a deleted expense's receipt: %v", u.FirstName, err)
		}
	}
	// The site never: no user.
	if _, _, err := e.svc.OpenProjectFile(ctx, e.pr.ID, x.Files[0].ID, domain.User{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("site opens a receipt: %v", err)
	}
	if _, err := e.svc.Expenses(ctx, e.pr.ID, domain.User{}); err == nil {
		t.Fatal("site lists expenses")
	}
	// A file of another project is not found through this one.
	other := e.create("Other")
	if _, _, err := e.svc.OpenProjectFile(ctx, other.ID, x.Files[0].ID, e.admin); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross project: %v", err)
	}
}

func TestStageClosing(t *testing.T) {
	e := newExpEnv(t)
	title := "Wiring"
	st, err := e.svc.AddStage(ctx, e.pr.ID, domain.StageInput{Title: &title}, e.admin, act(e.admin))
	e.must(err)
	title2 := "Cameras"
	st2, err := e.svc.AddStage(ctx, e.pr.ID, domain.StageInput{Title: &title2}, e.admin, act(e.admin))
	e.must(err)

	// Setting Done through the status records who and when.
	done := domain.ProjectDone
	got, err := e.svc.UpdateStage(ctx, e.pr.ID, st.ID, domain.StageInput{Status: &done}, e.work, act(e.work))
	e.must(err)
	if got.ClosedBy == nil || *got.ClosedBy != e.work.ID || got.ClosedAt == nil {
		t.Fatalf("closing record: %+v", got)
	}
	if a := e.audits(domain.ActStageClosed); len(a) != 1 || len(e.audits(domain.ActStageStatusChanged)) != 0 {
		t.Fatalf("audit: %+v", a)
	}

	// The closing dialog: note and photos; Money alone may not.
	note := "Done by the contractor"
	in := domain.ClosingInput{Note: &note, Files: []domain.UploadFile{photo, receipt}}
	if _, err := e.svc.CloseStage(ctx, e.pr.ID, st2.ID, in, e.money, act(e.money)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("money closes: %v", err)
	}
	got, err = e.svc.CloseStage(ctx, e.pr.ID, st2.ID, in, e.work, act(e.work))
	e.must(err)
	if got.Status != domain.ProjectDone || got.ClosedNote != note {
		t.Fatalf("closed: %+v", got)
	}
	eleven := make([]domain.UploadFile, 9)
	for i := range eleven {
		eleven[i] = photo
	}
	var ve *domain.ValidationError
	if _, err := e.svc.CloseStage(ctx, e.pr.ID, st2.ID, domain.ClosingInput{Files: eleven}, e.lead, act(e.lead)); !errors.As(err, &ve) ||
		ve.Fields["files"] != "too_many" {
		t.Fatalf("eleven photos: %v", err)
	}
	// Everyone who sees the project in the cabinet sees the closing; the site does not.
	d := e.view(e.resident)
	files := d.Closing[st2.ID]
	if len(files) != 2 {
		t.Fatalf("resident closing: %+v", d.Closing)
	}
	if _, _, err := e.svc.OpenProjectFile(ctx, e.pr.ID, files[0].ID, e.resident); err != nil {
		t.Fatalf("resident photo: %v", err)
	}
	if _, _, err := e.svc.OpenProjectFile(ctx, e.pr.ID, files[0].ID, domain.User{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("site photo: %v", err)
	}
	if strings.Contains(string(e.listRows()[0]["stages"]), note) {
		t.Fatal("projects.list has the closing note")
	}
	// A photo is deleted by Work / Project, not by a resident.
	if err := e.svc.DeleteClosingFile(ctx, e.pr.ID, files[0].ID, "", e.resident, act(e.resident)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("resident deletes a photo: %v", err)
	}
	e.must(e.svc.DeleteClosingFile(ctx, e.pr.ID, files[0].ID, "blurry", e.lead, act(e.lead)))
	if e.store.Exists(files[0].StoredName) || len(e.view(e.admin).Closing[st2.ID]) != 1 {
		t.Fatal("photo not deleted")
	}
	// Reopening keeps the record; the note changes on a Done stage.
	note2 := "Accepted by the board"
	got, err = e.svc.CloseStage(ctx, e.pr.ID, st2.ID, domain.ClosingInput{Note: &note2}, e.admin, act(e.admin))
	e.must(err)
	if got.ClosedNote != note2 || got.ClosedBy == nil || *got.ClosedBy != e.work.ID {
		t.Fatalf("note change: %+v", got)
	}

	// Deleting a stage with expenses is refused; its closing photos go with a deleted stage.
	title3 := "Paint"
	st3, err := e.svc.AddStage(ctx, e.pr.ID, domain.StageInput{Title: &title3}, e.admin, act(e.admin))
	e.must(err)
	_, err = e.svc.AddExpense(ctx, e.pr.ID, domain.ExpenseInput{StageID: st3.ID, What: "Wire", Amount: 100}, e.money, act(e.money))
	e.must(err)
	var ve2 *domain.ValidationError
	if err := e.svc.DeleteStage(ctx, e.pr.ID, st3.ID, e.admin, act(e.admin)); !errors.As(err, &ve2) || ve2.Fields["stage"] != "has_expenses" {
		t.Fatalf("stage with expenses: %v", err)
	}
	left := e.view(e.admin).Closing[st2.ID][0]
	e.must(e.svc.DeleteStage(ctx, e.pr.ID, st2.ID, e.admin, act(e.admin)))
	if e.store.Exists(left.StoredName) {
		t.Fatal("closing photo stays after the stage is deleted")
	}
}

func TestProjectDeleteWithExpenses(t *testing.T) {
	e := newExpEnv(t)
	pr := e.create("Clean-up")
	on := true
	_, err := e.svc.Update(ctx, pr.ID, domain.ProjectInput{ExpensesOn: &on}, e.admin, act(e.admin))
	e.must(err)
	x, err := e.svc.AddExpense(ctx, pr.ID, domain.ExpenseInput{What: "Bags", Amount: 500, Files: []domain.UploadFile{receipt}}, e.admin, act(e.admin))
	e.must(err)
	if err := e.svc.Delete(ctx, pr.ID, "", e.admin, act(e.admin)); !errors.Is(err, domain.ErrProjectHasExpenses) {
		t.Fatalf("delete with expenses: %v", err)
	}
	_, err = e.svc.DeleteExpense(ctx, pr.ID, x.ID, "not ours", e.admin, act(e.admin))
	e.must(err)
	e.must(e.svc.Delete(ctx, pr.ID, "", e.admin, act(e.admin)))
	if e.store.Exists(x.Files[0].StoredName) {
		t.Fatal("receipt stays after the project is deleted")
	}
}

func TestProjectCSV(t *testing.T) {
	e := newExpEnv(t)
	flat := e.apt(e.house, 3)
	_, err := e.record(e.money, domain.ContributionInput{PremiseID: &flat, Amount: 125050, Note: "thanks"})
	e.must(err)
	_, err = e.record(e.money, domain.ContributionInput{OtherName: "Sponsor", Amount: 1000000})
	e.must(err)
	_, err = e.record(e.money, domain.ContributionInput{OtherName: "=HYPERLINK(\"x\")", Amount: 100, Note: "@SUM(A1)"})
	e.must(err)
	e.mustAdd(e.money, "Camera; outdoor", 99900, receipt)

	var buf bytes.Buffer
	e.must(e.svc.ExportCSV(ctx, e.pr.ID, domain.ExportContributions, "uk", &buf, e.lead, act(e.lead)))
	out := buf.String()
	if !strings.HasPrefix(out, "\ufeffЗбір;Джерело;") || !strings.Contains(out, "1250,50") || !strings.Contains(out, "Sponsor") ||
		!strings.Contains(out, "Olena") || !strings.Contains(out, "thanks") {
		t.Fatalf("uk contributions:\n%s", out)
	}
	// Text people typed never reaches a spreadsheet as a formula.
	if !strings.Contains(out, `'=HYPERLINK`) || !strings.Contains(out, "'@SUM(A1)") {
		t.Fatalf("formulas not guarded:\n%s", out)
	}
	buf.Reset()
	e.must(e.svc.ExportCSV(ctx, e.pr.ID, domain.ExportExpenses, "en", &buf, e.money, act(e.money)))
	out = buf.String()
	if !strings.HasPrefix(out, "\ufeffStage,What,Amount,") || !strings.Contains(out, "Camera; outdoor,999.00") ||
		!strings.Contains(out, "receipt.pdf") || !strings.Contains(out, "\r\n") {
		t.Fatalf("en expenses:\n%s", out)
	}
	for _, u := range []domain.User{e.work, e.resident} {
		if err := e.svc.ExportCSV(ctx, e.pr.ID, domain.ExportExpenses, "en", io.Discard, u, act(u)); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s exports: %v", u.FirstName, err)
		}
	}
	a := e.audits(domain.ActProjectExported)
	if len(a) != 2 {
		t.Fatalf("exported audit: %+v", a)
	}
	raw, _ := json.Marshal(a[0].Details)
	if !strings.Contains(string(raw), `"rows"`) {
		t.Fatalf("details: %s", raw)
	}
}
