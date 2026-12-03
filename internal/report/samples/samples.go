// Package samples builds made-up reports of every shape the renderer draws:
// a poll with a grid by option, a collection with stages and sums, a large
// house of 500 premises and a person-mode poll without a grid. The demo
// command and the renderer's golden tests use them. Everything here is
// invented: the community, the houses and every number.
package samples

import (
	"fmt"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Sample is one sample report with a file name.
type Sample struct {
	Name   string
	Report domain.Report
}

// Names are the samples in order.
var Names = []string{"poll", "collection", "large-house", "person-poll", "poll-houses", "progress", "progress-team"}

// All returns every sample in lang ("uk" or "en"), generated at now.
func All(lang string, now time.Time) []Sample {
	w := words[lang]
	if w == nil {
		w, lang = words["en"], "en"
	}
	b := builder{w: w, lang: lang, now: now}
	return []Sample{
		{"poll", b.poll()},
		{"collection", b.collection()},
		{"large-house", b.largeHouse()},
		{"person-poll", b.personPoll()},
		{"poll-houses", b.pollHouses()},
		{"progress", b.progress()},
		{"progress-team", b.progressTeam()},
	}
}

type builder struct {
	w    map[string]string
	lang string
	now  time.Time
}

func (b builder) base(kind domain.ReportKind, level domain.ReportLevel, title, subtitle string) domain.Report {
	return domain.Report{Kind: kind, Title: title, Subtitle: subtitle, Community: b.w["community"], Generated: b.now,
		Level: level, Lang: b.lang, Currency: "UAH"}
}

func (b builder) f(key string, args ...any) string { return fmt.Sprintf(b.w[key], args...) }

// roll is a stable pseudo-random number in [0, 1) for (seed, i): splitmix64,
// so the samples (and the golden files) never change.
func roll(seed, i uint64) float64 {
	z := seed*0x9e3779b97f4a7c15 + i + 1
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / float64(1<<53)
}

func ptr(n int) *int { return &n }

// flats is a house: entrances × floors (1…floors) × perFloor, numbered on.
type flat struct {
	n        uint64
	number   string
	floor    *int
	entrance int
}

func flats(entrances, floors, perFloor int) []flat {
	var out []flat
	var n uint64
	for e := 1; e <= entrances; e++ {
		for f := 1; f <= floors; f++ {
			for k := 0; k < perFloor; k++ {
				n++
				out = append(out, flat{n: n, number: strconv.FormatUint(n, 10), floor: ptr(f), entrance: e})
			}
		}
	}
	return out
}

// poll is an apartment-mode poll at the open level with an open vote and
// visible results: turnout, results by option, a grid painted by option and
// the per-flat table.
func (b builder) poll() domain.Report {
	r := b.base(domain.ReportPoll, domain.ReportOpen, b.w["poll.title"], b.w["poll.subtitle"])
	fs := flats(4, 9, 3) // 108 flats: the card still shows the grid
	options := [...]string{b.w["poll.yes"], b.w["poll.no"], b.w["poll.abstain"]}
	votes := make([]int, len(options))
	byEntrance := map[int][2]int{}
	var gps []domain.GridPremise
	var rows [][]domain.TableCell
	voted := 0
	turnout := map[int]float64{1: 0.82, 2: 0.64, 3: 0.71, 4: 0.47}
	for _, f := range fs {
		x := roll(1, f.n)
		tone, choice, label := domain.ToneNone, -1, ""
		// Turnout differs by entrance, so the ranking has something to say.
		if x < turnout[f.entrance] {
			y := roll(2, f.n)
			switch {
			case y > 0.88:
				choice, label = 2, options[2]
			case y > 0.62:
				choice, label = 1, options[1]
			default:
				choice, label = 0, options[0]
			}
			votes[choice]++
			voted++
			tone = domain.ToneOption(choice + 1)
		}
		e := byEntrance[f.entrance]
		e[1]++
		if choice >= 0 {
			e[0]++
		}
		byEntrance[f.entrance] = e
		gps = append(gps, domain.GridPremise{Number: f.number, Floor: f.floor, Entrance: f.entrance,
			EntranceName: b.f("entrance", f.entrance), Tone: tone})
		vote, how := domain.TableCell{Text: b.w["no"], Tone: domain.ToneNone}, domain.TextCell("")
		if choice >= 0 {
			vote = domain.TableCell{Text: b.w["yes"], Tone: domain.ToneDone}
			how = domain.TableCell{Text: label, Tone: domain.ToneOption(choice + 1)}
		}
		rows = append(rows, []domain.TableCell{domain.TextCell(b.f("flat", f.number)), vote, how})
	}
	r.KPIs = []domain.KPI{
		{Label: b.w["poll.voted"], Value: domain.Count(voted), Of: &domain.Amount{V: int64(len(fs))}, Tone: domain.ToneDone},
		{Label: b.w["poll.for"], Value: domain.Count(votes[0]), Of: &domain.Amount{V: int64(voted)}, Tone: domain.ToneOption(1)},
		{Label: b.w["poll.needed"], Value: domain.Count(len(fs)/2 + 1), Tone: domain.ToneAccent},
		{Label: b.w["poll.closes"], Value: domain.Count(5), Tone: domain.TonePending},
	}
	r.Donut = &domain.Donut{Title: b.w["poll.turnout"], Parts: []domain.DonutPart{
		{Label: b.w["poll.votedPart"], Value: int64(voted), Tone: domain.ToneDone},
		{Label: b.w["poll.notVoted"], Value: int64(len(fs) - voted), Tone: domain.ToneNone},
	}}
	rk := &domain.Ranking{Title: b.w["poll.byEntrance"]}
	for e := 1; e <= 4; e++ {
		rk.Rows = append(rk.Rows, domain.RankRow{Section: b.f("entrance", e), Done: byEntrance[e][0], Of: byEntrance[e][1]})
	}
	domain.SortRanking(rk.Rows)
	r.Ranking = rk
	bars := domain.Bars{Title: b.w["poll.results"]}
	for i, o := range options {
		bar := domain.Bar{Label: o, Value: int64(votes[i]), Tone: domain.ToneOption(i + 1)}
		if i == 0 {
			bar.Note = b.w["poll.wins"]
		}
		bars.Rows = append(bars.Rows, bar)
	}
	r.Bars = []domain.Bars{bars}
	legend := []domain.Legend{
		{Tone: domain.ToneOption(1), Label: options[0]}, {Tone: domain.ToneOption(2), Label: options[1]},
		{Tone: domain.ToneOption(3), Label: options[2]}, {Tone: domain.ToneNone, Label: b.w["poll.notVoted"]},
	}
	r.Grids = []domain.Grid{domain.BuildGrid(b.w["house1"], gps, legend)}
	r.Table = &domain.Table{Columns: []domain.Column{{Title: b.w["col.premise"], Wide: true}, {Title: b.w["col.voted"]},
		{Title: b.w["col.option"], Wide: true}}, Rows: rows}
	r.Notes = []string{b.w["poll.note"]}
	return r
}

// collection is a project collection at the closed level: money KPIs, the
// donut of the target, sections with sums (one hidden), bars per stage, two
// houses and community premises in grids, and per-flat amounts.
func (b builder) collection() domain.Report {
	r := b.base(domain.ReportProject, domain.ReportClosed, b.w["col.title"], b.w["col.subtitle"])
	type house struct {
		name             string
		ents, floors, pf int
	}
	houses := []house{{b.w["house1"], 3, 6, 4}, {b.w["house2"], 0, 5, 4}}
	var grids []domain.Grid
	var rows [][]domain.TableCell
	var rank []domain.RankRow
	legend := []domain.Legend{
		{Tone: domain.ToneDone, Label: b.w["col.contributed"]}, {Tone: domain.TonePending, Label: b.w["col.pending"]},
		{Tone: domain.ToneNone, Label: b.w["col.notYet"]},
	}
	var collected, pending int64
	contributed, total := 0, 0
	seed := uint64(10)
	for hi, h := range houses {
		ents := max(h.ents, 1)
		fs := flats(ents, h.floors, h.pf)
		var gps []domain.GridPremise
		sec := map[int]*domain.RankRow{}
		for _, f := range fs {
			x := roll(seed+uint64(hi), f.n)
			number := f.number
			tone, amount, state := domain.ToneNone, int64(0), b.w["col.notYet"]
			switch {
			case x < 0.58:
				tone, amount, state = domain.ToneDone, int64(150000+int(roll(seed+5, f.n)*4)*50000), b.w["col.contributed"]
				collected += amount
				contributed++
			case x < 0.66:
				tone, amount, state = domain.TonePending, 200000, b.w["col.pending"]
				pending += amount
			}
			total++
			e := f.entrance
			if h.ents == 0 {
				e = 0
			}
			name := h.name
			if h.ents > 0 {
				name = h.name + ", " + b.f("entrance", e)
			}
			if sec[e] == nil {
				sec[e] = &domain.RankRow{Section: name, Value: &domain.Amount{Unit: domain.UnitMoney}}
			}
			sec[e].Of++
			if tone == domain.ToneDone {
				sec[e].Done++
				sec[e].Value.V += amount
			}
			gp := domain.GridPremise{Number: number, Floor: f.floor, Entrance: e, Tone: tone}
			if h.ents > 0 {
				gp.EntranceName = b.f("entrance", e)
			}
			gps = append(gps, gp)
			suggested := int64(250000)
			still := max(suggested-amount, 0)
			if tone != domain.ToneDone {
				still = suggested
			}
			rows = append(rows, []domain.TableCell{
				domain.TextCell(h.name + ", " + b.f("flat", number)),
				{Text: state, Tone: tone},
				domain.AmountCell(domain.Money(map[bool]int64{true: amount, false: 0}[tone == domain.ToneDone])),
				domain.AmountCell(domain.Money(suggested)),
				domain.AmountCell(domain.Money(still)),
			})
		}
		for e := 0; e <= ents; e++ {
			if s := sec[e]; s != nil {
				rank = append(rank, *s)
			}
		}
		grids = append(grids, domain.BuildGrid(h.name, gps, legend))
	}
	// Community premises: storage rooms without a house or a floor.
	var common []domain.GridPremise
	commonRow := domain.RankRow{Section: b.w["common"], Value: &domain.Amount{Unit: domain.UnitMoney}, ValueHidden: true}
	for i := 1; i <= 2; i++ {
		tone := domain.ToneNone
		if i == 1 {
			tone = domain.ToneDone
			commonRow.Done++
			collected += 100000
			contributed++
		}
		commonRow.Of++
		total++
		common = append(common, domain.GridPremise{Number: b.f("storage", i), Tone: tone})
	}
	rank = append(rank, commonRow)
	domain.SortRanking(rank)
	grids = append(grids, domain.BuildGrid(b.w["common"], common, legend))
	other := int64(2000000)
	target := int64(30000000)
	spent := int64(4230000)
	r.KPIs = []domain.KPI{
		{Label: b.w["col.collected"], Value: domain.Money(collected + other), Of: &domain.Amount{V: target, Unit: domain.UnitMoney}, Tone: domain.ToneDone},
		{Label: b.w["col.premises"], Value: domain.Count(contributed), Of: &domain.Amount{V: int64(total)}, Tone: domain.ToneDone},
		{Label: b.w["col.other"], Value: domain.Money(other), Tone: domain.ToneAccent},
		{Label: b.w["col.spent"], Value: domain.Money(spent), Tone: domain.TonePending},
	}
	r.Donut = &domain.Donut{Title: b.w["col.target"], Unit: domain.UnitMoney, Parts: []domain.DonutPart{
		{Label: b.w["col.collectedPart"], Value: collected + other, Tone: domain.ToneDone},
		{Label: b.w["col.pending"], Value: pending, Tone: domain.TonePending},
		{Label: b.w["col.left"], Value: max(target-collected-other-pending, 0), Tone: domain.ToneNone},
	}}
	r.Ranking = &domain.Ranking{Title: b.w["col.bySection"], Rows: rank}
	r.Bars = []domain.Bars{{Title: b.w["col.byStage"], Unit: domain.UnitMoney, Rows: []domain.Bar{
		{Label: b.w["col.stage1"], Value: 4500000, Of: 4500000, Tone: domain.ToneDone, Note: b.w["col.done"]},
		{Label: b.w["col.stage2"], Value: collected + other - 4500000, Of: 12000000, Tone: domain.ToneAccent, Note: b.w["col.collecting"]},
		{Label: b.w["col.stage3"], Value: 0, Of: 13500000, Tone: domain.ToneNone, Note: b.w["col.ahead"]},
	}}}
	r.Grids = grids
	r.Table = &domain.Table{Columns: []domain.Column{
		{Title: b.w["col.premise"], Wide: true}, {Title: b.w["col.state"], Wide: true},
		{Title: b.w["col.amount"], Unit: domain.UnitMoney, Numeric: true},
		{Title: b.w["col.suggested"], Unit: domain.UnitMoney, Numeric: true},
		{Title: b.w["col.still"], Unit: domain.UnitMoney, Numeric: true},
	}, Rows: rows}
	r.Notes = []string{b.w["col.note1"], b.w["col.note2"]}
	return r
}

// LargeHouse is the 500-premise house alone (the memory test's report).
func LargeHouse(lang string, now time.Time) domain.Report {
	w := words[lang]
	if w == nil {
		w, lang = words["en"], "en"
	}
	return builder{w: w, lang: lang, now: now}.largeHouse()
}

// largeHouse is coverage of one 500-premise house at the closed level:
// 5 entrances × 24 floors × 4 flats, two shops per entrance on the ground
// floor and ten storage rooms without a floor.
func (b builder) largeHouse() domain.Report {
	r := b.base(domain.ReportCoverage, domain.ReportClosed, b.w["cov.title"], b.w["cov.subtitle"])
	fs := flats(5, 24, 4)
	n := fs[len(fs)-1].n
	for e := 1; e <= 5; e++ {
		for k := 1; k <= 2; k++ {
			n++
			fs = append(fs, flat{n: n, number: b.f("shop", (e-1)*2+k), floor: ptr(0), entrance: e})
		}
	}
	for k := 1; k <= 10; k++ {
		n++
		fs = append(fs, flat{n: n, number: b.f("storage", k)})
	}
	legend := []domain.Legend{
		{Tone: domain.ToneDone, Label: b.w["cov.has"]}, {Tone: domain.TonePending, Label: b.w["cov.applied"]},
		{Tone: domain.ToneNone, Label: b.w["cov.none"]},
	}
	var gps []domain.GridPremise
	var rows [][]domain.TableCell
	sec := map[int]*domain.RankRow{}
	has, applied := 0, 0
	for _, f := range fs {
		x := roll(30, f.n)
		tone, residents, apps := domain.ToneNone, 0, 0
		share := [...]float64{0.3, 0.78, 0.66, 0.52, 0.41, 0.6}[f.entrance]
		switch {
		case x < share:
			tone, residents = domain.ToneDone, 1+int(roll(31, f.n)*3)
			has++
		case x < share+0.05:
			tone, apps = domain.TonePending, 1
			applied++
		}
		if f.floor != nil {
			if sec[f.entrance] == nil {
				sec[f.entrance] = &domain.RankRow{Section: b.f("entrance", f.entrance)}
			}
			sec[f.entrance].Of++
			if tone == domain.ToneDone {
				sec[f.entrance].Done++
			}
		}
		gp := domain.GridPremise{Number: f.number, Floor: f.floor, Entrance: f.entrance, Tone: tone}
		if f.entrance > 0 {
			gp.EntranceName = b.f("entrance", f.entrance)
		}
		gps = append(gps, gp)
		rows = append(rows, []domain.TableCell{domain.TextCell(b.f("flat", f.number)), {Text: map[bool]string{true: b.w["yes"], false: b.w["no"]}[residents > 0], Tone: tone},
			domain.AmountCell(domain.Count(residents)), domain.AmountCell(domain.Count(apps))})
	}
	r.KPIs = []domain.KPI{
		{Label: b.w["cov.withResidents"], Value: domain.Count(has), Of: &domain.Amount{V: int64(len(fs))}, Tone: domain.ToneDone},
		{Label: b.w["cov.applications"], Value: domain.Count(applied), Tone: domain.TonePending},
		{Label: b.w["cov.premises"], Value: domain.Count(len(fs)), Tone: domain.ToneAccent},
	}
	r.Donut = &domain.Donut{Title: b.w["cov.coverage"], Parts: []domain.DonutPart{
		{Label: b.w["cov.has"], Value: int64(has), Tone: domain.ToneDone},
		{Label: b.w["cov.applied"], Value: int64(applied), Tone: domain.TonePending},
		{Label: b.w["cov.none"], Value: int64(len(fs) - has - applied), Tone: domain.ToneNone},
	}}
	rk := &domain.Ranking{Title: b.w["cov.byEntrance"]}
	for e := 1; e <= 5; e++ {
		rk.Rows = append(rk.Rows, *sec[e])
	}
	domain.SortRanking(rk.Rows)
	r.Ranking = rk
	r.Grids = []domain.Grid{domain.BuildGrid(b.w["house3"], gps, legend)}
	r.Table = &domain.Table{Columns: []domain.Column{{Title: b.w["col.premise"], Wide: true}, {Title: b.w["cov.hasCol"]},
		{Title: b.w["cov.residents"], Numeric: true}, {Title: b.w["cov.appsCol"], Numeric: true}}, Rows: rows}
	return r
}

// personPoll is a person-mode poll at the open level: people, not flats, so
// no grid and no per-flat table; sections count people by residency.
func (b builder) personPoll() domain.Report {
	r := b.base(domain.ReportPoll, domain.ReportOpen, b.w["pp.title"], b.w["pp.subtitle"])
	r.KPIs = []domain.KPI{
		{Label: b.w["pp.voted"], Value: domain.Count(146), Of: &domain.Amount{V: 412}, Tone: domain.ToneDone},
		{Label: b.w["pp.leader"], Value: domain.Count(71), Of: &domain.Amount{V: 146}, Tone: domain.ToneOption(1)},
	}
	r.Donut = &domain.Donut{Title: b.w["poll.turnout"], Parts: []domain.DonutPart{
		{Label: b.w["poll.votedPart"], Value: 146, Tone: domain.ToneDone},
		{Label: b.w["poll.notVoted"], Value: 412 - 146, Tone: domain.ToneNone},
	}}
	rows := []domain.RankRow{
		{Section: b.w["house1"], Done: 52, Of: 118}, {Section: b.w["house2"], Done: 61, Of: 190},
		{Section: b.w["house3"], Done: 33, Of: 104},
	}
	domain.SortRanking(rows)
	r.Ranking = &domain.Ranking{Title: b.w["pp.byHouse"], Rows: rows}
	r.Bars = []domain.Bars{{Title: b.w["poll.results"], Rows: []domain.Bar{
		{Label: b.w["pp.opt1"], Value: 71, Tone: domain.ToneOption(1), Note: b.w["pp.leading"]},
		{Label: b.w["pp.opt2"], Value: 48, Tone: domain.ToneOption(2)},
		{Label: b.w["pp.opt3"], Value: 27, Tone: domain.ToneOption(3)},
	}}}
	r.Notes = []string{b.w["pp.note"]}
	return r
}

// pollHouses is an open-vote poll over two houses and community storage rooms
// at the open level: one grid per house, which the card draws side by side.
func (b builder) pollHouses() domain.Report {
	r := b.base(domain.ReportPoll, domain.ReportOpen, b.w["ph.title"], b.w["ph.subtitle"])
	options := [...]string{b.w["poll.yes"], b.w["poll.no"]}
	legend := []domain.Legend{{Tone: domain.ToneOption(1), Label: options[0]}, {Tone: domain.ToneOption(2), Label: options[1]},
		{Tone: domain.ToneNone, Label: b.w["poll.notVoted"]}}
	votes := make([]int, len(options))
	voted, total := 0, 0
	var rank []domain.RankRow
	var rows [][]domain.TableCell
	paint := func(seed, n uint64, share float64) (domain.Tone, int) {
		if roll(seed, n) >= share {
			return domain.ToneNone, -1
		}
		c := 0
		if roll(seed+1, n) > 0.7 {
			c = 1
		}
		votes[c]++
		voted++
		return domain.ToneOption(c + 1), c
	}
	add := func(house, number string, tone domain.Tone, c int) {
		total++
		vote, how := domain.TableCell{Text: b.w["no"], Tone: domain.ToneNone}, domain.TextCell("")
		if c >= 0 {
			vote, how = domain.TableCell{Text: b.w["yes"], Tone: domain.ToneDone}, domain.TableCell{Text: options[c], Tone: tone}
		}
		rows = append(rows, []domain.TableCell{domain.TextCell(house + ", " + number), vote, how})
	}
	// House 1: two entrances of five floors, two flats a floor.
	var h1 []domain.GridPremise
	sec := map[int]*domain.RankRow{}
	for _, f := range flats(2, 5, 2) {
		tone, c := paint(20, f.n, map[int]float64{1: 0.8, 2: 0.55}[f.entrance])
		h1 = append(h1, domain.GridPremise{Number: f.number, Floor: f.floor, Entrance: f.entrance, EntranceName: b.f("entrance", f.entrance), Tone: tone})
		if sec[f.entrance] == nil {
			sec[f.entrance] = &domain.RankRow{Section: b.w["house1"] + ", " + b.f("entrance", f.entrance)}
		}
		sec[f.entrance].Of++
		if c >= 0 {
			sec[f.entrance].Done++
		}
		add(b.w["house1"], b.f("flat", f.number), tone, c)
	}
	rank = append(rank, *sec[1], *sec[2])
	// House 2: no entrances, six floors of three flats, numbered on from 21.
	var h2 []domain.GridPremise
	row2 := domain.RankRow{Section: b.w["house2"]}
	for _, f := range flats(1, 6, 3) {
		number := strconv.FormatUint(f.n+20, 10)
		tone, c := paint(22, f.n, 0.62)
		h2 = append(h2, domain.GridPremise{Number: number, Floor: f.floor, Tone: tone})
		row2.Of++
		if c >= 0 {
			row2.Done++
		}
		add(b.w["house2"], b.f("flat", number), tone, c)
	}
	rank = append(rank, row2)
	// Community storage rooms: no floor; three of them, so their section shows.
	var common []domain.GridPremise
	rowC := domain.RankRow{Section: b.w["common"]}
	for i := 1; i <= 3; i++ {
		tone, c := paint(24, uint64(i), 0.5)
		common = append(common, domain.GridPremise{Number: b.f("storage", i), Tone: tone})
		rowC.Of++
		if c >= 0 {
			rowC.Done++
		}
		add(b.w["common"], b.f("storage", i), tone, c)
	}
	rank = append(rank, rowC)
	domain.SortRanking(rank)
	r.KPIs = []domain.KPI{
		{Label: b.w["poll.voted"], Value: domain.Count(voted), Of: &domain.Amount{V: int64(total)}, Tone: domain.ToneDone},
		{Label: b.w["poll.for"], Value: domain.Count(votes[0]), Of: &domain.Amount{V: int64(voted)}, Tone: domain.ToneOption(1)},
	}
	r.Donut = &domain.Donut{Title: b.w["poll.turnout"], Parts: []domain.DonutPart{
		{Label: b.w["poll.votedPart"], Value: int64(voted), Tone: domain.ToneDone},
		{Label: b.w["poll.notVoted"], Value: int64(total - voted), Tone: domain.ToneNone},
	}}
	r.Ranking = &domain.Ranking{Title: b.w["ph.bySection"], Rows: rank}
	bars := domain.Bars{Title: b.w["poll.results"]}
	for i, o := range options {
		bars.Rows = append(bars.Rows, domain.Bar{Label: o, Value: int64(votes[i]), Of: int64(voted), Tone: domain.ToneOption(i + 1)})
	}
	r.Bars = []domain.Bars{bars}
	r.Grids = []domain.Grid{domain.BuildGrid(b.w["house1"], h1, legend), domain.BuildGrid(b.w["house2"], h2, legend),
		domain.BuildGrid(b.w["common"], common, legend)}
	r.Table = &domain.Table{Columns: []domain.Column{{Title: b.w["col.premise"], Wide: true}, {Title: b.w["col.voted"]},
		{Title: b.w["col.option"], Wide: true}}, Rows: rows}
	r.Notes = []string{b.w["poll.note"]}
	return r
}

// progress is a project without a collection, at the open level: stages by state as a donut, a bar per stage with
// its state, and the facts beside them.
func (b builder) progress() domain.Report {
	r := b.base(domain.ReportProject, domain.ReportOpen, b.w["pr.title"], b.w["pr.subtitle"])
	r.Donut = &domain.Donut{Title: b.w["pr.progress"], Center: "50%", Parts: []domain.DonutPart{
		{Label: b.w["pr.done"], Value: 2, Tone: domain.ToneDone}, {Label: b.w["pr.work"], Value: 1, Tone: domain.TonePartial},
		{Label: b.w["pr.rest"], Value: 1, Tone: domain.ToneNone},
	}}
	r.Bars = []domain.Bars{{Title: b.w["col.byStage"], Rows: []domain.Bar{
		{Label: b.w["pr.stage1"], Value: 2, Of: 2, Tone: domain.ToneDone, Text: b.w["pr.doneOn1"]},
		{Label: b.w["pr.stage2"], Value: 2, Of: 2, Tone: domain.ToneDone, Text: b.w["pr.doneOn2"]},
		{Label: b.w["pr.stage3"], Value: 1, Of: 2, Tone: domain.TonePartial, Text: b.w["pr.inWork"]},
		{Label: b.w["pr.stage4"], Value: 0, Of: 2, Tone: domain.ToneNone, Text: b.w["pr.idea"]},
	}}}
	r.Facts = &domain.Facts{Title: b.w["pr.about"], Rows: []domain.Fact{
		{Label: b.w["pr.status"], Value: b.w["pr.inWork"]}, {Label: b.w["pr.plan"], Value: b.w["pr.planDays"]},
		{Label: b.w["pr.spent"], Value: domain.FormatMoney(b.lang, "UAH", 4825000)}, {Label: b.w["pr.update"], Value: b.w["pr.updateDay"]},
	}}
	return r
}

// progressTeam is a project without stages or a collection: the team's percentage as a donut whose legend is in
// words only, and the facts beside it.
func (b builder) progressTeam() domain.Report {
	r := b.base(domain.ReportProject, domain.ReportOpen, b.w["pt.title"], b.w["pt.subtitle"])
	r.Donut = &domain.Donut{Title: b.w["pr.progress"], Center: "60%", Plain: true, Parts: []domain.DonutPart{
		{Label: b.w["pt.done"], Value: 60, Tone: domain.ToneDone}, {Label: b.w["pt.left"], Value: 40, Tone: domain.ToneNone},
	}}
	r.Facts = &domain.Facts{Title: b.w["pr.about"], Rows: []domain.Fact{
		{Label: b.w["pr.status"], Value: b.w["pr.inWork"]}, {Label: b.w["pr.plan"], Value: b.w["pt.planDays"]},
		{Label: b.w["pr.spent"], Value: domain.FormatMoney(b.lang, "UAH", 345000)},
	}}
	r.Notes = []string{b.w["pt.note"]}
	return r
}
