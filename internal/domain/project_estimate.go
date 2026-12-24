package domain

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"time"
)

// The estimate (#460): what a project plans to do and buy, line by line, next to what it spent. Lines are on a
// stage (the hidden one of a project without stages), like the collection target. The fact of a line is the live
// expenses that point at it; an expense may point at none ("outside the estimate"). Every sum is computed.

const (
	maxEstimateLines = 300
	maxEstimateUnit  = 20
	maxEstimateFiles = 10
	// maxEstimateQty is in thousandths: a million units.
	maxEstimateQty = int64(1_000_000_000)
	// EstimateQtyScale is how many parts of a unit a quantity counts: thousandths.
	EstimateQtyScale = 1000
)

// ErrEstimateOff says the project does not keep an estimate: its lines are hidden and unchanged.
var ErrEstimateOff = fmt.Errorf("estimate_off: %w", ErrConflict)

// EstimateLine is one line of a project's estimate. Qty is in thousandths of the unit, Price in minor units for
// one unit.
type EstimateLine struct {
	ID        int64
	ProjectID int64
	StageID   int64
	What      string
	Qty       int64
	Unit      string
	Price     int64
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// Sum is what the line should cost, in minor units, rounded half up.
func (l EstimateLine) Sum() int64 { return (l.Qty*l.Price + EstimateQtyScale/2) / EstimateQtyScale }

// EstimateSnapshot is a line's fields as one version of its history keeps them.
type EstimateSnapshot struct {
	StageID int64  `json:"stageId"`
	What    string `json:"what"`
	Qty     int64  `json:"qty"`
	Unit    string `json:"unit"`
	Price   int64  `json:"price"`
}

// Snapshot returns the line's fields for its history.
func (l EstimateLine) Snapshot() EstimateSnapshot {
	return EstimateSnapshot{StageID: l.StageID, What: l.What, Qty: l.Qty, Unit: l.Unit, Price: l.Price}
}

// EstimateEvent is one change of an estimate: created, updated or deleted, and the line as it became.
type EstimateEvent struct {
	ID        int64
	ProjectID int64
	LineID    int64
	At        time.Time
	By        *int64
	Action    string
	Snapshot  EstimateSnapshot
}

// EstimateRepo stores estimates' lines and their history.
type EstimateRepo interface {
	// Create inserts l and sets its ID.
	Create(ctx context.Context, l *EstimateLine) error
	Update(ctx context.Context, l *EstimateLine) error
	// List returns a project's live lines in the order they were added.
	List(ctx context.Context, projectID int64) ([]EstimateLine, error)
	// Spent returns the live expenses' total of each line of a project, by line id.
	Spent(ctx context.Context, projectID int64) (map[int64]int64, error)
	AddEvent(ctx context.Context, e *EstimateEvent) error
	// Events returns the estimate's history, newest first.
	Events(ctx context.Context, projectID int64, limit int) ([]EstimateEvent, error)
}

// Estimate audit actions.
const (
	ActEstimateLineCreated = "estimate.line_created"
	ActEstimateLineUpdated = "estimate.line_updated"
	ActEstimateLineDeleted = "estimate.line_deleted"
	ExportProjectEstimate  = "estimate"
)

// SeesEstimate reports whether the person sees the estimate's lines, plan and fact: admins and the Money and
// Project team always, everyone else who sees the project only with "Show the estimate to residents" on.
func (a ProjectAccess) SeesEstimate(p Project) bool {
	if !p.EstimateOn || a.UserID == 0 || !a.CanView(p) {
		return false
	}
	return a.SeesMoney(p) || p.ShowEstimate
}

func estimateOn(p Project) error {
	if !p.EstimateOn {
		return ErrEstimateOff
	}
	return nil
}

// EstimateLineInput is a line as the team enters it: ID 0 adds a line; StageID 0 is the line's own stage, or the
// default one for a new line.
type EstimateLineInput struct {
	ID      int64
	StageID int64
	What    string
	Qty     int64
	Unit    string
	Price   int64
}

// EstimateLineView is a line with its fact.
type EstimateLineView struct {
	EstimateLine
	Spent int64
}

// ProjectEstimate is a project's estimate as one viewer may see it.
type ProjectEstimate struct {
	Lines []EstimateLineView
	// Files are the contractors' quotes: only for the Money and Project team and admins.
	Files []ProjectFile
	// Full: the viewer is the Money or Project team or an admin.
	Full bool
}

// checkEstimateLine validates and cleans in; prefix names the line in the errors ("lines.2.").
func checkEstimateLine(v validation, in *EstimateLineInput, prefix string) {
	in.What, in.Unit = cleanText(in.What), cleanText(in.Unit)
	textLen(v, prefix+"what", in.What, maxExpenseWhat, true)
	textLen(v, prefix+"unit", in.Unit, maxEstimateUnit, false)
	switch {
	case in.Qty <= 0:
		v.add(prefix+"qty", "required")
	case in.Qty > maxEstimateQty:
		v.add(prefix+"qty", "out_of_range")
	case in.Price < 0 || in.Price > maxTarget*EstimateQtyScale/in.Qty: // the sum stays within maxTarget
		v.add(prefix+"price", "out_of_range")
	}
}

func (s *ProjectService) logEstimate(ctx context.Context, l EstimateLine, action, audit string, before *EstimateSnapshot, a Actor) error {
	if err := s.R.Estimates.AddEvent(ctx, &EstimateEvent{ProjectID: l.ProjectID, LineID: l.ID, At: s.Now(), By: a.UserID, Action: action,
		Snapshot: l.Snapshot()}); err != nil {
		return err
	}
	d := map[string]any{"line": l.ID, "stage": l.StageID, "what": l.What, "qty": l.Qty, "unit": l.Unit, "price": l.Price, "sum": l.Sum()}
	if before != nil {
		d["before"] = *before
	}
	return s.audit(ctx, a, audit, l.ProjectID, d)
}

// SaveEstimate adds and changes lines and deletes others, all or nothing. The Money or Project tick, or an admin. A
// line with expenses keeps its stage; the expenses of a deleted line count as outside the estimate. It returns the
// saved lines in the order they were given.
func (s *ProjectService) SaveEstimate(ctx context.Context, id int64, lines []EstimateLineInput, remove []int64, u User, a Actor) ([]EstimateLine, error) {
	v := validation{}
	field := func(i int) string {
		if len(lines) == 1 {
			return ""
		}
		return "lines." + strconv.Itoa(i) + "."
	}
	for i := range lines {
		checkEstimateLine(v, &lines[i], field(i))
	}
	saved := make([]EstimateLine, 0, len(lines))
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpExpenses)
		if err == nil {
			err = estimateOn(p)
		}
		if err != nil {
			return err
		}
		stages, err := s.R.Projects.Stages(ctx, p.ID)
		if err != nil {
			return err
		}
		if len(stages) == 0 {
			return ErrNotFound
		}
		have, err := s.R.Estimates.List(ctx, p.ID)
		if err != nil {
			return err
		}
		spent, err := s.R.Estimates.Spent(ctx, p.ID)
		if err != nil {
			return err
		}
		byID := map[int64]EstimateLine{}
		for _, l := range have {
			byID[l.ID] = l
		}
		added := 0
		seen := map[int64]bool{}
		for i := range lines {
			in := &lines[i]
			old, known := byID[in.ID]
			if in.ID != 0 && (!known || seen[in.ID] || slices.Contains(remove, in.ID)) {
				return ErrNotFound
			}
			seen[in.ID] = in.ID != 0
			switch {
			case in.StageID == 0 && known:
				in.StageID = old.StageID
			case in.StageID == 0:
				in.StageID = defaultStage(stages).ID
			case !slices.ContainsFunc(stages, func(st ProjectStage) bool { return st.ID == in.StageID }):
				v.add(field(i)+"stageId", "invalid")
			case known && in.StageID != old.StageID && spent[in.ID] > 0:
				v.add(field(i)+"stageId", "line_has_expenses")
			}
			if in.ID == 0 {
				added++
			}
		}
		for _, rid := range remove {
			if _, ok := byID[rid]; !ok {
				return ErrNotFound
			}
		}
		if len(have)+added-len(remove) > maxEstimateLines {
			v.add("lines", "too_many")
		}
		if err := v.err(); err != nil {
			return err
		}
		now := s.Now()
		for _, rid := range remove {
			l, live := byID[rid]
			if !live {
				continue // named twice
			}
			delete(byID, rid)
			l.DeletedAt, l.UpdatedAt = &now, now
			if err := s.R.Estimates.Update(ctx, &l); err != nil {
				return err
			}
			if err := s.logEstimate(ctx, l, "deleted", ActEstimateLineDeleted, nil, a); err != nil {
				return err
			}
		}
		for _, in := range lines {
			l, known := byID[in.ID]
			before := l.Snapshot()
			l.ProjectID, l.StageID, l.What, l.Qty, l.Unit, l.Price, l.UpdatedAt = p.ID, in.StageID, in.What, in.Qty, in.Unit, in.Price, now
			switch {
			case !known:
				l.CreatedAt = now
				if err := s.R.Estimates.Create(ctx, &l); err != nil {
					return err
				}
				err = s.logEstimate(ctx, l, "created", ActEstimateLineCreated, nil, a)
			case l.Snapshot() != before:
				if err := s.R.Estimates.Update(ctx, &l); err != nil {
					return err
				}
				err = s.logEstimate(ctx, l, "updated", ActEstimateLineUpdated, &before, a)
			}
			if err != nil {
				return err
			}
			byID[l.ID] = l
			saved = append(saved, l)
		}
		totals := map[int64]int64{}
		for _, l := range byID {
			if totals[l.StageID] += l.Sum(); totals[l.StageID] > maxTarget { // a target may follow it
				return &ValidationError{Fields: map[string]string{"lines": "total_too_large"}}
			}
		}
		return s.Refresh(ctx)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// Estimate returns a project's estimate for someone who may see it.
func (s *ProjectService) Estimate(ctx context.Context, id int64, u User) (ProjectEstimate, error) {
	p, acc, err := s.authorize(ctx, id, u, OpProjectView)
	if err == nil {
		err = estimateOn(p)
	}
	if err != nil {
		return ProjectEstimate{}, err
	}
	if !acc.SeesEstimate(p) {
		return ProjectEstimate{}, ErrForbidden
	}
	out := ProjectEstimate{Lines: []EstimateLineView{}, Files: []ProjectFile{}, Full: acc.SeesMoney(p)}
	lines, err := s.R.Estimates.List(ctx, p.ID)
	if err != nil {
		return out, err
	}
	spent := map[int64]int64{}
	if p.ExpensesOn {
		if spent, err = s.R.Estimates.Spent(ctx, p.ID); err != nil {
			return out, err
		}
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, EstimateLineView{EstimateLine: l, Spent: spent[l.ID]})
	}
	if out.Full {
		out.Files, err = s.estimateFiles(ctx, p.ID)
	}
	return out, err
}

// EstimateHistory returns every change of a project's estimate, newest first: the Money and Project team, admins.
func (s *ProjectService) EstimateHistory(ctx context.Context, id int64, u User) ([]EstimateEvent, error) {
	p, _, err := s.authorize(ctx, id, u, OpMoneyView)
	if err == nil {
		err = estimateOn(p)
	}
	if err != nil {
		return nil, err
	}
	return s.R.Estimates.Events(ctx, p.ID, 500)
}

func (s *ProjectService) estimateFiles(ctx context.Context, projectID int64) ([]ProjectFile, error) {
	files, err := s.R.Expenses.Files(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(files, func(f ProjectFile) bool { return !f.Estimate }), nil
}

// AddEstimateFiles keeps contractors' quotes with the estimate, up to 10. The Money or Project tick, or an admin.
func (s *ProjectService) AddEstimateFiles(ctx context.Context, id int64, in []UploadFile, u User, a Actor) error {
	v := validation{}
	files := checkUploads(v, in)
	if len(files) == 0 {
		v.add("files", "required")
	}
	var written []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.authorize(ctx, id, u, OpExpenses)
		if err == nil {
			err = estimateOn(p)
		}
		if err != nil {
			return err
		}
		have, err := s.estimateFiles(ctx, p.ID)
		if err != nil {
			return err
		}
		if len(have)+len(files) > maxEstimateFiles {
			v.add("files", "too_many")
		}
		if err := v.err(); err != nil {
			return err
		}
		_, err = s.putFiles(ctx, p, nil, nil, files, a, &written)
		return err
	})
	s.afterFiles(err, written, nil)
	return err
}

// freezeTargets gives the stages whose target follows the estimate their own target, the same number, before the
// project stops keeping an estimate.
func (s *ProjectService) freezeTargets(ctx context.Context, p Project, a Actor) error {
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return err
	}
	for _, st := range stages {
		if !st.TargetFromEstimate {
			continue
		}
		st.TargetFromEstimate, st.UpdatedAt = false, s.Now()
		if err := s.R.Projects.UpdateStage(ctx, &st); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActStageUpdated, p.ID, stageDetails(st, map[string]fieldChange{"targetFromEstimate": {true, false}})); err != nil {
			return err
		}
	}
	return nil
}

// FormatQty writes a quantity in thousandths without needless zeros: 1500 → "1.5".
func FormatQty(qty int64) string {
	return strconv.FormatFloat(float64(qty)/EstimateQtyScale, 'f', -1, 64)
}

// ScaledNumber turns a number a person or an agent wrote into whole parts (thousandths, kopecks); ok is false when
// it cannot be one or is finer than a part.
func ScaledNumber(n float64, scale int64) (int64, bool) {
	x := n * float64(scale)
	r := math.Round(x)
	if math.IsNaN(x) || math.Abs(r) > float64(maxTarget)*EstimateQtyScale || math.Abs(x-r) > 1e-4 {
		return 0, false
	}
	return int64(r), true
}

var estimateHeaders = map[string][]string{
	"en": {"Stage", "What", "Quantity", "Unit", "Unit price", "Plan", "Fact"},
	"uk": {"Етап", "Що", "Кількість", "Одиниця", "Ціна за одиницю", "План", "Факт"},
}

var estimateWords = map[string]map[string]string{
	"en": {"project": "The project", "outside": "Outside the estimate", "total": "Total", "sheet": "Estimate"},
	"uk": {"project": "Проєкт", "outside": "Поза кошторисом", "total": "Разом", "sheet": "Кошторис"},
}

// ExportEstimateXLSX writes a project's estimate with plan and fact as an Excel file in lang and audits it. The
// Money or Project tick, or an admin.
func (s *ProjectService) ExportEstimateXLSX(ctx context.Context, id int64, lang string, w io.Writer, u User, a Actor) error {
	lang = csvLang(lang)
	p, _, err := s.authorize(ctx, id, u, OpMoneyView)
	if err == nil {
		err = estimateOn(p)
	}
	if err != nil {
		return err
	}
	est, err := s.Estimate(ctx, id, u)
	if err != nil {
		return err
	}
	stages, err := s.R.Projects.Stages(ctx, p.ID)
	if err != nil {
		return err
	}
	spent := map[int64]int64{}
	if p.ExpensesOn {
		if spent, err = s.R.Expenses.Spent(ctx, p.ID); err != nil {
			return err
		}
	}
	words := estimateWords[lang]
	titles := stageNames(stages, words["project"])
	rows := [][]string{estimateHeaders[lang]}
	var plan, fact int64
	for _, st := range stages {
		outside := spent[st.ID]
		for _, l := range est.Lines {
			if l.StageID != st.ID {
				continue
			}
			rows = append(rows, []string{titles[st.ID], l.What, FormatQty(l.Qty), l.Unit, csvMoney(l.Price, "en"), csvMoney(l.Sum(), "en"),
				csvMoney(l.Spent, "en")})
			plan += l.Sum()
			outside -= l.Spent
		}
		if outside > 0 {
			rows = append(rows, []string{titles[st.ID], words["outside"], "", "", "", "", csvMoney(outside, "en")})
		}
		fact += spent[st.ID]
	}
	rows = append(rows, []string{words["total"], "", "", "", "", csvMoney(plan, "en"), csvMoney(fact, "en")})
	if err := s.audit(ctx, a, ActProjectExported, p.ID, map[string]any{"kind": ExportProjectEstimate, "lang": lang, "rows": len(rows) - 1}); err != nil {
		return err
	}
	return WriteXLSXNumbers(w, words["sheet"], rows, 2, 4, 5, 6)
}
