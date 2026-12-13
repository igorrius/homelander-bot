package domain

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The poll report (reports design §5.1): turnout, sections, results, the grid
// of flats and the per-flat table, at the open level (what residents may see)
// or the closed one (admins). Every privacy rule of the open level is decided
// here; the renderer draws whatever it is given.

// minOpenSection is the fewest units a section must have in scope to show on
// its own at the open level; smaller ones fold into "Other" (design §5).
const minOpenSection = 3

// Locale is the community's language: texts for chats, and for people who chose none.
func (s *PollService) Locale(ctx context.Context) string { return s.locale(ctx) }

// reportPerFlat says whether the poll's report has the grid of flats and the per-flat table at a level: per
// apartment, and at the open level only with Open vote once the results are visible (as the cabinet shows it).
func (p Poll) reportPerFlat(closed bool) bool {
	return p.Count == CountApartment && (closed || (p.OpenVote && p.ResultsVisible()))
}

// Report builds p's report at a level, with every text in lang. A draft has no
// report (ErrNotFound), nor a cancelled poll (ErrConflict).
func (s *PollService) Report(ctx context.Context, p Poll, level ReportLevel, lang string) (Report, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return Report{}, err
	}
	switch p.State {
	case PollDraft:
		return Report{}, ErrNotFound
	case PollCancelled:
		return Report{}, ErrConflict
	}
	closed := level == ReportClosed
	f, err := s.facts(ctx, p)
	if err != nil {
		return Report{}, err
	}
	var res PollResult
	if p.State == PollClosed && p.Result != nil {
		res = *p.Result
	} else if res, err = s.Tally(ctx, p); err != nil {
		return Report{}, err
	}
	b := pollReport{s: s, ctx: ctx, p: p, lang: lang, f: f, houses: map[int64]string{}}
	statuses, err := s.statusNames(ctx, lang, p)
	if err != nil {
		return Report{}, err
	}
	site, err := s.R.Site.Get(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Report{}, err
	}
	r := Report{Kind: ReportPoll, Title: p.Question, Subtitle: b.subtitle(statuses), Community: reportCommunity(site, lang),
		Generated: s.Now(), Level: level, Lang: lang, Location: b.zone()}

	resultsShown := closed || p.ResultsVisible()
	perFlat := p.reportPerFlat(closed)

	r.KPIs = []KPI{{Label: b.t("report.poll.voted."+string(p.Count), nil), Value: Count(res.Cast),
		Of: &Amount{V: int64(res.Eligible)}, Tone: ToneDone}}
	if resultsShown {
		if k, ok := b.resultKPI(res); ok {
			r.KPIs = append(r.KPIs, k)
		}
	}
	r.Donut = &Donut{Title: b.t("report.poll.turnout", nil), Parts: []DonutPart{
		{Label: b.t("report.poll.votedPart", nil), Value: int64(res.Cast), Tone: ToneDone},
		{Label: b.t("report.poll.notVoted", nil), Value: int64(max(res.Eligible-res.Cast, 0)), Tone: ToneNone},
	}}
	folded, err := b.ranking(&r, closed)
	if err != nil {
		return Report{}, err
	}
	if resultsShown {
		r.Bars = []Bars{b.results(res)}
	}
	if perFlat {
		if err := b.grids(&r); err != nil {
			return Report{}, err
		}
		if err := b.table(&r, closed); err != nil {
			return Report{}, err
		}
	}

	// Notes: why something is not here, and what to keep in mind.
	note := func(key string) { r.Notes = append(r.Notes, b.t("report.poll.note."+key, nil)) }
	if !resultsShown {
		note("resultsLater")
	}
	if p.Count == CountApartment && !closed {
		switch {
		case !p.OpenVote:
			note("secret")
		case !perFlat:
			note("perFlatLater")
		}
	}
	if closed && p.Count == CountApartment && !p.OpenVote {
		note("closedSecret")
	}
	if p.Multiple && resultsShown {
		note("multiple")
	}
	if p.Count == CountPerson {
		note("person")
	}
	if folded {
		note("folded")
	}
	if p.State == PollClosed && !f.kept {
		note("legacy")
	}
	return r, nil
}

// reportCommunity is the community's name in lang, else in any language.
func reportCommunity(st SiteSettings, lang string) string {
	if v := strings.TrimSpace(st.CommunityName[lang]); v != "" {
		return v
	}
	keys := make([]string, 0, len(st.CommunityName))
	for k := range st.CommunityName {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if v := strings.TrimSpace(st.CommunityName[k]); v != "" {
			return v
		}
	}
	return "Homelander"
}

// pollReport builds one report.
type pollReport struct {
	s      *PollService
	ctx    context.Context
	p      Poll
	lang   string
	f      pollFacts
	houses map[int64]string
}

func (b *pollReport) t(key string, data map[string]any) string { return b.s.I18n.T(b.lang, key, data, nil) }

// house is a house's name; house 0 is the community premises.
func (b *pollReport) house(id int64) (string, error) {
	if id == 0 {
		return b.t("report.poll.common", nil), nil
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

func (b *pollReport) option(i int) string { return optionText(b.s.I18n, b.lang, b.p, i) }

// zone is the community's time zone, as the bot shows poll dates in.
func (b *pollReport) zone() *time.Location {
	if b.s.Location != nil {
		return b.s.Location
	}
	return time.Local
}

// when writes a time as the renderer writes the report's own date.
func (b *pollReport) when(t time.Time) string {
	if b.lang == "en" {
		return t.In(b.zone()).Format("2 Jan 2006, 15:04")
	}
	return t.In(b.zone()).Format("02.01.2006, 15:04")
}

// subtitle is the state with its date, who votes and what one vote is.
func (b *pollReport) subtitle(statuses []string) string {
	var parts []string
	if b.p.State == PollOpen {
		parts = append(parts, b.t("report.poll.open", map[string]any{"Until": b.when(b.p.EndsAt)}))
	} else if b.p.ClosedAt != nil {
		parts = append(parts, b.t("report.poll.closed", map[string]any{"At": b.when(*b.p.ClosedAt)}))
	}
	if len(statuses) > 0 {
		parts = append(parts, b.t("polls.who", map[string]any{"Statuses": strings.Join(statuses, ", ")}))
	}
	parts = append(parts, b.t("polls.count."+string(b.p.Count), nil))
	return strings.Join(parts, " · ")
}

// resultKPI is the rule's option against its base, or the leading option
// against the votes cast; none before anyone voted.
func (b *pollReport) resultKPI(res PollResult) (KPI, bool) {
	if o := b.p.RuleOption; o != nil && *o < len(res.Counts) {
		base := res.Eligible
		if b.p.RuleBase == RuleOfCast {
			base = res.Cast
		}
		return KPI{Label: b.t("report.poll.rule", map[string]any{"Option": b.option(*o), "Percent": b.p.RulePercent}),
			Value: Count(res.Counts[*o]), Of: &Amount{V: int64(base)}, Tone: ToneOption(*o + 1)}, true
	}
	lead := -1
	for i, n := range res.Counts {
		if n > 0 && (lead < 0 || n > res.Counts[lead]) {
			lead = i
		}
	}
	if lead < 0 {
		return KPI{}, false
	}
	return KPI{Label: b.t("report.poll.leading", map[string]any{"Option": b.option(lead)}), Value: Count(res.Counts[lead]),
		Of: &Amount{V: int64(res.Cast)}, Tone: ToneOption(lead + 1)}, true
}

// results is a bar per option, against the votes cast; the rule's option
// says whether it passed.
func (b *pollReport) results(res PollResult) Bars {
	bars := Bars{Title: b.t("report.poll.results", nil)}
	for i := range b.p.Options {
		n := 0
		if i < len(res.Counts) {
			n = res.Counts[i]
		}
		bar := Bar{Label: b.option(i), Value: int64(n), Of: int64(res.Cast), Tone: ToneOption(i + 1)}
		if b.p.RuleOption != nil && *b.p.RuleOption == i && res.Passed != nil {
			bar.Note = b.t(map[bool]string{true: "report.poll.passed", false: "report.poll.failed"}[*res.Passed], nil)
		}
		bars.Rows = append(bars.Rows, bar)
	}
	return bars
}

// upperFirst capitalises a label that starts a line: "під'їзд 2" → "Під'їзд 2".
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// ranking sets the turnout by section; the open level folds sections with
// fewer than minOpenSection units into one "Other" row, or leaves them out
// when even together they are fewer (reports true either way).
func (b *pollReport) ranking(r *Report, closed bool) (bool, error) {
	secs := b.f.sections()
	houses := map[int64]bool{}
	for _, s := range secs {
		houses[s.HouseID] = true
	}
	// The title says what the shown sections are.
	withEntrance, without := false, false
	for _, s := range secs {
		if s.HouseID == 0 || (!closed && s.Eligible < minOpenSection) {
			continue
		}
		if s.EntranceID != 0 {
			withEntrance = true
		} else {
			without = true
		}
	}
	title := "report.poll.byHouse"
	switch {
	case withEntrance && without:
		title = "report.poll.bySection"
	case withEntrance:
		title = "report.poll.byEntrance"
	}
	rk := &Ranking{Title: b.t(title, nil)}
	other := RankRow{Section: b.t("report.poll.otherSections", nil)}
	folded := false
	for _, s := range secs {
		name, err := b.house(s.HouseID)
		if err != nil {
			return false, err
		}
		if s.EntranceID != 0 {
			label := EntranceLabel(b.s.I18n, b.lang, s.EntranceNumber, s.EntranceName)
			if len(houses) == 1 {
				name = upperFirst(label)
			} else {
				name += ", " + label
			}
		}
		if !closed && s.Eligible < minOpenSection {
			other.Done += s.Voted
			other.Of += s.Eligible
			folded = true
			continue
		}
		rk.Rows = append(rk.Rows, RankRow{Section: name, Done: s.Voted, Of: s.Eligible})
	}
	SortRanking(rk.Rows)
	// "Other" of fewer than minOpenSection units would itself point at a
	// flat: it is left out then (the donut still counts them).
	if folded && other.Of >= minOpenSection {
		rk.Rows = append(rk.Rows, other)
	}
	if len(rk.Rows) > 0 {
		r.Ranking = rk
	}
	return folded, nil
}

// flat is one unit of an apartment-mode poll with its premise and ballot.
type flat struct {
	premise Premise
	ballot  *Ballot
}

// flats are the poll's units (that could vote, or voted) by house order (the
// community premises last) and premise order.
func (b *pollReport) flats() []flat {
	ballots := map[int64]*Ballot{}
	for i, x := range b.f.ballots {
		ballots[x.Unit.PremiseID] = &b.f.ballots[i]
	}
	seen := map[int64]bool{}
	var out []flat
	add := func(id int64) {
		pr, ok := b.f.premises[id]
		if !ok || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, flat{premise: pr, ballot: ballots[id]})
	}
	for _, u := range b.f.units {
		add(u.Unit.PremiseID)
	}
	for _, x := range b.f.ballots {
		add(x.Unit.PremiseID)
	}
	last := func(id int64) int64 {
		if id == 0 {
			return 1 << 62
		}
		return id
	}
	slices.SortFunc(out, func(a, c flat) int {
		if x := cmp.Compare(last(a.premise.HouseID), last(c.premise.HouseID)); x != 0 {
			return x
		}
		if x := naturalCompare(a.premise.Number, c.premise.Number); x != 0 {
			return x
		}
		return cmp.Compare(a.premise.ID, c.premise.ID)
	})
	return out
}

// tone paints a flat: single choice by its option, multiple choice voted.
func (b *pollReport) tone(x *Ballot) Tone {
	if x == nil {
		return ToneNone
	}
	if !b.p.Multiple {
		if o := maskOptions(x.Mask); len(o) == 1 {
			return ToneOption(o[0] + 1)
		}
	}
	return ToneDone
}

// grids paints each house's flats (and the community premises) by vote.
func (b *pollReport) grids(r *Report) error {
	var legend []Legend
	if b.p.Multiple {
		legend = append(legend, Legend{Tone: ToneDone, Label: b.t("report.poll.votedPart", nil)})
	} else {
		for i := range b.p.Options {
			legend = append(legend, Legend{Tone: ToneOption(i + 1), Label: b.option(i)})
		}
	}
	legend = append(legend, Legend{Tone: ToneNone, Label: b.t("report.poll.notVoted", nil)})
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
	for _, x := range b.flats() {
		if x.premise.HouseID != house {
			if err := flush(); err != nil {
				return err
			}
			house = x.premise.HouseID
		}
		gp := GridPremise{Number: x.premise.Number, Floor: x.premise.Floor, Entrance: x.premise.EntranceNumber, Tone: b.tone(x.ballot)}
		if x.premise.EntranceID != nil {
			gp.EntranceName = upperFirst(EntranceLabel(b.s.I18n, b.lang, x.premise.EntranceNumber, x.premise.EntranceName))
		}
		cells = append(cells, gp)
	}
	return flush()
}

// table is a row per flat: premise, voted, answer; the closed level adds when
// and the channel.
func (b *pollReport) table(r *Report, closed bool) error {
	t := &Table{Columns: []Column{{Title: b.t("report.poll.col.premise", nil), Wide: true},
		{Title: b.t("report.poll.col.voted", nil)}, {Title: b.t("report.poll.col.option", nil), Wide: true}}, Rows: [][]TableCell{}}
	if closed {
		t.Columns = append(t.Columns, Column{Title: b.t("report.poll.col.when", nil)}, Column{Title: b.t("report.poll.col.channel", nil)})
	}
	for _, x := range b.flats() {
		name, err := b.house(x.premise.HouseID)
		if err != nil {
			return err
		}
		label := PremiseLabel(b.s.I18n, b.lang, x.premise.Type, x.premise.Number)
		if name != "" {
			label = name + ", " + label
		}
		row := []TableCell{TextCell(label), {Text: b.t("report.poll.no", nil), Tone: ToneNone}, TextCell("")}
		if x.ballot != nil {
			row[1] = TableCell{Text: b.t("report.poll.yes", nil), Tone: ToneDone}
			row[2] = TableCell{Text: answerText(b.s.I18n, b.lang, b.p, x.ballot.Mask), Tone: b.tone(x.ballot)}
		}
		if closed {
			when, via := "", ""
			if x.ballot != nil {
				when = b.when(x.ballot.CastAt)
				if x.ballot.Via != "" {
					via = b.t("report.poll.via."+x.ballot.Via, nil)
				}
			}
			row = append(row, TextCell(when), TextCell(via))
		}
		t.Rows = append(t.Rows, row)
	}
	r.Table = t
	return nil
}

// InReportScope says whether u may open p's report in the cabinet (the open
// level): a holder of polls.results.view; a resident who may vote in p now; or, for a closed poll
// whose units were kept, one whose premise (person mode: themself) could vote.
func (s *PollService) InReportScope(ctx context.Context, p Poll, u User) (bool, error) {
	if u.Can(PermPollsResultsView) {
		return true, nil
	}
	units, err := s.Eligible(ctx, p, u.ID)
	if err != nil || len(units) > 0 {
		return len(units) > 0, err
	}
	if p.State != PollClosed {
		return false, nil
	}
	kept, ok, err := s.R.Polls.KeptEligible(ctx, p.ID)
	if err != nil || !ok {
		return false, err
	}
	rs, err := s.R.Residencies.ListByUser(ctx, u.ID)
	if err != nil {
		return false, err
	}
	for _, k := range kept {
		if k.Unit.UserID == u.ID && u.ID != 0 {
			return true, nil
		}
		for _, r := range rs {
			if k.Unit.PremiseID != 0 && k.Unit.PremiseID == r.PremiseID {
				return true, nil
			}
		}
	}
	return false, nil
}

// ReportExported writes a closed-level download of p's report to the audit
// log; the open level is what residents see anyway and is not logged.
func (s *PollService) ReportExported(ctx context.Context, a Actor, id int64, level ReportLevel, format string) error {
	if level != ReportClosed {
		return nil
	}
	return s.audit(ctx, a, ActReportExported, id, map[string]any{"kind": string(ReportPoll), "level": string(level), "format": format})
}
