package report

import (
	"math"
	"slices"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The card's margins and grid limits.
const (
	cardMargin = 9.0
	// cardKPIs is how many KPIs the card shows: one row.
	cardKPIs = 4
	// CardGridLimit is the most premises the card draws as a grid; a larger
	// scope shows the ranking instead.
	CardGridLimit = 120
	cardMinCell   = 4.2
)

// card draws the square card: the header, the KPIs, the donut and the main
// block — the grid when the scope is small (then the bars and, with room,
// the ranking), else the ranking and the bars — and the footer.
func (d *doc) card() (*sheet, error) {
	s := newSheet(d.fam, cardSize, cardSize)
	s.rect(0, 0, cardSize, cardSize, 0, colWhite)
	x, w := cardMargin, cardSize-2*cardMargin
	y := d.header(s, x, cardMargin, w, false)
	// One row of headline numbers: the first cardKPIs; the PDF has them all.
	y = d.kpis(s, x, y-1, w, d.rep.KPIs[:min(len(d.rep.KPIs), cardKPIs)], cardKPIs, 15)
	if err := d.check(); err != nil {
		return nil, err
	}
	bottom := cardSize - 14.0
	r := d.rep
	mainX, mainW := x, w
	if r.Donut != nil {
		colW := 46.0
		dia := 42.0
		for dia > 26 && y+b2f(r.Donut.Title != "")*7+dia+d.donutLegendHeight(s, colW) > bottom {
			dia -= 2
		}
		// The legend under the donut takes the column's width.
		d.donut(s, x, y, dia, 0, colW)
		mainX, mainW = x+colW+7, w-colW-7
	}
	my := y
	// The grid first (who voted how, flat by flat), keeping room for the bars
	// (a poll's results) when it can; then the bars; then the ranking while it
	// fits. What does not fit stays in the PDF.
	barsH := 0.0
	if len(r.Bars) > 0 && len(r.Bars[0].Rows) > 0 {
		// The grid's gap, the title and up to three rows (at least what the check below asks).
		barsH = 5 + sectionTitleHeight(s, mainW, r.Bars[0].Title) + math.Max(23, 11.4*float64(min(len(r.Bars[0].Rows), 3))) + 1
	}
	drew := false
	if barsH > 0 {
		my, drew = d.cardGrid(s, mainX, y, mainW, bottom-y-barsH)
	}
	if !drew {
		my, drew = d.cardGrid(s, mainX, y, mainW, bottom-y)
	}
	if drew {
		my += 5
	}
	rankingH := 0.0
	if r.Ranking != nil && len(r.Ranking.Rows) > 0 {
		rankingH = sectionTitleHeight(s, mainW, r.Ranking.Title) + 11*float64(min(len(r.Ranking.Rows), 2)) + 6
	}
	if !drew && rankingH > 0 && !r.BarsFirst {
		my = d.cardRanking(s, mainX, y, mainW, bottom-y) + 5
	}
	// The bars when the title and two rows still fit.
	if len(r.Bars) > 0 && len(r.Bars[0].Rows) > 0 && my+sectionTitleHeight(s, mainW, r.Bars[0].Title)+23 <= bottom {
		my = d.cardBars(s, mainX, my, mainW, bottom-my) + 5
	}
	// With a grid or the bars first, the ranking too when its title and two rows fit under them.
	if (drew || r.BarsFirst) && rankingH > 0 && my+rankingH <= bottom {
		my = d.cardRanking(s, mainX, my, mainW, bottom-my) + 5
	}
	// The facts (status, dates, spent) under the rest, when they fit whole.
	if fh := d.factsHeight(s, mainW); fh > 0 && my+fh <= bottom {
		my = d.facts(s, mainX, my, mainW)
	}
	if my == y && r.Donut == nil && len(r.KPIs) == 0 {
		s.text(x, y+4, s.face(10, false, colMuted), d.t("report.empty", nil), alignLeft, w)
	}
	d.footer(s, x, cardSize-9.5, w, 0, 0)
	return s, d.check()
}

// cardBlock is one grid (a house, or the community premises) on the card:
// its entrances, the floors that have premises, and the premises without one.
type cardBlock struct {
	title   string
	ents    []domain.GridEntrance
	floors  []int
	noFloor []domain.GridCell
	lw      float64
	cols    []int
	n       int // cells across: the entrances' columns, or the no-floor row's
	head    bool
	titleW  float64 // the house name's width, at most maxBlockTitleW
}

// The card's grid blocks: the gap between houses, a house's name row.
const (
	houseGap    = 5.0
	blockTitleH = 5.5
	maxNoFloorW = 9.0
	// maxBlockTitleW is the widest a house name gets on the card; a longer one is shortened.
	maxBlockTitleW = 40.0
)

// cardLayout is the blocks sized to a box: side by side or stacked, with one
// cell size for all.
type cardLayout struct {
	blocks []cardBlock
	side   bool
	cw, ch float64
	titled bool // each block shows its house's name
}

func (l cardLayout) nfCell() float64 { return math.Min(l.cw, maxNoFloorW) }

// inRow says whether block b goes in the side-by-side row; a block without
// floors (storage rooms, say) goes under the row at full width.
func (l cardLayout) inRow(b cardBlock) bool { return l.side && len(b.floors) > 0 }

// width is how wide block b is drawn: its cells, or its name when that is wider.
func (l cardLayout) width(b cardBlock, w float64) float64 {
	if !l.inRow(b) {
		return w
	}
	gw := b.lw + groupGap*float64(max(len(b.ents)-1, 0)) + float64(b.n)*(l.cw+cellGap) - cellGap
	if l.titled {
		gw = math.Max(gw, b.titleW)
	}
	return math.Max(gw, 0)
}

// rowWidth is how wide the side-by-side row is.
func (l cardLayout) rowWidth(w float64) float64 {
	t, n := 0.0, 0
	for _, b := range l.blocks {
		if l.inRow(b) {
			t += l.width(b, w)
			n++
		}
	}
	return t + houseGap*float64(max(n-1, 0))
}

// blockHeight is how tall block b is drawn at width bw.
func (l cardLayout) blockHeight(b cardBlock, bw float64) float64 {
	h := 0.0
	if l.titled {
		h += blockTitleH
	}
	if len(b.floors) > 0 {
		h += float64(len(b.floors)) * (l.ch + cellGap)
		if b.head {
			h += headH
		}
	}
	if len(b.noFloor) > 0 {
		if len(b.floors) > 0 {
			h += 2
		}
		h += noFloorHeight(len(b.noFloor), bw, l.nfCell())
	}
	return h
}

// height is how tall the whole layout is in a box w wide: the row (its
// tallest block), then the other blocks one under another.
func (l cardLayout) height(w float64) float64 {
	row, rest, n := 0.0, 0.0, 0
	for _, b := range l.blocks {
		bh := l.blockHeight(b, l.width(b, w))
		if l.inRow(b) {
			row = math.Max(row, bh)
			continue
		}
		if n > 0 || row > 0 {
			rest += houseGap
		}
		rest += bh
		n++
	}
	return row + rest
}

// fitCard sizes the blocks to w × h, side by side or stacked; ok is false
// when cells would be smaller than cardMinCell wide or 3.6 mm tall.
func fitCard(blocks []cardBlock, side, titled bool, w, h float64) (cardLayout, bool) {
	l := cardLayout{blocks: blocks, side: side, titled: titled}
	const maxCell, minH = 11.0, 3.6
	l.cw = maxCell
	if side {
		fixed, n, k := 0.0, 0, 0
		for _, b := range blocks {
			if l.inRow(b) {
				fixed += b.lw + groupGap*float64(max(len(b.ents)-1, 0))
				n += b.n
				k++
			}
		}
		if k < 2 {
			return l, false // one house is the stacked layout
		}
		l.cw = (w-fixed-houseGap*float64(k-1))/float64(n) - cellGap
	}
	for _, b := range blocks {
		if !l.inRow(b) && len(b.floors) > 0 {
			l.cw = math.Min(l.cw, (w-b.lw-groupGap*float64(max(len(b.ents)-1, 0)))/float64(max(b.n, 1))-cellGap)
		}
	}
	l.cw = math.Min(l.cw, maxCell)
	// Names wider than their cells take room from the cells.
	for side && l.cw >= cardMinCell && l.rowWidth(w) > w {
		l.cw -= 0.1
	}
	if l.cw < cardMinCell {
		return l, false
	}
	// The tallest cells that fit, at most the width's natural height.
	l.ch = cellHeight(l.cw)
	for l.ch >= minH && l.height(w) > h {
		l.ch -= 0.1
	}
	return l, l.ch >= minH
}

// cardBlocks turns the grids into blocks; the card skips floors without
// premises (the PDF draws every floor), so a sparse house stays readable.
func (d *doc) cardBlocks(s *sheet) []cardBlock {
	var out []cardBlock
	for _, g := range d.rep.Grids {
		b := cardBlock{title: g.Title, ents: g.Entrances, noFloor: g.NoFloor,
			titleW: math.Min(s.face(8, true, colInk).TextWidth(g.Title), maxBlockTitleW)}
		for _, e := range g.Entrances {
			for _, f := range e.Floors {
				if len(f.Cells) > 0 && !slices.Contains(b.floors, f.Floor) {
					b.floors = append(b.floors, f.Floor)
				}
			}
		}
		slices.Sort(b.floors)
		slices.Reverse(b.floors)
		if len(b.floors) > 0 {
			b.lw = d.labelWidth(s, b.floors)
			b.head = len(b.ents) > 1 || (len(b.ents) == 1 && b.ents[0].Name != "")
			for _, e := range b.ents {
				c := columns(e)
				b.cols = append(b.cols, c)
				b.n += c
			}
		} else {
			b.ents = nil
			// Premises without a floor: a row of up to 6 cells.
			b.n = min(len(b.noFloor), 6)
		}
		if b.n > 0 {
			out = append(out, b)
		}
	}
	return out
}

// cardGrid draws the grids when the scope has at most CardGridLimit premises
// and the cells stay readable in w × h: one block per house, side by side or
// stacked (whichever gives larger cells), each named by its house, under one
// legend. It returns the y below and whether it drew.
func (d *doc) cardGrid(s *sheet, x, y, w, h float64) (float64, bool) {
	gs := d.rep.Grids
	total := 0
	var legend []domain.Legend
	for _, g := range gs {
		total += g.Premises()
		legend = mergeLegend(legend, g.Legend)
	}
	if total == 0 || total > CardGridLimit {
		return y, false
	}
	blocks := d.cardBlocks(s)
	if len(blocks) == 0 {
		return y, false
	}
	single := len(blocks) == 1
	top := 0.0
	if single {
		top = sectionTitleHeight(s, w, blocks[0].title)
	}
	top += d.legend(newSheet(d.fam, w, h), 0, 0, w, legend, 7.5) + 2.5
	// Measure first: nothing is drawn unless the grid fits.
	best, found := cardLayout{}, false
	for _, side := range []bool{true, false} {
		if single && side {
			continue
		}
		l, ok := fitCard(blocks, side, !single, w, h-top)
		if ok && (!found || l.ch > best.ch+0.05 || (math.Abs(l.ch-best.ch) <= 0.05 && l.cw > best.cw)) {
			best, found = l, true
		}
	}
	if !found {
		return y, false
	}
	cy := y
	if single {
		cy = sectionTitle(s, x, cy, w, blocks[0].title)
	}
	cy = d.legend(s, x, cy, w, legend, 7.5) + 2.5
	bx, bottom := x, cy
	draw := func(b cardBlock, bx, by, bw float64) float64 {
		if best.titled {
			s.text(bx, by+3.8, s.face(8, true, colInk), b.title, alignLeft, maxBlockTitleW)
			by += blockTitleH
		}
		if len(b.floors) > 0 {
			g := gridGeom{ents: b.ents, floors: b.floors, cols: b.cols, lw: b.lw, cw: best.cw, ch: best.ch, head: b.head}
			d.drawGrid(s, bx, by, g)
			by += g.height()
			if len(b.noFloor) > 0 {
				by += 2
			}
		}
		return d.noFloorRow(s, bx, by, bw, b.noFloor, best.nfCell())
	}
	for _, b := range best.blocks {
		if best.inRow(b) {
			bw := best.width(b, w)
			bottom = math.Max(bottom, draw(b, bx, cy, bw))
			bx += bw + houseGap
		}
	}
	for _, b := range best.blocks {
		if !best.inRow(b) {
			if bottom > cy {
				bottom += houseGap
			}
			bottom = draw(b, x, bottom, w)
		}
	}
	return bottom, true
}

// mergeLegend adds b's counts to a, tone by tone.
func mergeLegend(a, b []domain.Legend) []domain.Legend {
	for _, l := range b {
		found := false
		for i := range a {
			if a[i].Tone == l.Tone {
				a[i].Count += l.Count
				found = true
			}
		}
		if !found {
			a = append(a, l)
		}
	}
	return a
}

// cardRanking draws as many ranking rows as fit, then "+N more"; it returns
// the y below.
func (d *doc) cardRanking(s *sheet, x, y, w, h float64) float64 {
	rk := d.rep.Ranking
	y0 := y
	y = sectionTitle(s, x, y, w, rk.Title)
	room := int((h - (y - y0) - 6) / 11)
	rows := rk.Rows
	more := 0
	if len(rows) > room {
		more = len(rows) - (room - 1)
		rows = rows[:max(room-1, 0)]
	}
	for _, r := range rows {
		y = d.rankRow(s, x, y, w, r, true)
	}
	if more > 0 {
		s.text(x, y+4, s.face(8, false, colMuted), d.t("report.more", map[string]any{"N": more}), alignLeft, w)
		y += 6
	}
	return y
}

// cardBars draws the first bars block, as many rows as fit; it returns the y below.
func (d *doc) cardBars(s *sheet, x, y, w, h float64) float64 {
	b := d.rep.Bars[0]
	end := y + h
	y = sectionTitle(s, x, y, w, b.Title)
	total, largest := barTotals(b)
	for i, row := range b.Rows {
		if y+11.4 > end {
			s.text(x, y+4, s.face(8, false, colMuted), d.t("report.more", map[string]any{"N": len(b.Rows) - i}), alignLeft, w)
			return y + 6
		}
		y = d.barRow(s, x, y, w, row, b.Unit, total, largest, 8.5, 2.6)
	}
	return y
}
