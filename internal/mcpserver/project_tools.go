package mcpserver

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Projects' estimates and expenses through MCP (#460): an agent reads a contractor's quote or a bill and puts its
// rows where they belong. Amounts are in currency units, as people write them. Who recorded what and the files' names
// are never shown.

const maxExpensesPerCall = 50

type projectListIn struct {
	Tab string `json:"tab,omitempty" jsonschema:"active, finished or drafts; absent: active and drafts"`
}

type projectBriefOut struct {
	ID         int64                `json:"id"`
	Title      string               `json:"title"`
	Status     domain.ProjectStatus `json:"status"`
	Published  bool                 `json:"published" jsonschema:"false: a draft residents do not see"`
	EstimateOn bool                 `json:"estimate_on" jsonschema:"the project keeps an estimate"`
	ExpensesOn bool                 `json:"expenses_on" jsonschema:"the project keeps its expenses"`
	Spent      *float64             `json:"spent,omitempty" jsonschema:"while the project keeps expenses"`
}

type projectListOut struct {
	Currency string            `json:"currency"`
	Projects []projectBriefOut `json:"projects"`
	Total    int               `json:"total"`
}

type projectIDIn struct {
	ProjectID int64 `json:"project_id"`
}

type estimateLineOut struct {
	ID        int64   `json:"id"`
	StageID   int64   `json:"stage_id"`
	What      string  `json:"what"`
	Quantity  float64 `json:"quantity"`
	Unit      string  `json:"unit,omitempty"`
	UnitPrice float64 `json:"unit_price"`
	Plan      float64 `json:"plan" jsonschema:"quantity × unit_price"`
	Fact      float64 `json:"fact" jsonschema:"what the expenses on this line add up to"`
}

type estimateStageOut struct {
	ID                 int64                `json:"id"`
	Title              string               `json:"title,omitempty" jsonschema:"absent: the project has no stages, this is the project itself"`
	Status             domain.ProjectStatus `json:"status,omitempty"`
	Plan               float64              `json:"plan"`
	Fact               float64              `json:"fact"`
	OutsideEstimate    float64              `json:"outside_estimate" jsonschema:"spent on no line of the estimate"`
	Target             *float64             `json:"target,omitempty" jsonschema:"the collection's target"`
	TargetFromEstimate bool                 `json:"target_from_estimate" jsonschema:"the target is always the stage's plan"`
}

type projectExpenseOut struct {
	ID      int64   `json:"id"`
	StageID int64   `json:"stage_id"`
	LineID  *int64  `json:"line_id,omitempty" jsonschema:"the estimate line it pays for; absent: outside the estimate"`
	What    string  `json:"what"`
	Amount  float64 `json:"amount"`
	Day     string  `json:"day"`
	Files   int     `json:"files" jsonschema:"how many receipts it has"`
}

type projectEstimateOut struct {
	ProjectID    int64               `json:"project_id"`
	Title        string              `json:"title"`
	Currency     string              `json:"currency"`
	EstimateOn   bool                `json:"estimate_on"`
	ShowEstimate bool                `json:"show_estimate" jsonschema:"residents see the estimate in their cabinet"`
	CollectionOn bool                `json:"collection_on"`
	ExpensesOn   bool                `json:"expenses_on"`
	Plan         float64             `json:"plan"`
	Fact         float64             `json:"fact"`
	Stages       []estimateStageOut  `json:"stages"`
	Lines        []estimateLineOut   `json:"lines"`
	Expenses     []projectExpenseOut `json:"expenses" jsonschema:"live expenses, newest first"`
	Files        int                 `json:"files" jsonschema:"how many contractors' files the estimate has"`
}

type projectFileIn struct {
	Name   string `json:"name" jsonschema:"file name with its extension"`
	Base64 string `json:"base64" jsonschema:"the file, standard base64: PDF, JPEG, PNG or WebP up to 10 MB"`
}

type estimateLineIn struct {
	ID        int64    `json:"id,omitempty" jsonschema:"the line to change; absent adds a new one"`
	StageID   int64    `json:"stage_id,omitempty" jsonschema:"absent: the line's own stage, for a new line the current stage"`
	What      *string  `json:"what,omitempty" jsonschema:"what to do or buy; required for a new line"`
	Quantity  *float64 `json:"quantity,omitempty" jsonschema:"up to three decimals; 1 for a new line when absent"`
	Unit      *string  `json:"unit,omitempty" jsonschema:"pcs, m, m², h… in the community's language"`
	UnitPrice *float64 `json:"unit_price,omitempty" jsonschema:"in currency units, up to two decimals; required for a new line"`
}

type stageTargetIn struct {
	StageID      int64 `json:"stage_id"`
	FromEstimate bool  `json:"from_estimate" jsonschema:"true: the collection's target is always the stage's plan; false: it stays the same number and is edited by hand"`
}

type estimateSaveIn struct {
	ProjectID     int64            `json:"project_id"`
	EstimateOn    *bool            `json:"estimate_on,omitempty" jsonschema:"turn the project's estimate on or off; off hides the lines and keeps them"`
	ShowEstimate  *bool            `json:"show_estimate,omitempty" jsonschema:"show residents the lines, plan and fact in their cabinet; only when the admin asks"`
	ExpensesOn    *bool            `json:"expenses_on,omitempty" jsonschema:"turn the project's expenses on or off (off hides them and keeps them)"`
	Lines         []estimateLineIn `json:"lines,omitempty" jsonschema:"lines to add or change; fields left out stay as they are"`
	DeleteLineIDs []int64          `json:"delete_line_ids,omitempty" jsonschema:"lines to delete; their expenses stay and count as outside the estimate"`
	Targets       []stageTargetIn  `json:"targets,omitempty" jsonschema:"stages whose collection target follows the estimate, or stops following it"`
	Files         []projectFileIn  `json:"files,omitempty" jsonschema:"contractors' quotes to keep with the estimate (only the team and admins see them)"`
}

type expenseIn struct {
	ID      int64           `json:"id,omitempty" jsonschema:"the expense to correct (reason required); absent records a new one"`
	StageID int64           `json:"stage_id,omitempty" jsonschema:"absent: the stage of line_id, else the current stage"`
	LineID  *int64          `json:"line_id,omitempty" jsonschema:"the estimate line it pays for; 0 or absent on a new expense: outside the estimate"`
	What    *string         `json:"what,omitempty" jsonschema:"required for a new expense; no people's names or card numbers: residents may see it"`
	Amount  *float64        `json:"amount,omitempty" jsonschema:"in currency units, up to two decimals; required for a new expense"`
	Day     *string         `json:"day,omitempty" jsonschema:"YYYY-MM-DD, today when absent on a new expense"`
	Files   []projectFileIn `json:"files,omitempty" jsonschema:"receipts or bills to attach, up to 5 per expense"`
	Reason  string          `json:"reason,omitempty" jsonschema:"why it is corrected; required with id"`
}

type expenseSaveIn struct {
	ProjectID int64       `json:"project_id"`
	Expenses  []expenseIn `json:"expenses" jsonschema:"up to 50"`
}

type expenseSavedOut struct {
	ID    int64  `json:"id,omitempty"`
	Error string `json:"error,omitempty" jsonschema:"this expense was not saved"`
}

type expenseSaveOut struct {
	Saved   int               `json:"saved"`
	Results []expenseSavedOut `json:"results" jsonschema:"one per expense, in order; send again only the ones with an error"`
}

type expenseDeleteIn struct {
	ProjectID int64  `json:"project_id"`
	ExpenseID int64  `json:"expense_id"`
	Reason    string `json:"reason" jsonschema:"why; it stays in the history"`
}

func money(minor int64) float64 { return float64(minor) / 100 }

func moneyPtr(minor *int64) *float64 {
	if minor == nil {
		return nil
	}
	v := money(*minor)
	return &v
}

// scaled reads a number of a tool call as whole parts; what names it in the error.
func scaled(n float64, scale int64, what string) (int64, error) {
	v, ok := domain.ScaledNumber(n, scale)
	if !ok {
		return 0, inputError("%s: too large or has too many decimals", what)
	}
	return v, nil
}

func uploads(files []projectFileIn) ([]domain.UploadFile, error) {
	out := make([]domain.UploadFile, 0, len(files))
	for _, f := range files {
		data, err := base64.StdEncoding.DecodeString(f.Base64)
		if err != nil {
			return nil, inputError("%s: base64 is not valid standard base64", f.Name)
		}
		out = append(out, domain.UploadFile{Name: f.Name, Data: data})
	}
	return out, nil
}

// projectError says in words how to turn on the part of a project a call needs.
func projectError(err error) error {
	switch {
	case errors.Is(err, domain.ErrEstimateOff):
		return inputError("the project keeps no estimate; turn it on with project_estimate_save (estimate_on: true)")
	case errors.Is(err, domain.ErrExpensesOff):
		return inputError("the project keeps no expenses; if the admin agrees, turn them on with project_estimate_save (expenses_on: true)")
	}
	return err
}

func (t tools) projectEstimate(ctx context.Context, id int64, u domain.User) (projectEstimateOut, error) {
	ps := t.d.Projects
	d, err := ps.Get(ctx, id, u)
	if err != nil {
		return projectEstimateOut{}, err
	}
	set, err := ps.Settings(ctx)
	if err != nil {
		return projectEstimateOut{}, err
	}
	p := d.Project
	out := projectEstimateOut{ProjectID: p.ID, Title: p.Title, Currency: set.Currency, EstimateOn: p.EstimateOn, ShowEstimate: p.ShowEstimate,
		CollectionOn: p.CollectionOn, ExpensesOn: p.ExpensesOn, Stages: []estimateStageOut{}, Lines: []estimateLineOut{},
		Expenses: []projectExpenseOut{}, Fact: money(d.SpentTotal)}
	plan, tied := map[int64]int64{}, map[int64]int64{}
	var total int64
	if p.EstimateOn {
		est, err := ps.Estimate(ctx, id, u)
		if err != nil {
			return out, err
		}
		out.Files = len(est.Files)
		for _, l := range est.Lines {
			plan[l.StageID] += l.Sum()
			tied[l.StageID] += l.Spent
			total += l.Sum()
			out.Lines = append(out.Lines, estimateLineOut{ID: l.ID, StageID: l.StageID, What: l.What,
				Quantity: float64(l.Qty) / domain.EstimateQtyScale, Unit: l.Unit, UnitPrice: money(l.Price), Plan: money(l.Sum()), Fact: money(l.Spent)})
		}
	}
	out.Plan = money(total)
	for _, st := range d.Stages {
		o := estimateStageOut{ID: st.ID, Plan: money(plan[st.ID]), Fact: money(d.Spent[st.ID]),
			OutsideEstimate: money(d.Spent[st.ID] - tied[st.ID]), TargetFromEstimate: st.TargetFromEstimate}
		if !st.Hidden {
			o.Title, o.Status = st.Title, st.Status
		}
		if p.CollectionOn {
			o.Target = moneyPtr(st.Target)
		}
		out.Stages = append(out.Stages, o)
	}
	if p.ExpensesOn {
		list, err := ps.Expenses(ctx, id, u)
		if err != nil {
			return out, err
		}
		for _, e := range list.Items {
			if e.State != domain.ExpenseLive {
				continue
			}
			o := projectExpenseOut{ID: e.ID, StageID: e.StageID, What: e.What, Amount: money(e.Amount), Day: e.Day, Files: len(e.Files)}
			for _, l := range out.Lines { // an expense of a deleted line is outside the estimate
				if e.LineID != nil && *e.LineID == l.ID {
					o.LineID = e.LineID
				}
			}
			out.Expenses = append(out.Expenses, o)
		}
	}
	return out, nil
}

// estimateLines turns the lines of a call into the domain's, filling what a changed line leaves out.
func estimateLines(in []estimateLineIn, have []domain.EstimateLineView) ([]domain.EstimateLineInput, error) {
	out := make([]domain.EstimateLineInput, 0, len(in))
	for _, l := range in {
		o := domain.EstimateLineInput{ID: l.ID, StageID: l.StageID, Qty: domain.EstimateQtyScale}
		if l.ID == 0 && (l.What == nil || l.UnitPrice == nil) {
			return nil, inputError("a new line needs what and unit_price")
		}
		for _, h := range have {
			if h.ID == l.ID {
				o.What, o.Qty, o.Unit, o.Price = h.What, h.Qty, h.Unit, h.Price
			}
		}
		if l.What != nil {
			o.What = *l.What
		}
		if l.Unit != nil {
			o.Unit = *l.Unit
		}
		var err error
		if l.Quantity != nil {
			if o.Qty, err = scaled(*l.Quantity, domain.EstimateQtyScale, "quantity"); err != nil {
				return nil, err
			}
		}
		if l.UnitPrice != nil {
			if o.Price, err = scaled(*l.UnitPrice, 100, "unit_price"); err != nil {
				return nil, err
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// saveEstimate does everything of one call or, on an error, nothing (a contractor's files go last).
func (t tools) saveEstimate(ctx context.Context, u domain.User, a domain.Actor, in estimateSaveIn) error {
	ps := t.d.Projects
	files, err := uploads(in.Files)
	if err != nil {
		return err
	}
	return ps.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if in.EstimateOn != nil || in.ShowEstimate != nil || in.ExpensesOn != nil {
			if _, err := ps.Update(ctx, in.ProjectID, domain.ProjectInput{EstimateOn: in.EstimateOn, ShowEstimate: in.ShowEstimate,
				ExpensesOn: in.ExpensesOn}, u, a); err != nil {
				return err
			}
		}
		if len(in.Lines) > 0 || len(in.DeleteLineIDs) > 0 {
			est, err := ps.Estimate(ctx, in.ProjectID, u)
			if err != nil {
				return err
			}
			lines, err := estimateLines(in.Lines, est.Lines)
			if err != nil {
				return err
			}
			if _, err := ps.SaveEstimate(ctx, in.ProjectID, lines, in.DeleteLineIDs, u, a); err != nil {
				return err
			}
		}
		if len(in.Targets) > 0 {
			d, err := ps.Get(ctx, in.ProjectID, u)
			if err != nil {
				return err
			}
			for _, tg := range in.Targets {
				change := domain.StageInput{TargetFromEstimate: &tg.FromEstimate}
				if len(d.Stages) == 1 && d.Stages[0].Hidden && d.Stages[0].ID == tg.StageID {
					_, err = ps.Update(ctx, in.ProjectID, domain.ProjectInput{Collection: &change}, u, a)
				} else {
					_, err = ps.UpdateStage(ctx, in.ProjectID, tg.StageID, change, u, a)
				}
				if err != nil {
					return err
				}
			}
		}
		if len(files) > 0 {
			return ps.AddEstimateFiles(ctx, in.ProjectID, files, u, a)
		}
		return nil
	})
}

func (t tools) saveExpense(ctx context.Context, u domain.User, a domain.Actor, id int64, in expenseIn, lines []estimateLineOut) (domain.Expense, error) {
	ps := t.d.Projects
	files, err := uploads(in.Files)
	if err != nil {
		return domain.Expense{}, err
	}
	x := domain.ExpenseInput{StageID: in.StageID, LineID: in.LineID, Files: files}
	if in.ID != 0 {
		old, _, err := ps.ExpenseHistory(ctx, id, in.ID, u)
		if err != nil {
			return old, err
		}
		x.What, x.Amount, x.Day = old.What, old.Amount, old.Day
		if x.StageID == 0 {
			x.StageID = old.StageID
		}
	}
	if in.StageID == 0 && in.LineID != nil {
		for _, l := range lines {
			if l.ID == *in.LineID {
				x.StageID = l.StageID
			}
		}
	}
	if in.What != nil {
		x.What = *in.What
	}
	if in.Day != nil {
		x.Day = *in.Day
	}
	if in.Amount != nil {
		if x.Amount, err = scaled(*in.Amount, 100, "amount"); err != nil {
			return domain.Expense{}, err
		}
	}
	if in.ID != 0 {
		return ps.EditExpense(ctx, id, in.ID, x, in.Reason, u, a)
	}
	return ps.AddExpense(ctx, id, x, u, a)
}

func (t tools) addProjects(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "project_list", Description: "The community's projects (repairs, purchases, collections) with what " +
		"each keeps: an estimate, expenses. Then read one with project_estimate_get."},
		userHandler(t, func(ctx context.Context, u domain.User, _ domain.Actor, in projectListIn) (projectListOut, error) {
			out := projectListOut{Projects: []projectBriefOut{}}
			tabs := []string{in.Tab}
			switch in.Tab {
			case "":
				tabs = []string{domain.ProjectTabActive, domain.ProjectTabDrafts}
			case domain.ProjectTabActive, domain.ProjectTabFinished, domain.ProjectTabDrafts:
			default:
				return out, inputError("tab must be active, finished or drafts")
			}
			set, err := d.Projects.Settings(ctx)
			if err != nil {
				return out, err
			}
			out.Currency = set.Currency
			var list []domain.ProjectDetail
			for _, tab := range tabs {
				part, total, err := d.Projects.AdminList(ctx, tab, u, 200, 0)
				if err != nil {
					return out, err
				}
				list, out.Total = append(list, part...), out.Total+total
			}
			for _, p := range list {
				o := projectBriefOut{ID: p.Project.ID, Title: p.Project.Title, Status: p.Project.Status,
					Published: p.Project.PublishedAt != nil, EstimateOn: p.Project.EstimateOn,
					ExpensesOn: p.Project.ExpensesOn}
				if o.ExpensesOn {
					o.Spent = moneyPtr(&p.SpentTotal)
				}
				out.Projects = append(out.Projects, o)
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "project_estimate_get", Description: "A project's money plan and what came of it: the stages, the " +
		"estimate's lines (quantity, unit price, plan, fact), what was spent outside the estimate, and the expenses with the " +
		"line each pays for. Read it before you write anything: it shows which lines a bill's rows match and whether the bill " +
		"is recorded already. Amounts are in currency units."},
		userHandler(t, func(ctx context.Context, u domain.User, _ domain.Actor, in projectIDIn) (projectEstimateOut, error) {
			return t.projectEstimate(ctx, in.ProjectID, u)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "project_estimate_save", Description: "Write a project's estimate: turn it on, add and change lines " +
		"(from a contractor's quote, a list, the admin's words), delete lines, make a stage's collection target follow the " +
		"estimate, attach the quote. All or nothing. The estimate is a plan: money already paid goes to project_expense_save. " +
		"Answers with the estimate as project_estimate_get does."},
		userHandler(t, func(ctx context.Context, u domain.User, a domain.Actor, in estimateSaveIn) (projectEstimateOut, error) {
			if err := t.saveEstimate(ctx, u, a, in); err != nil {
				return projectEstimateOut{}, projectError(err)
			}
			return t.projectEstimate(ctx, in.ProjectID, u)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "project_expense_save", Description: "Record what a project spent, or correct it: one expense per row of " +
		"a bill, each on the estimate line it pays for (line_id), rows that match no line without one. First read " +
		"project_estimate_get so nothing is recorded twice. Attach the bill to the expenses it proves. Each expense is saved on " +
		"its own: see results."},
		userHandler(t, func(ctx context.Context, u domain.User, a domain.Actor, in expenseSaveIn) (expenseSaveOut, error) {
			out := expenseSaveOut{Results: []expenseSavedOut{}}
			if len(in.Expenses) == 0 || len(in.Expenses) > maxExpensesPerCall {
				return out, inputError("expenses: from 1 to %d", maxExpensesPerCall)
			}
			est, err := t.projectEstimate(ctx, in.ProjectID, u)
			if err != nil {
				return out, err
			}
			if !est.ExpensesOn {
				return out, projectError(domain.ErrExpensesOff)
			}
			for _, x := range in.Expenses {
				e, err := t.saveExpense(ctx, u, a, in.ProjectID, x, est.Lines)
				if err != nil {
					out.Results = append(out.Results, expenseSavedOut{Error: t.toolError(projectError(err)).Error()})
					continue
				}
				out.Saved++
				out.Results = append(out.Results, expenseSavedOut{ID: e.ID})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "project_expense_delete", Description: "Delete an expense recorded by mistake, with a reason. It no longer " +
		"counts and stays with its receipts in the project's history. Only when the admin asks for it."},
		userHandler(t, func(ctx context.Context, u domain.User, a domain.Actor, in expenseDeleteIn) (projectEstimateOut, error) {
			if _, err := d.Projects.DeleteExpense(ctx, in.ProjectID, in.ExpenseID, in.Reason, u, a); err != nil {
				return projectEstimateOut{}, projectError(err)
			}
			return t.projectEstimate(ctx, in.ProjectID, u)
		}))
}
