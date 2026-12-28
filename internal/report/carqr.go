package report

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/tdewolff/canvas"
	"rsc.io/qr"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/plate"
)

// Sizes of the printed layouts, mm.
const (
	carStickerGap = 5.0
	carSheetRows  = 5
)

// carLayout is where the parts of a card stand, mm: on the left the icon with the question, the plate and what to do,
// on the right the code. Only black on white, as most people print without colour.
type carLayout struct {
	w, h, r, line float64 // the card, its corners and its frame, which is also where to cut

	iconX, iconY, iconR      float64 // the centre of the black circle and its radius
	headX, headY, headW      float64 // left, middle, width
	headSize, headLine       float64 // letters and lines
	plateX, plateY           float64
	plateW, plateH           float64
	plateSize, plateFrame    float64
	bodyX, bodyY, bodyW      float64
	bodySize, bodyLine       float64
	codeX, codeY, codeSquare float64
}

var (
	carCard = carLayout{
		w: 180, h: 100, r: 6, line: 1.4,
		iconX: 21.5, iconY: 23, iconR: 12.5,
		headX: 39, headY: 23, headW: 57, headSize: 11.5, headLine: 12.5,
		plateX: 9, plateY: 42.4, plateW: 86.6, plateH: 24.2, plateSize: 16, plateFrame: 1.2,
		bodyX: 9, bodyY: 81.5, bodyW: 87, bodySize: 7, bodyLine: 9.5,
		codeX: 97, codeY: 10, codeSquare: 80,
	}
	carSticker = carLayout{
		w: 85, h: 48, r: 3.5, line: 0.8,
		iconX: 9.8, iconY: 10.5, iconR: 6,
		headX: 18, headY: 10.5, headW: 25, headSize: 5.3, headLine: 5.8,
		plateX: 3.8, plateY: 19.65, plateW: 37.85, plateH: 11.2, plateSize: 7, plateFrame: 0.7,
		bodyX: 3.8, bodyY: 38.7, bodyW: 38, bodySize: 3.6, bodyLine: 4.8,
		codeX: 42, codeY: 3.5, codeSquare: 41,
	}
)

// CarQR draws a car's QR code as an A4 page to print: a card for under the windshield, one sticker or a page of
// them. It shows the car's plate, so that codes of several cars are not mixed up, but not its owner or the community.
func (r *Renderer) CarQR(ctx context.Context, w io.Writer, p domain.CarQRPrint) error {
	code, err := qr.Encode(p.Link, qr.Q)
	if err != nil {
		return fmt.Errorf("report: car qr: %w", err)
	}
	rep := domain.Report{Lang: p.Lang}
	return r.run(ctx, w, rep, func(d *doc, buf *bytes.Buffer) error {
		d.rep.Title = d.t("report.carqr.title", nil)
		s := newSheet(d.fam, pageW, pageH)
		number := plate.Spaced(p.Plate)
		switch p.Layout {
		case domain.CarQRCard:
			d.carCard(s, carCard, (pageW-carCard.w)/2, 20, number, code)
		case domain.CarQRSticker:
			d.carCard(s, carSticker, (pageW-carSticker.w)/2, 20, number, code)
		case domain.CarQRSheet:
			stepX, stepY := carSticker.w+carStickerGap, carSticker.h+carStickerGap
			left, top := (pageW-2*stepX+carStickerGap)/2, (pageH-carSheetRows*stepY+carStickerGap)/2
			for i := range 2 * carSheetRows {
				d.carCard(s, carSticker, left+float64(i%2)*stepX, top+float64(i/2)*stepY, number, code)
			}
		default:
			return fmt.Errorf("report: car qr: unknown layout %q", p.Layout)
		}
		return writePDF(buf, []*sheet{s}, d.rep)
	})
}

// frame is a white box with a black line inside its edge.
func (s *sheet) frame(x, y, w, h, r, line float64) {
	s.rect(x, y, w, h, r, canvas.Black)
	s.rect(x+line, y+line, w-2*line, h-2*line, r-line, colWhite)
}

func (d *doc) carCard(s *sheet, l carLayout, x, y float64, number string, code *qr.Code) {
	s.frame(x, y, l.w, l.h, l.r, l.line)
	s.path(canvas.Circle(l.iconR).Translate(x+l.iconX, y+l.iconY), canvas.Black)
	k := l.iconR * 1.28 / 24
	s.path(phoneIcon.Copy().Transform(canvas.Identity.Translate(x+l.iconX-12*k, y+l.iconY-12*k).Scale(k, k)), colWhite)
	s.carText(x+l.headX, y+l.headY, l.headW, l.headSize, l.headLine, d.t("report.carqr.head", nil))

	s.frame(x+l.plateX, y+l.plateY, l.plateW, l.plateH, l.plateH*0.13, l.plateFrame)
	inside := l.plateW - l.plateH*0.36
	size := l.plateSize
	if w := s.carFace(size, number).TextWidth(number); w > inside {
		size *= inside / w
	}
	s.textMid(x+l.plateX+l.plateW/2, y+l.plateY+l.plateH/2, s.carFace(size, number), number, alignCenter, 0)

	s.carText(x+l.bodyX, y+l.bodyY, l.bodyW, l.bodySize, l.bodyLine, d.t("report.carqr.body", nil))
	s.qr(x+l.codeX, y+l.codeY, l.codeSquare, code)
}

// carText is a text of at most two lines centred on cy. A longer one, in another language, gets smaller letters.
func (s *sheet) carText(x, cy, w, size, line float64, text string) {
	rows := wrap(s.carFace(size, text), text, w, 2)
	for range 12 {
		if !slices.ContainsFunc(rows, func(r string) bool { return strings.HasSuffix(r, "…") }) {
			break
		}
		size, line = size*0.95, line*0.95
		rows = wrap(s.carFace(size, text), text, w, 2)
	}
	top := cy - float64(len(rows)-1)*line/2
	for i, t := range rows {
		s.textMid(x, top+float64(i)*line, s.carFace(size, text), t, alignLeft, 0)
	}
}

// carFace is Rubik with letters of size mm, or the reports' own bold font for a text with letters Rubik lacks.
func (s *sheet) carFace(size float64, text string) *canvas.FontFace {
	if f := signFont(); f != nil {
		face := f.Face(size/ptMM, canvas.Black, canvas.FontBold, canvas.FontNormal)
		if !slices.ContainsFunc([]rune(text), func(r rune) bool { return !unicode.IsSpace(r) && face.Font.GlyphIndex(r) == 0 }) {
			return face
		}
	}
	return s.face(size/ptMM, true, canvas.Black)
}

// phoneIcon is a ringing handset on a 24 by 24 grid ("phone in talk", Material Icons, Apache License 2.0).
var phoneIcon = canvas.MustParseSVGPath("M6.62 10.79c1.44 2.83 3.76 5.14 6.59 6.59l2.2-2.2c.27-.27.67-.36 1.02-.24 1.12.37 2.33.57 3.57.57.55 0 1 .45 1 1V20c0 .55-.45 1-1 1-9.39 0-17-7.61-17-17 0-.55.45-1 1-1h3.5c.55 0 1 .45 1 1 0 1.25.2 2.45.57 3.57.11.35.03.74-.25 1.02l-2.2 2.2z" +
	"M19 12h2c0-4.97-4.03-9-9-9v2c3.87 0 7 3.13 7 7z" +
	"M15 12h2c0-2.76-2.24-5-5-5v2c1.66 0 3 1.34 3 3z")

// qr draws a code in a square of side mm, the four empty modules around it that scanners need included. It is one
// path, so no hairlines show between the modules.
func (s *sheet) qr(x, y, side float64, code *qr.Code) {
	m := side / float64(code.Size+8)
	p := &canvas.Path{}
	for row := range code.Size {
		for col := 0; col < code.Size; col++ {
			if !code.Black(col, row) {
				continue
			}
			from := col
			for col+1 < code.Size && code.Black(col+1, row) {
				col++
			}
			x0, x1, y0 := x+float64(from+4)*m, x+float64(col+5)*m, y+float64(row+4)*m
			p.MoveTo(x0, y0)
			p.LineTo(x1, y0)
			p.LineTo(x1, y0+m)
			p.LineTo(x0, y0+m)
			p.Close()
		}
	}
	s.path(p, canvas.Black)
}
