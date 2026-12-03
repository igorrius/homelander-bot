package report

import (
	"math"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The card's margins and grid limits.
const (
	cardMargin = 9.0
	// CardGridLimit is the most premises the card draws as a grid; a larger
	// scope shows the ranking instead.
	CardGridLimit = 120
	cardMinCell   = 4.2
)

// card draws the square card: the header, the KPIs, the donut and the main
// block — the grid when the scope is small, else the ranking, then the first
// bars while they fit — and the footer.
func (d *doc) card() (*sheet, error) {
	s := newSheet(d.fam, cardSize, cardSize)
	s.rect(0, 0, cardSize, cardSize, 0, colWhite)
	x, w := cardMargin, cardSize-2*cardMargin
	y := d.header(s, x, cardMargin, w, false)
	y = d.kpis(s, x, y-1, w, 4, 15)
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
	if d.cardGrid(s, mainX, y, mainW, bottom-y) {
		my = bottom
	} else if r.Ranking != nil && len(r.Ranking.Rows) > 0 {
		my = d.cardRanking(s, mainX, y, mainW, bottom-y) + 5
	}
	// The bars (a poll's results) when the title and two rows still fit.
	if len(r.Bars) > 0 && len(r.Bars[0].Rows) > 0 && my+sectionTitleHeight(s, mainW, r.Bars[0].Title)+23 <= bottom {
		my = d.cardBars(s, mainX, my, mainW, bottom-my)
	}
	if my == y && r.Donut == nil && len(r.KPIs) == 0 {
		s.text(x, y+4, s.face(10, false, colMuted), d.t("report.empty", nil), alignLeft, w)
	}
	d.footer(s, x, cardSize-9.5, w, 0, 0)
	return s, d.check()
}

// cardGrid draws the grids side by side when the scope has at most
// CardGridLimit premises and the cells stay readable; false when it did not.
func (d *doc) cardGrid(s *sheet, x, y, w, h float64) bool {
	gs := d.rep.Grids
	if len(gs) == 0 {
		return false
	}
	total := 0
	var ents []domain.GridEntrance
	var noFloor []domain.GridCell
	var legend []domain.Legend
	for _, g := range gs {
		total += g.Premises()
		ents = append(ents, g.Entrances...)
		noFloor = append(noFloor, g.NoFloor...)
		legend = mergeLegend(legend, g.Legend)
	}
	if total == 0 || total > CardGridLimit {
		return false
	}
	if len(gs) > 1 {
		// Name each house's group by the house.
		ents = ents[:0]
		for _, g := range gs {
			for _, e := range g.Entrances {
				if e.Name == "" || len(g.Entrances) == 1 {
					e.Name = g.Title
				} else {
					e.Name = g.Title + " · " + e.Name
				}
				ents = append(ents, e)
			}
		}
	}
	title := ""
	if len(gs) == 1 {
		title = gs[0].Title
	}
	// Measure first: nothing is drawn unless the grid fits.
	top := y
	if title != "" {
		top += 8
	}
	top += d.legend(newSheet(d.fam, w, h), 0, 0, w, legend, 7.5) + 2.5
	floors := floorsOf(ents)
	nf := 0.0
	if len(noFloor) > 0 {
		nf = noFloorHeight(len(noFloor), w, 7) + 2
	}
	var geo gridGeom
	if len(floors) > 0 {
		var ok bool
		if geo, ok = fitGrid(ents, floors, d.labelWidth(s, floors), w, y+h-top-nf, cardMinCell, 11, 3.6); !ok {
			return false
		}
	} else if top+nf > y+h {
		return false
	}
	sectionTitle(s, x, y, w, title)
	d.legend(s, x, y+b2f(title != "")*8, w, legend, 7.5)
	if len(floors) == 0 {
		d.noFloorRow(s, x, top, w, noFloor, 7)
		return true
	}
	d.drawGrid(s, x, top, geo)
	if nf > 0 {
		d.noFloorRow(s, x, top+geo.height()+2, w, noFloor, math.Min(geo.cw, 9))
	}
	return true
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
