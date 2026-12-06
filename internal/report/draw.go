package report

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/tdewolff/canvas"
)

// mm per typographic point.
const ptMM = 25.4 / 72

// sheet is one page or card being drawn, in millimetres with the origin at the
// top left and y growing down (canvas itself has y up). It records the texts it
// draws, so tests can read a page without parsing the PDF.
type sheet struct {
	c     *canvas.Canvas
	ctx   *canvas.Context
	w, h  float64
	fam   *canvas.FontFamily
	texts []string
}

func newSheet(fam *canvas.FontFamily, w, h float64) *sheet {
	c := canvas.New(w, h)
	return &sheet{c: c, ctx: canvas.NewContext(c), w: w, h: h, fam: fam}
}

// face is the font at size pt.
func (s *sheet) face(pt float64, bold bool, col color.RGBA) *canvas.FontFace {
	style := canvas.FontRegular
	if bold {
		style = canvas.FontBold
	}
	return s.fam.Face(pt, col, style, canvas.FontNormal)
}

// rect fills a rectangle (r: corner radius).
func (s *sheet) rect(x, y, w, h, r float64, fill color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	var p *canvas.Path
	if r > 0 {
		p = canvas.RoundedRectangle(w, h, math.Min(r, math.Min(w, h)/2))
	} else {
		p = canvas.Rectangle(w, h)
	}
	s.ctx.SetFillColor(fill)
	s.ctx.SetStrokeColor(canvas.Transparent)
	s.ctx.DrawPath(x, s.h-y-h, p)
}

// image draws a square picture with its top left at (x, y), size mm wide.
func (s *sheet) image(x, y, size float64, img image.Image) {
	px := img.Bounds().Dx()
	if px == 0 || size <= 0 {
		return
	}
	s.ctx.DrawImage(x, s.h-y-size, img, canvas.Resolution(float64(px)/size))
}

// line draws a horizontal rule.
func (s *sheet) hline(x, y, w, width float64, col color.RGBA) {
	s.rect(x, y-width/2, w, width, 0, col)
}

// path fills a path given in top-left coordinates.
func (s *sheet) path(p *canvas.Path, fill color.RGBA) {
	p = p.Transform(canvas.Identity.Translate(0, s.h).Scale(1, -1))
	s.ctx.SetFillColor(fill)
	s.ctx.SetStrokeColor(canvas.Transparent)
	s.ctx.DrawPath(0, 0, p)
}

// textAlign is where x is: the left end, the centre or the right end.
type textAlign int

const (
	alignLeft textAlign = iota
	alignCenter
	alignRight
)

// text draws one line with its baseline at y; it is cut with "…" to maxW
// (0: no limit). It returns the width drawn.
func (s *sheet) text(x, y float64, f *canvas.FontFace, str string, align textAlign, maxW float64) float64 {
	if maxW > 0 {
		str = fit(f, str, maxW)
	}
	if str == "" {
		return 0
	}
	s.texts = append(s.texts, str)
	w := f.TextWidth(str)
	switch align {
	case alignCenter:
		x -= w / 2
	case alignRight:
		x -= w
	}
	s.ctx.DrawText(x, s.h-y, canvas.NewTextLine(f, str, canvas.Left))
	return w
}

// wrap breaks str into lines of at most maxW, at most maxLines (the last one
// cut with "…"; 0: no limit).
func wrap(f *canvas.FontFace, str string, maxW float64, maxLines int) []string {
	var lines []string
	for _, para := range strings.Split(str, "\n") {
		words := strings.Fields(para)
		cur := ""
		for _, w := range words {
			next := w
			if cur != "" {
				next = cur + " " + w
			}
			if f.TextWidth(next) <= maxW || cur == "" {
				cur = next
				continue
			}
			lines = append(lines, cur)
			cur = w
		}
		lines = append(lines, cur)
	}
	if maxLines > 0 && len(lines) > maxLines {
		last := strings.Join(lines[maxLines-1:], " ")
		lines = append(lines[:maxLines-1], fit(f, last+"…", maxW))
		if !strings.HasSuffix(lines[maxLines-1], "…") {
			lines[maxLines-1] = fit(f, lines[maxLines-1]+"…", maxW)
		}
	}
	for i, l := range lines {
		lines[i] = fit(f, l, maxW)
	}
	return lines
}

// fit cuts str with "…" so it is at most maxW wide.
func fit(f *canvas.FontFace, str string, maxW float64) string {
	if f.TextWidth(str) <= maxW {
		return str
	}
	r := []rune(strings.TrimSuffix(str, "…"))
	lo, hi := 0, len(r)
	for lo < hi { // the longest prefix that fits with the ellipsis
		mid := (lo + hi + 1) / 2
		if f.TextWidth(strings.TrimRight(string(r[:mid]), " ")+"…") <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ""
	}
	return strings.TrimRight(string(r[:lo]), " ") + "…"
}

// capHeight is the height of a capital letter of f, to centre text in a box.
func capHeight(f *canvas.FontFace) float64 { return f.Metrics().CapHeight }

// textMid draws text vertically centred on cy.
func (s *sheet) textMid(x, cy float64, f *canvas.FontFace, str string, align textAlign, maxW float64) float64 {
	return s.text(x, cy+capHeight(f)/2, f, str, align, maxW)
}

// ring is a donut slice from angle a0 to a1 (radians, 0 at the top, clockwise)
// between radii rIn and rOut around (cx, cy), in top-left coordinates.
func ring(cx, cy, rIn, rOut, a0, a1 float64) *canvas.Path {
	pt := func(r, a float64) (float64, float64) { return cx + r*math.Sin(a), cy - r*math.Cos(a) }
	large := a1-a0 > math.Pi
	p := &canvas.Path{}
	x, y := pt(rOut, a0)
	p.MoveTo(x, y)
	x, y = pt(rOut, a1)
	// In top-left coordinates a clockwise turn on the page is the positive
	// sweep of the y-down frame.
	p.ArcTo(rOut, rOut, 0, large, true, x, y)
	x, y = pt(rIn, a1)
	p.LineTo(x, y)
	x, y = pt(rIn, a0)
	p.ArcTo(rIn, rIn, 0, large, false, x, y)
	p.Close()
	return p
}

// runes counts the characters of s.
func runes(s string) int { return utf8.RuneCountInString(s) }

func pow(x, y float64) float64 { return math.Pow(x, y) }
