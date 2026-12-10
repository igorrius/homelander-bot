package domain

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The project report (reports design §5.2, §5.2.1): about the whole project, as the chat status message shows it.
// With the collection on it is the collection report — collected of the stages' targets, who contributed by
// section, bars per stage, the grid of premises and the per-flat table by level, expenses; with it off, the
// progress report — status, progress, stages with their states and closing dates, spent. Every privacy rule of the
// open level is decided here; who gets which level and file is ProjectAccess.ReportLevels / ReportFormats.

// minSectionSum is the fewest premises of a section that must have contributed for its sum to show at the open
// level (design §5, call 2).
const minSectionSum = 3

// Locale is the community's language: texts for chats, and for people who chose none.
func (s *ProjectService) Locale(ctx context.Context) string { return s.locale(ctx) }

// Report is project id's report for u at level as format (the format is checked against the person's files), with
// every text in lang.
func (s *ProjectService) Report(ctx context.Context, id int64, level ReportLevel, format, lang string, u User) (Report, error) {
	p, acc, err := s.authorize(ctx, id, u, OpProjectView)
	if err != nil {
		return Report{}, err
	}
	if err := acc.CanReport(p, level, format); err != nil {
		return Report{}, err
	}
	return s.BuildReport(ctx, p, level, lang)
}

// ReportExported writes a closed-level download of project id's report to the audit log; the open level is what
// residents see anyway and is not logged.
func (s *ProjectService) ReportExported(ctx context.Context, a Actor, id int64, level ReportLevel, format string) error {
	if level != ReportClosed {
		return nil
	}
	return s.audit(ctx, a, ActReportExported, id, map[string]any{"kind": string(ReportProject), "level": string(level), "format": format})
}

// reportTable says whether the project's report has the grid and the per-flat table at a level: with the collection
// on, at the closed level or with Open collection.
func (p Project) reportTable(closed bool) bool {
	return p.CollectionOn && (closed || p.ShowContributors)
}

// BuildReport builds p's report at a level in lang, whoever asks: the caller checks who may have it. A draft has
// none (ErrProjectDraft).
func (s *ProjectService) BuildReport(ctx context.Context, p Project, level ReportLevel, lang string) (Report, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return Report{}, err
	}
	if !p.Published() {
		return Report{}, ErrProjectDraft
	}
	// The public view of the project: the same totals the status message posts to the chats.
	d, err := s.detail(ctx, p, ProjectAccess{})
	if err != nil {
		return Report{}, err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return Report{}, err
	}
	site, err := s.R.Site.Get(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Report{}, err
	}
	b := &projectReport{s: s, ctx: ctx, p: p, d: d, lang: lang, closed: level == ReportClosed, houses: map[int64]string{}}
	r := Report{Kind: ReportProject, Title: p.Title, Community: reportCommunity(site, lang), Generated: s.Now(), Level: level,
		Lang: lang, Currency: set.Currency, Location: b.zone()}
	if r.Subtitle, err = b.subtitle(); err != nil {
		return Report{}, err
	}
	if p.CollectionOn {
		err = b.collection(&r)
	} else {
		err = b.progress(&r)
	}
	if err != nil {
		return Report{}, err
	}
	if err := b.expenses(&r); err != nil {
		return Report{}, err
	}
	r.KPIs = append(r.KPIs, b.after...)
	return r, nil
}

// projectReport builds one report.
type projectReport struct {
	s      *ProjectService
	ctx    context.Context
	p      Project
	d      ProjectDetail
	lang   string
	closed bool
	houses map[int64]string
	// after are KPIs that go after the expenses' (the card shows the first four).
	after []KPI
}

func (b *projectReport) t(key string, data map[string]any) string { return b.s.t(b.lang, key, data) }

func (b *projectReport) zone() *time.Location {
	if b.s.Location != nil {
		return b.s.Location
	}
	return time.Local
}

// date writes a time as a day in the community's zone.
func (b *projectReport) date(t time.Time) string {
	if b.lang == "en" {
		return t.In(b.zone()).Format("2 Jan 2006")
	}
	return t.In(b.zone()).Format("02.01.2006")
}

// day writes a "YYYY-MM-DD" day as date does ("" stays "").
func (b *projectReport) day(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	if b.lang == "en" {
		return t.Format("2 Jan 2006")
	}
	return t.Format("02.01.2006")
}

func (b *projectReport) status(st ProjectStatus) string {
	return b.t("notify.projects.status.state."+string(st), nil)
}

// house is a house's name; house 0 is the community premises.
func (b *projectReport) house(id int64) (string, error) {
	if id == 0 {
		return b.t("report.project.common", nil), nil
	}
	if n, ok := b.houses[id]; ok {
		return n, nil
	}
	h, err := b.s.R.Houses.Get(b.ctx, id)
	if errors.Is(err, ErrNotFound) {
		err = nil
	}
	b.houses[id] = h.Name
	return h.Name, err
}

// subtitle is who the project is for, its status and how far the work is.
func (b *projectReport) subtitle() (string, error) {
	scope, err := b.s.ScopeText(b.ctx, b.lang, b.p)
	if err != nil {
		return "", err
	}
	parts := []string{}
	if scope != "" {
		parts = append(parts, scope)
	}
	if b.p.CollectionOn {
		// The progress report says the status in its facts.
		parts = append(parts, b.status(b.p.Status))
	}
	if pr := b.d.Progress(); pr != nil {
		if pr.FromStages {
			parts = append(parts, b.t("report.project.stagesDone", map[string]any{"Done": pr.Done, "Total": pr.Total}))
		} else {
			parts = append(parts, b.t("report.project.percent", map[string]any{"Percent": pr.Percent}))
		}
	}
	return strings.Join(parts, " · "), nil
}

// collecting reports whether a collection is open now, as the status message and the cabinet say it.
func (b *projectReport) collecting() bool {
	return b.d.Money.Open != nil && b.p.Published() && !b.p.Status.Finished()
}

// premiseMoney is one premise's money to the project.
type premiseMoney struct {
	confirmed, pending int64
	byStage            map[int64]int64 // confirmed, by stage
}

// reportSection is the premises of one entrance, or of a house's premises in no entrance, or the community's.
type reportSection struct {
	house, entrance int64
	number          int
	name            string
	premises        int   // in scope
	contributed     int   // of them with confirmed money
	sum             int64 // their confirmed money
}

// collection fills the collection report (§5.2).
func (b *projectReport) collection(r *Report) error {
	d, p := b.d, b.p
	tot := d.Money.Totals
	target := stagesTarget(d.Stages)
	hasTarget := target != nil && *target > 0

	// Facts: the premises that count, each premise's money, and the premises behind both.
	ids, err := b.s.R.Contributions.CountedPremises(b.ctx, ScopeOf(p))
	if err != nil {
		return err
	}
	rows, err := b.s.R.Contributions.PremiseMoney(b.ctx, p.ID)
	if err != nil {
		return err
	}
	money := map[int64]*premiseMoney{}
	all := slices.Clone(ids)
	for _, m := range rows {
		pm := money[m.PremiseID]
		if pm == nil {
			pm = &premiseMoney{byStage: map[int64]int64{}}
			money[m.PremiseID] = pm
			all = append(all, m.PremiseID)
		}
		pm.confirmed += m.Confirmed
		pm.pending += m.Pending
		pm.byStage[m.StageID] += m.Confirmed
	}
	premises, err := b.s.R.Premises.GetMany(b.ctx, all)
	if err != nil {
		return err
	}
	inScope := map[int64]bool{}
	for _, id := range ids {
		inScope[id] = true
	}
	contributors := 0 // every premise with confirmed money, in scope or not
	outside := false
	for id, m := range money {
		if m.confirmed > 0 {
			contributors++
			if !inScope[id] {
				outside = true
			}
		}
	}

	// KPIs: collected (of the target), contributed of counted, the collection open now, pending (closed).
	k := KPI{Label: b.t("report.project.collected", nil), Value: Money(tot.Collected), Tone: ToneDone}
	if hasTarget {
		k.Of = &Amount{V: *target, Unit: UnitMoney}
	}
	r.KPIs = append(r.KPIs, k)
	if d.Counted > 0 {
		r.KPIs = append(r.KPIs, KPI{Label: b.t("report.project.contributed", nil), Value: Count(tot.Contributed),
			Of: &Amount{V: int64(d.Counted)}, Tone: ToneDone})
	}
	if st := d.Money.Open; b.collecting() && !st.Hidden {
		k := KPI{Label: b.t("report.project.collectingFor", map[string]any{"Stage": st.Title}), Value: Money(d.Money.Stages[st.ID].Collected),
			Tone: ToneAccent}
		if st.Target != nil && *st.Target > 0 {
			k.Of = &Amount{V: *st.Target, Unit: UnitMoney}
		}
		r.KPIs = append(r.KPIs, k)
	}
	if b.closed {
		sums, err := b.s.R.Contributions.Sums(b.ctx, p.ID)
		if err != nil {
			return err
		}
		var pending int64
		for _, sm := range sums {
			pending += sm.Pending
		}
		// Last: the card shows four KPIs, and the grid already paints the premises waiting.
		b.after = append(b.after, KPI{Label: b.t("report.project.pending", nil), Value: Money(pending), Tone: TonePending})
	}

	// The donut: money against the target, or premises without one.
	if hasTarget {
		dn := &Donut{Title: b.t("report.project.collected", nil), Unit: UnitMoney,
			Center: SharePercent(float64(tot.Collected), float64(*target))}
		dn.Parts = append(dn.Parts, DonutPart{Label: b.t("report.project.fromPremises", nil), Value: tot.Collected - tot.OtherSources, Tone: ToneDone})
		if tot.OtherSources > 0 {
			dn.Parts = append(dn.Parts, DonutPart{Label: b.t("report.project.otherSources", nil), Value: tot.OtherSources, Tone: ToneAccent})
		}
		dn.Parts = append(dn.Parts, DonutPart{Label: b.t("report.project.toCollect", nil), Value: max(*target-tot.Collected, 0), Tone: ToneNone})
		r.Donut = dn
	} else if d.Counted > 0 {
		r.Donut = &Donut{Title: b.t("report.project.contributed", nil), Parts: []DonutPart{
			{Label: b.t("report.project.contributedPart", nil), Value: int64(tot.Contributed), Tone: ToneDone},
			{Label: b.t("report.project.notContributed", nil), Value: int64(max(d.Counted-tot.Contributed, 0)), Tone: ToneNone},
		}}
		if tot.OtherSources > 0 {
			r.Notes = append(r.Notes, b.t("report.project.note.otherSources", map[string]any{
				"Sum": FormatMoney(b.lang, r.Currency, tot.OtherSources)}))
		}
	}

	// Sections, ranked.
	folded, hidden, err := b.ranking(r, ids, premises, money, contributors)
	if err != nil {
		return err
	}

	// Bars per stage.
	if bars := b.stageBars(); len(bars.Rows) > 0 {
		r.Bars = append(r.Bars, bars)
	}

	// Who contributed, premise by premise: the closed level, or the open one with Open collection.
	listed := map[int64]bool{}
	consentHides := false
	if p.reportTable(b.closed) {
		var given []int64
		for _, id := range ids {
			if m := money[id]; m != nil && m.confirmed > 0 {
				given = append(given, id)
			}
		}
		shown := given
		if !b.closed {
			if shown, err = b.s.listedContributors(b.ctx, given); err != nil {
				return err
			}
		}
		for _, id := range shown {
			listed[id] = true
		}
		consentHides = len(shown) < len(given)
		if err := b.grids(r, ids, premises, money, listed, consentHides); err != nil {
			return err
		}
		if err := b.table(r, ids, premises, money, listed); err != nil {
			return err
		}
	}

	note := func(key string) { r.Notes = append(r.Notes, b.t("report.project.note."+key, nil)) }
	if !b.closed && !p.ShowContributors {
		note("noGrid")
	}
	if consentHides {
		note("consent")
	}
	if folded {
		note("folded")
	}
	if hidden {
		note("hiddenSums")
	}
	if outside {
		note("outside")
	}
	if b.closed && b.suggests() {
		r.Notes = append(r.Notes, b.t("report.project.note.suggested", map[string]any{"Stage": b.openName()}))
	}
	return nil
}

// openName is the open collection's name: its stage's title, or the project's own collection.
func (b *projectReport) openName() string {
	if st := b.d.Money.Open; st != nil && !st.Hidden {
		return st.Title
	}
	return b.t("report.project.ownCollection", nil)
}

// sectionOf is a premise's section key.
func sectionOf(pr Premise) (house, entrance int64) {
	if pr.EntranceID != nil {
		entrance = *pr.EntranceID
	}
	return pr.HouseID, entrance
}

// sections splits the premises in scope: houses by id (the community premises last), a house's entrances by
// number and its premises in no entrance after them.
func (b *projectReport) sections(ids []int64, premises map[int64]Premise, money map[int64]*premiseMoney) []*reportSection {
	type key struct{ house, entrance int64 }
	by := map[key]*reportSection{}
	var out []*reportSection
	for _, id := range ids {
		pr, ok := premises[id]
		if !ok {
			continue
		}
		h, e := sectionOf(pr)
		sec := by[key{h, e}]
		if sec == nil {
			sec = &reportSection{house: h, entrance: e, number: pr.EntranceNumber, name: pr.EntranceName}
			by[key{h, e}] = sec
			out = append(out, sec)
		}
		sec.premises++
		if m := money[id]; m != nil && m.confirmed > 0 {
			sec.contributed++
			sec.sum += m.confirmed
		}
	}
	last := func(id int64) int64 {
		if id == 0 {
			return 1 << 62
		}
		return id
	}
	slices.SortFunc(out, func(a, c *reportSection) int {
		if x := cmp.Compare(last(a.house), last(c.house)); x != 0 {
			return x
		}
		if (a.entrance == 0) != (c.entrance == 0) {
			if a.entrance == 0 {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.number, c.number)
	})
	return out
}

// ranking sets the sections by the share of premises that contributed, with their sums. The open level folds
// sections with fewer than minOpenSection premises into "Other" (left out when even together they are fewer) and
// shows a sum only where at least minSectionSum premises contributed — and hides more sums while the money
// nobody can see would be that of one or two premises (it is the total less the sums shown). It reports whether
// sections were folded and whether sums were hidden.
func (b *projectReport) ranking(r *Report, ids []int64, premises map[int64]Premise, money map[int64]*premiseMoney, contributors int) (bool, bool, error) {
	secs := b.sections(ids, premises, money)
	houses := map[int64]bool{}
	for _, s := range secs {
		houses[s.house] = true
	}
	withEntrance, without := false, false
	for _, s := range secs {
		if s.house == 0 || (!b.closed && s.premises < minOpenSection) {
			continue
		}
		if s.entrance != 0 {
			withEntrance = true
		} else {
			without = true
		}
	}
	title := "report.project.byHouse"
	switch {
	case withEntrance && without:
		title = "report.project.bySection"
	case withEntrance:
		title = "report.project.byEntrance"
	}
	type row struct {
		RankRow
		sum   int64
		other bool
	}
	var rows []row
	other := row{RankRow: RankRow{Section: b.t("report.project.otherSections", nil)}, other: true}
	folded := false
	for _, s := range secs {
		name, err := b.house(s.house)
		if err != nil {
			return false, false, err
		}
		if s.entrance != 0 {
			label := EntranceLabel(b.s.I18n, b.lang, s.number, s.name)
			if len(houses) == 1 {
				name = upperFirst(label)
			} else {
				name += ", " + label
			}
		}
		if !b.closed && s.premises < minOpenSection {
			other.Done += s.contributed
			other.Of += s.premises
			other.sum += s.sum
			folded = true
			continue
		}
		rows = append(rows, row{RankRow: RankRow{Section: name, Done: s.contributed, Of: s.premises}, sum: s.sum})
	}
	if folded && other.Of >= minOpenSection {
		rows = append(rows, other)
	}
	hidden := false
	if !b.closed {
		// A sum shows only with enough contributors; then, while the hidden money is that of one or two
		// premises, the shown sum of the section with the fewest contributors is hidden too.
		shown := 0
		for i := range rows {
			if rows[i].Done >= minSectionSum {
				shown += rows[i].Done
			} else {
				rows[i].ValueHidden = true
			}
		}
		for rest := contributors - shown; rest > 0 && rest < minSectionSum; rest = contributors - shown {
			pick := -1
			for i := range rows {
				if !rows[i].ValueHidden && (pick < 0 || rows[i].Done < rows[pick].Done) {
					pick = i
				}
			}
			if pick < 0 {
				break
			}
			rows[pick].ValueHidden = true
			shown -= rows[pick].Done
		}
		for _, x := range rows {
			hidden = hidden || (x.ValueHidden && x.Done > 0)
		}
	}
	rk := &Ranking{Title: b.t(title, nil)}
	var last *RankRow
	for _, x := range rows {
		rr := x.RankRow
		if !rr.ValueHidden {
			rr.Value = new(Money(x.sum))
		}
		if x.other {
			last = &rr
			continue
		}
		rk.Rows = append(rk.Rows, rr)
	}
	SortRanking(rk.Rows)
	if last != nil {
		rk.Rows = append(rk.Rows, *last)
	}
	if len(rk.Rows) > 0 {
		r.Ranking = rk
	}
	return folded, hidden, nil
}

// stageTone paints a stage by where it is.
func stageTone(st ProjectStage) Tone {
	switch {
	case st.Status == ProjectDone:
		return ToneDone
	case st.CollectionOpen:
		return ToneAccent
	case st.Status == ProjectExecution:
		return TonePartial
	}
	return ToneNone
}

// stageBars are the visible stages' money: collected of the target, the status as the note.
func (b *projectReport) stageBars() Bars {
	bars := Bars{Title: b.t("report.project.stages", nil), Unit: UnitMoney}
	for _, st := range b.d.VisibleStages() {
		bar := Bar{Label: st.Title, Value: b.d.Money.Stages[st.ID].Collected, Tone: stageTone(st), Note: b.status(st.Status)}
		if st.Target != nil && *st.Target > 0 {
			bar.Of = *st.Target
		}
		if st.CollectionOpen && b.collecting() {
			bar.Note = b.t("report.project.collectingNow", nil)
		}
		bars.Rows = append(bars.Rows, bar)
	}
	return bars
}

// ordered are premise ids by house (the community premises last), then by number.
func ordered(ids []int64, premises map[int64]Premise) []Premise {
	out := make([]Premise, 0, len(ids))
	for _, id := range ids {
		if pr, ok := premises[id]; ok {
			out = append(out, pr)
		}
	}
	last := func(id int64) int64 {
		if id == 0 {
			return 1 << 62
		}
		return id
	}
	slices.SortFunc(out, func(a, c Premise) int {
		if x := cmp.Compare(last(a.HouseID), last(c.HouseID)); x != 0 {
			return x
		}
		if x := naturalCompare(a.Number, c.Number); x != 0 {
			return x
		}
		return cmp.Compare(a.ID, c.ID)
	})
	return out
}

// grids paints each house's premises in scope: contributed / not at the open level (only those residents may see
// listed), contributed / pending / not at the closed one.
func (b *projectReport) grids(r *Report, ids []int64, premises map[int64]Premise, money map[int64]*premiseMoney, listed map[int64]bool, consentHides bool) error {
	legend := []Legend{{Tone: ToneDone, Label: b.t("report.project.contributedPart", nil)}}
	if b.closed {
		legend = append(legend, Legend{Tone: TonePending, Label: b.t("report.project.pendingPart", nil)})
	}
	none := "report.project.notContributed"
	if consentHides {
		none = "report.project.noMark"
	}
	legend = append(legend, Legend{Tone: ToneNone, Label: b.t(none, nil)})
	var house int64 = -1
	var cells []GridPremise
	flush := func() error {
		if len(cells) == 0 {
			return nil
		}
		name, err := b.house(house)
		if err != nil {
			return err
		}
		r.Grids = append(r.Grids, BuildGrid(name, cells, legend))
		cells = nil
		return nil
	}
	for _, pr := range ordered(ids, premises) {
		if pr.HouseID != house {
			if err := flush(); err != nil {
				return err
			}
			house = pr.HouseID
		}
		tone := ToneNone
		m := money[pr.ID]
		switch {
		case listed[pr.ID]:
			tone = ToneDone
		case b.closed && m != nil && m.pending > 0:
			tone = TonePending
		}
		gp := GridPremise{Number: pr.Number, Floor: pr.Floor, Entrance: pr.EntranceNumber, Tone: tone}
		if pr.EntranceID != nil {
			gp.EntranceName = upperFirst(EntranceLabel(b.s.I18n, b.lang, pr.EntranceNumber, pr.EntranceName))
		}
		cells = append(cells, gp)
	}
	return flush()
}

// suggests reports whether the open collection suggests an amount per premise now (the closed table shows it).
func (b *projectReport) suggests() bool {
	st := b.d.Money.Open
	return b.collecting() && st.Suggest != SuggestNone && st.Suggest != "" && st.Target != nil && *st.Target > 0
}

// premiseLabel is "House, apt 5".
func (b *projectReport) premiseLabel(pr Premise) (string, error) {
	name, err := b.house(pr.HouseID)
	if err != nil {
		return "", err
	}
	label := PremiseLabel(b.s.I18n, b.lang, pr.Type, pr.Number)
	if name != "" {
		label = name + ", " + label
	}
	return label, nil
}

// table is a row per premise: at the open level whether it contributed (as the grid); at the closed one its
// confirmed and pending money, and the open collection's suggestion and what is still suggested. Premises out of
// the project's scope that gave money follow, marked.
func (b *projectReport) table(r *Report, ids []int64, premises map[int64]Premise, money map[int64]*premiseMoney, listed map[int64]bool) error {
	t := &Table{Columns: []Column{{Title: b.t("report.project.col.premise", nil), Wide: true}}, Rows: [][]TableCell{}}
	if !b.closed {
		t.Columns = append(t.Columns, Column{Title: b.t("report.project.col.contributed", nil)})
		for _, pr := range ordered(ids, premises) {
			label, err := b.premiseLabel(pr)
			if err != nil {
				return err
			}
			cell := TableCell{Text: "—", Tone: ToneNone}
			if listed[pr.ID] {
				cell = TableCell{Text: b.t("report.project.yes", nil), Tone: ToneDone}
			}
			t.Rows = append(t.Rows, []TableCell{TextCell(label), cell})
		}
		r.Table = t
		return nil
	}
	t.Columns = append(t.Columns,
		Column{Title: b.t("report.project.col.amount", nil), Unit: UnitMoney, Numeric: true},
		Column{Title: b.t("report.project.col.pending", nil), Unit: UnitMoney, Numeric: true})
	suggest := b.suggests()
	var areaTotal int64
	open := b.d.Money.Open
	if suggest {
		t.Columns = append(t.Columns,
			Column{Title: b.t("report.project.col.suggested", nil), Unit: UnitMoney, Numeric: true},
			Column{Title: b.t("report.project.col.stillSuggested", nil), Unit: UnitMoney, Numeric: true})
		if open.Suggest == SuggestArea {
			var err error
			if _, areaTotal, err = b.s.R.Contributions.CountedAreas(b.ctx, ScopeOf(b.p)); err != nil {
				return err
			}
		}
	}
	amount := func(v int64) TableCell {
		if v == 0 {
			return TextCell("")
		}
		return AmountCell(Money(v))
	}
	row := func(pr Premise, out bool) error {
		label, err := b.premiseLabel(pr)
		if err != nil {
			return err
		}
		if out {
			label += " " + b.t("report.project.outside", nil)
		}
		m := money[pr.ID]
		if m == nil {
			m = &premiseMoney{}
		}
		cells := []TableCell{TextCell(label), amount(m.confirmed), amount(m.pending)}
		if m.confirmed > 0 {
			cells[1].Tone = ToneDone
		}
		if m.pending > 0 {
			cells[2].Tone = TonePending
		}
		if suggest {
			var sg *int64
			if !out {
				switch open.Suggest {
				case SuggestEqual:
					sg = SuggestEqualShare(open.Target, b.d.Counted)
				case SuggestArea:
					sg = SuggestAreaShare(open.Target, pr.AreaTotal, areaTotal)
				}
			}
			if sg == nil {
				cells = append(cells, TextCell(""), TextCell(""))
			} else {
				cells = append(cells, AmountCell(Money(*sg)), AmountCell(Money(max(*sg-m.byStage[open.ID], 0))))
			}
		}
		t.Rows = append(t.Rows, cells)
		return nil
	}
	inScope := map[int64]bool{}
	for _, pr := range ordered(ids, premises) {
		inScope[pr.ID] = true
		if err := row(pr, false); err != nil {
			return err
		}
	}
	var others []int64
	for id, m := range money {
		if !inScope[id] && m.confirmed+m.pending > 0 {
			others = append(others, id)
		}
	}
	for _, pr := range ordered(others, premises) {
		if err := row(pr, true); err != nil {
			return err
		}
	}
	r.Table = t
	return nil
}

// progress fills the progress report (§5.2.1): how far the work is, the stages with their states, and the facts.
func (b *projectReport) progress(r *Report) error {
	// No KPIs: the subtitle and the donut's centre already say how far it is, and the facts say the rest.
	pr := b.d.Progress()
	vis := b.d.VisibleStages()
	switch {
	case pr != nil && pr.FromStages:
		var done, work, rest int64
		for _, st := range vis {
			switch st.Status {
			case ProjectCancelled:
			case ProjectDone:
				done++
			case ProjectExecution:
				work++
			default:
				rest++
			}
		}
		dn := &Donut{Title: b.t("report.project.progress", nil), Center: strconv.Itoa(pr.Percent) + "%"}
		for _, p := range []DonutPart{{b.t("report.project.stageDone", nil), done, ToneDone}, {b.t("report.project.stageWork", nil), work, TonePartial},
			{b.t("report.project.stageRest", nil), rest, ToneNone}} {
			if p.Value > 0 {
				dn.Parts = append(dn.Parts, p)
			}
		}
		r.Donut = dn
	case pr != nil:
		// The team's percentage: the centre says it, the legend only names the parts.
		r.Donut = &Donut{Title: b.t("report.project.progress", nil), Center: strconv.Itoa(pr.Percent) + "%", Plain: true, Parts: []DonutPart{
			{Label: b.t("report.project.workDone", nil), Value: int64(pr.Percent), Tone: ToneDone},
			{Label: b.t("report.project.workLeft", nil), Value: int64(100 - pr.Percent), Tone: ToneNone},
		}}
	}
	if err := b.facts(r); err != nil {
		return err
	}
	if len(vis) == 0 {
		return nil
	}
	bars := Bars{Title: b.t("report.project.stages", nil)}
	for _, st := range vis {
		bar := Bar{Label: st.Title, Of: 2, Tone: stageTone(st), Text: b.status(st.Status)}
		switch st.Status {
		case ProjectDone:
			bar.Value = 2
			if st.ClosedAt != nil {
				bar.Text = b.t("report.project.doneOn", map[string]any{"Date": b.date(*st.ClosedAt)})
			}
		case ProjectExecution:
			bar.Value = 1
		}
		bars.Rows = append(bars.Rows, bar)
	}
	r.Bars = append(r.Bars, bars)
	return nil
}

// facts are the progress report's words about the project: status, plan, when it was finished, what was spent
// and the day of the latest update — whichever there are. An update's text is not shown: it may name people.
func (b *projectReport) facts(r *Report) error {
	p := b.p
	fs := &Facts{Title: b.t("report.project.about", nil)}
	add := func(key, value string) { fs.Rows = append(fs.Rows, Fact{Label: b.t("report.project.fact."+key, nil), Value: value}) }
	add("status", b.status(p.Status))
	switch from, to := b.day(p.PlannedStart), b.day(p.PlannedEnd); {
	case from != "" && to != "":
		add("plan", from+" – "+to)
	case from != "":
		add("plan", b.t("report.project.from", map[string]any{"Day": from}))
	case to != "":
		add("plan", b.t("report.project.until", map[string]any{"Day": to}))
	}
	if p.ActualEnd != "" && p.Status.Finished() {
		add("finished", b.day(p.ActualEnd))
	}
	if p.ExpensesOn {
		add("spent", FormatMoney(b.lang, r.Currency, b.d.SpentTotal))
	}
	if on, err := b.s.FeedOn(b.ctx); err != nil {
		return err
	} else if on {
		posts, err := b.s.R.Feed.ByProject(b.ctx, p.ID, 1)
		if err != nil {
			return err
		}
		if len(posts) > 0 && posts[0].PublishedAt != nil {
			add("update", b.date(*posts[0].PublishedAt))
		}
	}
	r.Facts = fs
	return nil
}

// expenses adds what was spent (expenses on): the total always; the lines at the closed level, or with Show
// expense lines.
func (b *projectReport) expenses(r *Report) error {
	if !b.p.ExpensesOn {
		return nil
	}
	if b.p.CollectionOn {
		// The progress report says it in its facts.
		r.KPIs = append(r.KPIs, KPI{Label: b.t("report.project.spent", nil), Value: Money(b.d.SpentTotal), Tone: ToneNone})
		// The balance: at the closed level (the team's), or at the open one while the project shows it to residents.
		if b.closed || b.d.BalancePublic {
			r.KPIs = append(r.KPIs, KPI{Label: b.t("report.project.balance", nil), Value: Money(b.d.Money.Totals.Collected - b.d.SpentTotal), Tone: ToneNone})
		}
	}
	if !b.closed && !b.p.ShowExpenses {
		r.Notes = append(r.Notes, b.t("report.project.note.noExpenseLines", nil))
		return nil
	}
	list, err := b.s.R.Expenses.List(b.ctx, b.p.ID, false)
	if err != nil {
		return err
	}
	bars := Bars{Title: b.t("report.project.expenses", nil), Unit: UnitMoney}
	for _, e := range list {
		bars.Rows = append(bars.Rows, Bar{Label: e.What + " · " + b.day(e.Day), Value: e.Amount, Tone: ToneAccent})
	}
	if len(bars.Rows) > 0 {
		r.Bars = append(r.Bars, bars)
	}
	return nil
}
