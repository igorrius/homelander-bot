package report

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/pdf"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// pdfcpu keeps no configuration directory on a server.
func init() { model.ConfigPath = "disable" }

// VerifyURL is where anyone can check a signature file without Homelander: the Central Certification Authority's
// service.
const VerifyURL = "czo.gov.ua/verify"

// Stamp colours: the seal blue and the "valid" green.
var (
	colSeal   = hex("#1c5fb8")
	colSealBg = hex("#f3f8ff")
	colValid  = hex("#0b8a5e")
	colValidB = hex("#e6fcf5")
)

const (
	footStrip = 9.0 // the line on every page of the document, mm
	ptPerMM   = 72 / 25.4
)

// SignedCopy draws the document's copy with stamps: every page of the PDF gets a line about its signatures at the
// bottom, and the verification sheet with one stamp per valid signature follows the last page. The document's own
// pages are not changed otherwise. If a page line cannot be put on this PDF, the copy is the PDF and the sheet.
func (r *Renderer) SignedCopy(ctx context.Context, w io.Writer, original []byte, c domain.SignedCopy) error {
	rep := domain.Report{Title: c.Title, Community: c.Community, Lang: c.Lang, Location: c.Location, Generated: c.Made}
	return r.run(ctx, w, rep, func(d *doc, buf *bytes.Buffer) error {
		conf := model.NewDefaultConfiguration()
		conf.ValidationMode = model.ValidationRelaxed
		dims, err := api.PageDims(d.ctx, bytes.NewReader(original), conf)
		if err != nil {
			return fmt.Errorf("report: read the document: %w", err)
		}
		d.noLevel = true
		d.pageOffset, d.pageTotal = len(dims), len(dims)
		sheet := &bytes.Buffer{}
		pages := d.verificationSheet(c)
		if err := writePDF(sheet, pages, rep); err != nil {
			return err
		}
		stamped := &bytes.Buffer{}
		strips := &bytes.Buffer{}
		if err := d.pageStrips(strips, c, dims, len(pages)); err != nil {
			return err
		}
		wm, err := api.PDFMultiWatermarkForReadSeeker(d.ctx, bytes.NewReader(strips.Bytes()), 1, 1,
			"pos:bl, off:0 0, scale:1 abs, rot:0, op:1", true, false, types.POINTS)
		if err == nil {
			err = api.AddWatermarks(d.ctx, bytes.NewReader(original), stamped, nil, wm, conf)
		}
		base := stamped.Bytes()
		if err != nil {
			base = original // the sheet still says everything
		}
		return api.MergeRaw(d.ctx, []io.ReadSeeker{bytes.NewReader(base), bytes.NewReader(sheet.Bytes())}, buf, false, conf)
	})
}

// pageStrips draws the line of each page as a PDF page as wide as it.
func (d *doc) pageStrips(w io.Writer, c domain.SignedCopy, dims []types.Dim, sheetPages int) error {
	if len(dims) == 0 {
		return errors.New("report: the document has no pages")
	}
	total := len(dims) + sheetPages
	var out *pdf.PDF
	for i, dim := range dims {
		pw := dim.Width / ptPerMM
		if dim.Width <= 0 {
			pw = pageW
		}
		s := newSheet(d.fam, pw, footStrip)
		d.pageStrip(s, c, i+1, total)
		if out == nil {
			opts := pdf.DefaultOptions
			out = pdf.New(w, s.w, s.h, &opts)
		} else {
			out.NewPage(s.w, s.h)
		}
		s.c.RenderTo(out)
	}
	return out.Close()
}

// pageStrip: "✓ Signed with a qualified signature · 2 of 2 · Document No. 12 · see the sheet" on the left, the hash
// and the page number on the right, on a light band so it reads over the page.
func (d *doc) pageStrip(s *sheet, c domain.SignedCopy, n, of int) {
	x := math.Min(10, s.w*0.05)
	w := s.w - 2*x
	s.rect(x, 1.2, w, footStrip-2.4, 1.6, color4{colWhite, 0.92}.rgba())
	s.rect(x, 1.2, 0.8, footStrip-2.4, 0, colSeal)
	cy := footStrip / 2
	d.checkMark(s, x+2.2, cy-1.6, 3.2, colSeal)
	f := s.face(6.5, false, colMuted)
	fb := s.face(6.5, true, colSeal)
	right := d.t("report.signcopy.strip.page", map[string]any{"Hash": shortHash(c.SHA256), "N": n, "Of": of})
	rw := s.textMid(x+w-2, cy, f, right, alignRight, 0)
	signed := "report.signcopy.strip.signed"
	if slices.ContainsFunc(c.Stamps, func(st domain.SignStamp) bool { return !st.QSCD }) {
		signed = "report.signcopy.strip.signedAny" // not all are qualified signatures
	}
	used := s.textMid(x+6.4, cy, fb, d.t(signed, map[string]any{"N": len(c.Stamps), "Of": c.Signers}),
		alignLeft, 0)
	rest := "  ·  " + d.t("report.signcopy.strip.doc", map[string]any{"ID": c.DocID})
	s.textMid(x+6.4+used, cy, f, rest, alignLeft, w-6.4-used-rw-6)
}

// checkMark draws a filled circle with a tick, size mm wide, top left at (x, y).
func (d *doc) checkMark(s *sheet, x, y, size float64, col colorRGBA) {
	circle := canvas.Circle(size/2).Translate(x+size/2, y+size/2)
	s.path(circle, col)
	k := size / 10
	tick := &canvas.Path{}
	tick.MoveTo(x+2.6*k, y+5.2*k)
	tick.LineTo(x+4.3*k, y+6.9*k)
	tick.LineTo(x+7.4*k, y+3.4*k)
	stroked := tick.Stroke(1.1*k, canvas.RoundCap, canvas.RoundJoin, 0.01)
	s.path(stroked, colWhite)
}

func shortHash(h string) string {
	if len(h) <= 16 {
		return h
	}
	return h[:8] + "…" + h[len(h)-8:]
}

// ---- the verification sheet ----

const (
	stampW   = (contentW - 6) / 2
	stampH   = 58.0
	stampGap = 6.0
)

// verificationSheet lays out the sheet: what was signed, then the stamps two in a row, then how to check.
func (d *doc) verificationSheet(c domain.SignedCopy) []*sheet {
	d.rep.Title = d.t("report.signcopy.title", nil)
	d.rep.Subtitle = c.Title
	var pages []*sheet
	newPage := func() (*sheet, float64) {
		s := newSheet(d.fam, pageW, pageH)
		var y float64
		if len(pages) == 0 {
			y = d.header(s, margin, 12, contentW, true)
		} else {
			y = d.smallHeader(s)
		}
		pages = append(pages, s)
		return s, y
	}
	s, y := newPage()
	y = d.documentFacts(s, y, c)
	if len(c.Stamps) == 0 {
		s.text(margin, y+6, s.face(10, false, colMuted), d.t("report.signcopy.none", nil), alignLeft, contentW)
		y += 12
	}
	for i := 0; i < len(c.Stamps); i += 2 {
		if y+stampH > contentEnd-22 && i > 0 {
			s, y = newPage()
		}
		for j := i; j < min(i+2, len(c.Stamps)); j++ {
			d.stamp(s, margin+float64(j-i)*(stampW+6), y, c.Stamps[j], j+1)
		}
		y += stampH + stampGap
	}
	d.howToCheck(s, c)
	for i, p := range pages {
		d.footer(p, margin, footerRule, contentW, d.pageOffset+i+1, d.pageTotal+len(pages))
	}
	return pages
}

// documentFacts: the document's number, state, dates, count and hash in a light box.
func (d *doc) documentFacts(s *sheet, y float64, c domain.SignedCopy) float64 {
	type fact struct{ label, value string }
	state := d.t("report.signcopy.state."+c.State, nil)
	facts := []fact{
		{d.t("report.signcopy.fact.doc", nil), "№ " + strconv.FormatInt(c.DocID, 10)},
		{d.t("report.signcopy.fact.state", nil), state},
		{d.t("report.signcopy.fact.signed", nil), d.t("report.signcopy.count", map[string]any{"N": len(c.Stamps), "Of": c.Signers})},
		{d.t("report.signcopy.fact.created", nil), d.stampTime(&c.CreatedAt)},
	}
	if c.CompletedAt != nil {
		facts = append(facts, fact{d.t("report.signcopy.fact.completed", nil), d.stampTime(c.CompletedAt)})
	}
	rows := (len(facts) + 1) / 2
	h := float64(rows)*9 + 15
	s.rect(margin, y, contentW, h, 2, colZebra)
	fl := s.face(7, false, colFaint)
	fv := s.face(9, true, colInk)
	colW := contentW / 2
	for i, f := range facts {
		x := margin + 5 + float64(i%2)*colW
		ry := y + 5 + float64(i/2)*9
		s.text(x, ry+2.4, fl, f.label, alignLeft, colW-8)
		s.text(x, ry+6.6, fv, f.value, alignLeft, colW-8)
	}
	hy := y + 5 + float64(rows)*9
	s.text(margin+5, hy+2.4, fl, "SHA-256", alignLeft, 0)
	s.text(margin+5, hy+6.4, s.face(7.4, false, colInk), c.SHA256, alignLeft, contentW-10)
	return y + h + 8
}

// stamp draws one signature as a seal-like card: the person, their tax number, the provider, the certificate, when
// it was signed (by the qualified time-stamp) and that the check passed.
func (d *doc) stamp(s *sheet, x, y float64, st domain.SignStamp, n int) {
	s.rect(x, y, stampW, stampH, 3, colSeal)
	s.rect(x+0.6, y+0.6, stampW-1.2, stampH-1.2, 2.5, colSealBg)
	s.rect(x+2, y+2, stampW-4, stampH-4, 2, colWhite)
	s.rect(x+2, y+2, stampW-4, 0.35, 0, colSeal)
	ix, iw := x+6, stampW-12
	// The band: "QUALIFIED ELECTRONIC SIGNATURE" (or an advanced one: its key is not on a secure device) and the number.
	kind := "report.signcopy.stamp.kind"
	if !st.QSCD {
		kind = "report.signcopy.stamp.kindAdvanced"
	}
	fh := s.face(6.4, true, colSeal)
	s.text(ix, y+8, fh, strings.ToUpper(d.t(kind, nil)), alignLeft, iw-10)
	s.text(ix+iw, y+8, fh, "#"+strconv.Itoa(n), alignRight, 0)
	name := st.CertName
	if name == "" {
		name = st.Signer
	}
	fn := s.face(11, true, colInk)
	lines := wrap(fn, name, iw-8, 2)
	ny := y + 14.5
	d.checkMark(s, ix, ny-3.6, 4.4, colValid)
	for i, l := range lines {
		s.text(ix+6, ny+float64(i)*4.6, fn, l, alignLeft, 0)
	}
	ry := ny + float64(len(lines)-1)*4.6 + 6
	fl := s.face(6.6, false, colFaint)
	fv := s.face(7.6, false, colInk)
	fs := s.face(6.1, false, colInk)
	row := func(label, value string) {
		if value == "" {
			return
		}
		f := fv
		if fv.TextWidth(value) > iw-21 {
			f = fs // a long certificate number
		}
		s.text(ix, ry, fl, label, alignLeft, 20)
		s.text(ix+21, ry, f, value, alignLeft, iw-21)
		ry += 4.6
	}
	row(d.t("report.signcopy.stamp.taxId", nil), st.TaxID)
	row(d.t("report.signcopy.stamp.issuer", nil), st.CertIssuer)
	row(d.t("report.signcopy.stamp.serial", nil), st.CertSerial)
	row(d.t("report.signcopy.stamp.time", nil), d.stampTime(st.SigningTime))
	format := st.Format
	if st.PAdES {
		format += " · PAdES"
	}
	if st.QSCD {
		format += " · " + d.t("report.signcopy.stamp.qscd", nil)
	}
	row(d.t("report.signcopy.stamp.format", nil), format)
	if st.Signer != "" && st.Signer != name {
		row(d.t("report.signcopy.stamp.person", nil), st.Signer)
	}
	// The result: a green "valid" badge and when it was checked.
	by := y + stampH - 9.5
	fb := s.face(6.8, true, colValid)
	label := d.t("report.signcopy.stamp.valid", nil)
	bw := fb.TextWidth(label) + 5
	s.rect(ix, by, bw, 5, 1.4, colValidB)
	s.textMid(ix+bw/2, by+2.5, fb, label, alignCenter, 0)
	s.textMid(ix+bw+2.5, by+2.5, s.face(6.4, false, colFaint),
		d.t("report.signcopy.stamp.checked", map[string]any{"Time": d.shortTime(st.CheckedAt)}), alignLeft, iw-bw-2.5)
}

// howToCheck closes the sheet: what the copy is and how to check the originals without Homelander.
func (d *doc) howToCheck(s *sheet, c domain.SignedCopy) {
	f := s.face(7.4, false, colMuted)
	lines := wrap(f, d.t("report.signcopy.note", map[string]any{"URL": VerifyURL, "Made": d.stampTime(&c.Made)}), contentW-10, 4)
	h := float64(len(lines))*3.6 + 6
	y := footerRule - 4 - h
	s.rect(margin, y, contentW, h, 2, colSealBg)
	s.rect(margin, y, 0.8, h, 0, colSeal)
	for i, l := range lines {
		s.text(margin+5, y+5.4+float64(i)*3.6, f, l, alignLeft, 0)
	}
}

// stampTime writes a time in the community's zone with seconds, as a stamp shows it.
func (d *doc) stampTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	loc := d.rep.Location
	if loc == nil {
		loc = time.UTC
	}
	x := t.In(loc)
	zone := x.Format("-07:00")
	if d.rep.Lang == "en" {
		return x.Format("2 Jan 2006, 15:04:05") + " (UTC" + zone + ")"
	}
	return x.Format("02.01.2006, 15:04:05") + " (UTC" + zone + ")"
}

// shortTime writes a time in the community's zone to the minute.
func (d *doc) shortTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	loc := d.rep.Location
	if loc == nil {
		loc = time.UTC
	}
	if d.rep.Lang == "en" {
		return t.In(loc).Format("2 Jan 2006, 15:04")
	}
	return t.In(loc).Format("02.01.2006, 15:04")
}
