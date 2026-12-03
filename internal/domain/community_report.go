package domain

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
)

// The reports about the whole community (reports design §5.3, §5.4): the register (ownership) report, while the
// Property module is on, and the coverage report — who is in the system. Both are counts at the open level (what
// residents may see: the donut and the sections, no grid, no per-flat table) and add the grid and the per-flat table
// at the closed one (admins). A report is about premises: no names, no phones, no owner identity at either level.
// Every privacy rule is decided here; the renderer draws whatever it is given.

// CommunityReportService builds the register and coverage reports.
type CommunityReportService struct {
	R             Repos
	Now           Clock
	Modules       *ModuleService
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// Location is the zone "today" and the report's time are taken in; nil = the process's (TZ).
	Location *time.Location
}

// Locale is the community's language: texts for chats, and for people who chose none.
func (s *CommunityReportService) Locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *CommunityReportService) zone() *time.Location {
	if s.Location != nil {
		return s.Location
	}
	return time.Local
}

// propertyOn reports whether the Property module is on (the register report needs it).
func (s *CommunityReportService) propertyOn(ctx context.Context) (bool, error) {
	if s.Modules == nil {
		return true, nil
	}
	return s.Modules.Enabled(ctx, PropertyCode)
}

// Kinds are the community reports there are now: coverage always, the register while Property is on.
func (s *CommunityReportService) Kinds(ctx context.Context) ([]ReportKind, error) {
	on, err := s.propertyOn(ctx)
	if err != nil {
		return nil, err
	}
	if on {
		return []ReportKind{ReportRegister, ReportCoverage}, nil
	}
	return []ReportKind{ReportCoverage}, nil
}

// ParseCommunityKind reads a community report's kind ("register", "coverage"); anything else is ErrNotFound.
func ParseCommunityKind(s string) (ReportKind, error) {
	switch k := ReportKind(s); k {
	case ReportRegister, ReportCoverage:
		return k, nil
	}
	return "", ErrNotFound
}

// ReportExported writes a closed-level download of a community report to the audit log; the open level is what
// residents see anyway and is not logged.
func (s *CommunityReportService) ReportExported(ctx context.Context, a Actor, kind ReportKind, level ReportLevel, format string) error {
	if level != ReportClosed {
		return nil
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: ActReportExported,
		Target: PremisesTarget, Details: a.AuditDetails(map[string]any{"kind": string(kind), "level": string(level), "format": format}), IP: a.IP})
}

// CoverageCounts are the coverage report's headline: premises in its scope and those with a registered resident.
type CoverageCounts struct {
	// Apartments says the scope is the apartments (false: every premise, in a community without apartments).
	Apartments bool
	Premises   int
	Covered    int
}

// RegisterCounts are the register report's headline: premises by ownership state today.
type RegisterCounts struct {
	Premises, Verified, Pending, None int
}

// CommunitySummary is what the cabinet's My home shows of the two reports: their open-level counts.
type CommunitySummary struct {
	Coverage CoverageCounts
	// Register is nil while Property is off.
	Register *RegisterCounts
}

// Summary is the open level's headline numbers of both reports.
func (s *CommunityReportService) Summary(ctx context.Context) (CommunitySummary, error) {
	f, err := s.facts(ctx)
	if err != nil {
		return CommunitySummary{}, err
	}
	var out CommunitySummary
	scope, apartments := f.coverageScope()
	out.Coverage = CoverageCounts{Apartments: apartments, Premises: len(scope)}
	for _, p := range scope {
		if p.Residents > 0 {
			out.Coverage.Covered++
		}
	}
	if f.states != nil {
		rc := RegisterCounts{Premises: len(f.premises)}
		for _, p := range f.premises {
			switch f.state(p.ID) {
			case OwnershipVerified:
				rc.Verified++
			case OwnershipPending:
				rc.Pending++
			default:
				rc.None++
			}
		}
		out.Register = &rc
	}
	return out, nil
}

// communityFacts is what both reports are built from.
type communityFacts struct {
	// premises are every premise of the active houses and the community's, houses in their order (the community
	// premises last), then by number.
	premises []Premise
	houses   map[int64]string
	// pending counts, per premise, the residents whose application waits for approval.
	pending map[int64]int
	// people is how many residents are registered (each once).
	people int
	// states is each premise's ownership today; nil while Property is off.
	states map[int64]OwnershipState
	// ownerships are each premise's ownership records (the closed register report only).
	ownerships map[int64][]Ownership
	today      string
}

func (f communityFacts) state(id int64) OwnershipState {
	if st, ok := f.states[id]; ok && st.Valid() {
		return st
	}
	return OwnershipNone
}

// coverageScope is the premises the coverage report counts: the apartments, or every premise when there are none.
func (f communityFacts) coverageScope() ([]Premise, bool) {
	var out []Premise
	for _, p := range f.premises {
		if p.Type == PremiseApartment {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return f.premises, false
	}
	return out, true
}

func (s *CommunityReportService) facts(ctx context.Context) (communityFacts, error) {
	f := communityFacts{houses: map[int64]string{}, today: Day(s.Now().In(s.zone()))}
	ps, _, err := s.R.Premises.List(ctx, PremiseFilter{ActiveHouses: true})
	if err != nil {
		return f, err
	}
	hs, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return f, err
	}
	order := map[int64]int{}
	for i, h := range hs {
		f.houses[h.ID] = h.Name
		order[h.ID] = i
	}
	rank := func(id int64) int {
		if id == 0 {
			return len(hs) + 1
		}
		if r, ok := order[id]; ok {
			return r
		}
		return len(hs)
	}
	slices.SortStableFunc(ps, func(a, b Premise) int {
		if c := cmp.Compare(rank(a.HouseID), rank(b.HouseID)); c != 0 {
			return c
		}
		if c := naturalCompare(a.Number, b.Number); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	f.premises = ps
	if f.pending, err = s.R.Premises.PendingApplications(ctx); err != nil {
		return f, err
	}
	if f.people, err = s.R.Premises.CountedPeople(ctx); err != nil {
		return f, err
	}
	on, err := s.propertyOn(ctx)
	if err != nil {
		return f, err
	}
	if on {
		if f.states, err = s.R.Property.PremiseStates(ctx, nil, f.today); err != nil {
			return f, err
		}
		if f.states == nil {
			f.states = map[int64]OwnershipState{}
		}
	}
	return f, nil
}

// Build is the community report of a kind at a level, with every text in lang. The register report needs the
// Property module (ErrModuleOff while it is off); an unknown kind is ErrNotFound.
func (s *CommunityReportService) Build(ctx context.Context, kind ReportKind, level ReportLevel, lang string) (Report, error) {
	if _, err := ParseCommunityKind(string(kind)); err != nil {
		return Report{}, err
	}
	if kind == ReportRegister && s.Modules != nil {
		if err := s.Modules.Require(ctx, PropertyCode); err != nil {
			return Report{}, err
		}
	}
	f, err := s.facts(ctx)
	if err != nil {
		return Report{}, err
	}
	site, err := s.R.Site.Get(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Report{}, err
	}
	if kind == ReportRegister && level == ReportClosed {
		os, err := s.R.Property.ExportOwnerships(ctx, nil)
		if err != nil {
			return Report{}, err
		}
		f.ownerships = map[int64][]Ownership{}
		for _, o := range os {
			f.ownerships[o.PremiseID] = append(f.ownerships[o.PremiseID], o)
		}
	}
	b := &communityReport{s: s, lang: lang, closed: level == ReportClosed, f: f}
	r := Report{Kind: kind, Community: reportCommunity(site, lang), Generated: s.Now(), Level: level, Lang: lang, Location: s.zone()}
	if kind == ReportRegister {
		b.register(&r)
	} else {
		b.coverage(&r)
	}
	return r, nil
}

// communityReport builds one report.
type communityReport struct {
	s      *CommunityReportService
	lang   string
	closed bool
	f      communityFacts
}

func (b *communityReport) t(key string, data map[string]any) string { return b.s.I18n.T(b.lang, key, data, nil) }

// house is a house's name; house 0 is the community premises.
func (b *communityReport) house(id int64) string {
	if id == 0 {
		return b.t("report.community.common", nil)
	}
	return b.f.houses[id]
}

// subtitle counts the houses and the premises the report is about.
func (b *communityReport) subtitle(ps []Premise, key string) string {
	houses := map[int64]bool{}
	for _, p := range ps {
		if p.HouseID != 0 {
			houses[p.HouseID] = true
		}
	}
	return b.t(key, map[string]any{"Houses": len(houses), "Premises": len(ps)})
}

// countSection is the premises of one entrance, of a house's premises in no entrance, or of the community's.
type countSection struct {
	house, entrance int64
	number          int
	name            string
	of, done, wait  int
}

// sections splits premises as the other reports do: houses in their order (the community premises last), a
// house's entrances by number and its premises in no entrance after them. done and wait say what a premise counts
// as.
func (b *communityReport) sections(ps []Premise, done, wait func(Premise) bool) []*countSection {
	type key struct{ house, entrance int64 }
	by := map[key]*countSection{}
	var out []*countSection
	for _, p := range ps {
		h, e := sectionOf(p)
		sec := by[key{h, e}]
		if sec == nil {
			sec = &countSection{house: h, entrance: e, number: p.EntranceNumber, name: p.EntranceName}
			by[key{h, e}] = sec
			out = append(out, sec)
		}
		sec.of++
		if done(p) {
			sec.done++
		}
		if wait != nil && wait(p) {
			sec.wait++
		}
	}
	// ps come in house order already; inside a house, entrances by number and no entrance last.
	idx := map[int64]int{}
	for i, s := range out {
		if _, ok := idx[s.house]; !ok {
			idx[s.house] = i
		}
	}
	slices.SortStableFunc(out, func(a, c *countSection) int {
		if x := cmp.Compare(idx[a.house], idx[c.house]); x != 0 {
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

// ranking ranks sections by their share done; the open level folds sections with fewer than minOpenSection premises
// into "Other" (left out when even together they are fewer). prefix names the title keys (prefix+".byEntrance", …);
// note writes a row's note from its waiting count. It reports whether sections were folded.
func (b *communityReport) ranking(r *Report, secs []*countSection, prefix string, note func(wait int) string) bool {
	houses := map[int64]bool{}
	for _, s := range secs {
		houses[s.house] = true
	}
	withEntrance, without := false, false
	for _, s := range secs {
		if s.house == 0 || (!b.closed && s.of < minOpenSection) {
			continue
		}
		if s.entrance != 0 {
			withEntrance = true
		} else {
			without = true
		}
	}
	title := prefix + ".byHouse"
	switch {
	case withEntrance && without:
		title = prefix + ".bySection"
	case withEntrance:
		title = prefix + ".byEntrance"
	}
	rk := &Ranking{Title: b.t(title, nil)}
	other := RankRow{Section: b.t("report.community.otherSections", nil)}
	otherWait := 0
	folded := false
	row := func(done, of, wait int, name string) RankRow {
		rr := RankRow{Section: name, Done: done, Of: of}
		if note != nil && wait > 0 {
			rr.Note = note(wait)
		}
		return rr
	}
	for _, s := range secs {
		name := b.house(s.house)
		if s.entrance != 0 {
			label := EntranceLabel(b.s.I18n, b.lang, s.number, s.name)
			if len(houses) == 1 {
				name = upperFirst(label)
			} else {
				name += ", " + label
			}
		}
		if !b.closed && s.of < minOpenSection {
			other.Done += s.done
			other.Of += s.of
			otherWait += s.wait
			folded = true
			continue
		}
		rk.Rows = append(rk.Rows, row(s.done, s.of, s.wait, name))
	}
	SortRanking(rk.Rows)
	if folded && other.Of >= minOpenSection {
		rk.Rows = append(rk.Rows, row(other.Done, other.Of, otherWait, other.Section))
	}
	if len(rk.Rows) > 0 {
		r.Ranking = rk
	}
	return folded
}

// grids paints each house's premises (and the community's) with tone, under legend.
func (b *communityReport) grids(r *Report, ps []Premise, legend []Legend, tone func(Premise) Tone) {
	var house int64 = -1
	var cells []GridPremise
	flush := func() {
		if len(cells) > 0 {
			r.Grids = append(r.Grids, BuildGrid(b.house(house), cells, legend))
			cells = nil
		}
	}
	for _, p := range ps {
		if p.HouseID != house {
			flush()
			house = p.HouseID
		}
		gp := GridPremise{Number: p.Number, Floor: p.Floor, Entrance: p.EntranceNumber, Tone: tone(p)}
		if p.EntranceID != nil {
			gp.EntranceName = upperFirst(EntranceLabel(b.s.I18n, b.lang, p.EntranceNumber, p.EntranceName))
		}
		cells = append(cells, gp)
	}
	flush()
}

// premiseLabel is "House, apt 5".
func (b *communityReport) premiseLabel(p Premise) string {
	label := PremiseLabel(b.s.I18n, b.lang, p.Type, p.Number)
	if name := b.house(p.HouseID); name != "" {
		label = name + ", " + label
	}
	return label
}

// note adds a note by key.
func (b *communityReport) note(r *Report, key string, data map[string]any) {
	r.Notes = append(r.Notes, b.t(key, data))
}

// --- coverage (§5.4)

// coverage fills the coverage report: the premises with at least one registered resident (counted as house
// statistics count them: active, awaiting activation or awaiting approval), the donut, the sections ranked; the
// closed level adds the grid and the per-flat table (residents and applications waiting, never who).
func (b *communityReport) coverage(r *Report) {
	scope, apartments := b.f.coverageScope()
	what := "premises"
	if apartments {
		what = "apartments"
	}
	r.Title = b.t("report.coverage.title", nil)
	r.Subtitle = b.subtitle(scope, "report.coverage.subtitle."+what)
	covered := func(p Premise) bool { return p.Residents > 0 }
	// registered: someone counted is not merely waiting for approval.
	registered := func(p Premise) bool { return p.Residents > b.f.pending[p.ID] }
	n, reg, apps := 0, 0, 0
	for _, p := range scope {
		if covered(p) {
			n++
		}
		if registered(p) {
			reg++
		}
		apps += b.f.pending[p.ID]
	}
	r.KPIs = []KPI{{Label: b.t("report.coverage.covered."+what, nil), Value: Count(n), Of: &Amount{V: int64(len(scope))}, Tone: ToneDone},
		{Label: b.t("report.coverage.people", nil), Value: Count(b.f.people), Tone: ToneAccent}}
	if b.closed {
		r.KPIs = append(r.KPIs, KPI{Label: b.t("report.coverage.applications", nil), Value: Count(apps), Tone: TonePending})
	}
	dn := &Donut{Title: b.t("report.coverage.donut", nil), Center: SharePercent(float64(n), float64(len(scope)))}
	if b.closed {
		dn.Parts = []DonutPart{
			{Label: b.t("report.coverage.registered", nil), Value: int64(reg), Tone: ToneDone},
			{Label: b.t("report.coverage.applicationOnly", nil), Value: int64(n - reg), Tone: TonePending},
		}
	} else {
		dn.Parts = []DonutPart{{Label: b.t("report.coverage.hasResidents", nil), Value: int64(n), Tone: ToneDone}}
	}
	dn.Parts = append(dn.Parts, DonutPart{Label: b.t("report.coverage.nobody", nil), Value: int64(len(scope) - n), Tone: ToneNone})
	if len(scope) > 0 {
		r.Donut = dn
	}
	folded := b.ranking(r, b.sections(scope, covered, nil), "report.coverage."+what, nil)

	// The other types with residents, in words: an apartment block's shops and parking places.
	if apartments {
		fs := &Facts{Title: b.t("report.coverage.otherTypes", nil)}
		for _, typ := range PremiseTypes[1:] {
			total, with := 0, 0
			for _, p := range b.f.premises {
				if p.Type == typ {
					total++
					if covered(p) {
						with++
					}
				}
			}
			// A type of one or two premises would point at them at the open level.
			if total == 0 || (!b.closed && total < minOpenSection) {
				continue
			}
			fs.Rows = append(fs.Rows, Fact{Label: b.t("report.types."+string(typ), nil),
				Value: b.t("report.community.nOf", map[string]any{"N": FormatAmount(b.lang, "", Count(with)), "Of": FormatAmount(b.lang, "", Count(total))})})
		}
		if len(fs.Rows) > 0 {
			r.Facts = fs
		}
	}

	if b.closed {
		legend := []Legend{{Tone: ToneDone, Label: b.t("report.coverage.registered", nil)},
			{Tone: TonePending, Label: b.t("report.coverage.applicationOnly", nil)},
			{Tone: ToneNone, Label: b.t("report.coverage.nobody", nil)}}
		b.grids(r, scope, legend, func(p Premise) Tone {
			switch {
			case registered(p):
				return ToneDone
			case covered(p):
				return TonePending
			}
			return ToneNone
		})
		t := &Table{Columns: []Column{{Title: b.t("report.community.col.premise", nil), Wide: true},
			{Title: b.t("report.coverage.col.residents", nil), Numeric: true},
			{Title: b.t("report.coverage.col.applications", nil), Numeric: true}}, Rows: [][]TableCell{}}
		for _, p := range scope {
			wait := b.f.pending[p.ID]
			res := AmountCell(Count(p.Residents - wait))
			if p.Residents-wait > 0 {
				res.Tone = ToneDone
			}
			app := TextCell("")
			if wait > 0 {
				app = TableCell{Amount: &Amount{V: int64(wait)}, Tone: TonePending}
			}
			t.Rows = append(t.Rows, []TableCell{TextCell(b.premiseLabel(p)), res, app})
		}
		r.Table = t
	}

	if !b.closed {
		b.note(r, "report.coverage.note.open", nil)
	}
	if folded {
		b.note(r, "report.community.note.folded", nil)
	}
	b.note(r, "report.coverage.note.counted", nil)
	if !apartments {
		b.note(r, "report.coverage.note.allTypes", nil)
	}
}

// --- register (§5.3)

// register fills the register report: premises by type, areas known and missing, ownership verified / pending /
// none, by section; the closed level adds the grid painted by ownership and the per-flat table (area, state, the
// number of verified owners and their shares' sum — never who they are).
func (b *communityReport) register(r *Report) {
	ps := b.f.premises
	r.Title = b.t("report.register.title", nil)
	r.Subtitle = b.subtitle(ps, "report.register.subtitle")
	counts := map[OwnershipState]int{}
	withArea := 0
	var areaTotal, areaLiving int64
	for _, p := range ps {
		counts[b.f.state(p.ID)]++
		if p.AreaTotal != nil {
			withArea++
			areaTotal += *p.AreaTotal
		}
		if p.AreaLiving != nil {
			areaLiving += *p.AreaLiving
		}
	}
	total := int64(len(ps))
	r.KPIs = []KPI{
		{Label: b.t("report.register.premises", nil), Value: Count(len(ps)), Tone: ToneAccent},
		{Label: b.t("report.register.verified", nil), Value: Count(counts[OwnershipVerified]), Of: &Amount{V: total}, Tone: ToneDone},
		{Label: b.t("report.register.pending", nil), Value: Count(counts[OwnershipPending]), Tone: TonePending},
		{Label: b.t("report.register.areaKnown", nil), Value: Count(withArea), Of: &Amount{V: total}, Tone: ToneAccent},
	}
	if len(ps) > 0 {
		r.Donut = &Donut{Title: b.t("report.register.donut", nil), Parts: []DonutPart{
			{Label: b.t("report.register.state.verified", nil), Value: int64(counts[OwnershipVerified]), Tone: ToneDone},
			{Label: b.t("report.register.state.pending", nil), Value: int64(counts[OwnershipPending]), Tone: TonePending},
			{Label: b.t("report.register.state.none", nil), Value: int64(counts[OwnershipNone]), Tone: ToneNone},
		}}
	}
	secs := b.sections(ps, func(p Premise) bool { return b.f.state(p.ID) == OwnershipVerified },
		func(p Premise) bool { return b.f.state(p.ID) == OwnershipPending })
	folded := b.ranking(r, secs, "report.register", func(wait int) string {
		return b.t("report.register.waiting", map[string]any{"N": wait})
	})

	// Premises by type.
	bars := Bars{Title: b.t("report.register.byType", nil)}
	for _, typ := range PremiseTypes {
		n := 0
		for _, p := range ps {
			if p.Type == typ {
				n++
			}
		}
		if n > 0 {
			bars.Rows = append(bars.Rows, Bar{Label: b.t("report.types."+string(typ), nil), Value: int64(n), Tone: ToneAccent})
		}
	}
	if len(bars.Rows) > 0 {
		r.Bars = []Bars{bars}
	}

	// Areas, in words.
	sqm := " " + b.t("report.sqm", nil)
	fs := &Facts{Title: b.t("report.register.areas", nil)}
	if withArea > 0 {
		fs.Rows = append(fs.Rows, Fact{Label: b.t("report.register.areaTotal", nil), Value: areaText(b.lang, areaTotal) + sqm})
		if areaLiving > 0 {
			fs.Rows = append(fs.Rows, Fact{Label: b.t("report.register.areaLiving", nil), Value: areaText(b.lang, areaLiving) + sqm})
		}
	}
	fs.Rows = append(fs.Rows,
		Fact{Label: b.t("report.register.areaKnownFor", nil), Value: b.t("report.community.nOf", map[string]any{
			"N": FormatAmount(b.lang, "", Count(withArea)), "Of": FormatAmount(b.lang, "", Count(len(ps)))})},
		Fact{Label: b.t("report.register.areaMissing", nil), Value: FormatAmount(b.lang, "", Count(len(ps)-withArea))})
	r.Facts = fs

	if b.closed {
		tone := map[OwnershipState]Tone{OwnershipVerified: ToneDone, OwnershipPending: TonePending, OwnershipNone: ToneNone}
		legend := []Legend{{Tone: ToneDone, Label: b.t("report.register.state.verified", nil)},
			{Tone: TonePending, Label: b.t("report.register.state.pending", nil)},
			{Tone: ToneNone, Label: b.t("report.register.state.none", nil)}}
		b.grids(r, ps, legend, func(p Premise) Tone { return tone[b.f.state(p.ID)] })
		r.Table = b.registerTable(ps, tone)
	}

	if !b.closed {
		b.note(r, "report.register.note.open", nil)
	}
	if folded {
		b.note(r, "report.community.note.folded", nil)
	}
	if b.closed {
		b.note(r, "report.register.note.shares", nil)
	}
}

// registerTable is a row per premise: its area, ownership state, the number of owners holding a verified share
// today and the sum of those shares.
func (b *communityReport) registerTable(ps []Premise, tone map[OwnershipState]Tone) *Table {
	t := &Table{Columns: []Column{{Title: b.t("report.community.col.premise", nil), Wide: true},
		{Title: b.t("report.register.col.area", nil), Unit: UnitArea, Numeric: true},
		{Title: b.t("report.register.col.state", nil)},
		{Title: b.t("report.register.col.owners", nil), Numeric: true},
		{Title: b.t("report.register.col.shares", nil), Numeric: true}}, Rows: [][]TableCell{}}
	held := b.f.ownerships
	for _, p := range ps {
		st := b.f.state(p.ID)
		area := TextCell("")
		if p.AreaTotal != nil {
			area = AmountCell(Amount{V: *p.AreaTotal, Unit: UnitArea})
		}
		os := held[p.ID]
		owners := map[int64]bool{}
		for _, o := range os {
			if o.State == StateVerified && o.HeldOn(b.f.today) {
				owners[o.OwnerID] = true
			}
		}
		shares := TextCell("—")
		if sum := sumOn(os, b.f.today); sum.Num != nil && sum.Num.Sign() > 0 {
			shares = TextCell(sum.Text())
			if sum.OK {
				shares.Tone = ToneDone
			} else {
				shares.Tone = TonePartial
			}
		}
		ownersCell := TextCell("")
		if len(owners) > 0 {
			ownersCell = AmountCell(Count(len(owners)))
		}
		t.Rows = append(t.Rows, []TableCell{TextCell(b.premiseLabel(p)), area,
			{Text: b.t("report.register.state."+string(st), nil), Tone: tone[st]}, ownersCell, shares})
	}
	return t
}

// areaText writes a total area in whole m², grouped: "12 388".
func areaText(lang string, hundredths int64) string { return groupThousands((hundredths+50)/100, lang) }
