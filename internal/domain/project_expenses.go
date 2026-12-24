package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Expenses (§7): the Money or Project team and admins record what a project spent, with receipts; edits and
// deletions keep history with a reason. Every call starts with the module's one permission check (authorize).

const (
	maxExpenseWhat   = 200
	maxExpenseFiles  = 5
	maxClosingFiles  = 10
	maxClosingNote   = 2000
	maxExpenseReason = 500
)

// ErrExpenseDeleted says a deleted expense is not changed any more.
var ErrExpenseDeleted = fmt.Errorf("expense_deleted: %w", ErrConflict)

// UploadFile is a file as someone sent it: its name and bytes.
type UploadFile struct {
	Name string
	Data []byte
}

// ExpenseInput is an expense as the team enters it. StageID 0 is the default stage; Files are new receipts and
// RemoveFiles (on an edit) the receipts to delete.
type ExpenseInput struct {
	StageID     int64
	What        string
	Amount      int64
	Day         string
	Files       []UploadFile
	RemoveFiles []int64
	// LineID is the estimate line it pays for: 0 none; nil keeps the expense's own on an edit (none if its stage
	// changes).
	LineID *int64
}

// checkedFile is an uploaded file that passed the checks.
type checkedFile struct {
	name, contentType string
	data              []byte
}

// checkUploads checks uploaded files (each like a Property document) under "files".
func checkUploads(v validation, files []UploadFile) []checkedFile {
	out := make([]checkedFile, 0, len(files))
	for _, f := range files {
		t, name := checkDocumentFile(v, "files", f.Data, f.Name)
		out = append(out, checkedFile{name: name, contentType: t, data: f.Data})
	}
	return out
}

// checkExpense validates and cleans in; today is the latest day allowed.
func checkExpense(v validation, in *ExpenseInput, today string) {
	in.What = cleanText(in.What)
	textLen(v, "what", in.What, maxExpenseWhat, true)
	if in.Amount <= 0 {
		v.add("amount", "required")
	} else if in.Amount > maxTarget {
		v.add("amount", "out_of_range")
	}
	if in.Day == "" {
		in.Day = today
	}
	if _, err := ParseDay(in.Day); err != nil {
		v.add("day", "invalid")
	} else if in.Day > today {
		v.add("day", "future")
	}
}

func expenseReason(reason string) (string, bool) {
	reason = strings.TrimSpace(reason)
	return reason, reason != "" && utf8.RuneCountInString(reason) <= maxExpenseReason
}

// expenseStage resolves the stage of an expense: the given one of the project, or the default stage.
func (s *ProjectService) expenseStage(ctx context.Context, p Project, in *ExpenseInput, v validation) error {
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return err
	}
	if len(stages) == 0 {
		return ErrNotFound
	}
	if in.StageID == 0 {
		in.StageID = defaultStage(stages).ID
	} else if !slices.ContainsFunc(stages, func(st ProjectStage) bool { return st.ID == in.StageID }) {
		v.add("stageId", "invalid")
	}
	return nil
}

// expenseLine resolves the estimate line of an expense on stageID: a live line of that stage, or none. was is the
// expense before an edit: it keeps its own line when in does not name one and the stage stays.
func (s *ProjectService) expenseLine(ctx context.Context, p Project, in ExpenseInput, was *Expense, v validation) (*int64, error) {
	if in.LineID == nil {
		if was != nil && was.StageID == in.StageID {
			return was.LineID, nil
		}
		return nil, nil
	}
	if *in.LineID == 0 {
		return nil, nil
	}
	if !p.EstimateOn {
		v.add("estimateLineId", "invalid")
		return nil, nil
	}
	lines, err := s.R.Estimates.List(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(lines, func(l EstimateLine) bool { return l.ID == *in.LineID && l.StageID == in.StageID }) {
		v.add("estimateLineId", "invalid")
	}
	return in.LineID, nil
}

func fileDetails(f ProjectFile) map[string]any {
	d := map[string]any{"file": f.ID, "fileName": f.FileName, "contentType": f.ContentType, "size": f.Size, "sha256": f.SHA256}
	if f.ExpenseID != nil {
		d["expense"] = *f.ExpenseID
	}
	if f.Estimate {
		d["estimate"] = true
	}
	if f.StageID != nil {
		d["stage"] = *f.StageID
	}
	return d
}

// putFiles stores checked files of an expense, a stage's closing or (neither) the estimate, and audits each; written
// gets the store names so a failed transaction can remove them.
func (s *ProjectService) putFiles(ctx context.Context, p Project, expenseID, stageID *int64, files []checkedFile, a Actor, written *[]string) ([]ProjectFile, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if s.Store == nil {
		return nil, errors.New("projects: no file store")
	}
	out := []ProjectFile{}
	for _, cf := range files {
		var by int64
		if a.UserID != nil {
			by = *a.UserID
		}
		sf := newFile(FileOwnerProject, by, cf.name, cf.contentType, cf.data, s.Now(), true)
		err := putFile(ctx, s.R.Files, s.Store, &sf, cf.data)
		if sf.StoredName != "" {
			*written = append(*written, sf.StoredName)
		}
		if err != nil {
			return nil, err
		}
		f := ProjectFile{FileID: sf.ID, ProjectID: p.ID, ExpenseID: expenseID, StageID: stageID,
			Estimate: expenseID == nil && stageID == nil, FileName: sf.FileName,
			ContentType: sf.ContentType, Size: sf.Size, SHA256: sf.SHA256, StoredName: sf.StoredName, UploadedBy: sf.UploadedBy,
			UploadedAt: sf.UploadedAt}
		if err := s.R.Expenses.CreateFile(ctx, &f); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, a, ActProjectFileAdded, p.ID, fileDetails(f)); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// deleteFile marks a file deleted (the row stays as the fact), removes its S3 copy and audits it; the caller
// removes the bytes from the store once the transaction is done (removeStored).
func (s *ProjectService) deleteFile(ctx context.Context, f ProjectFile, reason string, a Actor) error {
	if err := s.R.Expenses.MarkFileDeleted(ctx, f.ID, a.UserID, s.Now(), reason); err != nil {
		return err
	}
	d := fileDetails(f)
	if reason != "" {
		d["reason"] = reason
	}
	if f.BackedUpAt != nil {
		d["backup"] = f.BackupDest + ":" + f.BackupName
		if s.RemoveBackup != nil {
			if err := s.RemoveBackup(ctx, f.Document()); err != nil {
				d["backupRemoveError"] = err.Error()
			}
		}
	}
	return s.audit(ctx, a, ActProjectFileDeleted, f.ProjectID, d)
}

// removeStored removes files' bytes from the store; a failure leaves an orphan file, never a broken record.
func (s *ProjectService) removeStored(names []string) {
	if s.Store == nil {
		return
	}
	for _, n := range names {
		_ = s.Store.Remove(n)
	}
}

// afterFiles finishes a change with files: on failure the new bytes go, on success the backup wakes up and the
// deleted files' bytes go.
func (s *ProjectService) afterFiles(err error, written, dropped []string) {
	if err != nil {
		s.removeStored(written)
		return
	}
	s.removeStored(dropped)
	if len(written) > 0 && s.WakeBackup != nil {
		s.WakeBackup()
	}
}

// projectFiles groups a project's live files by expense and by stage.
func (s *ProjectService) projectFiles(ctx context.Context, projectID int64) (map[int64][]ProjectFile, map[int64][]ProjectFile, error) {
	files, err := s.R.Expenses.Files(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	byExpense, byStage := map[int64][]ProjectFile{}, map[int64][]ProjectFile{}
	for _, f := range files {
		switch {
		case f.ExpenseID != nil:
			byExpense[*f.ExpenseID] = append(byExpense[*f.ExpenseID], f)
		case f.StageID != nil:
			byStage[*f.StageID] = append(byStage[*f.StageID], f)
		}
	}
	return byExpense, byStage, nil
}

// expenseOf loads an expense of project p with its files.
func (s *ProjectService) expenseOf(ctx context.Context, p Project, eid int64) (Expense, error) {
	e, err := s.R.Expenses.Get(ctx, eid)
	if err == nil && e.ProjectID != p.ID {
		err = ErrNotFound
	}
	if err != nil {
		return e, err
	}
	byExpense, _, err := s.projectFiles(ctx, p.ID)
	e.Files = byExpense[e.ID]
	return e, err
}

func expenseDetails(e Expense) map[string]any {
	d := map[string]any{"expense": e.ID, "stage": e.StageID, "what": e.What, "amount": e.Amount, "day": e.Day, "state": e.State,
		"files": len(e.Files)}
	if e.LineID != nil {
		d["estimateLine"] = *e.LineID
	}
	if e.Reason != "" {
		d["reason"] = e.Reason
	}
	return d
}

// logExpense keeps a version of e in its history and in the audit log.
func (s *ProjectService) logExpense(ctx context.Context, e Expense, action, reason string, a Actor, extra map[string]any) error {
	ev := ExpenseEvent{ExpenseID: e.ID, At: s.Now(), By: a.UserID, Action: strings.TrimPrefix(action, "expense."), Snapshot: e.Snapshot(), Reason: reason}
	if err := s.R.Expenses.AddEvent(ctx, &ev); err != nil {
		return err
	}
	d := expenseDetails(e)
	for k, v := range extra {
		d[k] = v
	}
	if reason != "" {
		d["reason"] = reason
	}
	return s.audit(ctx, a, action, e.ProjectID, d)
}

// AddExpense records an expense with 0–5 receipts. The Money or Project tick, or an admin.
func (s *ProjectService) AddExpense(ctx context.Context, id int64, in ExpenseInput, u User, a Actor) (Expense, error) {
	var e Expense
	v := validation{}
	checkExpense(v, &in, Day(s.Now()))
	files := checkUploads(v, in.Files)
	if len(files) > maxExpenseFiles {
		v.add("files", "too_many")
	}
	var written []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpExpenses)
		if err == nil {
			err = expensesOn(p)
		}
		if err != nil {
			return err
		}
		if err := s.expenseStage(ctx, p, &in, v); err != nil {
			return err
		}
		line, err := s.expenseLine(ctx, p, in, nil, v)
		if err != nil {
			return err
		}
		if err := v.err(); err != nil {
			return err
		}
		now := s.Now()
		e = Expense{LineID: line, ProjectID: p.ID, StageID: in.StageID, What: in.What, Amount: in.Amount, Day: in.Day, State: ExpenseLive,
			CreatedBy: a.UserID, UpdatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
		if err := s.R.Expenses.Create(ctx, &e); err != nil {
			return err
		}
		if e.Files, err = s.putFiles(ctx, p, &e.ID, nil, files, a, &written); err != nil {
			return err
		}
		if err := s.logExpense(ctx, e, ActExpenseCreated, "", a, nil); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	s.afterFiles(err, written, nil)
	return e, err
}

// EditExpense corrects a live expense with a reason: its fields, new receipts and receipts to delete (up to 5
// remain). The history keeps the version before. The Money or Project tick, or an admin.
func (s *ProjectService) EditExpense(ctx context.Context, id, eid int64, in ExpenseInput, reason string, u User, a Actor) (Expense, error) {
	var e Expense
	v := validation{}
	checkExpense(v, &in, Day(s.Now()))
	files := checkUploads(v, in.Files)
	reason, okReason := expenseReason(reason)
	if !okReason {
		v.add("reason", "required")
	}
	var written, dropped []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpExpenses)
		if err == nil {
			err = expensesOn(p)
		}
		if err != nil {
			return err
		}
		if e, err = s.expenseOf(ctx, p, eid); err != nil {
			return err
		}
		if e.State != ExpenseLive {
			return ErrExpenseDeleted
		}
		if in.StageID == 0 {
			in.StageID = e.StageID
		}
		if err := s.expenseStage(ctx, p, &in, v); err != nil {
			return err
		}
		line, err := s.expenseLine(ctx, p, in, &e, v)
		if err != nil {
			return err
		}
		var remove []ProjectFile
		for _, fid := range in.RemoveFiles {
			i := slices.IndexFunc(e.Files, func(f ProjectFile) bool { return f.ID == fid })
			if i < 0 {
				v.add("removeFiles", "invalid")
				continue
			}
			remove = append(remove, e.Files[i])
		}
		if len(e.Files)-len(remove)+len(files) > maxExpenseFiles {
			v.add("files", "too_many")
		}
		if err := v.err(); err != nil {
			return err
		}
		before := e.Snapshot()
		for _, f := range remove {
			if err := s.deleteFile(ctx, f, reason, a); err != nil {
				return err
			}
			dropped = append(dropped, f.StoredName)
		}
		e.Files = slices.DeleteFunc(e.Files, func(f ProjectFile) bool {
			return slices.ContainsFunc(remove, func(r ProjectFile) bool { return r.ID == f.ID })
		})
		added, err := s.putFiles(ctx, p, &e.ID, nil, files, a, &written)
		if err != nil {
			return err
		}
		e.Files = append(e.Files, added...)
		e.StageID, e.What, e.Amount, e.Day, e.LineID = in.StageID, in.What, in.Amount, in.Day, line
		after := e.Snapshot()
		if after.StageID == before.StageID && after.What == before.What && after.Amount == before.Amount && after.Day == before.Day &&
			equalPtr(after.LineID, before.LineID) &&
			slices.Equal(after.FileIDs, before.FileIDs) {
			return nil
		}
		e.UpdatedBy, e.UpdatedAt = a.UserID, s.Now()
		if err := s.R.Expenses.Update(ctx, &e); err != nil {
			return err
		}
		if err := s.logExpense(ctx, e, ActExpenseUpdated, reason, a, map[string]any{"before": before}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	s.afterFiles(err, written, dropped)
	return e, err
}

// DeleteExpense stops counting an expense, with a reason; the row and its receipts stay for the team's history.
// The Money or Project tick, or an admin.
func (s *ProjectService) DeleteExpense(ctx context.Context, id, eid int64, reason string, u User, a Actor) (Expense, error) {
	var e Expense
	reason, ok := expenseReason(reason)
	if !ok {
		return e, &ValidationError{Fields: map[string]string{"reason": "required"}}
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpExpenses)
		if err == nil {
			err = expensesOn(p)
		}
		if err != nil {
			return err
		}
		if e, err = s.expenseOf(ctx, p, eid); err != nil {
			return err
		}
		if e.State != ExpenseLive {
			return ErrExpenseDeleted
		}
		now := s.Now()
		e.State, e.Reason, e.DeletedBy, e.DeletedAt, e.UpdatedBy, e.UpdatedAt = ExpenseDeleted, reason, a.UserID, &now, a.UserID, now
		if err := s.R.Expenses.Update(ctx, &e); err != nil {
			return err
		}
		if err := s.logExpense(ctx, e, ActExpenseDeleted, reason, a, nil); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return e, err
}

// ProjectExpenses is a project's expenses as one viewer may see them.
type ProjectExpenses struct {
	Items []Expense
	// Full: the viewer is the Money or Project team or an admin — deleted ones, who recorded them and history.
	Full bool
}

// Expenses lists a project's expenses with their receipts, newest day first (§6): the Money and Project team and
// admins all of them, deleted ones too; anyone else who sees the project the live ones, only with "Show expense
// lines" on.
func (s *ProjectService) Expenses(ctx context.Context, id int64, u User) (ProjectExpenses, error) {
	p, acc, err := s.authorize(ctx, id, u, OpProjectView)
	if err == nil {
		err = expensesOn(p)
	}
	if err != nil {
		return ProjectExpenses{}, err
	}
	if !acc.SeesExpenseLines(p) {
		return ProjectExpenses{}, ErrForbidden
	}
	out := ProjectExpenses{Full: acc.SeesMoney(p)}
	if out.Items, err = s.R.Expenses.List(ctx, p.ID, out.Full); err != nil {
		return out, err
	}
	byExpense, _, err := s.projectFiles(ctx, p.ID)
	if err != nil {
		return out, err
	}
	for i := range out.Items {
		out.Items[i].Files = byExpense[out.Items[i].ID]
	}
	return out, nil
}

// ExpenseHistory returns one expense with every version of it, for the Money and Project team and admins.
func (s *ProjectService) ExpenseHistory(ctx context.Context, id, eid int64, u User) (Expense, []ExpenseEvent, error) {
	p, _, err := s.authorize(ctx, id, u, OpMoneyView)
	if err == nil {
		err = expensesOn(p)
	}
	if err != nil {
		return Expense{}, nil, err
	}
	e, err := s.expenseOf(ctx, p, eid)
	if err != nil {
		return e, nil, err
	}
	evs, err := s.R.Expenses.Events(ctx, e.ID)
	return e, evs, err
}

// fileVisible reports whether acc may open f of p: a receipt whoever sees its expense line (a deleted expense's
// only the Money and Project team and admins), a closing photo whoever sees the project — never the site.
func (s *ProjectService) fileVisible(ctx context.Context, p Project, acc ProjectAccess, f ProjectFile) (bool, error) {
	if acc.UserID == 0 || f.Deleted() {
		return false, nil
	}
	if f.StageID != nil {
		return true, nil
	}
	if f.Estimate {
		return p.EstimateOn && acc.SeesMoney(p), nil // a contractor's quote may name people: the team's only
	}
	if !acc.SeesExpenseLines(p) {
		return false, nil
	}
	e, err := s.R.Expenses.Get(ctx, *f.ExpenseID)
	if err != nil {
		return false, err
	}
	return e.State == ExpenseLive || acc.SeesMoney(p), nil
}

// OpenProjectFile returns a project's file and its bytes for someone who may see it; anyone else gets ErrNotFound.
func (s *ProjectService) OpenProjectFile(ctx context.Context, id, fid int64, u User) (ProjectFile, io.ReadCloser, error) {
	p, acc, err := s.authorize(ctx, id, u, OpProjectView)
	if err != nil {
		return ProjectFile{}, nil, err
	}
	f, err := s.R.Expenses.File(ctx, fid)
	if err != nil {
		return f, nil, err
	}
	if f.ProjectID != p.ID {
		return ProjectFile{}, nil, ErrNotFound
	}
	if ok, err := s.fileVisible(ctx, p, acc, f); err != nil {
		return ProjectFile{}, nil, err
	} else if !ok {
		return ProjectFile{}, nil, ErrNotFound
	}
	if s.Store == nil {
		return ProjectFile{}, nil, ErrNotFound
	}
	r, err := s.Store.Open(f.StoredName)
	if err != nil {
		return ProjectFile{}, nil, err
	}
	return f, r, nil
}
