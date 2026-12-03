package domain_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// entranceHouse adds a house with entrances 1..entrances, each floors 1..floors
// with perFloor apartments, numbered on through the entrances.
func (p *pollEnv) entranceHouse(name string, entrances, floors, perFloor int) domain.House {
	p.t.Helper()
	h := domain.House{Name: name}
	p.must(p.r.Houses.Create(ctx, &h))
	n := 0
	for e := 1; e <= entrances; e++ {
		ent := domain.Entrance{HouseID: h.ID, Number: e}
		p.must(p.r.Entrances.Create(ctx, &ent))
		for f := 1; f <= floors; f++ {
			for k := 0; k < perFloor; k++ {
				n++
				floor := f
				pr := domain.Premise{HouseID: h.ID, EntranceID: &ent.ID, Floor: &floor, Number: strconv.Itoa(n), Type: domain.PremiseApartment,
					SortKey: domain.PremiseSortKey(strconv.Itoa(n)), Origin: domain.OriginMigrated}
				p.must(p.r.Premises.Create(ctx, &pr))
			}
		}
	}
	return h
}

// vote casts u's vote for premise n of h (mask: option bits).
func (p *pollEnv) vote(poll domain.Poll, u domain.User, h domain.House, n int, mask uint16) {
	p.t.Helper()
	_, err := p.polls.Cast(ctx, poll.ID, u.ID, p.unit(h, n), mask, 0, "telegram")
	p.must(err)
}

func TestTurnoutBySection(t *testing.T) {
	p := newPollEnv(t)
	he := p.entranceHouse("E", 2, 2, 1) // entrance 1: flats 1, 2; entrance 2: flats 3, 4
	common := p.mkPremise(0, "К-1", domain.PremiseNonresidential, nil)
	a := p.resident("+380501110001", he, 1, p.tenant)
	p.resident("+380501110002", he, 2, p.tenant)
	c := p.resident("+380501110003", he, 3, p.tenant)
	d := p.resident("+380501110004", p.house, 5, p.tenant)
	cm := p.mkUser("+380501110005")
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: cm.ID, PremiseID: common.ID, StatusID: p.tenant.ID}))
	poll := p.open()
	p.vote(poll, a, he, 1, 1)
	p.vote(poll, c, he, 3, 2)
	p.vote(poll, d, p.house, 5, 1)
	got, err := p.polls.TurnoutBySection(ctx, poll)
	p.must(err)
	type row struct {
		house           int64
		entrance        int
		voted, eligible int
	}
	var rows []row
	for _, s := range got {
		rows = append(rows, row{s.HouseID, s.EntranceNumber, s.Voted, s.Eligible})
	}
	want := []row{{p.house.ID, 0, 1, 1}, {he.ID, 1, 1, 2}, {he.ID, 2, 1, 1}, {0, 0, 0, 1}}
	if len(rows) != len(want) {
		t.Fatalf("sections = %+v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("sections = %+v, want %+v", rows, want)
		}
	}

	// Person mode: a person with flats in two entrances counts once, in the first.
	two := p.resident("+380501110006", he, 4, p.tenant, he, 2, p.tenant)
	person := p.open(func(in *domain.PollInput) { in.Count = ptr(domain.CountPerson) })
	_, err = p.polls.Cast(ctx, person.ID, two.ID, domain.PollUnit{UserID: two.ID}, 1, 0, "cabinet")
	p.must(err)
	got, err = p.polls.TurnoutBySection(ctx, person)
	p.must(err)
	total := 0
	for _, s := range got {
		total += s.Eligible
		if s.HouseID == he.ID && s.EntranceNumber == 1 && (s.Eligible != 3 || s.Voted != 1) {
			t.Fatalf("entrance 1 in person mode = %+v", s)
		}
	}
	if total != 6 {
		t.Fatalf("people = %d in %+v", total, got)
	}
}

// reportScene is two houses: "Е" with two entrances (flats 1–6 and 7–12, three
// floors of two) and the env's house "1" (no floors). Residents live in Е 1–6,
// Е 7–9 and 1/1, 1/2: sections of 6, 3 and 2 units.
type reportScene struct {
	*pollEnv
	he     domain.House
	people map[string]domain.User // "Е5", "15"…
}

func newReportScene(t *testing.T) *reportScene {
	p := newPollEnv(t)
	s := &reportScene{pollEnv: p, he: p.entranceHouse("Е", 2, 3, 2), people: map[string]domain.User{}}
	n := 0
	add := func(h domain.House, flat int) {
		n++
		s.people[h.Name+strconv.Itoa(flat)] = p.resident("+38050222"+fmtN(n), h, flat, p.tenant)
	}
	for f := 1; f <= 9; f++ {
		add(s.he, f)
	}
	add(p.house, 1)
	add(p.house, 2)
	return s
}

func fmtN(n int) string { return strconv.Itoa(1000 + n) }

// votes casts: Е1, Е2, Е3 for option 0, Е4 for 1, Е7 for 0, 1/1 for 1.
func (s *reportScene) votes(poll domain.Poll) {
	for _, v := range []struct {
		h    domain.House
		flat int
		mask uint16
	}{{s.he, 1, 1}, {s.he, 2, 1}, {s.he, 3, 1}, {s.he, 4, 2}, {s.he, 7, 1}, {s.house, 1, 2}} {
		s.vote(poll, s.people[v.h.Name+strconv.Itoa(v.flat)], v.h, v.flat, v.mask)
	}
}

func (s *reportScene) report(poll domain.Poll, level domain.ReportLevel) domain.Report {
	s.t.Helper()
	got, err := s.polls.Get(ctx, poll.ID)
	s.must(err)
	r, err := s.polls.Report(ctx, got, level, "uk")
	s.must(err)
	return r
}

func (s *reportScene) closed(mod ...func(*domain.PollInput)) domain.Poll {
	poll := s.open(mod...)
	s.votes(poll)
	s.must(s.polls.Close(ctx, poll.ID, s.a))
	got, err := s.polls.Get(ctx, poll.ID)
	s.must(err)
	return got
}

func openVote(in *domain.PollInput) { in.OpenVote = ptr(true) }

type rankRow struct {
	section  string
	done, of int
}

func rankRows(r domain.Report) []rankRow {
	if r.Ranking == nil {
		return nil
	}
	var out []rankRow
	for _, x := range r.Ranking.Rows {
		out = append(out, rankRow{x.Section, x.Done, x.Of})
	}
	return out
}

func columnTitles(r domain.Report) []string {
	var out []string
	for _, c := range r.Table.Columns {
		out = append(out, c.Title)
	}
	return out
}

func gridTones(g domain.Grid) map[string]domain.Tone {
	out := map[string]domain.Tone{}
	for _, c := range g.NoFloor {
		out[c.Number] = c.Tone
	}
	for _, e := range g.Entrances {
		for _, f := range e.Floors {
			for _, c := range f.Cells {
				out[c.Number] = c.Tone
			}
		}
	}
	return out
}

func TestPollReportClosedLevel(t *testing.T) {
	s := newReportScene(t)
	poll := s.closed(func(in *domain.PollInput) { in.RuleOption, in.RulePercent, in.RuleBase = ptr(0), ptr(50), ptr(domain.RuleOfCast) })
	r := s.report(poll, domain.ReportClosed)
	if r.Kind != domain.ReportPoll || r.Level != domain.ReportClosed || r.Lang != "uk" || r.Title != "Cameras in the yard?" {
		t.Fatalf("header = %+v", r)
	}
	if !strings.Contains(r.Subtitle, "Завершено") || !strings.Contains(r.Subtitle, "1 квартира = 1 голос") || !strings.Contains(r.Subtitle, "Голосують:") {
		t.Fatalf("subtitle = %q", r.Subtitle)
	}
	if len(r.KPIs) != 2 || r.KPIs[0].Value.V != 6 || r.KPIs[0].Of.V != 11 || r.KPIs[1].Value.V != 4 || r.KPIs[1].Of.V != 6 {
		t.Fatalf("kpis = %+v", r.KPIs)
	}
	if r.Donut == nil || r.Donut.Parts[0].Value != 6 || r.Donut.Parts[1].Value != 5 {
		t.Fatalf("donut = %+v", r.Donut)
	}
	// Closed: every section, small ones too, ranked by share.
	want := []rankRow{{"Е, під'їзд 1", 4, 6}, {"1", 1, 2}, {"Е, під'їзд 2", 1, 3}}
	if got := rankRows(r); fmt.Sprint(got) != fmt.Sprint(want) || r.Ranking.Title != "Явка за будинками й під'їздами" {
		t.Fatalf("ranking = %q %+v", r.Ranking.Title, got)
	}
	if len(r.Bars) != 1 || len(r.Bars[0].Rows) != 2 || r.Bars[0].Rows[0].Value != 4 || r.Bars[0].Rows[0].Of != 6 ||
		r.Bars[0].Rows[0].Note != "прийнято" || r.Bars[0].Rows[1].Note != "" {
		t.Fatalf("bars = %+v", r.Bars)
	}
	if len(r.Grids) != 2 || r.Grids[0].Title != "1" || r.Grids[1].Title != "Е" {
		t.Fatalf("grids = %+v", r.Grids)
	}
	tones := gridTones(r.Grids[1])
	if tones["1"] != domain.ToneOption(1) || tones["4"] != domain.ToneOption(2) || tones["5"] != domain.ToneNone || len(tones) != 9 {
		t.Fatalf("grid Е = %v", tones)
	}
	if len(r.Grids[1].Entrances) != 2 || r.Grids[1].Entrances[0].Name != "Під'їзд 1" {
		t.Fatalf("entrances = %+v", r.Grids[1].Entrances)
	}
	if got := columnTitles(r); fmt.Sprint(got) != "[Приміщення Голосували Відповідь Коли Канал]" || len(r.Table.Rows) != 11 {
		t.Fatalf("table = %v, %d rows", got, len(r.Table.Rows))
	}
	row := r.Table.Rows[0] // house 1, flat 1: voted "Проти" by Telegram
	if row[0].Text != "1, кв. 1" || row[1].Text != "так" || row[2].Text != "Проти" || row[3].Text == "" || row[4].Text != "Telegram" {
		t.Fatalf("row = %+v", row)
	}
	if row := r.Table.Rows[1]; row[1].Text != "ні" || row[2].Text != "" || row[3].Text != "" {
		t.Fatalf("not voted row = %+v", row)
	}
	// A secret poll's closed report says it is not for sharing.
	if !hasNote(r, "таємне") {
		t.Fatalf("notes = %v", r.Notes)
	}
}

func hasNote(r domain.Report, part string) bool {
	for _, n := range r.Notes {
		if strings.Contains(n, part) {
			return true
		}
	}
	return false
}

func TestPollReportOpenVisible(t *testing.T) {
	s := newReportScene(t)
	poll := s.closed(openVote)
	r := s.report(poll, domain.ReportOpen)
	if len(r.Bars) != 1 || len(r.Grids) != 2 || r.Table == nil {
		t.Fatalf("open vote, closed: bars %d grids %d table %v", len(r.Bars), len(r.Grids), r.Table)
	}
	if got := columnTitles(r); fmt.Sprint(got) != "[Приміщення Голосували Відповідь]" {
		t.Fatalf("open columns = %v", got)
	}
	for _, row := range r.Table.Rows {
		if len(row) != 3 {
			t.Fatalf("open row = %+v", row)
		}
	}
	if hasNote(r, "таємне") {
		t.Fatalf("notes = %v", r.Notes)
	}
}

func TestPollReportOpenHidesSecretRunning(t *testing.T) {
	for _, c := range []struct {
		name string
		mod  func(*domain.PollInput)
		full bool
	}{
		{"secret", func(*domain.PollInput) {}, false},
		{"open vote, results hidden", openVote, false},
		{"secret, live results", func(in *domain.PollInput) { in.LiveResults = ptr(true) }, false},
		{"open vote, live results", func(in *domain.PollInput) { in.OpenVote, in.LiveResults = ptr(true), ptr(true) }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newReportScene(t)
			poll := s.open(c.mod)
			s.votes(poll)
			r := s.report(poll, domain.ReportOpen)
			live := c.name == "secret, live results" || c.full
			if (len(r.Bars) == 1) != live || (len(r.KPIs) == 2) != live {
				t.Fatalf("bars %d kpis %d", len(r.Bars), len(r.KPIs))
			}
			if (len(r.Grids) > 0) != c.full || (r.Table != nil) != c.full {
				t.Fatalf("grids %d table %v", len(r.Grids), r.Table != nil)
			}
			if r.Donut == nil || r.Ranking == nil || !strings.Contains(r.Subtitle, "Триває до") {
				t.Fatalf("turnout missing: %+v", r)
			}
			if !live && !hasNote(r, "Результати") {
				t.Fatalf("notes = %v", r.Notes)
			}
			// The closed level of the same running poll shows everything.
			cl := s.report(poll, domain.ReportClosed)
			if len(cl.Bars) != 1 || len(cl.Grids) != 2 || cl.Table == nil {
				t.Fatalf("closed level of a running poll: %+v", cl)
			}
		})
	}
}

func TestPollReportFoldsSmallSections(t *testing.T) {
	s := newReportScene(t)
	poll := s.closed(openVote)
	r := s.report(poll, domain.ReportOpen)
	// House 1 has 2 flats in scope: too few on its own, and too few as "Інші" too, so it is left out.
	want := []rankRow{{"Е, під'їзд 1", 4, 6}, {"Е, під'їзд 2", 1, 3}}
	if got := rankRows(r); fmt.Sprint(got) != fmt.Sprint(want) || !hasNote(r, "менше трьох") || r.Ranking.Title != "Явка за під'їздами" {
		t.Fatalf("open ranking = %q %+v, notes %v", r.Ranking.Title, got, r.Notes)
	}
	if got := rankRows(s.report(poll, domain.ReportClosed)); len(got) != 3 || got[1].section != "1" || hasNote(s.report(poll, domain.ReportClosed), "менше трьох") {
		t.Fatalf("closed ranking = %+v", got)
	}

	// With a flat of house 2 as well, the small ones together make "Інші".
	s2 := newReportScene(t)
	s2.resident("+380502227777", s2.houseB, 1, s2.tenant)
	poll2 := s2.closed(openVote)
	want = []rankRow{{"Е, під'їзд 1", 4, 6}, {"Е, під'їзд 2", 1, 3}, {"Інші", 1, 3}}
	if got := rankRows(s2.report(poll2, domain.ReportOpen)); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("open ranking with Інші = %+v", got)
	}
}

func TestPollReportPersonMode(t *testing.T) {
	s := newReportScene(t)
	poll := s.open(func(in *domain.PollInput) { in.Count, in.LiveResults = ptr(domain.CountPerson), ptr(true) })
	for _, k := range []string{"Е1", "Е7", "11"} {
		u := s.people[k]
		_, err := s.polls.Cast(ctx, poll.ID, u.ID, domain.PollUnit{UserID: u.ID}, 1, 0, "cabinet")
		s.must(err)
	}
	s.must(s.polls.Close(ctx, poll.ID, s.a))
	for _, level := range []domain.ReportLevel{domain.ReportOpen, domain.ReportClosed} {
		r := s.report(poll, level)
		if len(r.Grids) != 0 || r.Table != nil || len(r.Bars) != 1 {
			t.Fatalf("%s: grids %d table %v bars %d", level, len(r.Grids), r.Table, len(r.Bars))
		}
		if r.KPIs[0].Label != "Проголосували людей" || r.KPIs[0].Value.V != 3 || r.KPIs[0].Of.V != 11 {
			t.Fatalf("%s: kpi = %+v", level, r.KPIs[0])
		}
		total := 0
		for _, x := range r.Ranking.Rows {
			total += x.Of
		}
		// The open level leaves out house 1's two people (too few, even as "Інші").
		if want := map[domain.ReportLevel]int{domain.ReportOpen: 9, domain.ReportClosed: 11}[level]; total != want {
			t.Fatalf("%s: people in sections = %d, want %d", level, total, want)
		}
	}
}

func TestPollReportUsesKeptUnits(t *testing.T) {
	s := newReportScene(t)
	poll := s.closed(openVote)
	before := s.report(poll, domain.ReportClosed)
	// People move after the closing.
	s.moveOut(s.people["Е5"])
	s.resident("+380502229999", s.he, 10, s.tenant)
	after := s.report(poll, domain.ReportClosed)
	if fmt.Sprint(rankRows(before)) != fmt.Sprint(rankRows(after)) || len(after.Table.Rows) != 11 || hasNote(after, "сьогоднішніми") {
		t.Fatalf("before %+v, after %+v, notes %v", rankRows(before), rankRows(after), after.Notes)
	}
	// A poll closed before the units were kept uses today's residents and says so.
	if _, err := s.db.DB.Exec(`UPDATE polls SET eligible_kept = 0 WHERE id = ?`, poll.ID); err != nil {
		t.Fatal(err)
	}
	legacy := s.report(poll, domain.ReportClosed)
	if !hasNote(legacy, "сьогоднішніми") || legacy.Donut.Parts[0].Value != 6 {
		t.Fatalf("legacy notes = %v", legacy.Notes)
	}
}

func TestPollReportNoNamesOrPhones(t *testing.T) {
	s := newReportScene(t)
	poll := s.closed(openVote)
	for _, level := range []domain.ReportLevel{domain.ReportOpen, domain.ReportClosed} {
		b, err := json.Marshal(s.report(poll, level))
		s.must(err)
		for _, u := range s.people {
			for _, bad := range []string{u.FirstName, u.Phone, u.Phone[4:]} {
				if strings.Contains(string(b), bad) {
					t.Fatalf("%s report contains %q", level, bad)
				}
			}
		}
		var buf bytes.Buffer
		s.must(domain.WriteReportCSV(&buf, s.report(poll, level)))
		if strings.Contains(buf.String(), "Olena") || strings.Contains(buf.String(), "+38050") {
			t.Fatalf("%s csv has a name or phone", level)
		}
	}
}

func TestPollReportMultipleChoice(t *testing.T) {
	s := newReportScene(t)
	poll := s.open(func(in *domain.PollInput) {
		in.Standard, in.Options, in.Multiple, in.OpenVote = ptr(false), ptr([]string{"Камери", "Шлагбаум", "Світло"}), ptr(true), ptr(true)
	})
	s.vote(poll, s.people["Е1"], s.he, 1, 0b101)
	s.vote(poll, s.people["Е2"], s.he, 2, 0b010)
	s.must(s.polls.Close(ctx, poll.ID, s.a))
	r := s.report(poll, domain.ReportOpen)
	tones := gridTones(r.Grids[1])
	if tones["1"] != domain.ToneDone || tones["2"] != domain.ToneDone || tones["3"] != domain.ToneNone {
		t.Fatalf("tones = %v", tones)
	}
	if r.Table.Rows[2][2].Text != "Камери, Світло" || !hasNote(r, "кілька") {
		t.Fatalf("row = %+v notes %v", r.Table.Rows[2], r.Notes)
	}
}

func TestPollReportStates(t *testing.T) {
	s := newReportScene(t)
	d, err := s.polls.Create(ctx, s.input(), s.a)
	s.must(err)
	if _, err := s.polls.Report(ctx, d, domain.ReportClosed, "uk"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("draft = %v", err)
	}
	poll := s.open()
	s.must(s.polls.Cancel(ctx, poll.ID, "no", s.a))
	poll, _ = s.polls.Get(ctx, poll.ID)
	if _, err := s.polls.Report(ctx, poll, domain.ReportClosed, "uk"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("cancelled = %v", err)
	}
	// English texts.
	r, err := s.polls.Report(ctx, s.closed(openVote), domain.ReportOpen, "en")
	s.must(err)
	if r.Lang != "en" || r.Table.Columns[0].Title != "Premises" || !strings.Contains(r.Subtitle, "Closed") {
		t.Fatalf("en = %q %+v", r.Subtitle, r.Table.Columns)
	}
}

func TestPollReportScope(t *testing.T) {
	s := newReportScene(t)
	poll := s.open(func(in *domain.PollInput) { in.HouseIDs = ptr([]int64{s.he.ID}) })
	in := s.people["Е1"]
	out := s.people["11"]
	for _, c := range []struct {
		u    domain.User
		want bool
	}{{in, true}, {out, false}, {s.admin, true}} {
		if got, err := s.polls.InReportScope(ctx, poll, c.u); err != nil || got != c.want {
			t.Fatalf("%s in scope = %v %v", c.u.Phone, got, err)
		}
	}
	// After the closing, someone who moved out of a kept flat… is out; who moved into one is in.
	s.must(s.polls.Close(ctx, poll.ID, s.a))
	poll, _ = s.polls.Get(ctx, poll.ID)
	s.moveOut(in)
	newcomer := s.resident("+380502228888", s.he, 1, s.tenant)
	if got, _ := s.polls.InReportScope(ctx, poll, in); got {
		t.Fatal("moved out: still in scope")
	}
	if got, _ := s.polls.InReportScope(ctx, poll, newcomer); !got {
		t.Fatal("moved into a kept flat: not in scope")
	}
}
