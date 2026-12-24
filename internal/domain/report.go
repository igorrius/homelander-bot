package domain

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A report is described as data: a module turns its state into a Report at a
// level, and the renderer (internal/report) draws every report the same way
// as a PDF, a PNG card and an SVG; WriteReportCSV writes its per-flat table.
// The renderer never reads module data, so whatever a level may not show is
// left out here, by the module that builds the report.
//
// A report is about premises, never people: there is no field for a name or a
// phone, and modules must not put them in labels or table cells.

// ReportKind names what a report is about.
type ReportKind string

// The report kinds of the design (#132); ReportDemo is the samples' kind.
const (
	ReportPoll     ReportKind = "poll"
	ReportProject  ReportKind = "project"
	ReportRegister ReportKind = "register"
	ReportCoverage ReportKind = "coverage"
	ReportDemo     ReportKind = "demo"
	ReportMeeting  ReportKind = "meeting" // the voting of a general meeting (#109)
)

// ReportLevel is who a report is for.
type ReportLevel string

// ReportOpen is what residents may see and what goes to chats; ReportClosed is
// for admins and the team, still without names or phones.
const (
	ReportOpen   ReportLevel = "open"
	ReportClosed ReportLevel = "closed"
)

// Tone is the meaning of a coloured thing in a report; the renderer maps it to
// a colour. Options are ToneOption(1)…ToneOption(8).
type Tone string

// The tones.
const (
	ToneDone    Tone = "done"    // voted, contributed, verified, has residents
	TonePartial Tone = "partial" // part of the way: a share collected, partly verified
	TonePending Tone = "pending" // waiting: pending confirmation or verification
	ToneNone    Tone = "none"    // nothing yet
	ToneAccent  Tone = "accent"  // a highlight without a state
)

// MaxToneOptions is how many distinct option tones there are.
const MaxToneOptions = 8

// ToneOption is the tone of option n (1-based); options above the maximum wrap.
func ToneOption(n int) Tone {
	if n < 1 {
		n = 1
	}
	return Tone("option-" + strconv.Itoa((n-1)%MaxToneOptions+1))
}

// Unit is what an Amount counts.
type Unit string

// The units: a plain count, money in minor units (kopecks) of the report's
// currency, area in hundredths of m².
const (
	UnitCount Unit = ""
	UnitMoney Unit = "money"
	UnitArea  Unit = "area"
)

// Amount is a number with its unit.
type Amount struct {
	V    int64 `json:"v"`
	Unit Unit  `json:"unit,omitempty"`
}

// Count is a plain number.
func Count(n int) Amount { return Amount{V: int64(n)} }

// Money is minor units of the report's currency.
func Money(minor int64) Amount { return Amount{V: minor, Unit: UnitMoney} }

// Report is one report at one level, in one language.
type Report struct {
	Kind      ReportKind  `json:"kind"`
	Title     string      `json:"title"`
	Subtitle  string      `json:"subtitle,omitempty"`
	Community string      `json:"community"`
	Generated time.Time   `json:"generated"`
	Level     ReportLevel `json:"level"`
	// Lang is the language of every text in the report ("uk", "en"); the
	// renderer formats numbers and its own words in it.
	Lang string `json:"lang"`
	// Currency is the code of money amounts ("UAH").
	Currency string `json:"currency,omitempty"`
	// Location is the zone Generated is shown in (nil: UTC).
	Location *time.Location `json:"-"`

	// KPIs are the headline numbers; the PNG card shows the first four, the PDF all.
	KPIs    []KPI    `json:"kpis,omitempty"`
	Donut   *Donut   `json:"donut,omitempty"`
	Ranking *Ranking `json:"ranking,omitempty"`
	// BarsFirst has the card draw the bars over the ranking: the decisions matter more than who is ahead.
	BarsFirst bool   `json:"-"`
	Bars      []Bars `json:"bars,omitempty"`
	Grids     []Grid `json:"grids,omitempty"`
	Table     *Table `json:"table,omitempty"`
	// Facts are a short list of what the report is about in words (status, dates, spent): beside the donut on the
	// card, after it in the PDF.
	Facts *Facts   `json:"facts,omitempty"`
	Notes []string `json:"notes,omitempty"`
}

// Facts is a titled list of label–value lines.
type Facts struct {
	Title string `json:"title,omitempty"`
	Rows  []Fact `json:"rows"`
}

// Fact is one line: "Plan" — "1 Nov 2026 – 31 Jan 2027".
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// KPI is a headline number: "Voted 128 of 200 (64%)".
type KPI struct {
	Label string  `json:"label"`
	Value Amount  `json:"value"`
	Of    *Amount `json:"of,omitempty"` // shows "of" and the percent
	Tone  Tone    `json:"tone,omitempty"`
}

// Donut is a ring of parts; the centre shows the first part's share of the
// total, or Center when set.
type Donut struct {
	Title  string `json:"title,omitempty"`
	Unit   Unit   `json:"unit,omitempty"`
	Center string `json:"center,omitempty"`
	// Plain shows the legend in words only, without the values (the centre already says it: "60%").
	Plain bool        `json:"plain,omitempty"`
	Parts []DonutPart `json:"parts"`
}

// DonutPart is one part of a donut.
type DonutPart struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
	Tone  Tone   `json:"tone"`
}

// Total is the sum of the parts.
func (d Donut) Total() int64 {
	var t int64
	for _, p := range d.Parts {
		t += p.Value
	}
	return t
}

// Ranking compares sections by a share: turnout, premises that contributed.
type Ranking struct {
	Title string    `json:"title"`
	Rows  []RankRow `json:"rows"`
}

// RankRow is one section: Done of Of (the share), and an optional amount
// (a section's sum) and note.
type RankRow struct {
	Section string  `json:"section"`
	Done    int     `json:"done"`
	Of      int     `json:"of"`
	Value   *Amount `json:"value,omitempty"`
	// ValueHidden shows "—" where the value would be (a sum hidden so it cannot
	// point at a flat).
	ValueHidden bool   `json:"valueHidden,omitempty"`
	Note        string `json:"note,omitempty"`
}

// Share is Done / Of in 0…1 (0 when Of is 0).
func (r RankRow) Share() float64 {
	if r.Of <= 0 {
		return 0
	}
	return float64(r.Done) / float64(r.Of)
}

// SortRanking orders rows by share, then by count, then by name.
func SortRanking(rows []RankRow) {
	slices.SortStableFunc(rows, func(a, b RankRow) int {
		// Compare a.Done/a.Of with b.Done/b.Of without floats.
		if c := cmp.Compare(int64(b.Done)*int64(max(a.Of, 1)), int64(a.Done)*int64(max(b.Of, 1))); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Done, a.Done); c != 0 {
			return c
		}
		return strings.Compare(a.Section, b.Section)
	})
}

// Bars is a list of horizontal bars: poll options, collection by stage.
type Bars struct {
	Title string `json:"title"`
	Unit  Unit   `json:"unit,omitempty"`
	Rows  []Bar  `json:"rows"`
}

// Bar is one bar. With Of > 0 its length is Value / Of and it reads
// "Value of Of"; otherwise its length is Value against the largest bar.
type Bar struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
	Of    int64  `json:"of,omitempty"`
	Tone  Tone   `json:"tone"`
	Note  string `json:"note,omitempty"` // "passed", "Done", …
	// Text is shown instead of the numbers ("Done 12.11.2026"): a bar that is a state, not an amount.
	Text string `json:"text,omitempty"`
}

// Grid is the premises of one house (or the community premises) painted by
// tone, laid out like the admin floor grid: entrances left to right, floors
// top-down, then the premises without a floor.
type Grid struct {
	Title     string         `json:"title"`
	Entrances []GridEntrance `json:"entrances"`
	// NoFloor is the premises without a floor, in one row under the grid.
	NoFloor []GridCell `json:"noFloor,omitempty"`
	Legend  []Legend   `json:"legend"`
}

// GridEntrance is one column group; Name "" is the premises in no entrance
// (or a house without entrances).
type GridEntrance struct {
	Name   string      `json:"name"`
	Floors []GridFloor `json:"floors"`
}

// GridFloor is one floor row of an entrance, premises left to right.
type GridFloor struct {
	Floor int        `json:"floor"`
	Cells []GridCell `json:"cells"`
}

// GridCell is one premise.
type GridCell struct {
	Number string `json:"number"`
	Tone   Tone   `json:"tone"`
}

// Legend explains a tone; Count is how many cells have it.
type Legend struct {
	Tone  Tone   `json:"tone"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Premises is how many cells the grid has.
func (g Grid) Premises() int {
	n := len(g.NoFloor)
	for _, e := range g.Entrances {
		for _, f := range e.Floors {
			n += len(f.Cells)
		}
	}
	return n
}

// CountLegend sets each legend entry's count from the cells and drops entries
// no cell has.
func (g *Grid) CountLegend() {
	n := map[Tone]int{}
	count := func(cs []GridCell) {
		for _, c := range cs {
			n[c.Tone]++
		}
	}
	count(g.NoFloor)
	for _, e := range g.Entrances {
		for _, f := range e.Floors {
			count(f.Cells)
		}
	}
	out := g.Legend[:0]
	for _, l := range g.Legend {
		if l.Count = n[l.Tone]; l.Count > 0 {
			out = append(out, l)
		}
	}
	g.Legend = out
}

// GridPremise is what BuildGrid needs of a premise.
type GridPremise struct {
	Number string
	// SortKey orders premises in a row ("" = by Number, numbers first).
	SortKey string
	Floor   *int
	// Entrance is the entrance's number (0 = none) and EntranceName its name.
	Entrance     int
	EntranceName string
	Tone         Tone
}

// BuildGrid lays premises out as the admin floor grid does: one column group
// per entrance by number (the premises with a floor but no entrance last),
// each entrance's floors from its highest down to its lowest (the ground
// floor 0 only when one of its premises is on it), premises left to right; premises without a floor
// go to NoFloor. legend lists the tones in order with their labels; counts are
// filled in.
func BuildGrid(title string, ps []GridPremise, legend []Legend) Grid {
	g := Grid{Title: title, Legend: slices.Clone(legend)}
	groups := map[int][]GridPremise{}
	names := map[int]string{}
	for _, p := range ps {
		if p.Floor == nil {
			g.NoFloor = append(g.NoFloor, GridCell{Number: p.Number, Tone: p.Tone})
			continue
		}
		groups[p.Entrance] = append(groups[p.Entrance], p)
		if p.EntranceName != "" {
			names[p.Entrance] = p.EntranceName
		}
	}
	sortCells(g.NoFloor)
	// Each entrance spans its own floors: sections of one house often differ
	// in height, and a 20-floor section must not get the 27-floor one's rows.
	floorsOf := func(ps []GridPremise) []int {
		var at, floors []int
		for _, p := range ps {
			at = append(at, *p.Floor)
		}
		low, high := slices.Min(at), slices.Max(at)
		for f := high; f >= low; f-- {
			if f != 0 || slices.Contains(at, 0) {
				floors = append(floors, f)
			}
		}
		return floors
	}
	nums := make([]int, 0, len(groups))
	for n := range groups {
		nums = append(nums, n)
	}
	// Entrances by number; the premises in none (0) last.
	slices.SortFunc(nums, func(a, b int) int {
		if (a == 0) != (b == 0) {
			if a == 0 {
				return 1
			}
			return -1
		}
		return cmp.Compare(a, b)
	})
	for _, n := range nums {
		e := GridEntrance{Name: names[n]}
		for _, f := range floorsOf(groups[n]) {
			row := GridFloor{Floor: f}
			for _, p := range groups[n] {
				if *p.Floor == f {
					row.Cells = append(row.Cells, GridCell{Number: p.Number, Tone: p.Tone})
				}
			}
			sortCells(row.Cells)
			e.Floors = append(e.Floors, row)
		}
		g.Entrances = append(g.Entrances, e)
	}
	g.CountLegend()
	return g
}

// sortCells orders premise numbers naturally: "2" before "10", "П-1" after the numbers.
func sortCells(cs []GridCell) {
	slices.SortStableFunc(cs, func(a, b GridCell) int { return naturalCompare(a.Number, b.Number) })
}

// naturalCompare compares strings with their digit runs as numbers.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digitRun(a), digitRun(b)
		switch {
		case da > 0 && db > 0:
			na, _ := strconv.ParseInt(a[:min(da, 18)], 10, 64)
			nb, _ := strconv.ParseInt(b[:min(db, 18)], 10, 64)
			if c := cmp.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
		case da > 0:
			return -1
		case db > 0:
			return 1
		default:
			if a[0] != b[0] {
				return cmp.Compare(a[0], b[0])
			}
			a, b = a[1:], b[1:]
		}
	}
	return cmp.Compare(len(a), len(b))
}

func digitRun(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

// Table is the per-flat table: the last pages of the PDF and the CSV.
type Table struct {
	Title   string        `json:"title,omitempty"`
	Columns []Column      `json:"columns"`
	Rows    [][]TableCell `json:"rows"`
}

// Column is a table column; Unit says how its amounts are written, Wide asks
// for more room (the premise, an option text).
type Column struct {
	Title string `json:"title"`
	Unit  Unit   `json:"unit,omitempty"`
	Wide  bool   `json:"wide,omitempty"`
	// Numeric aligns the column right.
	Numeric bool `json:"numeric,omitempty"`
}

// TableCell is text, or an amount, with an optional tone mark.
type TableCell struct {
	Text   string  `json:"text,omitempty"`
	Amount *Amount `json:"amount,omitempty"`
	Tone   Tone    `json:"tone,omitempty"`
}

// TextCell is a text cell.
func TextCell(s string) TableCell { return TableCell{Text: s} }

// AmountCell is a number cell.
func AmountCell(a Amount) TableCell { return TableCell{Amount: &a} }

// FormatAmount writes an amount for people: "12 500 ₴", "1 234", "45,5 м²"
// (the unit word is the caller's).
func FormatAmount(lang, currency string, a Amount) string {
	switch a.Unit {
	case UnitMoney:
		return FormatMoney(lang, currency, a.V)
	case UnitArea:
		s := strconv.FormatFloat(float64(a.V)/100, 'f', -1, 64)
		if lang != "en" {
			s = strings.Replace(s, ".", ",", 1)
		}
		return s
	default:
		return groupThousands(a.V, lang)
	}
}

// SharePercent writes done of of as a whole percent the way every report shows it: rounded, "<1%" for a little
// more than nothing, ">99%" for a little less than all, "—" when of is 0.
func SharePercent(done, of float64) string {
	if of <= 0 {
		return "—"
	}
	p := done / of * 100
	switch {
	case done > 0 && p < 1:
		return "<1%"
	case done < of && p > 99:
		return ">99%"
	}
	return fmt.Sprintf("%d%%", int(math.Round(p)))
}

// groupThousands writes 12500 as "12 500" (uk, with a no-break space as
// FormatMoney) or "12,500" (en).
func groupThousands(n int64, lang string) string {
	sep := "\u00a0"
	if lang == "en" {
		sep = ","
	}
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// csvAmount writes an amount for a spreadsheet: no grouping, two decimals for
// money and area, a decimal comma in Ukrainian.
func csvAmount(lang string, a Amount) string {
	if a.Unit == UnitCount {
		return strconv.FormatInt(a.V, 10)
	}
	v := a.V
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	s := fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
	if lang == "uk" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
