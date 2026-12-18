package report

import (
	"image"
	"image/png"
	"io"
	"math"
	"strconv"

	"github.com/tdewolff/canvas"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Sizes in millimetres.
const (
	pageW, pageH = 210.0, 297.0 // A4 portrait
	margin       = 14.0
	contentW     = pageW - 2*margin
	footerRule   = pageH - 12.0
	contentEnd   = footerRule - 4 // the lowest y a block may reach
	blockGap     = 7.0
)

// CardPixels is the PNG card's side in pixels.
const CardPixels = 1280

// cardSize is the card's side in millimetres (8 px per mm in the PNG).
const cardSize = 160.0

// The logo: favicon.svg's shapes on a 64-unit square.
var (
	logoBack  = "M14 0H50A14 14 0 0 1 64 14V50A14 14 0 0 1 50 64H14A14 14 0 0 1 0 50V14A14 14 0 0 1 14 0Z"
	logoLeft  = "M19 20L32 31V53H6V31Z"
	logoRight = "M40 13L58 29V53H22V29Z"
	logoOut   = "M40 11.2L59.5 28.5V54.5H20.5V28.5Z" // the right house grown by its 1.5-unit stroke
	logoDoor  = "M36.5 39H43.5A1.5 1.5 0 0 1 45 40.5V53H35V40.5A1.5 1.5 0 0 1 36.5 39Z"
)

// drawLogo draws the community's icon (its own, else the default one) with
// its top left at (x, y), size mm wide.
func (d *doc) drawLogo(s *sheet, x, y, size float64) {
	if d.logo == nil {
		s.logo(x, y, size)
		return
	}
	s.image(x, y, size, d.logo)
}

// logo draws the default Homelander logo with its top left at (x, y), size mm wide.
func (s *sheet) logo(x, y, size float64) {
	k := size / 64
	draw := func(d string, c color4) {
		p := canvas.MustParseSVGPath(d).Transform(canvas.Identity.Translate(x, y).Scale(k, k))
		s.path(p, c.rgba())
	}
	draw(logoBack, color4{colAccent, 1})
	draw(logoLeft, color4{colWhite, 0.6})
	draw(logoOut, color4{colAccent, 1})
	draw(logoRight, color4{colWhite, 1})
	draw(logoDoor, color4{colAccent, 1})
}

// header draws the full header (the first page and the card) and returns the
// y below it.
func (d *doc) header(s *sheet, x, y, w float64, big bool) float64 {
	logo, titlePt, smallPt := 13.0, 15.0, 8.5
	if !big {
		logo, titlePt, smallPt = 12.0, 13.5, 8.0
	}
	d.drawLogo(s, x, y, logo)
	tx := x + logo + 4
	// The right column: when and the level.
	right := x + w
	when := d.t("report.generated", map[string]any{"Time": d.when()})
	fs := s.face(smallPt-0.5, false, colFaint)
	s.text(right, y+3.2, fs, when, alignRight, 0)
	badge := 0.0
	if !d.noLevel {
		badge = d.levelBadge(s, right, y+5.5, smallPt-1)
	}
	rightW := math.Max(fs.TextWidth(when), badge) + 5
	textW := w - logo - 4 - rightW
	cy := y + 3.2
	s.text(tx, cy, s.face(smallPt, false, colMuted), d.rep.Community, alignLeft, textW)
	ft := s.face(titlePt, true, colInk)
	lines := wrap(ft, d.rep.Title, textW, 2)
	lh := titlePt * ptMM * 1.2
	cy += lh + 0.6
	for _, l := range lines {
		s.text(tx, cy, ft, l, alignLeft, 0)
		cy += lh
	}
	cy -= lh
	if d.rep.Subtitle != "" {
		fsub := s.face(smallPt+0.5, false, colMuted)
		cy += 1.2
		for _, l := range wrap(fsub, d.rep.Subtitle, textW, 2) {
			cy += smallPt * ptMM * 1.5
			s.text(tx, cy, fsub, l, alignLeft, 0)
		}
	}
	bottom := math.Max(cy+3, y+logo+2)
	s.hline(x, bottom, w, 0.3, colLine)
	return bottom + 6
}

// levelBadge draws the level as a small label ending at right; it returns its width.
func (d *doc) levelBadge(s *sheet, right, y, pt float64) float64 {
	text, fg, bg := d.t("report.level.open", nil), hex("#087f5b"), colOpenB
	if d.rep.Level == domain.ReportClosed {
		text, fg, bg = d.t("report.level.closed", nil), colClosed, colClosedB
	}
	f := s.face(pt, true, fg)
	w := f.TextWidth(text) + 4
	h := pt*ptMM + 2.4
	s.rect(right-w, y, w, h, 1.2, bg)
	s.textMid(right-w/2, y+h/2, f, text, alignCenter, 0)
	return w
}

// smallHeader is the header of the pages after the first.
func (d *doc) smallHeader(s *sheet) float64 {
	y := 10.0
	d.drawLogo(s, margin, y, 7)
	f := s.face(8.5, true, colInk)
	fm := s.face(8, false, colMuted)
	when := d.when()
	ww := fm.TextWidth(when)
	x := margin + 10
	used := s.text(x, y+4.9, f, d.rep.Title, alignLeft, (contentW-10-ww-8)*0.6)
	if d.rep.Community != "" {
		s.text(x+used, y+4.9, fm, "  ·  "+d.rep.Community, alignLeft, contentW-10-ww-8-used)
	}
	s.text(margin+contentW, y+4.9, fm, when, alignRight, 0)
	s.hline(margin, y+9.5, contentW, 0.3, colLine)
	return y + 16
}

// footer draws the credit and, when of > 0, "Page n of N".
func (d *doc) footer(s *sheet, x, ruleY, w float64, n, of int) {
	s.hline(x, ruleY, w, 0.3, colLine)
	f := s.face(7.5, false, colFaint)
	fb := s.face(7.5, true, colMuted)
	y := ruleY + 4.6
	used := s.text(x, y, fb, d.t("report.poweredBy", nil), alignLeft, 0)
	s.text(x+used, y, f, "  ·  "+Repo, alignLeft, 0)
	if of > 0 {
		s.text(x+w, y, f, d.t("report.page", map[string]any{"N": n, "Of": of}), alignRight, 0)
	}
}

// kpis draws up to perRow boxes per row and returns the y below them.
func (d *doc) kpis(s *sheet, x, y, w float64, ks []domain.KPI, perRow int, valuePt float64) float64 {
	if len(ks) == 0 {
		return y
	}
	const gap, lineH = 4.0, 3.3
	fl := s.face(7.5, false, colMuted)
	fv := s.face(valuePt, true, colInk)
	fo := s.face(7.5, false, colMuted)
	n := float64(min(perRow, len(ks)))
	bw := (w - gap*(n-1)) / n
	type box struct {
		label     []string
		value, of string
		below     bool
		tone      domain.Tone
	}
	for i := 0; i < len(ks); i += perRow {
		row := ks[i:min(i+perRow, len(ks))]
		boxes := make([]box, len(row))
		labelLines, below := 1, false
		for j, k := range row {
			b := box{label: wrap(fl, k.Label, bw-6, 2), value: d.amount(k.Value), tone: k.Tone}
			if b.tone == "" {
				b.tone = domain.ToneAccent
			}
			if k.Of != nil {
				b.of = d.t("report.of", map[string]any{"Of": d.amount(*k.Of)}) + " · " + pct(float64(k.Value.V), float64(k.Of.V))
				b.below = fv.TextWidth(b.value)+1.6+fo.TextWidth(b.of) > bw-6
			}
			labelLines = max(labelLines, len(b.label))
			below = below || b.below
			boxes[j] = b
		}
		h := 4.6 + float64(labelLines-1)*lineH + valuePt*ptMM*1.05 + 3.4 + b2f(below)*4.2
		for j, b := range boxes {
			bx := x + float64(j)*(bw+gap)
			s.rect(bx, y, bw, h, 2, colZebra)
			s.rect(bx, y, 1.3, h, 0.6, toneOf(b.tone).fill)
			ly := y + 4.6
			for _, l := range b.label {
				s.text(bx+4, ly, fl, l, alignLeft, 0)
				ly += lineH
			}
			vy := y + 4.6 + float64(labelLines-1)*lineH + valuePt*ptMM*1.05
			used := s.text(bx+4, vy, fv, b.value, alignLeft, bw-6)
			switch {
			case b.of == "":
			case b.below:
				s.text(bx+4, vy+4.2, fo, b.of, alignLeft, bw-6)
			default:
				s.text(bx+4+used+1.6, vy, fo, b.of, alignLeft, 0)
			}
		}
		y += h + gap
	}
	return y - gap + blockGap
}

// donut draws the donut at (x, y) with diameter dia and its legend to the
// right (legendW > 0), or centred in a column colW wide with the legend below
// (legendW 0); it returns the y below.
func (d *doc) donut(s *sheet, x, y, dia, legendW, colW float64) float64 {
	dn := d.rep.Donut
	if dn == nil {
		return y
	}
	if dn.Title != "" {
		s.text(x, y+3.5, s.face(10.5, true, colInk), dn.Title, alignLeft, math.Max(dia+legendW, colW))
		y += 7
	}
	r := dia / 2
	cx, cy := x+r, y+r
	if legendW <= 0 {
		cx = x + colW/2
	}
	total := float64(dn.Total())
	if total <= 0 {
		s.path(ring(cx, cy, r*0.64, r, 0, 2*math.Pi-1e-6), toneOf(domain.ToneNone).fill)
	} else {
		a := 0.0
		for _, p := range dn.Parts {
			if p.Value <= 0 {
				continue
			}
			da := float64(p.Value) / total * 2 * math.Pi
			end := math.Min(a+da, 2*math.Pi-1e-6)
			s.path(ring(cx, cy, r*0.64, r, a, end), toneOf(p.Tone).fill)
			a += da
		}
	}
	centre := dn.Center
	if centre == "" && len(dn.Parts) > 0 {
		centre = pct(float64(dn.Parts[0].Value), total)
	}
	fc := s.face(math.Min(18, dia*0.36/ptMM*0.5), true, colInk)
	s.textMid(cx, cy, fc, centre, alignCenter, r*1.2)
	// The legend: beside the donut, one line a part; under it, the label
	// and then the value on a line of its own.
	fl := s.face(9, false, colInk)
	fv := s.face(9, true, colInk)
	value := func(p domain.DonutPart) string {
		if dn.Plain {
			return ""
		}
		v := d.amount(domain.Amount{V: p.Value, Unit: dn.Unit})
		if total > 0 {
			v += " · " + pct(float64(p.Value), total)
		}
		return v
	}
	if legendW <= 0 {
		ly := y + dia + 5
		for _, p := range dn.Parts {
			s.rect(x, ly, 3.6, 3.6, 0.8, toneOf(p.Tone).fill)
			for i, l := range wrap(fl, p.Label, colW-5.5, 2) {
				s.textMid(x+5.5, ly+1.8+float64(i)*3.9, fl, l, alignLeft, 0)
				if i == 1 {
					ly += 3.9
				}
			}
			if dn.Plain {
				ly += 6.5
				continue
			}
			s.textMid(x+5.5, ly+1.8+4.3, fv, value(p), alignLeft, colW-5.5)
			ly += 11
		}
		return ly + blockGap - 4
	}
	lx, ly, lw := x+dia+7, y+r-float64(len(dn.Parts))*7/2+2, legendW-7
	for _, p := range dn.Parts {
		s.rect(lx, ly, 3.6, 3.6, 0.8, toneOf(p.Tone).fill)
		val := value(p)
		vw := fv.TextWidth(val)
		s.textMid(lx+5.5, ly+1.8, fl, p.Label, alignLeft, lw-5.5-vw-3)
		s.textMid(lx+lw, ly+1.8, fv, val, alignRight, 0)
		ly += 7
	}
	return math.Max(y+dia, ly) + blockGap
}

// donutLegendHeight is how tall the legend under a donut is in a column colW wide.
func (d *doc) donutLegendHeight(s *sheet, colW float64) float64 {
	h := 5.0
	fl := s.face(9, false, colInk)
	row := 11.0
	if d.rep.Donut.Plain {
		row = 6.5
	}
	for _, p := range d.rep.Donut.Parts {
		h += row + 3.9*float64(len(wrap(fl, p.Label, colW-5.5, 2))-1)
	}
	return h
}

// factRowH is the height of one fact: the label on the left, the value on the right, a hairline under them.
const factRowH = 7.0

// factsHeight is how tall the facts are in a box w wide, title included.
func (d *doc) factsHeight(s *sheet, w float64) float64 {
	fs := d.rep.Facts
	if fs == nil || len(fs.Rows) == 0 {
		return 0
	}
	h := factRowH * float64(len(fs.Rows))
	if fs.Title != "" {
		h += sectionTitleHeight(s, w, fs.Title)
	}
	return h
}

// facts draws the facts at (x, y) in a box w wide, a line each, and returns the y below them.
func (d *doc) facts(s *sheet, x, y, w float64) float64 {
	fs := d.rep.Facts
	if fs == nil || len(fs.Rows) == 0 {
		return y
	}
	if fs.Title != "" {
		y = sectionTitle(s, x, y, w, fs.Title)
	}
	fl := s.face(9, false, colMuted)
	fv := s.face(9.5, true, colInk)
	for i, f := range fs.Rows {
		mid := y + factRowH/2
		vw := s.textMid(x+w, mid, fv, f.Value, alignRight, w*0.62)
		s.textMid(x, mid, fl, f.Label, alignLeft, w-vw-4)
		if i < len(fs.Rows)-1 {
			s.hline(x, y+factRowH, w, 0.2, colTrack)
		}
		y += factRowH
	}
	return y
}

// rankRow draws one ranking row in a box w wide and returns the y below it.
// The page has room for a table-like row: name, bar, share, count, sum. The
// card (compact) writes the name and the numbers on one line and the bar
// under them.
func (d *doc) rankRow(s *sheet, x, y, w float64, r domain.RankRow, compact bool) float64 {
	share := pct(float64(r.Done), float64(r.Of))
	count := strconv.Itoa(r.Done) + " / " + strconv.Itoa(r.Of)
	hasValue := r.Value != nil || r.ValueHidden
	value := ""
	if hasValue {
		value = "—"
		if r.Value != nil && !r.ValueHidden {
			value = d.amount(*r.Value)
		}
	}
	bar := func(bx, by, bw, bh float64) {
		s.rect(bx, by, bw, bh, bh/2, colTrack)
		if f := r.Share(); f > 0 {
			s.rect(bx, by, math.Max(bh, bw*math.Min(f, 1)), bh, bh/2, toneOf(domain.ToneDone).fill)
		}
	}
	if compact {
		fn := s.face(8.5, false, colInk)
		fb := s.face(8.5, true, colInk)
		fm := s.face(7.5, false, colMuted)
		right := x + w
		if hasValue {
			right -= s.text(right, y+3.4, fb, value, alignRight, w*0.4) + 3
		}
		right -= s.text(right, y+3.4, fm, count, alignRight, 0) + 2.4
		right -= s.text(right, y+3.4, fb, share, alignRight, 0) + 3
		s.text(x, y+3.4, fn, r.Section, alignLeft, right-x)
		bar(x, y+5.3, w, 2.8)
		return y + 11
	}
	pt := 9.0
	nameW := w * 0.27
	valueW := 0.0
	if hasValue {
		valueW = w * 0.17
	}
	countW := w * 0.16
	pctW := 12.0
	barW := w - nameW - valueW - countW - pctW - 6
	rowH := 7.0
	mid := y + rowH/2
	s.textMid(x, mid, s.face(pt, false, colInk), r.Section, alignLeft, nameW-2)
	bx := x + nameW
	bar(bx, mid-1.8, barW, 3.6)
	s.textMid(bx+barW+2+pctW, mid, s.face(pt, true, colInk), share, alignRight, pctW)
	s.textMid(bx+barW+4+pctW+countW, mid, s.face(pt-1, false, colMuted), count, alignRight, countW-1)
	if hasValue {
		s.textMid(x+w, mid, s.face(pt, false, colInk), value, alignRight, valueW-2)
	}
	if r.Note != "" {
		s.text(x, y+rowH+2.2, s.face(7, false, colFaint), r.Note, alignLeft, w)
		return y + rowH + 4
	}
	return y + rowH
}

// barRow draws one bar of a Bars block; total is the sum of the block's
// values and largest its biggest value.
func (d *doc) barRow(s *sheet, x, y, w float64, b domain.Bar, unit domain.Unit, total, largest int64, pt, after float64) float64 {
	fl := s.face(pt, false, colInk)
	fn := s.face(pt-0.5, true, toneOf(b.Tone).text)
	label := b.Label
	noteW := 0.0
	if b.Note != "" {
		noteW = fn.TextWidth(b.Note) + 4
	}
	val := d.amount(domain.Amount{V: b.Value, Unit: unit})
	share := ""
	frac := 0.0
	switch {
	case b.Of > 0:
		val += " " + d.t("report.of", map[string]any{"Of": d.amount(domain.Amount{V: b.Of, Unit: unit})})
		share = pct(float64(b.Value), float64(b.Of))
		frac = float64(b.Value) / float64(b.Of)
	case total > 0:
		share = pct(float64(b.Value), float64(total))
		frac = float64(b.Value) / float64(max(largest, 1))
	}
	fv := s.face(pt, true, colInk)
	right := val
	if share != "" {
		right += " · " + share
	}
	if b.Text != "" {
		right = b.Text
	}
	rw := fv.TextWidth(right)
	s.text(x, y+3.4, fl, label, alignLeft, w-rw-noteW-4)
	if noteW > 0 {
		lw := math.Min(fl.TextWidth(fit(fl, label, w-rw-noteW-4)), w-rw-noteW-4)
		tc := toneOf(b.Tone)
		bg := tc.fill
		s.rect(x+lw+2, y+0.2, noteW, pt*ptMM+1.6, 1.2, bg)
		s.textMid(x+lw+2+noteW/2, y+0.2+(pt*ptMM+1.6)/2, s.face(pt-0.5, true, tc.text), b.Note, alignCenter, 0)
	}
	s.text(x+w, y+3.4, fv, right, alignRight, 0)
	by := y + 5.4
	s.rect(x, by, w, 3.4, 1.7, colTrack)
	if frac > 0 {
		s.rect(x, by, math.Max(3.4, w*math.Min(frac, 1)), 3.4, 1.7, toneOf(b.Tone).fill)
	}
	return by + 3.4 + after
}

// sectionTitle draws a block's title (up to two lines) and returns the y below it.
func sectionTitle(s *sheet, x, y, w float64, title string) float64 {
	if title == "" {
		return y
	}
	f := s.face(10.5, true, colInk)
	for i, l := range wrap(f, title, w, 2) {
		if i > 0 {
			y += 4.8
		}
		s.text(x, y+3.6, f, l, alignLeft, 0)
	}
	return y + 8
}

// sectionTitleHeight is how much room sectionTitle takes.
func sectionTitleHeight(s *sheet, w float64, title string) float64 {
	if title == "" {
		return 0
	}
	return 8 + 4.8*float64(len(wrap(s.face(10.5, true, colInk), title, w, 2))-1)
}

// color4 is a colour with opacity.
type color4 struct {
	c     colorRGBA
	alpha float64
}

func (c color4) rgba() colorRGBA {
	if c.alpha >= 1 {
		return c.c
	}
	// Premultiplied, as image/color expects.
	return colorRGBA{R: uint8(float64(c.c.R) * c.alpha), G: uint8(float64(c.c.G) * c.alpha),
		B: uint8(float64(c.c.B) * c.alpha), A: uint8(255 * c.alpha)}
}

func encodePNG(w io.Writer, img image.Image) error {
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return enc.Encode(w, img)
}
