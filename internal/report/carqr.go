package report

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/tdewolff/canvas"
	"rsc.io/qr"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Sizes of the printed layouts, mm.
const (
	carCardW, carCardH       = 180.0, 100.0
	carStickerW, carStickerH = 85.0, 48.0
	carStickerGap            = 5.0
	carSheetRows             = 5
)

// CarQR draws a car's QR code as an A4 page to print: a card for under the windshield, one sticker or a page of
// them. A thin line shows where to cut. Nothing on it names the car, its owner or the community.
func (r *Renderer) CarQR(ctx context.Context, w io.Writer, p domain.CarQRPrint) error {
	code, err := qr.Encode(p.Link, qr.Q)
	if err != nil {
		return fmt.Errorf("report: car qr: %w", err)
	}
	rep := domain.Report{Lang: p.Lang}
	return r.run(ctx, w, rep, func(d *doc, buf *bytes.Buffer) error {
		d.rep.Title = d.t("report.carqr.title", nil)
		s := newSheet(d.fam, pageW, pageH)
		switch p.Layout {
		case domain.CarQRCard:
			d.carCard(s, (pageW-carCardW)/2, 20, code)
		case domain.CarQRSticker:
			d.carSticker(s, (pageW-carStickerW)/2, 20, code)
		case domain.CarQRSheet:
			left := (pageW - 2*carStickerW - carStickerGap) / 2
			top := (pageH - carSheetRows*carStickerH - (carSheetRows-1)*carStickerGap) / 2
			for i := range 2 * carSheetRows {
				d.carSticker(s, left+float64(i%2)*(carStickerW+carStickerGap), top+float64(i/2)*(carStickerH+carStickerGap), code)
			}
		default:
			return fmt.Errorf("report: car qr: unknown layout %q", p.Layout)
		}
		return writePDF(buf, []*sheet{s}, d.rep)
	})
}

// cutBox is a white box with a thin line around it to cut along.
func (s *sheet) cutBox(x, y, w, h, r float64) {
	const line = 0.2
	s.rect(x, y, w, h, r, colFaint)
	s.rect(x+line, y+line, w-2*line, h-2*line, r-line, colWhite)
}

// carCard: the question and what to do on the left, the code on the right.
func (d *doc) carCard(s *sheet, x, y float64, code *qr.Code) {
	s.cutBox(x, y, carCardW, carCardH, 5)
	const pad, side = 9.0, 82.0
	s.qr(x+carCardW-pad-side, y+(carCardH-side)/2, side, code)
	d.carText(s, x+pad, y+carCardH/2, carCardW-2*pad-side-4, 30, 15)
}

// carSticker: the same, small.
func (d *doc) carSticker(s *sheet, x, y float64, code *qr.Code) {
	s.cutBox(x, y, carStickerW, carStickerH, 3)
	const pad, side = 3.0, 42.0
	s.qr(x+carStickerW-pad-side, y+(carStickerH-side)/2, side, code)
	d.carText(s, x+pad+1, y+carStickerH/2, carStickerW-2*pad-side-2, 13, 7.5)
}

// carText is the question in bold and the instruction under it, as one block centred on cy.
func (d *doc) carText(s *sheet, x, cy, w, big, small float64) {
	fb, f := s.face(big, true, colInk), s.face(small, false, colInk)
	head := wrap(fb, d.t("report.carqr.head", nil), w, 3)
	body := wrap(f, d.t("report.carqr.body", nil), w, 5)
	lb, l := big*ptMM*1.15, small*ptMM*1.35
	gap := l * 0.6
	top := cy - (float64(len(head))*lb+gap+float64(len(body))*l)/2
	for i, t := range head {
		s.textMid(x, top+(float64(i)+0.5)*lb, fb, t, alignLeft, 0)
	}
	top += float64(len(head))*lb + gap
	for i, t := range body {
		s.textMid(x, top+(float64(i)+0.5)*l, f, t, alignLeft, 0)
	}
}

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
