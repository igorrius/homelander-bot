package domain

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Reports of a general meeting (#109): turnout by area, the decisions, the sections and which premises took part,
// never how anyone voted.

// What a meeting's report covers.
const (
	MeetingReportAll     = "all"     // the whole voting, with the sections compared
	MeetingReportSection = "section" // one entrance, or a house without entrances
	MeetingReportPublic  = "public"  // turnout and decisions alone, for people outside
)

// MeetingReportScope picks a report: Part is a MeetingReport… value ("" is all), Section the key of its section.
type MeetingReportScope struct {
	Part    string
	Section string
}

// MeetingSection is an entrance, or a house's premises in no entrance, and how it voted so far.
type MeetingSection struct {
	Key      string `json:"key"` // "e12" an entrance, "h3" a house
	Name     string `json:"name"`
	Premises int    `json:"premises"`
	Full     int    `json:"-"`
	Part     int    `json:"-"`
	Area     int64  `json:"-"`
	Voted    int64  `json:"-"`
	// Before is the area that had voted a day ago.
	Before int64 `json:"-"`
}

type meetingPlace struct {
	key, house, entrance string
	houseID              int64
	number               int
	premise              Premise
}

// placed finds each premise of the register with its section; the community's own premises have none.
func (s *MeetingService) placed(ctx context.Context, loc string) (map[int64]meetingPlace, error) {
	hs, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return nil, err
	}
	out := map[int64]meetingPlace{}
	for i := range len(hs) + 1 {
		var id int64
		name := ""
		if i < len(hs) {
			id, name = hs[i].ID, hs[i].Name
		}
		ps, err := s.R.Premises.ByHouse(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			x := meetingPlace{house: name, houseID: id, premise: p}
			switch {
			case p.EntranceID != nil:
				x.key, x.number = "e"+strconv.FormatInt(*p.EntranceID, 10), p.EntranceNumber
				x.entrance = EntranceLabel(s.I18n, loc, p.EntranceNumber, p.EntranceName)
			case id != 0:
				x.key = "h" + strconv.FormatInt(id, 10)
			}
			out[p.ID] = x
		}
	}
	return out, nil
}

// sections groups the premises by section, in the order of the houses and entrances. before are the ballots as they
// were a day ago.
func sections(ps, before []PremiseTurnout, at map[int64]meetingPlace) []MeetingSection {
	type group struct {
		MeetingSection
		at meetingPlace
	}
	var gs []*group
	byKey, houses := map[string]*group{}, map[int64]bool{}
	for i, p := range ps {
		where, ok := at[p.ID]
		if !ok || where.key == "" {
			continue
		}
		g := byKey[where.key]
		if g == nil {
			g = &group{MeetingSection: MeetingSection{Key: where.key}, at: where}
			byKey[where.key] = g
			gs = append(gs, g)
			houses[where.houseID] = true
		}
		g.Premises++
		g.Area += p.Area
		g.Voted += p.Voted
		g.Before += before[i].Voted
		switch p.State {
		case TurnoutFull:
			g.Full++
		case TurnoutPart:
			g.Part++
		}
	}
	slices.SortStableFunc(gs, func(a, b *group) int {
		if a.at.houseID != b.at.houseID {
			return int(a.at.houseID - b.at.houseID)
		}
		return a.at.number - b.at.number
	})
	out := make([]MeetingSection, 0, len(gs))
	for _, g := range gs {
		switch {
		case g.at.entrance == "":
			g.Name = g.at.house
		case len(houses) == 1:
			g.Name = upperFirst(g.at.entrance)
		default:
			g.Name = g.at.house + ", " + g.at.entrance
		}
		out = append(out, g.MeetingSection)
	}
	return out
}

// ballotsAt is the ballots as they were at a time.
func ballotsAt(bs []MeetingBallot, at time.Time) []MeetingBallot {
	var out []MeetingBallot
	for _, b := range bs {
		if b.CreatedAt.After(at) {
			continue
		}
		if b.AnnulledAt != nil && b.AnnulledAt.After(at) {
			b.AnnulledAt = nil
		}
		out = append(out, b)
	}
	return out
}

// Sections lists the sections whose premises vote, before the start too; a trial's invented apartments are in none.
func (s *MeetingService) Sections(ctx context.Context, id int64) ([]MeetingSection, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return nil, err
	}
	m, err := s.R.Meetings.Get(ctx, id)
	if err != nil || m.Settings.Trial {
		return []MeetingSection{}, err
	}
	var ps []MeetingPremise
	if m.StartedAt != nil {
		ps, err = s.R.Meetings.Premises(ctx, id)
	}
	if err == nil && len(ps) == 0 {
		ps, err = s.meetingPremises(ctx, m.Settings)
	}
	if err != nil {
		return nil, err
	}
	at, err := s.placed(ctx, s.lang(ctx, ""))
	if err != nil {
		return nil, err
	}
	none := premiseTurnout(ps, nil)
	return sections(none, none, at), nil
}

// reportTable says whether a level shows which premises took part.
func (m Meeting) reportTable(closed bool) bool { return closed || m.shown(m.Settings.Turnout) }

type meetingReport struct {
	s    *MeetingService
	x    voting
	lang string
	res  MeetingResults
	// ps are the premises of the report, all of the voting's or the section's.
	ps  []PremiseTurnout
	at  map[int64]meetingPlace
	all []MeetingSection
	sec *MeetingSection
}

func (b *meetingReport) t(key string, data map[string]any) string {
	return b.s.I18n.T(b.lang, "report.meeting."+key, data, nil)
}

func (b *meetingReport) area(v int64) string {
	return FormatAmount(b.lang, "", Amount{V: v, Unit: UnitArea}) + " " + b.s.I18n.T(b.lang, "report.sqm", nil, nil)
}

// Report builds the report of a voting that started. A draft has none (ErrNotFound), nor a cancelled one
// (ErrConflict).
func (s *MeetingService) Report(ctx context.Context, id int64, scope MeetingReportScope, level ReportLevel, lang string) (Report, error) {
	b, err := s.reportOf(ctx, id, scope, lang)
	if err != nil {
		return Report{}, err
	}
	site, err := s.R.Site.Get(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Report{}, err
	}
	return b.build(scope, level == ReportClosed, reportCommunity(site, b.lang)), nil
}

func (s *MeetingService) reportOf(ctx context.Context, id int64, scope MeetingReportScope, lang string) (*meetingReport, error) {
	if s.I18n == nil {
		return nil, ErrTryLater
	}
	x, err := s.voting(ctx, id)
	if errors.Is(err, ErrConflict) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if x.m.State == MeetingCancelled {
		return nil, ErrConflict
	}
	b := &meetingReport{s: s, x: x, lang: s.lang(ctx, lang), res: x.results(), at: map[int64]meetingPlace{}}
	b.ps = premiseTurnout(x.premises, x.ballots)
	if !x.m.Settings.Trial { // a trial's premises are not in the register
		if b.at, err = s.placed(ctx, b.lang); err != nil {
			return nil, err
		}
	}
	b.all = sections(b.ps, premiseTurnout(x.premises, ballotsAt(x.ballots, s.Now().Add(-24*time.Hour))), b.at)
	switch scope.Part {
	case "", MeetingReportAll, MeetingReportPublic:
	case MeetingReportSection:
		i := slices.IndexFunc(b.all, func(g MeetingSection) bool { return g.Key == scope.Section })
		if i < 0 {
			return nil, ErrNotFound
		}
		b.sec = &b.all[i]
		b.ps = slices.DeleteFunc(b.ps, func(p PremiseTurnout) bool { return b.at[p.ID].key != scope.Section })
	default:
		return nil, &ValidationError{Fields: map[string]string{"part": "invalid"}}
	}
	return b, nil
}

func (b *meetingReport) build(scope MeetingReportScope, closed bool, community string) Report {
	m, tn := b.x.m, b.res.Turnout
	loc := b.s.Location
	if loc == nil {
		loc = time.Local
	}
	r := Report{Kind: ReportMeeting, Title: b.s.shownTitle(m, b.lang), Community: community, Generated: b.s.Now(), Level: ReportOpen, BarsFirst: true,
		Lang: b.lang, Location: loc}
	if closed {
		r.Level = ReportClosed
	}
	if m.State == MeetingClosed {
		r.Subtitle = b.t("closed", map[string]any{"At": localDay(Day(b.s.local(*m.ClosedAt)), b.lang)})
	} else {
		r.Subtitle = b.t("open", map[string]any{"From": localDay(m.SurveyFrom, b.lang), "Until": localDay(m.SurveyTo, b.lang)})
	}
	area, voted, full, part, premises := tn.Area, tn.Voted, tn.Full, tn.Part, tn.Premises
	if b.sec != nil {
		r.Subtitle = b.sec.Name + " · " + r.Subtitle
		area, voted, full, part, premises = b.sec.Area, b.sec.Voted, b.sec.Full, b.sec.Part, b.sec.Premises
	}
	r.KPIs = []KPI{{Label: b.t("voted", nil), Value: Amount{V: voted, Unit: UnitArea}, Of: &Amount{V: area, Unit: UnitArea}, Tone: ToneDone}}
	all := Count(premises)
	r.KPIs = append(r.KPIs, KPI{Label: b.t("premises", nil), Value: Count(full + part), Of: &all, Tone: ToneAccent})
	shown := closed || m.shown(m.Settings.Results)
	accepted, asked := b.decided()
	if shown && asked > 0 {
		of := Count(asked)
		r.KPIs = append(r.KPIs, KPI{Label: b.t("accepted", nil), Value: Count(accepted), Of: &of, Tone: ToneOption(1)})
	}
	if b.sec != nil {
		r.Donut = &Donut{Title: b.t("premisesTitle", nil), Parts: []DonutPart{
			{Label: b.t("full", nil), Value: int64(full), Tone: ToneDone},
			{Label: b.t("part", nil), Value: int64(part), Tone: TonePartial},
			{Label: b.t("none", nil), Value: int64(premises - full - part), Tone: ToneNone}}}
	} else {
		r.Donut = &Donut{Title: b.t("turnout", nil), Unit: UnitArea, Parts: []DonutPart{
			{Label: b.t("votedPart", nil), Value: voted, Tone: ToneDone},
			{Label: b.t("notVoted", nil), Value: max(area-voted, 0), Tone: ToneNone}}}
	}
	if shown {
		r.Bars = b.bars()
	} else {
		r.Notes = append(r.Notes, b.t("note.resultsLater", nil))
	}
	if scope.Part == MeetingReportPublic {
		return r
	}
	if b.sec == nil {
		if folded := b.ranking(&r, closed); folded {
			r.Notes = append(r.Notes, b.t("note.folded", nil))
		}
	}
	r.Facts = b.facts(shown)
	if m.reportTable(closed) {
		b.perPremise(&r)
		r.Notes = append(r.Notes, b.t("note.secret", nil))
	} else {
		r.Notes = append(r.Notes, b.t("note.premisesLater", nil))
	}
	return r
}

// decided counts the accepted decisions among those people vote on.
func (b *meetingReport) decided() (accepted, asked int) {
	for _, q := range b.res.Questions {
		if q.Verdict == VerdictWithdrawn {
			continue
		}
		asked++
		if q.Verdict == VerdictAccepted {
			accepted++
		}
	}
	return accepted, asked
}

// bars show the votes for each decision: by area, then those where one owner is one vote.
func (b *meetingReport) bars() []Bars {
	word := b.x.m.Settings.Answers.For
	byArea := Bars{Title: b.t("byArea", map[string]any{"For": word}), Unit: UnitArea}
	byOwner := Bars{Title: b.t("byOwner", map[string]any{"For": word})}
	for i, q := range b.res.Questions {
		if q.Verdict == VerdictWithdrawn {
			continue
		}
		bar := Bar{Label: strconv.Itoa(q.Number) + ". " + b.x.m.Questions[i].Title, Value: q.For, Of: q.Total, Tone: ToneAccent,
			Note: b.t("verdict."+q.Verdict, nil), Text: cutPercent(b.lang, q.For, q.Total)}
		switch q.Verdict {
		case VerdictAccepted:
			bar.Tone = ToneDone
		case VerdictRejected:
			bar.Tone = TonePending
		case VerdictWaiting:
			missing := FormatAmount(b.lang, "", Count(int(q.Missing)))
			if q.Base == BaseArea {
				missing = b.area(q.Missing)
			}
			bar.Note = b.t("short", map[string]any{"Missing": missing})
		}
		if q.Base == BaseArea {
			byArea.Rows = append(byArea.Rows, bar)
		} else {
			byOwner.Rows = append(byOwner.Rows, bar)
		}
	}
	return slices.DeleteFunc([]Bars{byArea, byOwner}, func(x Bars) bool { return len(x.Rows) == 0 })
}

// ranking compares the sections by the area that voted, in whole m². The open level folds the sections with fewer than
// minOpenSection premises, as other reports do, and says so.
func (b *meetingReport) ranking(r *Report, closed bool) bool {
	rk := &Ranking{Title: b.t("bySection", nil)}
	other, n := RankRow{Section: b.t("otherSections", nil)}, 0
	row := func(g MeetingSection) RankRow {
		return RankRow{Section: g.Name, Done: int((g.Voted + 50) / 100), Of: int((g.Area + 50) / 100)}
	}
	for _, g := range b.all {
		x := row(g)
		if !closed && g.Premises < minOpenSection {
			other.Done, other.Of, n = other.Done+x.Done, other.Of+x.Of, n+g.Premises
			continue
		}
		rk.Rows = append(rk.Rows, x)
	}
	SortRanking(rk.Rows)
	if n >= minOpenSection {
		rk.Rows = append(rk.Rows, other)
	}
	if len(rk.Rows) > 1 {
		r.Ranking = rk
	}
	return n > 0
}

// place is the section's place by turnout; equal turnouts share it.
func (b *meetingReport) place() int {
	n := 1
	for _, g := range b.all {
		if g.Voted*max(b.sec.Area, 1) > b.sec.Voted*max(g.Area, 1) {
			n++
		}
	}
	return n
}

// lastDay is the area that voted in the last day, of the section or the whole.
func (b *meetingReport) lastDay() int64 {
	if b.sec != nil {
		return b.sec.Voted - b.sec.Before
	}
	var before int64
	for _, p := range premiseTurnout(b.x.premises, ballotsAt(b.x.ballots, b.s.Now().Add(-24*time.Hour))) {
		before += p.Voted
	}
	return b.res.Turnout.Voted - before
}

// closest is the question with the smallest part of all votes still missing.
func (b *meetingReport) closest() (QuestionResult, bool) {
	var out QuestionResult
	for _, q := range b.res.Questions {
		if q.Verdict == VerdictWaiting && q.Base == BaseArea && q.Total > 0 && (out.Total == 0 || q.Missing*out.Total < out.Missing*q.Total) {
			out = q
		}
	}
	return out, out.Total > 0
}

func (b *meetingReport) facts(shown bool) *Facts {
	f := &Facts{Title: b.t("facts", nil)}
	add := func(key, value string) { f.Rows = append(f.Rows, Fact{Label: b.t(key, nil), Value: value}) }
	if b.sec != nil && len(b.all) > 1 {
		add("place", b.t("placeOf", map[string]any{"N": b.place(), "Of": len(b.all)}))
	}
	if b.x.m.State == MeetingOpen {
		add("lastDay", signed(b.lastDay(), b.area))
	}
	if b.sec != nil {
		add("whole", cutPercent(b.lang, b.res.Turnout.Voted, b.res.Turnout.Area))
	} else if t := b.res.Turnout; t.Electronic > 0 {
		add("sheets", b.t("sheetsOf", map[string]any{"Electronic": t.Electronic, "Paper": t.Sheets - t.Electronic}))
	}
	if q, ok := b.closest(); ok && shown {
		add("closest", b.t("missing", map[string]any{"N": q.Number, "Area": b.area(q.Missing)}))
	}
	if len(f.Rows) == 0 {
		return nil
	}
	return f
}

// cutPercent is a part in percent, cut to hundredths and never rounded: 49.999 % is not a half.
func cutPercent(lang string, part, of int64) string {
	if of <= 0 {
		return "—"
	}
	n := new(big.Int).Div(new(big.Int).Mul(big.NewInt(part), big.NewInt(10000)), big.NewInt(of)).Int64()
	s := strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%d.%02d", n/100, n%100), "0"), ".")
	if lang == "uk" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s + "%"
}

func signed(v int64, area func(int64) string) string {
	switch {
	case v > 0:
		return "+" + area(v)
	case v < 0:
		return "−" + area(-v)
	}
	return area(0)
}

// tones of a premise's part in the voting.
var turnoutTones = map[string]Tone{TurnoutFull: ToneDone, TurnoutPart: TonePartial, TurnoutNone: ToneNone}

// perPremise adds the grids and the table of which premises took part.
func (b *meetingReport) perPremise(r *Report) {
	legend := []Legend{}
	for _, st := range []string{TurnoutFull, TurnoutPart, TurnoutNone} {
		legend = append(legend, Legend{Tone: turnoutTones[st], Label: b.t(st, nil)})
	}
	var order []string
	cells := map[string][]GridPremise{}
	t := &Table{Columns: []Column{{Title: b.t("col.premise", nil), Wide: true}, {Title: b.t("col.voted", nil)},
		{Title: b.t("col.area", nil)}, {Title: b.t("col.votedArea", nil)}}, Rows: [][]TableCell{}}
	for _, p := range b.ps {
		at := b.at[p.ID]
		if _, ok := cells[p.House]; !ok {
			order = append(order, p.House)
		}
		gp := GridPremise{Number: p.Number, SortKey: p.SortKey, Floor: at.premise.Floor, Entrance: at.premise.EntranceNumber, Tone: turnoutTones[p.State]}
		if at.entrance != "" {
			gp.EntranceName = upperFirst(at.entrance)
		}
		cells[p.House] = append(cells[p.House], gp)
		label := PremiseLabel(b.s.I18n, b.lang, p.Type, p.Number)
		if p.House != "" {
			label = p.House + ", " + label
		}
		t.Rows = append(t.Rows, []TableCell{TextCell(label), {Text: b.t(p.State, nil), Tone: turnoutTones[p.State]},
			TextCell(b.area(p.Area)), TextCell(b.area(p.Voted))})
	}
	for _, h := range order {
		title := h
		if title == "" {
			title = b.t("common", nil)
			if b.x.m.Settings.Trial {
				title = b.t("premisesTitle", nil)
			}
		}
		r.Grids = append(r.Grids, BuildGrid(title, cells[h], legend))
	}
	r.Table = t
}

// ForChats leaves out what must not go to chats: which premises took part. An open picture is made to be sent there.
func (r Report) ForChats() Report {
	r.Grids, r.Table = nil, nil
	return r
}

// caption is the text over a report's picture in a chat.
func (b *meetingReport) caption(r Report) string {
	k := r.KPIs[0]
	lines := []string{"🏛 " + cut(r.Title, captionTitle)}
	data := map[string]any{"Percent": cutPercent(b.lang, k.Value.V, k.Of.V), "Voted": b.area(k.Value.V), "Of": b.area(k.Of.V)}
	if b.sec != nil {
		data["Section"] = b.sec.Name
		lines = append(lines, b.t("caption.section", data))
		if len(b.all) > 1 {
			lines = append(lines, b.t("caption.place", map[string]any{"N": b.place(), "Of": len(b.all)}))
		}
	} else {
		lines = append(lines, b.t("caption.all", data))
	}
	if len(r.Bars) > 0 {
		n, of := b.decided()
		lines = append(lines, b.t("caption.accepted", map[string]any{"N": n, "Of": of}))
	}
	if b.x.m.State == MeetingOpen {
		lines = append(lines, b.t("caption.until", map[string]any{"Until": localDay(b.x.m.SurveyTo, b.lang)}))
	}
	return strings.Join(lines, "\n")
}

// ResidentReport is the open report of a voting for a resident whom its settings let see the turnout.
func (s *MeetingService) ResidentReport(ctx context.Context, u User, id int64, lang string) (Report, error) {
	m, err := s.MyMeeting(ctx, u, id)
	if err != nil {
		return Report{}, err
	}
	if m.State == MeetingCancelled {
		return Report{}, ErrNotFound
	}
	if !m.SeeTurnout {
		return Report{}, ErrForbidden
	}
	return s.Report(ctx, id, MeetingReportScope{}, ReportOpen, lang)
}

// ReportExported writes a closed-level download to the audit log.
func (s *MeetingService) ReportExported(ctx context.Context, a Actor, id int64, level ReportLevel, format string) error {
	if level != ReportClosed {
		return nil
	}
	return s.audit(ctx, a, ActReportExported, id, map[string]any{"kind": string(ReportMeeting), "level": string(level), "format": format})
}
