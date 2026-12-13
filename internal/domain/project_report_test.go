package domain_test

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// projReport is a published community project over three houses, with the collection and expenses on:
//
//   - house "1": flats 1–10 (no floors); flats 1, 2, 3 gave 1 000 each;
//   - house "Е": entrance 1 with flats 1–6 and entrance 2 with flats 7–12 (three floors of two); flats 1–4 gave
//     2 000 each, flat 7 gave 500, flat 8 is waiting for confirmation of 300;
//   - house "S": flats 1, 2; flat 1 gave 700 (a section of two premises: folded at the open level);
//   - "HOA funds" gave 5 000 (another source).
//
// Stages: "Battery" (target 12 000, done) and "Wiring" (target 13 000, collecting, equal suggestion). An expense
// of 12 250. Residents carry distinctive names and phones that must never show.
type projReport struct {
	*statusEnv
	he, hs         domain.House
	battery, wire  domain.ProjectStage
	payer, waiting domain.User
	work           domain.User
}

const (
	secretName  = "Zinoviia"
	secretPhone = "+380509998877"
)

// reportHouse adds a house with entrances 1..entrances, each floors 1..floors with perFloor apartments,
// numbered on through the entrances.
func (e *env) reportHouse(name string, entrances, floors, perFloor int) domain.House {
	e.t.Helper()
	h := domain.House{Name: name}
	e.must(e.r.Houses.Create(ctx, &h))
	n := 0
	for k := 1; k <= entrances; k++ {
		ent := domain.Entrance{HouseID: h.ID, Number: k}
		e.must(e.r.Entrances.Create(ctx, &ent))
		for f := 1; f <= floors; f++ {
			for i := 0; i < perFloor; i++ {
				n++
				floor := f
				pr := domain.Premise{HouseID: h.ID, EntranceID: &ent.ID, Floor: &floor, Number: strconv.Itoa(n), Type: domain.PremiseApartment,
					SortKey: domain.PremiseSortKey(strconv.Itoa(n)), Origin: domain.OriginMigrated}
				e.must(e.r.Premises.Create(ctx, &pr))
			}
		}
	}
	return h
}

func newProjReport(t *testing.T) *projReport {
	t.Helper()
	s := newStatusEnv(t)
	r := &projReport{statusEnv: s}
	r.he = s.reportHouse("Е", 2, 3, 2)
	r.hs = s.mkHouse("S", 1, 2)
	on, open, equal := true, true, domain.SuggestEqual
	s.update(domain.ProjectInput{CollectionOn: &on, ExpensesOn: &on})
	var err error
	r.battery, err = s.svc.AddStage(ctx, s.pr.ID, domain.StageInput{Title: ptr("Battery"), Target: ptr(int64(1200000))}, s.lead, act(s.lead))
	s.must(err)
	r.wire, err = s.svc.AddStage(ctx, s.pr.ID, domain.StageInput{Title: ptr("Wiring"), Target: ptr(int64(1300000)), CollectionOpen: &open,
		Suggest: &equal}, s.lead, act(s.lead))
	s.must(err)
	r.work = s.mkResident("+380500000014", s.garage, func(u *domain.User) { u.FirstName = "Worker" })
	s.p.team(s.pr.ID, domain.TeamMember{UserID: s.money.ID, Perms: domain.ProjectPerms{Money: true}},
		domain.TeamMember{UserID: s.lead.ID, Perms: domain.ProjectPerms{Manage: true}},
		domain.TeamMember{UserID: r.work.ID, Perms: domain.ProjectPerms{Work: true}})
	give := func(stage int64, h domain.House, n int, amount int64) {
		t.Helper()
		pid := s.apt(h, n)
		_, err := s.svc.Record(ctx, s.pr.ID, domain.ContributionInput{StageID: stage, PremiseID: &pid, Amount: amount, Way: domain.PayCash}, s.money, act(s.money))
		s.must(err)
	}
	for n := 1; n <= 3; n++ {
		give(r.battery.ID, s.house, n, 100000)
	}
	for n := 1; n <= 4; n++ {
		give(r.wire.ID, r.he, n, 200000)
	}
	give(r.wire.ID, r.he, 7, 50000)
	give(r.battery.ID, r.hs, 1, 70000)
	_, err = s.svc.Record(ctx, s.pr.ID, domain.ContributionInput{StageID: r.battery.ID, OtherName: "HOA funds", Amount: 500000, Way: domain.PayAccount},
		s.money, act(s.money))
	s.must(err)
	// A resident of Е 8 says "I contributed": pending.
	r.waiting = s.mkUser(secretPhone, func(u *domain.User) { u.FirstName, u.LastName = secretName, "Secretenko" })
	s.must(s.r.Residencies.Create(ctx, &domain.Residency{UserID: r.waiting.ID, PremiseID: s.apt(r.he, 8), StatusID: s.tenantStatus().ID}))
	r.waiting = s.get(r.waiting.ID)
	_, err = s.svc.Submit(ctx, s.pr.ID, domain.ContributionInput{Amount: 30000, Way: domain.PayJar}, r.waiting, act(r.waiting))
	s.must(err)
	r.payer = s.mkUser("+380509998866", func(u *domain.User) { u.FirstName = "Payerovych" })
	s.must(s.r.Residencies.Create(ctx, &domain.Residency{UserID: r.payer.ID, PremiseID: s.apt(s.house, 1), StatusID: s.tenantStatus().ID}))
	r.payer = s.get(r.payer.ID)
	_, err = s.svc.AddExpense(ctx, s.pr.ID, domain.ExpenseInput{StageID: r.battery.ID, What: "Battery pack", Amount: 1225000, Day: "2026-11-27"},
		s.f().admin, act(s.f().admin))
	s.must(err)
	_, err = s.svc.UpdateStage(ctx, s.pr.ID, r.battery.ID, domain.StageInput{Status: ptr(domain.ProjectDone)}, s.lead, act(s.lead))
	s.must(err)
	return r
}

// tenantStatus is a residency status for test residents.
func (s *statusEnv) tenantStatus() domain.ResidencyStatus { return s.owner }

func (r *projReport) build(level domain.ReportLevel) domain.Report {
	r.t.Helper()
	p, err := r.r.Projects.Get(ctx, r.pr.ID)
	r.must(err)
	rep, err := r.svc.BuildReport(ctx, p, level, "en")
	r.must(err)
	return rep
}

func (r *projReport) set(in domain.ProjectInput) {
	r.t.Helper()
	r.update(in)
}

func kpi(rep domain.Report, label string) (domain.KPI, bool) {
	for _, k := range rep.KPIs {
		if k.Label == label {
			return k, true
		}
	}
	return domain.KPI{}, false
}

func sectionRows(rep domain.Report) map[string]domain.RankRow {
	out := map[string]domain.RankRow{}
	if rep.Ranking != nil {
		for _, r := range rep.Ranking.Rows {
			out[r.Section] = r
		}
	}
	return out
}

func barsTitled(rep domain.Report, title string) *domain.Bars {
	for i := range rep.Bars {
		if rep.Bars[i].Title == title {
			return &rep.Bars[i]
		}
	}
	return nil
}

func legendCounts(rep domain.Report) map[domain.Tone]int {
	out := map[domain.Tone]int{}
	for _, g := range rep.Grids {
		for _, l := range g.Legend {
			out[l.Tone] += l.Count
		}
	}
	return out
}

func TestProjectReportCollectionClosed(t *testing.T) {
	r := newProjReport(t)
	rep := r.build(domain.ReportClosed)
	if rep.Kind != domain.ReportProject || rep.Title != "Cameras" || rep.Level != domain.ReportClosed || rep.Lang != "en" {
		t.Fatalf("head = %+v", rep)
	}
	if rep.Subtitle != "the whole community · Idea · Stages: 1 of 2 done" {
		t.Errorf("subtitle = %q", rep.Subtitle)
	}
	// KPIs: collected of the stages' targets, contributed of counted, the open stage, spent, the balance (the closed
	// level is the team's), then pending (the card shows the first four).
	collected := int64(300000 + 800000 + 50000 + 70000 + 500000)
	want := []domain.KPI{
		{Label: "Collected", Value: domain.Money(collected), Of: &domain.Amount{V: 2500000, Unit: domain.UnitMoney}, Tone: domain.ToneDone},
		{Label: "Premises contributed", Value: domain.Count(9), Of: &domain.Amount{V: 24}, Tone: domain.ToneDone},
		{Label: "Collecting now for: Wiring", Value: domain.Money(850000), Of: &domain.Amount{V: 1300000, Unit: domain.UnitMoney}, Tone: domain.ToneAccent},
		{Label: "Spent", Value: domain.Money(1225000), Tone: domain.ToneNone},
		{Label: "Balance", Value: domain.Money(collected - 1225000), Tone: domain.ToneNone},
		{Label: "Awaiting confirmation", Value: domain.Money(30000), Tone: domain.TonePending},
	}
	if got, w := mustJSON(t, rep.KPIs), mustJSON(t, want); got != w {
		t.Errorf("KPIs =\n%s\nwant\n%s", got, w)
	}
	// The donut: from premises, other sources, still to collect; the centre the share of the target.
	if d := rep.Donut; d == nil || d.Unit != domain.UnitMoney || d.Center != "69%" || len(d.Parts) != 3 ||
		d.Parts[0].Value != collected-500000 || d.Parts[1].Value != 500000 || d.Parts[1].Label != "Other sources" || d.Parts[2].Value != 2500000-collected {
		t.Errorf("donut = %+v", rep.Donut)
	}
	// Every section on its own, with its sum.
	rows := sectionRows(rep)
	if rep.Ranking.Title != "Who contributed: by house and entrance" || len(rows) != 4 {
		t.Fatalf("ranking = %+v", rep.Ranking)
	}
	for name, w := range map[string]struct {
		done, of int
		sum      int64
	}{"1": {3, 10, 300000}, "Е, entrance 1": {4, 6, 800000}, "Е, entrance 2": {1, 6, 50000}, "S": {1, 2, 70000}} {
		row, ok := rows[name]
		if !ok || row.Done != w.done || row.Of != w.of || row.ValueHidden || row.Value == nil || row.Value.V != w.sum {
			t.Errorf("section %q = %+v, want %+v (rows %v)", name, row, w, rows)
		}
	}
	// Bars per stage, then the expense lines.
	st := barsTitled(rep, "Stages")
	if st == nil || len(st.Rows) != 2 || st.Rows[0] != (domain.Bar{Label: "Battery", Value: 300000 + 70000 + 500000, Of: 1200000, Tone: domain.ToneDone, Note: "Done"}) ||
		st.Rows[1] != (domain.Bar{Label: "Wiring", Value: 850000, Of: 1300000, Tone: domain.ToneAccent, Note: "collecting"}) {
		t.Errorf("stage bars = %+v", st)
	}
	if ex := barsTitled(rep, "Expenses"); ex == nil || len(ex.Rows) != 1 || ex.Rows[0].Label != "Battery pack · 27 Nov 2026" || ex.Rows[0].Value != 1225000 {
		t.Errorf("expense bars = %+v", ex)
	}
	// The grid: contributed / pending / not, one per house.
	if len(rep.Grids) != 3 || rep.Grids[0].Title != "1" || rep.Grids[1].Title != "Е" || rep.Grids[2].Title != "S" {
		t.Fatalf("grids = %+v", rep.Grids)
	}
	if c := legendCounts(rep); c[domain.ToneDone] != 9 || c[domain.TonePending] != 1 || c[domain.ToneNone] != 14 {
		t.Errorf("legend counts = %v", c)
	}
	// The table: premise, given, pending, suggested, still suggested.
	tb := rep.Table
	if tb == nil || len(tb.Columns) != 5 || tb.Columns[1].Title != "Given" || tb.Columns[4].Title != "Still suggested" || len(tb.Rows) != 24 {
		t.Fatalf("table = %+v", tb)
	}
	share := int64(54200) // 13 000 ÷ 24, rounded up to whole units
	byLabel := map[string][]domain.TableCell{}
	for _, row := range tb.Rows {
		byLabel[row[0].Text] = row
	}
	e1 := byLabel["Е, apt 1"]
	if e1 == nil || e1[1].Amount.V != 200000 || e1[3].Amount.V != share || e1[4].Amount.V != 0 {
		t.Errorf("Е 1 = %+v", e1)
	}
	e7 := byLabel["Е, apt 7"]
	if e7 == nil || e7[4].Amount.V != share-50000 {
		t.Errorf("Е 7 = %+v", e7)
	}
	if e8 := byLabel["Е, apt 8"]; e8 == nil || e8[1].Text != "" || e8[2].Amount.V != 30000 || e8[2].Tone != domain.TonePending {
		t.Errorf("Е 8 = %+v", e8)
	}
	// House 1's flat 1 gave to Battery only: Wiring still suggests the whole share.
	if h1 := byLabel["1, apt 1"]; h1 == nil || h1[1].Amount.V != 100000 || h1[4].Amount.V != share {
		t.Errorf("1/1 = %+v", h1)
	}
	if !hasNote(rep, "Suggested") || hasNote(rep, "Show which premises contributed") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

func TestProjectReportCollectionOpen(t *testing.T) {
	r := newProjReport(t)
	rep := r.build(domain.ReportOpen)
	// No pending at the open level; the rest of the KPIs as closed.
	if _, ok := kpi(rep, "Awaiting confirmation"); ok || len(rep.KPIs) != 4 {
		t.Errorf("KPIs = %+v", rep.KPIs)
	}
	// "S" (2 premises) folds into Other, which has fewer than 3 and is left out. Е 2's sum is hidden (one
	// contributor); then the hidden money would be S 1's and Е 7's only, so house 1's sum (the fewest
	// contributors among those shown) is hidden too.
	rows := sectionRows(rep)
	if len(rows) != 3 || rep.Ranking.Title != "Who contributed: by house and entrance" {
		t.Fatalf("ranking = %+v", rep.Ranking)
	}
	if _, ok := rows["S"]; ok {
		t.Error("a section of two premises is shown on its own")
	}
	if _, ok := rows["Other"]; ok {
		t.Error("an Other of fewer than three premises is shown")
	}
	if e1 := rows["Е, entrance 1"]; e1.ValueHidden || e1.Value == nil || e1.Value.V != 800000 || e1.Done != 4 || e1.Of != 6 {
		t.Errorf("Е 1 = %+v", e1)
	}
	if e2 := rows["Е, entrance 2"]; !e2.ValueHidden || e2.Value != nil || e2.Done != 1 {
		t.Errorf("Е 2 = %+v", e2)
	}
	if h1 := rows["1"]; !h1.ValueHidden || h1.Value != nil || h1.Done != 3 || h1.Of != 10 {
		t.Errorf("house 1 = %+v (its sum would point at Е 7 and S 1)", h1)
	}
	if !hasNote(rep, "Entrances and houses with fewer than three") || !hasNote(rep, "cannot be worked out") {
		t.Errorf("notes = %v", rep.Notes)
	}
	// Without Open collection: no grid, no table, a note why; expense lines only with the switch.
	if len(rep.Grids) != 0 || rep.Table != nil || !hasNote(rep, "Show which premises contributed") {
		t.Errorf("grid %d, table %v, notes %v", len(rep.Grids), rep.Table, rep.Notes)
	}
	if barsTitled(rep, "Expenses") != nil || !hasNote(rep, "expense lines") {
		t.Errorf("expense lines at the open level without the switch: %+v", rep.Bars)
	}
	r.set(domain.ProjectInput{ShowExpenses: ptr(true), ShowContributors: ptr(true)})
	rep = r.build(domain.ReportOpen)
	if barsTitled(rep, "Expenses") == nil {
		t.Error("Show expense lines: no lines")
	}
	// Open collection: the grid paints contributed / not (pending is not shown), the table says yes / —.
	if c := legendCounts(rep); c[domain.ToneDone] != 9 || c[domain.TonePending] != 0 || c[domain.ToneNone] != 15 {
		t.Errorf("legend counts = %v", c)
	}
	if tb := rep.Table; tb == nil || len(tb.Columns) != 2 || len(tb.Rows) != 24 {
		t.Fatalf("open table = %+v", tb)
	}
	for _, row := range rep.Table.Rows {
		for _, c := range row {
			if c.Amount != nil {
				t.Fatalf("an amount in the open table: %+v", row)
			}
		}
	}
	if hasNote(rep, "Show which premises contributed") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// With enough contributors in every shown section, no extra sum is hidden; Other shows once it has three premises.
func TestProjectReportHidesSmallSums(t *testing.T) {
	r := newProjReport(t)
	third := r.mkHouse("T", 1, 1) // one more small section: Other now has S 1, S 2, T 1
	give := func(h domain.House, n int, amount int64) {
		t.Helper()
		pid := r.apt(h, n)
		_, err := r.svc.Record(ctx, r.pr.ID, domain.ContributionInput{StageID: r.wire.ID, PremiseID: &pid, Amount: amount, Way: domain.PayCash}, r.money, act(r.money))
		r.must(err)
	}
	give(third, 1, 10000)
	// Other (S 1, T 1) has two contributors and Е 2 one: their sums are hidden, but together they are three
	// premises, so house 1's sum shows again.
	rows := sectionRows(r.build(domain.ReportOpen))
	if o, ok := rows["Other"]; !ok || o.Of != 3 || o.Done != 2 || !o.ValueHidden || rows["1"].ValueHidden || rows["Е, entrance 1"].ValueHidden {
		t.Errorf("rows = %v", rows)
	}
	give(r.hs, 2, 10000)
	give(r.he, 8, 10000)
	give(r.he, 9, 10000) // Е 2 and Other now have three contributors each
	rows = sectionRows(r.build(domain.ReportOpen))
	if o := rows["Other"]; o.Done != 3 || o.ValueHidden || o.Value.V != 90000 {
		t.Errorf("Other = %+v", o)
	}
	for _, name := range []string{"1", "Е, entrance 1", "Е, entrance 2"} {
		if rows[name].ValueHidden || rows[name].Value == nil {
			t.Errorf("%s = %+v", name, rows[name])
		}
	}
	if rows["Е, entrance 2"].Value.V != 70000 {
		t.Errorf("Е 2 = %+v", rows["Е, entrance 2"])
	}
	// The ranking keeps Other last whatever its share.
	rep := r.build(domain.ReportOpen)
	if last := rep.Ranking.Rows[len(rep.Ranking.Rows)-1]; last.Section != "Other" {
		t.Errorf("last row = %+v", last)
	}
}

// The report never carries a name or a phone, at either level: residents', the team's, nor an other source's.
func TestProjectReportNoNamesOrPhones(t *testing.T) {
	r := newProjReport(t)
	r.set(domain.ProjectInput{ShowExpenses: ptr(true), ShowContributors: ptr(true)})
	for _, level := range []domain.ReportLevel{domain.ReportOpen, domain.ReportClosed} {
		raw, err := json.Marshal(r.build(level))
		r.must(err)
		for _, bad := range []string{secretName, "Secretenko", secretPhone, "509998877", "Payerovych", "Olena", "Lead", "Worker", "HOA funds"} {
			if strings.Contains(string(raw), bad) {
				t.Errorf("%s level carries %q", level, bad)
			}
		}
	}
}

// The report's totals are the status message's.
func TestProjectReportAgreesWithStatus(t *testing.T) {
	r := newProjReport(t)
	m := r.message()
	rep := r.build(domain.ReportOpen)
	col, _ := kpi(rep, "Collected")
	con, _ := kpi(rep, "Premises contributed")
	open, _ := kpi(rep, "Collecting now for: Wiring")
	spent, _ := kpi(rep, "Spent")
	money := func(v int64) string { return domain.FormatMoney("en", "UAH", v) }
	for _, want := range []string{
		"Collected " + money(col.Value.V) + " of " + money(col.Of.V),
		"Contributed: " + strconv.FormatInt(con.Value.V, 10) + " of " + strconv.FormatInt(con.Of.V, 10) + " premises",
		"Collecting now for: Wiring — " + money(open.Value.V) + " of " + money(open.Of.V),
		"Spent " + money(spent.Value.V),
		"Stages: 1 of 2 done",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("status message has no %q:\n%s", want, m.Text)
		}
	}
	// Once the collection closes, neither says "Collecting now".
	r.must2(r.svc.UpdateStage(ctx, r.pr.ID, r.wire.ID, domain.StageInput{CollectionOpen: ptr(false)}, r.lead, act(r.lead)))
	if _, ok := kpi(r.build(domain.ReportOpen), "Collecting now for: Wiring"); ok || strings.Contains(r.message().Text, "Collecting now") {
		t.Error("a closed collection is still collecting")
	}
	// Without a suggestion now, the closed table has no suggestion columns.
	if tb := r.build(domain.ReportClosed).Table; len(tb.Columns) != 3 {
		t.Errorf("columns = %+v", tb.Columns)
	}
}

func (s *statusEnv) must2(_ any, err error) {
	s.t.Helper()
	s.must(err)
}

func TestProjectReportProgress(t *testing.T) {
	r := newProjReport(t)
	pending, _, err := r.r.Contributions.List(ctx, domain.ContributionFilter{ProjectID: r.pr.ID, States: []domain.ContributionState{domain.ContribPending}})
	r.must(err)
	for _, c := range pending {
		r.must2(r.svc.Reject(ctx, r.pr.ID, c.ID, "no such payment", r.money, act(r.money)))
	}
	r.set(domain.ProjectInput{CollectionOn: ptr(false)})
	_, err = r.svc.UpdateStage(ctx, r.pr.ID, r.wire.ID, domain.StageInput{Status: ptr(domain.ProjectExecution)}, r.lead, act(r.lead))
	r.must(err)
	third, err := r.svc.AddStage(ctx, r.pr.ID, domain.StageInput{Title: ptr("Cameras on poles")}, r.lead, act(r.lead))
	r.must(err)
	r.set(domain.ProjectInput{PlannedStart: ptr("2026-11-01"), PlannedEnd: ptr("2027-01-31")})
	_, err = r.svc.PostUpdate(ctx, r.pr.ID, domain.UpdateInput{Body: "Thanks to " + secretName + " for the cable"}, r.lead, act(r.lead))
	r.must(err)
	// No per-flat table without the collection: no CSV to offer.
	if _, err := r.svc.Report(ctx, r.pr.ID, domain.ReportClosed, "csv", "en", r.money); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("progress report CSV = %v", err)
	}
	for _, level := range []domain.ReportLevel{domain.ReportOpen, domain.ReportClosed} {
		rep := r.build(level)
		if len(rep.KPIs) != 0 {
			t.Errorf("%s KPIs = %+v", level, rep.KPIs)
		}
		// The facts: status, plan, spent and the day of the latest update (never its text: it may name people).
		facts := domain.Facts{Title: "About the project", Rows: []domain.Fact{{Label: "Status", Value: "Idea"},
			{Label: "Plan", Value: "1 Nov 2026 – 31 Jan 2027"}, {Label: "Spent", Value: domain.FormatMoney("en", "UAH", 1225000)},
			{Label: "Latest update", Value: "27 Nov 2026"}}}
		if got, w := mustJSON(t, rep.Facts), mustJSON(t, facts); got != w {
			t.Errorf("%s facts =\n%s\nwant\n%s", level, got, w)
		}
		if rep.Subtitle != "the whole community · Stages: 1 of 3 done" {
			t.Errorf("%s subtitle = %q", level, rep.Subtitle)
		}
		if d := rep.Donut; d == nil || d.Center != "33%" || len(d.Parts) != 3 || d.Parts[0].Value != 1 || d.Parts[1].Value != 1 || d.Parts[2].Value != 1 {
			t.Errorf("%s donut = %+v", level, rep.Donut)
		}
		st := barsTitled(rep, "Stages")
		if st == nil || len(st.Rows) != 3 || !strings.HasPrefix(st.Rows[0].Text, "Done ") || st.Rows[0].Value != 2 ||
			st.Rows[1].Text != "Execution" || st.Rows[1].Value != 1 || st.Rows[2].Text != "Idea" || st.Rows[2].Value != 0 || st.Rows[2].Label != third.Title {
			t.Errorf("%s stage bars = %+v", level, st)
		}
		// No money from residents anywhere.
		if rep.Ranking != nil || len(rep.Grids) != 0 || rep.Table != nil {
			t.Errorf("%s: ranking %v, grids %d, table %v", level, rep.Ranking, len(rep.Grids), rep.Table)
		}
		raw := mustJSON(t, rep)
		if strings.Contains(raw, "Collected") || strings.Contains(raw, "contributed") || strings.Contains(raw, secretName) {
			t.Errorf("%s progress report mentions the collection: %s", level, raw)
		}
		lines := barsTitled(rep, "Expenses") != nil
		if lines != (level == domain.ReportClosed) {
			t.Errorf("%s expense lines = %v", level, lines)
		}
	}
	// A project without stages but with the team's percentage: a donut of it, its legend in words only; done, the
	// facts say when.
	pr := r.p.create("Paint", func(in *domain.ProjectInput) { in.Progress = ptr(40) })
	r.p.publish(pr.ID)
	_, err = r.svc.Update(ctx, pr.ID, domain.ProjectInput{Status: ptr(domain.ProjectDone), ActualEnd: ptr("2026-11-20")}, r.f().admin, act(r.f().admin))
	r.must(err)
	p, err := r.r.Projects.Get(ctx, pr.ID)
	r.must(err)
	rep, err := r.svc.BuildReport(ctx, p, domain.ReportOpen, "en")
	r.must(err)
	if d := rep.Donut; d == nil || !d.Plain || d.Center != "40%" || len(d.Parts) != 2 || d.Parts[0].Value != 40 || d.Parts[1].Label != "Left" ||
		len(rep.Bars) != 0 || len(rep.KPIs) != 0 || rep.Subtitle != "the whole community · Progress: 40%" {
		t.Errorf("percentage report = %+v", rep)
	}
	if got := mustJSON(t, rep.Facts.Rows); got != `[{"label":"Status","value":"Done"},{"label":"Finished","value":"20 Nov 2026"}]` {
		t.Errorf("percentage facts = %s", got)
	}
}

func TestProjectReportLevelsByRole(t *testing.T) {
	r := newProjReport(t)
	resident := r.payer
	outsider := r.mkUser("+380500000099", func(u *domain.User) { u.IsResident = false })
	type try struct {
		u      domain.User
		level  domain.ReportLevel
		format string
		want   error
	}
	for _, c := range []try{
		{r.f().admin, domain.ReportClosed, "png", nil},
		{r.money, domain.ReportClosed, "csv", nil},
		{r.lead, domain.ReportClosed, "pdf", nil},
		{r.lead, domain.ReportClosed, "png", domain.ErrForbidden},
		{r.work, domain.ReportOpen, "pdf", nil},
		{r.work, domain.ReportClosed, "pdf", domain.ErrForbidden},
		{r.work, domain.ReportOpen, "csv", domain.ErrForbidden},
		{resident, domain.ReportOpen, "pdf", nil},
		{resident, domain.ReportClosed, "pdf", domain.ErrForbidden},
		{resident, domain.ReportOpen, "svg", domain.ErrForbidden},
		{outsider, domain.ReportOpen, "pdf", domain.ErrNotFound},
		{domain.User{}, domain.ReportOpen, "pdf", domain.ErrNotFound},
		// The cabinet drops an admin's rights: there they are a resident.
		{domain.CabinetUser(r.f().admin), domain.ReportClosed, "pdf", domain.ErrForbidden},
	} {
		_, err := r.svc.Report(ctx, r.pr.ID, c.level, c.format, "en", c.u)
		if !errors.Is(err, c.want) { // errors.Is(nil, nil) is true
			t.Errorf("user %d %s %s = %v, want %v", c.u.ID, c.level, c.format, err, c.want)
		}
	}
	// A draft has no report, not even for admins and the team.
	draft := r.p.create("Draft")
	r.p.team(draft.ID, domain.TeamMember{UserID: r.money.ID, Perms: domain.ProjectPerms{Money: true}})
	for _, u := range []domain.User{r.f().admin, r.money} {
		if _, err := r.svc.Report(ctx, draft.ID, domain.ReportOpen, "pdf", "en", u); !errors.Is(err, domain.ErrProjectDraft) {
			t.Errorf("draft for %d = %v", u.ID, err)
		}
	}
	// Closed downloads are audited, the open level is not.
	r.must(r.svc.ReportExported(ctx, act(r.money), r.pr.ID, domain.ReportOpen, "pdf"))
	r.must(r.svc.ReportExported(ctx, act(r.money), r.pr.ID, domain.ReportClosed, "csv"))
	entries, _, err := r.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActReportExported}})
	r.must(err)
	if len(entries) != 1 || entries[0].Target != domain.ProjectTarget(r.pr.ID) || !strings.Contains(mustJSON(t, entries[0].Details), `"kind":"project"`) {
		t.Errorf("audit = %+v", entries)
	}
}
