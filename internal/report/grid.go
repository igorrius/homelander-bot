package report

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Grid cells in millimetres: gaps, the floor label column, the entrance names row.
const (
	cellGap  = 0.9
	groupGap = 3.5
	headH    = 6.0
	labelPt  = 7.0 // the largest floor label size
)

// gridGeom is a laid-out part of a grid: some entrances side by side and some
// floors top-down, with the cell size that fits.
type gridGeom struct {
	ents   []domain.GridEntrance
	floors []int
	cols   []int   // cells per row of each entrance
	lw     float64 // the floor label column
	cw, ch float64
	head   bool // draw the entrance names
}

func (g gridGeom) height() float64 {
	h := float64(len(g.floors)) * (g.ch + cellGap)
	if g.head {
		h += headH
	}
	return h
}

// columns is the widest floor row of an entrance (at least 1).
func columns(e domain.GridEntrance) int {
	n := 1
	for _, f := range e.Floors {
		n = max(n, len(f.Cells))
	}
	return n
}

// floorsOf is every floor of the entrances, top-down.
func floorsOf(ents []domain.GridEntrance) []int {
	var fs []int
	for _, e := range ents {
		for _, f := range e.Floors {
			if !slices.Contains(fs, f.Floor) {
				fs = append(fs, f.Floor)
			}
		}
	}
	slices.Sort(fs)
	slices.Reverse(fs)
	return fs
}

// cellHeight is a cell's height for its width.
func cellHeight(cw float64) float64 { return math.Max(4.6, math.Min(cw*0.62, 7.5)) }

// fitGrid sizes the cells of ents × floors to w × h with cells between minCell
// and maxCell wide; ok is false when they do not fit at minCell wide and minH
// tall.
func fitGrid(ents []domain.GridEntrance, floors []int, lw, w, h, minCell, maxCell, minH float64) (gridGeom, bool) {
	g := gridGeom{ents: ents, floors: floors, lw: lw, head: len(ents) > 1 || (len(ents) == 1 && ents[0].Name != "")}
	n := 0
	for _, e := range ents {
		c := columns(e)
		g.cols = append(g.cols, c)
		n += c
	}
	g.cw = (w-lw-groupGap*float64(len(ents)-1))/float64(n) - cellGap
	g.cw = math.Min(g.cw, maxCell)
	g.ch = cellHeight(g.cw)
	rows := float64(len(floors))
	if hh := (h - b2f(g.head)*headH) / rows; g.ch+cellGap > hh {
		g.ch = hh - cellGap
	}
	return g, g.cw >= minCell && g.ch >= minH
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// numberFace is the font size that fits the longest number in a cell.
func (s *sheet) numberPt(cells [][]domain.GridCell, cw, ch float64) float64 {
	longest := ""
	for _, cs := range cells {
		for _, c := range cs {
			if runes(c.Number) > runes(longest) {
				longest = c.Number
			}
		}
	}
	pt := math.Min(8, ch*0.52/ptMM)
	if longest != "" {
		if w := s.face(pt, true, colInk).TextWidth(longest); w > cw*0.84 {
			pt *= cw * 0.84 / w
		}
	}
	return math.Max(pt, 3.5)
}

// drawGrid draws g with its top left at (x, y).
func (d *doc) drawGrid(s *sheet, x, y float64, g gridGeom) {
	var all [][]domain.GridCell
	for _, e := range g.ents {
		for _, f := range e.Floors {
			all = append(all, f.Cells)
		}
	}
	pt := s.numberPt(all, g.cw, g.ch)
	fl := s.face(math.Min(labelPt, math.Max(5, g.ch*0.42/ptMM)), false, colMuted)
	if g.head {
		fh := s.face(7.5, true, colInk)
		gx := x + g.lw
		for i, e := range g.ents {
			gw := float64(g.cols[i])*(g.cw+cellGap) - cellGap
			name := e.Name
			if name == "" {
				name = d.t("report.noEntrance", nil)
			}
			s.text(gx+gw/2, y+3.6, fh, name, alignCenter, gw+groupGap-1)
			s.hline(gx, y+headH-1.2, gw, 0.3, colLine)
			gx += gw + cellGap + groupGap
		}
		y += headH
	}
	for _, floor := range g.floors {
		mid := y + g.ch/2
		s.textMid(x+g.lw-2.5, mid, fl, d.floorLabel(floor), alignRight, g.lw-2.5)
		gx := x + g.lw
		for i, e := range g.ents {
			for _, f := range e.Floors {
				if f.Floor != floor {
					continue
				}
				for j, c := range f.Cells {
					d.cell(s, gx+float64(j)*(g.cw+cellGap), y, g.cw, g.ch, c, pt)
				}
			}
			gx += float64(g.cols[i])*(g.cw+cellGap) + groupGap
		}
		y += g.ch + cellGap
	}
}

// cell draws one premise.
func (d *doc) cell(s *sheet, x, y, w, h float64, c domain.GridCell, pt float64) {
	tc := toneOf(c.Tone)
	s.rect(x, y, w, h, math.Min(1, h*0.18), tc.fill)
	if c.Number != "" {
		s.textMid(x+w/2, y+h/2, s.face(pt, true, tc.text), c.Number, alignCenter, w-0.6)
	}
}

// labelWidth is the floor label column that fits every floor's label.
func (d *doc) labelWidth(s *sheet, floors []int) float64 {
	f := s.face(labelPt, false, colMuted)
	w := 0.0
	for _, fl := range floors {
		w = math.Max(w, f.TextWidth(d.floorLabel(fl)))
	}
	return math.Max(w+3, 6)
}

// floorLabel is a floor's row label: the number, or the ground floor's word.
func (d *doc) floorLabel(f int) string {
	if f == 0 {
		return d.t("report.groundFloor", nil)
	}
	return strconv.Itoa(f)
}

// legend draws the legend of g wrapping at w and returns the y below it.
func (d *doc) legend(s *sheet, x, y, w float64, items []domain.Legend, pt float64) float64 {
	f := s.face(pt, false, colInk)
	fb := s.face(pt, true, colInk)
	lh := pt*ptMM + 3
	cx := x
	for _, l := range items {
		count := strconv.Itoa(l.Count)
		iw := 3.4 + 1.6 + f.TextWidth(l.Label) + 1.4 + fb.TextWidth(count) + 5
		if cx > x && cx+iw > x+w {
			cx = x
			y += lh
		}
		s.rect(cx, y+lh/2-1.7, 3.4, 3.4, 0.7, toneOf(l.Tone).fill)
		used := s.textMid(cx+5, y+lh/2, f, l.Label, alignLeft, w-5)
		s.textMid(cx+5+used+1.4, y+lh/2, fb, count, alignLeft, 0)
		cx += iw
	}
	return y + lh
}

// noFloorRow draws the premises without a floor, wrapped, under a label;
// it returns the y below.
func (d *doc) noFloorRow(s *sheet, x, y, w float64, cells []domain.GridCell, cw float64) float64 {
	if len(cells) == 0 {
		return y
	}
	s.text(x, y+3.2, s.face(7.5, false, colMuted), d.t("report.noFloor", nil), alignLeft, w)
	y += 5
	ch := cellHeight(cw)
	pt := s.numberPt([][]domain.GridCell{cells}, cw, ch)
	perRow := max(1, int((w+cellGap)/(cw+cellGap)))
	for i, c := range cells {
		if i > 0 && i%perRow == 0 {
			y += ch + cellGap
		}
		d.cell(s, x+float64(i%perRow)*(cw+cellGap), y, cw, ch, c, pt)
	}
	return y + ch + cellGap
}

// noFloorHeight is how tall noFloorRow is.
func noFloorHeight(n int, w, cw float64) float64 {
	if n == 0 {
		return 0
	}
	perRow := max(1, int((w+cellGap)/(cw+cellGap)))
	rows := (n + perRow - 1) / perRow
	return 5 + float64(rows)*(cellHeight(cw)+cellGap)
}

// PDF grid cells: at least pdfMinCell wide so the numbers stay readable;
// entrances that do not fit side by side go to pages of their own.
const (
	pdfMinCell = 8.5
	pdfMaxCell = 15.0
	pdfMinH    = 5.0
	// pdfNoFloorCell is the width of the premises without a floor.
	pdfNoFloorCell = 11.0
)

// gridPages lays one grid out from a new page: entrances packed side by side
// while their cells fit at pdfMinCell, floors split when a house is too tall.
// A small grid that fits whole under the previous grid shares its page.
func (d *doc) gridPages(f *flow, g domain.Grid) {
	probe := newSheet(d.fam, 10, 10)
	lw := d.labelWidth(probe, floorsOf(g.Entrances))
	chunks := packEntrances(g.Entrances, lw, contentW)
	if len(chunks) == 0 {
		chunks = [][]domain.GridEntrance{nil}
	}
	shared := false
	if f.gridPage && len(chunks) == 1 {
		need := sectionTitleHeight(probe, contentW, g.Title) + d.legend(probe, 0, 0, contentW, g.Legend, 8) + 3 +
			noFloorHeight(len(g.NoFloor), contentW, pdfNoFloorCell) + 4
		room := contentEnd - f.y - 6 - need
		if floors := floorsOf(chunks[0]); len(floors) > 0 {
			_, shared = fitGrid(chunks[0], floors, lw, contentW, room, pdfMinCell, pdfMaxCell, pdfMinH)
		} else {
			shared = room >= 0
		}
	}
	defer func() { f.gridPage = true }()
	for ci, ents := range chunks {
		floors := floorsOf(ents)
		rowsLeft := floors
		for {
			if shared {
				shared = false
				f.y += 6
			} else {
				f.newPage()
			}
			s := f.cur
			title := g.Title
			if len(chunks) > 1 {
				title += " · " + entranceRange(d, ents)
			}
			if len(rowsLeft) < len(floors) {
				title = d.continued(title)
			}
			y := sectionTitle(s, margin, f.y, contentW, title)
			y = d.legend(s, margin, y, contentW, g.Legend, 8) + 3
			last := ci == len(chunks)-1
			avail := contentEnd - y
			nf := 0.0
			if last {
				nf = noFloorHeight(len(g.NoFloor), contentW, pdfNoFloorCell) + 4
			}
			if len(rowsLeft) == 0 {
				y = d.noFloorRow(s, margin, y, contentW, g.NoFloor, pdfNoFloorCell)
				f.y = y
				break
			}
			// The rows that fit at the smallest cell height.
			fitRows := len(rowsLeft)
			for fitRows > 1 {
				if geo, ok := fitGrid(ents, rowsLeft[:fitRows], lw, contentW, avail-b2f(fitRows == len(rowsLeft))*nf, pdfMinCell, pdfMaxCell, pdfMinH); ok || geo.cw < pdfMinCell {
					break
				}
				fitRows--
			}
			geo, _ := fitGrid(ents, rowsLeft[:fitRows], lw, contentW, avail-b2f(fitRows == len(rowsLeft))*nf, 0, pdfMaxCell, 0)
			d.drawGrid(s, margin, y, geo)
			y += geo.height() + 4
			rowsLeft = rowsLeft[fitRows:]
			if len(rowsLeft) == 0 {
				if last && len(g.NoFloor) > 0 {
					if y+nf > contentEnd {
						f.newPage()
						y = sectionTitle(f.cur, margin, f.y, contentW, d.continued(g.Title))
					}
					y = d.noFloorRow(f.cur, margin, y, contentW, g.NoFloor, pdfNoFloorCell)
				}
				f.y = y
				break
			}
		}
	}
}

// packEntrances groups entrances into pages, as many side by side as fit at
// pdfMinCell, then evens the pages out (five entrances on two pages are
// three and two, not four and one).
func packEntrances(ents []domain.GridEntrance, lw, w float64) [][]domain.GridEntrance {
	fits := func(group []domain.GridEntrance) bool {
		need := lw - groupGap
		for _, e := range group {
			need += float64(columns(e))*(pdfMinCell+cellGap) + groupGap
		}
		return need <= w
	}
	// How many pages the greedy packing needs.
	pages, start := 0, 0
	for start < len(ents) {
		end := start + 1
		for end < len(ents) && fits(ents[start:end+1]) {
			end++
		}
		pages++
		start = end
	}
	if pages == 0 {
		return nil
	}
	// The same number of pages with the entrances spread evenly, when they fit.
	var out [][]domain.GridEntrance
	start = 0
	for p := 0; p < pages; p++ {
		n := (len(ents) - start + (pages - p) - 1) / (pages - p)
		end := start + n
		for end > start+1 && !fits(ents[start:end]) {
			end--
		}
		if p == pages-1 {
			end = len(ents)
		}
		out = append(out, ents[start:end])
		start = end
	}
	if start < len(ents) || !fitsAll(out, fits) {
		return greedy(ents, fits)
	}
	return out
}

func fitsAll(groups [][]domain.GridEntrance, fits func([]domain.GridEntrance) bool) bool {
	for _, g := range groups {
		if len(g) > 1 && !fits(g) {
			return false
		}
	}
	return true
}

func greedy(ents []domain.GridEntrance, fits func([]domain.GridEntrance) bool) [][]domain.GridEntrance {
	var out [][]domain.GridEntrance
	start := 0
	for start < len(ents) {
		end := start + 1
		for end < len(ents) && fits(ents[start:end+1]) {
			end++
		}
		out = append(out, ents[start:end])
		start = end
	}
	return out
}

// entranceRange names the entrances on a page: "Під'їзд 1" or "Під'їзд 1 – Під'їзд 2".
func entranceRange(d *doc, ents []domain.GridEntrance) string {
	name := func(e domain.GridEntrance) string {
		if e.Name == "" {
			return d.t("report.noEntrance", nil)
		}
		return e.Name
	}
	if len(ents) == 1 {
		return name(ents[0])
	}
	return strings.Join([]string{name(ents[0]), name(ents[len(ents)-1])}, " – ")
}
