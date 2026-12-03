package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The bot's dialogs (§9.1). A dialog is a list of steps per kind; each step shows a prompt with buttons and takes a
// press, a typed text or a file. Presses edit the dialog's message in place; a typed answer or a file gets the next
// step as a new message and the previous one loses its buttons. Every answer checks the person's permission and the
// project's parts again; the last step makes the cabinet's domain call.

var dialogSteps = map[string][]string{
	DialogContribute: {"premise", "amount", "way", "note", "confirm"},
	DialogRecord:     {"source", "other", "amount", "way", "day", "confirm"},
	DialogExpense:    {"files", "amount", "what", "stage", "confirm"},
	DialogClose:      {"stage", "files", "note", "confirm"},
	DialogPost:       {"confirm"},
	DialogCollection: {"stage", "confirm"},
}

const (
	maxPremiseHits  = 8
	maxDialogStages = 20
)

// dlg is a dialog being answered: its row, its answers, the person and the project as they may see it now.
type dlg struct {
	d    ProjectDialog
	data dialogData
	u    User
	loc  string
	det  ProjectDetail
	// errLine is shown on top of the step when the last answer was not taken.
	errLine string
}

func (st *dlg) p() Project { return st.det.Project }

// dialogInput is one answer: a button's value, a typed text or a file.
type dialogInput struct {
	Value string
	Text  *string
	File  *IncomingFile
}

// dialogLoad reads the project for a dialog and checks that the person may still run it: "" when they may, else the
// text key of why not.
func (s *ProjectService) dialogLoad(ctx context.Context, st *dlg) (string, error) {
	p, err := s.R.Projects.Get(ctx, st.d.ProjectID)
	if errors.Is(err, ErrNotFound) {
		return "notify.projects.start.unavailable", nil
	} else if err != nil {
		return "", err
	}
	acc, err := s.botAccess(ctx, p, st.u)
	if err != nil {
		return "", err
	}
	if st.u.Status != StatusActive || !botVisible(p, acc) {
		return "notify.projects.bot.noAccess", nil // they could open it once: they lost it
	}
	if st.det, err = s.detail(ctx, p, acc); err != nil {
		return "", err
	}
	return s.dialogRefusal(st), nil
}

// dialogRefusal says why the person may not run the dialog now ("" when they may).
func (s *ProjectService) dialogRefusal(st *dlg) string {
	p, acc := st.p(), st.det.Access
	can := func(op ProjectOp) string {
		switch err := acc.Can(p, op); {
		case errors.Is(err, ErrProjectFinished):
			return "notify.projects.dlg.finished"
		case err != nil:
			return "notify.projects.bot.noAccess"
		}
		return ""
	}
	if p.Status.Finished() && st.d.Kind != DialogContribute {
		return "notify.projects.dlg.finished"
	}
	switch st.d.Kind {
	case DialogContribute:
		switch {
		case p.Status.Finished():
			return "notify.projects.dlg.finished"
		case !p.CollectionOn || st.det.Money.Open == nil:
			return "notify.projects.dlg.collectionClosed"
		case !st.det.Money.CanContribute:
			return "notify.projects.dlg.notCounted"
		}
	case DialogRecord:
		if r := can(OpProjectMoney); r != "" {
			return r
		}
		if !p.CollectionOn {
			return "notify.projects.dlg.collectionOff"
		}
	case DialogExpense:
		if r := can(OpExpenses); r != "" {
			return r
		}
		if !p.ExpensesOn {
			return "notify.projects.dlg.expensesOff"
		}
	case DialogClose:
		if r := can(OpStageStatus); r != "" {
			return r
		}
		if len(closeable(st.det)) == 0 {
			return "notify.projects.dlg.noStages"
		}
	case DialogPost:
		if r := can(OpProjectEdit); r != "" {
			return r
		}
		if len(p.LabelIDs) == 0 {
			return "notify.projects.dlg.noLabels"
		}
	case DialogCollection:
		if r := can(OpProjectEdit); r != "" {
			return r
		}
		if !p.CollectionOn {
			return "notify.projects.dlg.collectionOff"
		}
	}
	return ""
}

// countedHomes are the person's homes that count for the project.
func countedHomes(d ProjectDetail) []ProjectPremise {
	var out []ProjectPremise
	for _, pp := range d.Money.Premises {
		if pp.Counted {
			out = append(out, pp)
		}
	}
	return out
}

// expenseStages are the stages an expense may be put on: those not finished, or every shown one when all are.
func expenseStages(d ProjectDetail) []ProjectStage {
	if c := closeable(d); len(c) > 0 {
		return c
	}
	return d.VisibleStages()
}

// collectStages are the stages whose collection may be opened: those not finished.
func collectStages(d ProjectDetail) []ProjectStage { return closeable(d) }

// prefill answers what the dialog can work out itself and returns the first step, or a refusal key.
func (s *ProjectService) prefill(st *dlg) (string, string) {
	d := st.det
	switch st.d.Kind {
	case DialogContribute:
		if homes := countedHomes(d); len(homes) == 1 {
			st.data.PremiseID = &homes[0].PremiseID
		}
	case DialogExpense:
		switch {
		case d.HiddenStage() != nil:
			st.data.StageID = d.HiddenStage().ID
		case d.Money.Open != nil && d.CollectionOn:
			st.data.StageID = d.Money.Open.ID
		default:
			if c := closeable(d); len(c) == 1 {
				st.data.StageID = c[0].ID
			}
		}
	case DialogClose:
		if c := closeable(d); len(c) == 1 {
			st.data.StageID = c[0].ID
		}
	case DialogCollection:
		switch {
		case d.Money.Open != nil:
			st.data.StageID, st.data.Open = d.Money.Open.ID, false
		case d.HiddenStage() != nil:
			st.data.StageID, st.data.Open = d.HiddenStage().ID, true
		default:
			st.data.Open = true
			c := collectStages(d)
			if len(c) == 0 {
				return "", "notify.projects.dlg.noStages"
			}
			if len(c) == 1 {
				st.data.StageID = c[0].ID
			}
		}
	}
	return s.stepAfter(st, ""), ""
}

// stepAfter is the step that comes after step ("": the first), skipping what is answered already.
func (s *ProjectService) stepAfter(st *dlg, step string) string {
	steps := dialogSteps[st.d.Kind]
	i := 0
	if step != "" {
		i = slices.Index(steps, step) + 1
	}
	for ; i < len(steps); i++ {
		switch steps[i] {
		case "premise":
			if st.data.PremiseID != nil {
				continue
			}
		case "other":
			if st.data.PremiseID != nil {
				continue
			}
		case "stage":
			if st.data.StageID != 0 {
				continue
			}
		}
		return steps[i]
	}
	return "confirm"
}

func (s *ProjectService) currency(ctx context.Context) string {
	set, err := s.Settings(ctx)
	if err != nil {
		return "UAH"
	}
	return set.Currency
}

// answer is a button of the dialog's current step.
func (s *ProjectService) answer(st *dlg, text, value string) LinkButton {
	return LinkButton{Text: text, Data: projButton("a", st.d.ProjectID, st.d.Seq, value)}
}

func (s *ProjectService) stageName(d ProjectDetail, id int64) string {
	for _, st := range d.Stages {
		if st.ID == id && !st.Hidden {
			return st.Title
		}
	}
	return ""
}

// dialogTitle is the dialog's name on top of each step.
func (s *ProjectService) dialogTitle(st *dlg) string {
	key := "notify.projects.dlg.title." + st.d.Kind
	if st.d.Kind == DialogCollection && !st.data.Open {
		key += "Close"
	}
	return s.t(st.loc, key, nil)
}

// view renders the dialog's current step.
func (s *ProjectService) view(ctx context.Context, st *dlg) (OutMessage, error) {
	loc, cur := st.loc, s.currency(ctx)
	money := func(v int64) string { return FormatMoney(loc, cur, v) }
	head := "🏗 <b>" + esc(st.p().Title) + "</b>\n" + esc(s.dialogTitle(st)) + "\n\n"
	if st.errLine != "" {
		head += "⚠️ " + esc(st.errLine) + "\n\n"
	}
	var body []string
	var kb [][]LinkButton
	prompt := func(key string, data map[string]any) { body = append(body, esc(s.t(loc, key, data))) }
	btn := func(key string, data map[string]any, value string) LinkButton {
		return s.answer(st, s.t(loc, key, data), value)
	}
	switch st.d.Step {
	case "premise":
		prompt("notify.projects.dlg.premise", nil)
		for _, pp := range countedHomes(st.det) {
			name, err := s.premiseText(ctx, loc, pp.PremiseID)
			if err != nil {
				return OutMessage{}, err
			}
			if pp.Suggested != nil {
				name += " · " + money(*pp.Suggested)
			}
			kb = append(kb, []LinkButton{s.answer(st, name, "p"+strconv.FormatInt(pp.PremiseID, 10))})
		}
	case "source":
		prompt("notify.projects.dlg.source", nil)
		for _, id := range st.data.Hits {
			name, err := s.premiseText(ctx, loc, id)
			if err != nil {
				return OutMessage{}, err
			}
			kb = append(kb, []LinkButton{s.answer(st, name, "p"+strconv.FormatInt(id, 10))})
		}
		kb = append(kb, []LinkButton{btn("notify.projects.dlg.otherSource", nil, "o")})
	case "other":
		prompt("notify.projects.dlg.otherName", nil)
	case "amount":
		prompt("notify.projects.dlg.amount", map[string]any{"Example": money(50000)})
		if sg := s.suggestedFor(st); sg != nil {
			prompt("notify.projects.dlg.suggested", map[string]any{"Amount": money(*sg)})
			kb = append(kb, []LinkButton{s.answer(st, money(*sg), "s")})
		}
	case "way":
		prompt("notify.projects.dlg.way", nil)
		var row []LinkButton
		for _, w := range s.dialogWays(st) {
			row = append(row, btn(payKey(w), nil, string(w)))
		}
		kb = append(kb, row)
	case "note":
		key, limit := "notify.projects.dlg.note", maxContribNote
		if st.d.Kind == DialogClose {
			key, limit = "notify.projects.dlg.closeNote", maxClosingNote
		}
		prompt(key, map[string]any{"Max": limit})
		kb = append(kb, []LinkButton{btn("notify.projects.dlg.skip", nil, "skip")})
	case "day":
		prompt("notify.projects.dlg.day", nil)
		kb = append(kb, []LinkButton{btn("notify.projects.dlg.today", nil, "today"), btn("notify.projects.dlg.yesterday", nil, "yesterday")})
	case "what":
		prompt("notify.projects.dlg.what", map[string]any{"Max": maxExpenseWhat})
	case "files":
		limit, key, none := maxExpenseFiles, "notify.projects.dlg.receipts", "nofile"
		if st.d.Kind == DialogClose {
			limit, key, none = maxClosingFiles, "notify.projects.dlg.photos", "skip"
		}
		prompt(key, map[string]any{"Max": limit})
		if len(st.data.Files) > 0 {
			names := make([]string, 0, len(st.data.Files))
			for _, f := range st.data.Files {
				names = append(names, f.Name)
			}
			prompt("notify.projects.dlg.filesSoFar", map[string]any{"N": len(st.data.Files), "Max": limit, "Names": strings.Join(names, ", ")})
			kb = append(kb, []LinkButton{btn("notify.projects.dlg.filesDone", nil, "done")})
		} else if none == "nofile" {
			kb = append(kb, []LinkButton{btn("notify.projects.dlg.noFile", nil, "nofile")})
		} else {
			kb = append(kb, []LinkButton{btn("notify.projects.dlg.skip", nil, "skip")})
		}
	case "stage":
		var stages []ProjectStage
		key := "notify.projects.dlg.stage." + st.d.Kind
		switch st.d.Kind {
		case DialogExpense:
			stages = expenseStages(st.det)
		case DialogClose:
			stages = closeable(st.det)
		default:
			stages = collectStages(st.det)
		}
		prompt(key, nil)
		for i, sg := range stages {
			if i == maxDialogStages {
				break
			}
			text := sg.Title
			if st.d.Kind == DialogCollection && i == 0 {
				text += " · " + s.t(loc, "notify.projects.dlg.next", nil)
			}
			kb = append(kb, []LinkButton{s.answer(st, cut(text, 60), "t"+strconv.FormatInt(sg.ID, 10))})
		}
	default: // confirm
		lines, buttons, err := s.summary(ctx, st)
		if err != nil {
			return OutMessage{}, err
		}
		body = append(body, lines...)
		kb = append(kb, buttons)
	}
	kb = append(kb, []LinkButton{{Text: s.t(loc, "notify.projects.dlg.cancel", nil), Data: projButton("x", st.d.ProjectID, st.d.Seq)}})
	return OutMessage{HTML: true, Text: head + strings.Join(body, "\n"), Keyboard: kb}, nil
}

// suggestedFor is the suggested amount of the home a resident's "I contributed" is for.
func (s *ProjectService) suggestedFor(st *dlg) *int64 {
	if st.d.Kind != DialogContribute || st.data.PremiseID == nil {
		return nil
	}
	for _, pp := range st.det.Money.Premises {
		if pp.PremiseID == *st.data.PremiseID {
			return pp.Suggested
		}
	}
	return nil
}

// dialogWays are the ways a resident may say they paid: the kinds of the project's ways to pay, all four when it
// lists none (and always all four for the team).
func (s *ProjectService) dialogWays(st *dlg) []PayWayKind {
	all := []PayWayKind{PayJar, PayAccount, PayCash, PayOther}
	if st.d.Kind != DialogContribute || len(st.p().PayWays) == 0 {
		return all
	}
	var out []PayWayKind
	for _, k := range all {
		if slices.ContainsFunc(st.p().PayWays, func(w PayWay) bool { return w.Kind == k }) {
			out = append(out, k)
		}
	}
	return out
}

// summary is the last step: what will be saved, and the button that saves it.
func (s *ProjectService) summary(ctx context.Context, st *dlg) ([]string, []LinkButton, error) {
	loc, cur := st.loc, s.currency(ctx)
	money := func(v int64) string { return FormatMoney(loc, cur, v) }
	var lines []string
	line := func(key string, value string) {
		lines = append(lines, "<b>"+esc(s.t(loc, "notify.projects.dlg.field."+key, nil))+"</b>: "+esc(value))
	}
	source := func() error {
		if st.data.PremiseID == nil {
			line("source", st.data.OtherName)
			return nil
		}
		name, err := s.premiseText(ctx, loc, *st.data.PremiseID)
		if err != nil {
			return err
		}
		key := "source"
		if st.d.Kind == DialogContribute {
			key = "home"
		}
		line(key, name)
		return nil
	}
	day := func(d string) string {
		t, _ := ParseDay(d)
		return t.Format("02.01.2006")
	}
	way := func() { line("way", s.t(loc, wayKey(st.data.Way), nil)) }
	stage := func() {
		if name := s.stageName(st.det, st.data.StageID); name != "" {
			line("stage", name)
		}
	}
	files := func() {
		if len(st.data.Files) == 0 {
			line("files", s.t(loc, "notify.projects.dlg.none", nil))
			return
		}
		names := []string{}
		for _, f := range st.data.Files {
			names = append(names, f.Name)
		}
		line("files", strconv.Itoa(len(names))+" — "+strings.Join(names, ", "))
	}
	note := func() {
		if st.data.Note != nil && *st.data.Note != "" {
			line("note", *st.data.Note)
		}
	}
	save := func(key, value string) []LinkButton {
		return []LinkButton{s.answer(st, s.t(loc, key, nil), value)}
	}
	switch st.d.Kind {
	case DialogContribute:
		if err := source(); err != nil {
			return nil, nil, err
		}
		line("amount", money(st.data.Amount))
		way()
		note()
		lines = append(lines, "", esc(s.t(loc, "notify.projects.dlg.contributeHint", nil)))
		return lines, save("notify.projects.dlg.send", "ok"), nil
	case DialogRecord:
		if err := source(); err != nil {
			return nil, nil, err
		}
		line("amount", money(st.data.Amount))
		way()
		line("day", day(st.data.Day))
		if st.data.StageID == 0 {
			st.data.StageID = defaultStage(st.det.Stages).ID
		}
		stage()
		return lines, save("notify.projects.dlg.save", "ok"), nil
	case DialogExpense:
		line("what", st.data.What)
		line("amount", money(st.data.Amount))
		line("day", day(Day(s.Now())))
		stage()
		files()
		return lines, save("notify.projects.dlg.save", "ok"), nil
	case DialogClose:
		line("stage", s.stageName(st.det, st.data.StageID))
		line("status", s.t(loc, "notify.projects.status.state.done", nil))
		files()
		note()
		return lines, save("notify.projects.dlg.closeStage", "ok"), nil
	case DialogPost:
		names, err := s.labelNames(ctx, st.p().LabelIDs)
		if err != nil {
			return nil, nil, err
		}
		lines = append(lines, esc(s.t(loc, "notify.projects.dlg.postAsk", map[string]any{"Labels": strings.Join(names, ", ")})))
		return lines, []LinkButton{s.answer(st, s.t(loc, "notify.projects.dlg.post", nil), "ok"),
			s.answer(st, s.t(loc, "notify.projects.dlg.postPin", nil), "pin")}, nil
	default: // collection
		key, btn := "notify.projects.dlg.openAsk", "notify.projects.dlg.open"
		if !st.data.Open {
			key, btn = "notify.projects.dlg.closeAsk", "notify.projects.dlg.close"
		}
		data := map[string]any{"Stage": s.stageName(st.det, st.data.StageID)}
		if data["Stage"] == "" {
			key += "Project"
		}
		lines = append(lines, esc(s.t(loc, key, data)))
		return lines, save(btn, "ok"), nil
	}
}

// labelNames names labels for the post dialog.
func (s *ProjectService) labelNames(ctx context.Context, ids []int64) ([]string, error) {
	var out []string
	for _, id := range ids {
		l, err := s.R.Labels.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, l.Name)
	}
	return out, nil
}

// take applies one answer to the current step. done says the dialog's last step was answered (the caller then
// saves it); otherwise st.d.Step is the step to show next (the same one with st.errLine when the answer was not
// taken).
func (s *ProjectService) take(ctx context.Context, st *dlg, in dialogInput) (done bool, err error) {
	loc := st.loc
	fail := func(key string, data map[string]any) (bool, error) {
		st.errLine = s.t(loc, key, data)
		return false, nil
	}
	next := func() (bool, error) {
		st.d.Step = s.stepAfter(st, st.d.Step)
		return false, nil
	}
	if in.File != nil {
		if st.d.Step != "files" {
			return fail("notify.projects.dlg.err.noFiles", nil)
		}
		return s.takeFile(ctx, st, *in.File)
	}
	text := ""
	if in.Text != nil {
		text = strings.TrimSpace(*in.Text)
	}
	typed := in.Text != nil
	switch st.d.Step {
	case "premise":
		id, ok := strings.CutPrefix(in.Value, "p")
		n, err := strconv.ParseInt(id, 10, 64)
		if typed || !ok || err != nil || !slices.ContainsFunc(countedHomes(st.det), func(pp ProjectPremise) bool { return pp.PremiseID == n }) {
			return fail("notify.projects.dlg.err.buttons", nil)
		}
		st.data.PremiseID = &n
		return next()
	case "source":
		if in.Value == "o" {
			st.d.Step = "other"
			return false, nil
		}
		if typed {
			hits, err := s.findPremises(ctx, text)
			if err != nil {
				return false, err
			}
			st.data.Hits = hits
			if len(hits) == 0 {
				return fail("notify.projects.dlg.err.noPremise", map[string]any{"Number": text})
			}
			return false, nil // the same step, with the matches as buttons
		}
		id, ok := strings.CutPrefix(in.Value, "p")
		n, err := strconv.ParseInt(id, 10, 64)
		if !ok || err != nil || !slices.Contains(st.data.Hits, n) {
			return fail("notify.projects.dlg.err.buttons", nil)
		}
		st.data.PremiseID, st.data.Hits = &n, nil
		return next()
	case "other":
		name := cleanText(text)
		if !typed || name == "" || utf8.RuneCountInString(name) > maxOtherSourceName {
			return fail("notify.projects.dlg.err.length", map[string]any{"Max": maxOtherSourceName})
		}
		st.data.OtherName = name
		return next()
	case "amount":
		if in.Value == "s" {
			if sg := s.suggestedFor(st); sg != nil {
				st.data.Amount = *sg
				return next()
			}
		}
		v, ok := parseAmount(text, maxTarget)
		if !typed || !ok {
			return fail("notify.projects.dlg.err.amount", map[string]any{"Example": FormatMoney(loc, s.currency(ctx), 50000)})
		}
		st.data.Amount = v
		return next()
	case "way":
		w := PayWayKind(in.Value)
		if typed || !slices.Contains(s.dialogWays(st), w) {
			return fail("notify.projects.dlg.err.buttons", nil)
		}
		st.data.Way = w
		return next()
	case "note":
		limit := maxContribNote
		if st.d.Kind == DialogClose {
			limit = maxClosingNote
		}
		if in.Value == "skip" {
			st.data.Note = ptrTo("")
			return next()
		}
		if !typed || utf8.RuneCountInString(text) > limit {
			return fail("notify.projects.dlg.err.length", map[string]any{"Max": limit})
		}
		st.data.Note = &text
		return next()
	case "day":
		today := s.Now()
		switch in.Value {
		case "today":
			st.data.Day = Day(today)
		case "yesterday":
			st.data.Day = Day(today.AddDate(0, 0, -1))
		default:
			d, ok := parseTypedDay(text, today)
			if !typed || !ok {
				return fail("notify.projects.dlg.err.day", nil)
			}
			if d > Day(today) {
				return fail("notify.projects.dlg.err.future", nil)
			}
			st.data.Day = d
		}
		return next()
	case "what":
		what := cleanText(text)
		if !typed || what == "" || utf8.RuneCountInString(what) > maxExpenseWhat {
			return fail("notify.projects.dlg.err.length", map[string]any{"Max": maxExpenseWhat})
		}
		st.data.What = what
		return next()
	case "files":
		switch {
		case in.Value == "done" && len(st.data.Files) > 0, in.Value == "nofile" && st.d.Kind == DialogExpense,
			in.Value == "skip" && st.d.Kind == DialogClose:
			return next()
		case typed:
			return fail("notify.projects.dlg.err.sendFiles", nil)
		}
		return fail("notify.projects.dlg.err.buttons", nil)
	case "stage":
		id, ok := strings.CutPrefix(in.Value, "t")
		n, err := strconv.ParseInt(id, 10, 64)
		var allowed []ProjectStage
		switch st.d.Kind {
		case DialogExpense:
			allowed = expenseStages(st.det)
		case DialogClose:
			allowed = closeable(st.det)
		default:
			allowed = collectStages(st.det)
		}
		if typed || !ok || err != nil || !slices.ContainsFunc(allowed, func(sg ProjectStage) bool { return sg.ID == n }) {
			return fail("notify.projects.dlg.err.buttons", nil)
		}
		st.data.StageID = n
		return next()
	default: // confirm
		pin := in.Value == "pin" && st.d.Kind == DialogPost
		if typed || (in.Value != "ok" && !pin) {
			return fail("notify.projects.dlg.err.buttons", nil)
		}
		st.data.Pin = in.Value == "pin"
		return true, nil
	}
}

// findPremises finds the premises whose number starts with what was typed, in the whole community (§9.1): every
// type, houses that are not archived, exact matches first.
func (s *ProjectService) findPremises(ctx context.Context, q string) ([]int64, error) {
	q = strings.TrimSpace(q)
	if q == "" || utf8.RuneCountInString(q) > 20 {
		return nil, nil
	}
	ps, _, err := s.R.Premises.List(ctx, PremiseFilter{Query: q, ActiveHouses: true, Limit: maxPremiseHits})
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.ID)
	}
	return out, nil
}

// fetcher is the messenger that reads files people send.
func (s *ProjectService) fetcher(messenger string) (FileFetcher, bool) {
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return nil, false
	}
	f, ok := ms.(FileFetcher)
	return f, ok
}

// takeFile adds a file to the dialog after the upload's checks: count, size, type by its bytes.
func (s *ProjectService) takeFile(ctx context.Context, st *dlg, f IncomingFile) (bool, error) {
	limit := maxExpenseFiles
	if st.d.Kind == DialogClose {
		limit = maxClosingFiles
		if _, byStage, err := s.projectFiles(ctx, st.d.ProjectID); err != nil {
			return false, err
		} else if st.data.StageID != 0 {
			limit -= len(byStage[st.data.StageID])
		}
	}
	fail := func(key string) (bool, error) {
		st.errLine = s.t(st.loc, key, map[string]any{"Max": limit})
		return false, nil
	}
	if len(st.data.Files) >= limit {
		return fail("notify.projects.dlg.err.tooManyFiles")
	}
	if f.Size > MaxDocumentSize {
		return fail("notify.projects.dlg.err.fileSize")
	}
	fetch, ok := s.fetcher(st.d.Messenger)
	if !ok {
		return fail("notify.projects.dlg.err.fetch")
	}
	data, err := fetch.FetchFile(ctx, f.ID, MaxDocumentSize)
	switch {
	case errors.Is(err, ErrFileTooBig):
		return fail("notify.projects.dlg.err.fileSize")
	case err != nil:
		return fail("notify.projects.dlg.err.fetch")
	}
	name := f.Name
	if f.Photo || name == "" {
		name = "photo-" + strconv.Itoa(len(st.data.Files)+1) + ".jpg"
	}
	v := validation{}
	_, name = checkDocumentFile(v, "files", data, name)
	if err := v.err(); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) && ve.Fields["files"] == "size" {
			return fail("notify.projects.dlg.err.fileSize")
		}
		return fail("notify.projects.dlg.err.fileType")
	}
	st.data.Files = append(st.data.Files, dialogFile{ID: f.ID, Name: name})
	return false, nil
}

// uploads fetches the dialog's files again for the save.
func (s *ProjectService) uploads(ctx context.Context, st *dlg) ([]UploadFile, error) {
	if len(st.data.Files) == 0 {
		return nil, nil
	}
	fetch, ok := s.fetcher(st.d.Messenger)
	if !ok {
		return nil, ErrTryLater
	}
	out := make([]UploadFile, 0, len(st.data.Files))
	for _, f := range st.data.Files {
		data, err := fetch.FetchFile(ctx, f.ID, MaxDocumentSize)
		if err != nil {
			return nil, err
		}
		out = append(out, UploadFile{Name: f.Name, Data: data})
	}
	return out, nil
}

// finish makes the dialog's domain call and returns what the dialog's message becomes. retry says the call did not
// go through for a reason that may pass (the files could not be read): the dialog stays at its last step.
func (s *ProjectService) finish(ctx context.Context, st *dlg) (m OutMessage, retry bool, err error) {
	loc, pid, u, a := st.loc, st.d.ProjectID, st.u, Actor{UserID: &st.u.ID}
	cur := s.currency(ctx)
	money := func(v int64) string { return FormatMoney(loc, cur, v) }
	done := func(key string, data map[string]any, again string) OutMessage {
		m := s.noticeMessage(loc, s.t(loc, key, data), pid)
		if again != "" {
			m.Keyboard = [][]LinkButton{{{Text: s.t(loc, "notify.projects.dlg.again."+st.d.Kind, nil), Data: projButton("d", again, pid)},
				m.Keyboard[0][0]}}
		}
		return m
	}
	var files []UploadFile
	if st.d.Kind == DialogExpense || st.d.Kind == DialogClose {
		if files, err = s.uploads(ctx, st); err != nil {
			st.errLine = s.t(loc, "notify.projects.dlg.err.fetch", nil)
			return OutMessage{}, true, nil
		}
	}
	switch st.d.Kind {
	case DialogContribute:
		in := ContributionInput{PremiseID: st.data.PremiseID, Amount: st.data.Amount, Way: st.data.Way}
		if st.data.Note != nil {
			in.Note = *st.data.Note
		}
		_, err = s.Submit(ctx, pid, in, CabinetUser(u), a)
		if err == nil {
			return done("notify.projects.dlg.done.contribute", map[string]any{"Amount": money(st.data.Amount)}, ""), false, nil
		}
	case DialogRecord:
		in := ContributionInput{StageID: st.data.StageID, PremiseID: st.data.PremiseID, OtherName: st.data.OtherName, Amount: st.data.Amount,
			Way: st.data.Way, Day: st.data.Day}
		var c Contribution
		if c, err = s.Record(ctx, pid, in, u, a); err == nil {
			src, err := s.sourceText(ctx, loc, c)
			if err != nil {
				return OutMessage{}, false, err
			}
			return done("notify.projects.dlg.done.record", map[string]any{"Source": src, "Amount": money(c.Amount)}, "r"), false, nil
		}
	case DialogExpense:
		var e Expense
		if e, err = s.AddExpense(ctx, pid, ExpenseInput{StageID: st.data.StageID, What: st.data.What, Amount: st.data.Amount, Files: files}, u, a); err == nil {
			return done("notify.projects.dlg.done.expense", map[string]any{"What": e.What, "Amount": money(e.Amount), "N": len(e.Files)}, "e"), false, nil
		}
	case DialogClose:
		var sg ProjectStage
		if sg, err = s.CloseStage(ctx, pid, st.data.StageID, ClosingInput{Note: st.data.Note, Files: files}, u, a); err == nil {
			return done("notify.projects.dlg.done.close", map[string]any{"Stage": sg.Title}, ""), false, nil
		}
	case DialogPost:
		var n int
		if n, err = s.PostStatus(ctx, pid, st.data.Pin, u, a); err == nil {
			return s.noticeMessage(loc, s.I18n.T(loc, "notify.projects.dlg.posted", map[string]any{"N": n}, n), pid), false, nil
		}
	case DialogCollection:
		open := st.data.Open
		if st.det.HiddenStage() != nil && st.det.HiddenStage().ID == st.data.StageID {
			_, err = s.Update(ctx, pid, ProjectInput{Collection: &StageInput{CollectionOpen: &open}}, u, a)
		} else {
			_, err = s.UpdateStage(ctx, pid, st.data.StageID, StageInput{CollectionOpen: &open}, u, a)
		}
		if err == nil {
			key := "notify.projects.dlg.done.opened"
			if !open {
				key = "notify.projects.dlg.done.closed"
			}
			return done(key, nil, ""), false, nil
		}
	}
	key := s.finishError(err)
	if key == "" {
		return OutMessage{}, false, err
	}
	return s.noticeMessage(loc, s.t(loc, key, nil), pid), false, nil
}

// finishError is the text key of a refusal the domain call gave ("" for an error that is not one).
func (s *ProjectService) finishError(err error) string {
	var ve *ValidationError
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrResidentsOnly), errors.Is(err, ErrModuleOff):
		return "notify.projects.bot.noAccess"
	case errors.Is(err, ErrProjectFinished):
		return "notify.projects.dlg.finished"
	case errors.Is(err, ErrCollectionOff):
		return "notify.projects.dlg.collectionOff"
	case errors.Is(err, ErrExpensesOff):
		return "notify.projects.dlg.expensesOff"
	case errors.Is(err, ErrProjectDraft):
		return "notify.projects.start.unavailable"
	case errors.Is(err, ErrRateLimited):
		return "notify.projects.dlg.rateLimited"
	case errors.Is(err, ErrTryLater):
		return "notify.projects.dlg.tryLater"
	case errors.As(err, &ve):
		switch {
		case ve.Fields["collection"] == "closed":
			return "notify.projects.dlg.collectionClosed"
		case ve.Fields["collection"] == "off":
			return "notify.projects.dlg.collectionOff"
		case ve.Fields["contribution"] == "too_many_pending":
			return "notify.projects.dlg.tooManyPending"
		case ve.Fields["premiseId"] == "not_yours":
			return "notify.projects.dlg.notCounted"
		case ve.Fields["labelIds"] == "required":
			return "notify.projects.dlg.noLabels"
		case ve.Fields["labelIds"] == "no_chats":
			return "notify.projects.dlg.noChats"
		case ve.Fields["collectionOpen"] == "open_elsewhere":
			return "notify.projects.dlg.openElsewhere"
		case ve.Fields["files"] == "too_many":
			return "notify.projects.dlg.err.tooManyFilesSaved"
		}
		return "notify.projects.dlg.invalid"
	}
	return ""
}

// saveDialog stores the dialog with its current message, its time renewed.
func (s *ProjectService) saveDialog(ctx context.Context, st *dlg, messageID, text string) error {
	raw, err := json.Marshal(st.data)
	if err != nil {
		return err
	}
	st.d.Data, st.d.MessageID, st.d.MessageText, st.d.Until = string(raw), messageID, text, s.Now().Add(ProjectDialogTime)
	return s.R.Projects.SaveDialog(ctx, st.d)
}

// beginDialog starts a dialog from a card's button: the card's message becomes its first step.
func (s *ProjectService) beginDialog(ctx context.Context, messenger, externalID, messageID string, u User, loc, kind string, pid int64) (ButtonReply, error) {
	st := &dlg{u: u, loc: loc, d: ProjectDialog{Messenger: messenger, ExternalID: externalID, UserID: u.ID, ProjectID: pid, Kind: kind,
		ChatID: externalID, Seq: s.Now().UnixMilli()}}
	if old, err := s.R.Projects.Dialog(ctx, messenger, externalID); err == nil && old.Seq >= st.d.Seq {
		st.d.Seq = old.Seq + 1
	}
	refusal, err := s.dialogLoad(ctx, st)
	if err == nil && refusal == "" {
		st.d.Step, refusal = s.prefill(st)
	}
	if err != nil {
		return ButtonReply{}, err
	}
	if refusal != "" {
		m, err := s.card(ctx, u, loc, pid)
		return cardReply(m, s.t(loc, refusal, nil)), err
	}
	// The bot now waits for this dialog's answers only.
	if err := s.R.Contributions.DropWait(ctx, messenger, externalID); err != nil {
		return ButtonReply{}, err
	}
	m, err := s.view(ctx, st)
	if err != nil {
		return ButtonReply{}, err
	}
	if err := s.saveDialog(ctx, st, messageID, m.Text); err != nil {
		return ButtonReply{}, err
	}
	return cardReply(m, ""), nil
}

// loadDialog reads the person's dialog into st; ErrNotFound when none.
func (s *ProjectService) loadDialog(ctx context.Context, messenger, externalID string, u User, loc string) (*dlg, error) {
	d, err := s.R.Projects.Dialog(ctx, messenger, externalID)
	if err != nil {
		return nil, err
	}
	st := &dlg{d: d, u: u, loc: loc}
	if err := json.Unmarshal([]byte(d.Data), &st.data); err != nil {
		st.data = dialogData{}
	}
	return st, nil
}

// pressDialog answers a press of a dialog's button (an answer or Cancel).
func (s *ProjectService) pressDialog(ctx context.Context, messenger, externalID, messageID string, u User, loc string, b projPress) (ButtonReply, error) {
	st, err := s.loadDialog(ctx, messenger, externalID, u, loc)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return ButtonReply{}, err
	}
	toCard := func(toastKey string) (ButtonReply, error) {
		m, err := s.card(ctx, u, loc, b.ProjectID)
		return cardReply(m, s.t(loc, toastKey, nil)), err
	}
	if st == nil || st.d.Seq != b.Arg || st.d.ProjectID != b.ProjectID || st.d.UserID != u.ID {
		m := s.noticeMessage(loc, s.t(loc, "notify.projects.dlg.stale", nil), b.ProjectID)
		return cardReply(m, ""), nil
	}
	if !s.Now().Before(st.d.Until) {
		if err := s.R.Projects.DropDialog(ctx, messenger, externalID); err != nil {
			return ButtonReply{}, err
		}
		return toCard("notify.projects.dlg.timeout")
	}
	if b.Op == "x" {
		if err := s.R.Projects.DropDialog(ctx, messenger, externalID); err != nil {
			return ButtonReply{}, err
		}
		return toCard("notify.projects.dlg.cancelled")
	}
	m, err := s.step(ctx, st, dialogInput{Value: b.Value}, messageID)
	return cardReply(m, ""), err
}

// step takes one answer and returns what the dialog's message becomes: the next step, the result, or a refusal.
// messageID is the message that shows it ("" when the caller sends it as a new one and stores its id itself).
func (s *ProjectService) step(ctx context.Context, st *dlg, in dialogInput, messageID string) (OutMessage, error) {
	refusal, err := s.dialogLoad(ctx, st)
	if err != nil {
		return OutMessage{}, err
	}
	if refusal != "" {
		if err := s.R.Projects.DropDialog(ctx, st.d.Messenger, st.d.ExternalID); err != nil {
			return OutMessage{}, err
		}
		return s.noticeMessage(st.loc, s.t(st.loc, refusal, nil), st.d.ProjectID), nil
	}
	done, err := s.take(ctx, st, in)
	if err != nil {
		return OutMessage{}, err
	}
	if done {
		m, retry, err := s.finish(ctx, st)
		if err != nil {
			return OutMessage{}, err
		}
		if !retry {
			return m, s.R.Projects.DropDialog(ctx, st.d.Messenger, st.d.ExternalID)
		}
	}
	st.d.Seq++
	m, err := s.view(ctx, st)
	if err != nil {
		return OutMessage{}, err
	}
	return m, s.saveDialog(ctx, st, messageID, m.Text)
}

// typed takes a typed text or a file for the person's dialog: the previous step's message loses its buttons and the
// next step comes as a new message. False when the person has no dialog.
func (s *ProjectService) typed(ctx context.Context, messenger, externalID string, in dialogInput) (bool, error) {
	u, err := s.botUser(ctx, messenger, externalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	loc := s.userLoc(ctx, u)
	st, err := s.loadDialog(ctx, messenger, externalID, u, loc)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if st.d.UserID != u.ID {
		return false, s.R.Projects.DropDialog(ctx, messenger, externalID)
	}
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return true, err
	}
	chat := Destination{ChatID: st.d.ChatID}
	if st.d.MessageID != "" {
		// Its buttons go: the answer is below it now. A failed edit only leaves old buttons, which are stale.
		_ = ms.Edit(ctx, chat, st.d.MessageID, OutMessage{HTML: true, Text: st.d.MessageText, Keyboard: [][]LinkButton{}})
	}
	var m OutMessage
	if !s.Now().Before(st.d.Until) {
		if err := s.R.Projects.DropDialog(ctx, messenger, externalID); err != nil {
			return true, err
		}
		m = s.noticeMessage(loc, s.t(loc, "notify.projects.dlg.timeoutText", nil), st.d.ProjectID)
		_, err := ms.Send(ctx, chat, m)
		return true, err
	}
	if m, err = s.step(ctx, st, in, ""); err != nil {
		return true, err
	}
	sent, err := ms.Send(ctx, chat, m)
	if err != nil {
		return true, err
	}
	// The step stored the dialog without a message id: the new message is its message now.
	if d, err := s.R.Projects.Dialog(ctx, messenger, externalID); err == nil && d.Seq == st.d.Seq {
		d.MessageID = sent.ID
		return true, s.R.Projects.SaveDialog(ctx, d)
	}
	return true, nil
}

// OnFile takes a photo or a document someone sent the bot for their dialog's files step.
func (s *ProjectService) OnFile(ctx context.Context, messenger, fromExternalID string, f IncomingFile) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, ProjectsCode); err != nil || !on || s.I18n == nil {
		return false, err
	}
	s.dialogMu.Lock()
	defer s.dialogMu.Unlock()
	return s.typed(ctx, messenger, fromExternalID, dialogInput{File: &f})
}
