package report

import (
	"bytes"
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// The voting sheet of a general meeting: a form to print, black on white, with room to write by hand.
const (
	vsAnswerW   = 27.0
	vsSignW     = 27.0
	vsQuestionW = contentW - vsAnswerW - vsSignW
	vsPad       = 2.2 // inside a table cell
	vsTop       = 20.0
	vsBottom    = pageH - 13.0
	vsMinRow    = 16.0 // room for a word and a signature
	vsTextPt    = 9.0
	vsLineH     = 4.3
	vsRule      = 0.25
	// vsPreviewDPMM draws a preview page about 1000 pixels wide.
	vsPreviewDPMM = 4.8
)

var colDraft = hex("#c92a2a")

// SheetPDF draws the sheet as an A4 PDF.
func (r *Renderer) SheetPDF(ctx context.Context, v domain.VotingSheet) ([]byte, error) {
	rep := domain.Report{Title: r.tr.T(v.Lang, "meeting.sheet.title", nil, nil), Subtitle: v.Organisation, Community: v.Organisation,
		Lang: v.Lang, Generated: v.Made}
	out := &bytes.Buffer{}
	err := r.run(ctx, out, rep, func(d *doc, buf *bytes.Buffer) error {
		pages, err := d.votingSheet(v)
		if err != nil {
			return err
		}
		return writePDF(buf, pages, rep)
	})
	return out.Bytes(), err
}

// SheetPreview draws the sheet's pages as PNG pictures.
func (r *Renderer) SheetPreview(ctx context.Context, v domain.VotingSheet) ([][]byte, error) {
	var out [][]byte
	err := r.run(ctx, &bytes.Buffer{}, domain.Report{Lang: v.Lang}, func(d *doc, _ *bytes.Buffer) error {
		pages, err := d.votingSheet(v)
		if err != nil {
			return err
		}
		var pics [][]byte
		for _, p := range pages {
			if err := d.check(); err != nil {
				return err
			}
			// A page has no background of its own.
			back := canvas.New(p.w, p.h)
			c := canvas.NewContext(back)
			c.SetFillColor(canvas.White)
			c.DrawPath(0, 0, canvas.Rectangle(p.w, p.h))
			p.c.RenderTo(back)
			b := &bytes.Buffer{}
			if err := encodePNG(b, rasterizer.Draw(back, canvas.DPMM(vsPreviewDPMM), canvas.DefaultColorSpace)); err != nil {
				return err
			}
			pics = append(pics, b.Bytes())
		}
		out = pics
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SheetTexts is the texts on each page of the sheet (for tests).
func (r *Renderer) SheetTexts(ctx context.Context, v domain.VotingSheet) ([][]string, error) {
	var out [][]string
	err := r.run(ctx, &bytes.Buffer{}, domain.Report{Lang: v.Lang}, func(d *doc, _ *bytes.Buffer) error {
		pages, err := d.votingSheet(v)
		for _, p := range pages {
			out = append(out, p.texts)
		}
		return err
	})
	return out, err
}

type sheetFlow struct {
	d     *doc
	v     domain.VotingSheet
	pages []*sheet
	cur   *sheet
	y     float64
}

// electronic says the answers are printed and one e-signature stands for all the signatures by hand.
func (f *sheetFlow) electronic() bool { return f.v.Given != nil }

func (f *sheetFlow) newPage() {
	f.cur = newSheet(f.d.fam, pageW, pageH)
	f.pages = append(f.pages, f.cur)
	f.y = vsTop
}

func (f *sheetFlow) need(h float64) {
	if f.y+h > vsBottom {
		f.newPage()
	}
}

func (d *doc) votingSheet(v domain.VotingSheet) ([]*sheet, error) {
	f := &sheetFlow{d: d, v: v}
	f.newPage()
	f.title()
	f.facts()
	f.intro()
	f.howTo()
	f.tableHead()
	for _, q := range v.Questions {
		if err := d.check(); err != nil {
			return nil, err
		}
		f.question(q)
	}
	f.closing()
	for i, p := range f.pages {
		f.edge(p, i+1)
	}
	return f.pages, d.check()
}

// edge writes the top line of a page: whose sheet it is and which page.
func (f *sheetFlow) edge(s *sheet, n int) {
	d := f.d
	fn := s.face(8.5, false, colInk)
	label := d.t("meeting.sheet.pagePremise", nil)
	if f.v.Voter != nil {
		var ps []string
		for _, p := range f.v.Voter.Premises {
			ps = append(ps, premiseName(p))
		}
		label = d.t("meeting.sheet.pagePremiseOf", map[string]any{"Label": strings.Join(ps, ", ")})
	}
	const y = 11.5
	page := d.t("meeting.sheet.page", map[string]any{"N": n, "Of": len(f.pages)})
	pw := s.text(margin+contentW, y, fn, page, alignRight, 0)
	if f.v.Draft || f.v.Trial {
		mark := d.t("meeting.sheet.draft", nil)
		if f.v.Trial {
			mark = d.t("meeting.sheet.trial", nil)
		}
		fd := s.face(8.5, true, colDraft)
		s.text(pageW/2, y, fd, mark, alignCenter, 0)
		s.text(margin, y, fn, label, alignLeft, contentW/2-fd.TextWidth(mark)/2-4)
	} else {
		s.text(margin, y, fn, label, alignLeft, contentW-pw-6)
	}
	s.hline(margin, y+3, contentW, vsRule, colInk)
}

func premiseName(p domain.SheetPremise) string {
	if p.House != "" {
		return p.House + ", " + p.Label
	}
	return p.Label
}

// day writes "YYYY-MM-DD" as the sheet's language does.
func (f *sheetFlow) day(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "____________"
	}
	if f.v.Lang == "en" {
		return t.Format("2 January 2006")
	}
	return t.Format("02.01.2006")
}

func (f *sheetFlow) centred(pt float64, bold bool, text string) {
	fn := f.cur.face(pt, bold, colInk)
	lh := pt * ptMM * 1.35
	for _, l := range wrap(fn, text, contentW, 0) {
		f.y += lh
		f.cur.text(pageW/2, f.y, fn, l, alignCenter, 0)
	}
}

func (f *sheetFlow) title() {
	d := f.d
	f.centred(13, true, strings.ToUpper(d.t("meeting.sheet.title", nil)))
	f.centred(10, true, d.t("meeting.sheet.subtitle", nil))
	key := "meeting.sheet.of"
	if f.v.HeldOn == "" {
		key = "meeting.sheet.ofNoDate"
	}
	if f.v.Organisation != "" || f.v.HeldOn != "" {
		f.centred(10, true, strings.TrimPrefix(d.t(key, map[string]any{"Organisation": f.v.Organisation, "Date": f.day(f.v.HeldOn)}), ", "))
	}
	f.y += 1
	if f.v.SurveyFrom != "" && f.v.SurveyTo != "" {
		f.centred(8.5, false, d.t("meeting.sheet.survey", map[string]any{"From": f.day(f.v.SurveyFrom), "To": f.day(f.v.SurveyTo)}))
	}
	f.y += 7
	filled := d.t("meeting.sheet.filledOn", nil)
	if f.electronic() {
		filled = d.t("meeting.sheet.answeredOn", map[string]any{"Date": f.day(domain.Day(f.v.Made))})
	}
	f.cur.text(margin+contentW, f.y, f.cur.face(9, false, colInk), filled, alignRight, 0)
	f.y += 2.5
}

// fact writes "Label: value", or a line to write on when the value is "". lines adds whole lines to write on.
func (f *sheetFlow) fact(label, value string, lines int) {
	s := f.cur
	fl, fv := s.face(vsTextPt, false, colInk), s.face(vsTextPt, true, colInk)
	const lh, gap = 6.4, 2.0
	ls := wrap(fl, label+":", contentW, 0)
	f.need(float64(len(ls)+lines) * lh)
	s = f.cur
	for i, l := range ls {
		step := lh
		if i > 0 {
			step = vsLineH
		}
		f.y += step
		s.text(margin, f.y, fl, l, alignLeft, 0)
	}
	x := margin + fl.TextWidth(ls[len(ls)-1]) + gap
	if value != "" {
		rest := margin + contentW - x
		vals := wrap(fv, value, rest, 0)
		if len(vals) > 1 { // too long for the rest of the line: it goes below, whole
			vals, x = wrap(fv, value, contentW, 0), margin
			f.y += vsLineH + 0.6
		}
		for i, l := range vals {
			if i > 0 {
				f.y += vsLineH
			}
			s.text(x, f.y, fv, l, alignLeft, 0)
		}
		return
	}
	if rest := margin + contentW - x; rest > 25 {
		s.hline(x, f.y+0.8, rest, vsRule, colInk)
	} else {
		lines = max(lines, 1)
	}
	for range lines {
		f.y += lh
		s.hline(margin, f.y+0.8, contentW, vsRule, colInk)
	}
}

func (f *sheetFlow) facts() {
	d := f.d
	area := func(v int64) string {
		if v <= 0 {
			return ""
		}
		return domain.FormatAmount(f.v.Lang, "", domain.Amount{V: v, Unit: domain.UnitArea})
	}
	w := f.v.Voter
	if w == nil {
		w = &domain.SheetVoter{Premises: []domain.SheetPremise{{}}}
		for _, n := range f.v.Fields {
			w.Premises[0].Fields = append(w.Premises[0].Fields, domain.MeetingField{Name: n})
		}
	}
	extra := 0
	if f.v.Voter == nil {
		extra = 1 // a long name needs a second line
	}
	f.fact(d.t("meeting.sheet.owner", nil), w.Name, extra)
	for _, p := range w.Premises {
		name, share := "", ""
		if f.v.Voter != nil {
			name, share = premiseName(p), p.Share.String()
		}
		f.fact(d.t("meeting.sheet.premise", nil), name, 0)
		f.pair(d.t("meeting.sheet.area", nil), area(p.Area), d.t("meeting.sheet.share", nil), share)
		for _, x := range p.Fields {
			if x.Value == "" && f.electronic() {
				x.Value = "—"
			}
			f.fact(x.Name, x.Value, 0)
		}
	}
	if f.v.Voter != nil {
		f.fact(d.t("meeting.sheet.weight", nil), area(w.Weight), 0)
	}
	rep := ""
	if w.RepName != "" {
		key := "meeting.sheet.repBy"
		if w.RepTo != "" {
			key = "meeting.sheet.repUntil"
		}
		rep = d.t(key, map[string]any{"Name": w.RepName, "From": f.day(w.RepFrom), "To": f.day(w.RepTo)})
	}
	if rep != "" || !f.electronic() {
		f.fact(d.t("meeting.sheet.rep", nil), rep, 1)
	}
	f.y += 5
}

// pair writes two short facts side by side.
func (f *sheetFlow) pair(l1, v1, l2, v2 string) {
	f.need(6.4)
	f.y += 6.4
	s := f.cur
	fl, fv := s.face(vsTextPt, false, colInk), s.face(vsTextPt, true, colInk)
	const half = contentW / 2
	for i, x := range [2][2]string{{l1, v1}, {l2, v2}} {
		x0 := margin + float64(i)*half
		at := x0 + s.text(x0, f.y, fl, x[0]+":", alignLeft, 0) + 2
		end := x0 + half
		if i == 0 {
			end -= 5
		}
		if x[1] != "" {
			s.text(at, f.y, fv, x[1], alignLeft, end-at)
		} else {
			s.hline(at, f.y+0.8, end-at, vsRule, colInk)
		}
	}
}

func (f *sheetFlow) intro() {
	if len(f.v.Intro) == 0 {
		return
	}
	for _, l := range f.lines(f.v.Intro, contentW) {
		f.need(vsLineH)
		f.y += vsLineH
		l.draw(f.cur, margin, f.y)
	}
	f.y += 4
}

func (f *sheetFlow) howTo() {
	d := f.d
	var words []string
	for _, w := range f.v.Answers.Words() {
		words = append(words, "«"+strings.ToLower(w)+"»")
	}
	list := words[0]
	if n := len(words); n > 1 {
		list = strings.Join(words[:n-1], ", ") + " " + d.t("meeting.sheet.or", nil) + " " + words[n-1]
	}
	fn := f.cur.face(vsTextPt, false, colInk)
	how, title := d.t("meeting.sheet.how", map[string]any{"Words": list}), d.t("meeting.sheet.howTitle", nil)
	if f.electronic() {
		how, title = d.t("meeting.sheet.howSigned", nil), d.t("meeting.sheet.howSignedTitle", nil)
	}
	lines := wrap(fn, how, contentW-8, 0)
	h := float64(len(lines)+1)*vsLineH + 4.5
	f.need(h)
	s := f.cur
	f.box(margin, f.y, contentW, h)
	y := f.y + 1.8 + vsLineH*0.75
	s.text(margin+4, y, s.face(vsTextPt, true, colInk), title, alignLeft, 0)
	for _, l := range lines {
		y += vsLineH
		s.text(margin+4, y, fn, l, alignLeft, 0)
	}
	f.y += h + 3
	f.need(45) // the heading is never left alone at the end of a page
	f.centred(10, true, strings.ToUpper(d.t("meeting.sheet.agenda", nil)))
	f.y += 2.5
}

// box draws a rectangle's outline.
func (f *sheetFlow) box(x, y, w, h float64) {
	s := f.cur
	s.hline(x, y, w, vsRule, colInk)
	s.hline(x, y+h, w, vsRule, colInk)
	for _, vx := range []float64{x, x + w} {
		s.rect(vx-vsRule/2, y-vsRule/2, vsRule, h+vsRule, 0, colInk)
	}
}

// cells draws the outline of a table row's three cells.
func (f *sheetFlow) cells(y, h float64) {
	f.box(margin, y, contentW, h)
	for _, x := range []float64{margin + vsQuestionW, margin + vsQuestionW + vsAnswerW} {
		f.cur.rect(x-vsRule/2, y, vsRule, h, 0, colInk)
	}
}

func (f *sheetFlow) tableHead() {
	s, d := f.cur, f.d
	fn := s.face(8.5, true, colInk)
	const h = 7.5
	s.rect(margin, f.y, contentW, h, 0, colZebra)
	f.cells(f.y, h)
	cy := f.y + h/2
	s.textMid(margin+vsPad, cy, fn, d.t("meeting.sheet.question", nil), alignLeft, vsQuestionW-2*vsPad)
	s.textMid(margin+vsQuestionW+vsAnswerW/2, cy, fn, d.t("meeting.sheet.answer", nil), alignCenter, vsAnswerW-2)
	s.textMid(margin+contentW-vsSignW/2, cy, fn, d.t("meeting.sheet.sign", nil), alignCenter, vsSignW-2)
	f.y += h
}

// question draws a row of the table; a long one goes on over the next pages.
func (f *sheetFlow) question(q domain.SheetQuestion) {
	d := f.d
	const w = vsQuestionW - 2*vsPad
	bold := func(s string) pagemd.Block { return pagemd.Block{Lines: [][]pagemd.Run{{{Text: s, Bold: true}}}} }
	lines := f.lines([]pagemd.Block{bold(strconv.Itoa(q.Number) + ". " + q.Title)}, w)
	keep := len(lines) + 2 // the title stays with the first lines of its text
	if len(q.Resolution) > 0 {
		body := append([]pagemd.Block{bold(d.t("meeting.sheet.resolution", nil))}, q.Resolution...)
		lines = append(lines, f.lines(body, w)...)
	}
	if len(q.Files) > 0 {
		lines = append(lines, f.lines([]pagemd.Block{{Lines: [][]pagemd.Run{{{Text: d.t("meeting.sheet.files",
			map[string]any{"Files": strings.Join(q.Files, ", ")})}}}}}, w)...)
	}
	if q.Withdrawn {
		lines = append(lines, f.lines([]pagemd.Block{bold(d.t("meeting.sheet.withdrawn", nil))}, w)...)
	}
	first := true
	for len(lines) > 0 {
		least := min(keep, len(lines))
		if !first {
			least = 1
		}
		if f.y+math.Max(float64(least)*vsLineH+2*vsPad, vsMinRow) > vsBottom {
			f.newPage()
			f.tableHead()
		}
		fit := max(1, int((vsBottom-f.y-2*vsPad)/vsLineH))
		n := min(fit, len(lines))
		if len(lines)-n == 1 && n > 2 {
			n-- // never one line alone on the next page
		}
		h := float64(n)*vsLineH + 2*vsPad
		if first && (n == len(lines) || !q.Withdrawn) {
			h = math.Max(h, vsMinRow)
		}
		y := f.y + vsPad - 1
		for _, l := range lines[:n] {
			y += vsLineH
			l.draw(f.cur, margin+vsPad, y)
		}
		f.cells(f.y, h)
		if q.Withdrawn || !first {
			// Nothing is written here: a dash, so nobody looks for a missing answer.
			fd := f.cur.face(10, false, colInk)
			for _, x := range []float64{margin + vsQuestionW + vsAnswerW/2, margin + contentW - vsSignW/2} {
				f.cur.textMid(x, f.y+h/2, fd, "—", alignCenter, 0)
			}
		} else if f.electronic() {
			f.inCell(margin+vsQuestionW+vsAnswerW/2, h, vsAnswerW, f.cur.face(10, true, colInk), f.v.Given[q.Number])
			f.inCell(margin+contentW-vsSignW/2, h, vsSignW, f.cur.face(7.5, false, colInk), d.t("meeting.sheet.eSigned", nil))
		}
		f.y += h
		lines, first = lines[n:], false
	}
}

// inCell writes a text in the middle of a cell h high and w wide, around x.
func (f *sheetFlow) inCell(x, h, w float64, fn *canvas.FontFace, text string) {
	lines := wrap(fn, text, w-3, 0)
	y := f.y + h/2 - float64(len(lines)-1)*vsLineH/2
	for _, l := range lines {
		f.cur.textMid(x, y, fn, l, alignCenter, 0)
		y += vsLineH
	}
}

func (f *sheetFlow) closing() {
	d := f.d
	f.need(24)
	f.y += 9
	s := f.cur
	fl, fv := s.face(vsTextPt, false, colInk), s.face(vsTextPt, true, colInk)
	x := margin + s.text(margin, f.y, fl, d.t("meeting.sheet.surveyor", nil)+":", alignLeft, 0) + 2
	if f.v.Surveyor != "" {
		s.text(x, f.y, fv, f.v.Surveyor, alignLeft, margin+contentW-x)
	} else {
		s.hline(x, f.y+0.8, margin+contentW-x, vsRule, colInk)
	}
	if f.electronic() {
		return
	}
	f.y -= 6.4 - 10
	f.pair(d.t("meeting.sheet.signature", nil), "", d.t("meeting.sheet.date", nil), "")
}

// ---- text with bold runs ----

type richWord struct {
	text  string
	bold  bool
	space bool // a space stands before it
}

type richLine struct {
	marker string
	indent float64
	words  []richWord
}

func (l richLine) draw(s *sheet, x, y float64) {
	fr, fb := s.face(vsTextPt, false, colInk), s.face(vsTextPt, true, colInk)
	if l.marker != "" {
		s.text(x+l.indent-5, y, fr, l.marker, alignLeft, 0)
	}
	x += l.indent
	for i := 0; i < len(l.words); { // neighbours of one weight are drawn together
		j, str := i, ""
		for ; j < len(l.words) && l.words[j].bold == l.words[i].bold; j++ {
			if l.words[j].space && j > 0 {
				str += " "
			}
			str += l.words[j].text
		}
		face := fr
		if l.words[i].bold {
			face = fb
		}
		if strings.HasPrefix(str, " ") {
			x += face.TextWidth(" ")
			str = str[1:]
		}
		x += s.text(x, y, face, str, alignLeft, 0)
		i = j
	}
}

// lines breaks blocks into lines at most w wide.
func (f *sheetFlow) lines(bs []pagemd.Block, w float64) []richLine {
	fr, fb := f.cur.face(vsTextPt, false, colInk), f.cur.face(vsTextPt, true, colInk)
	width := func(x richWord) float64 {
		face := fr
		if x.bold {
			face = fb
		}
		n := face.TextWidth(x.text)
		if x.space {
			n += face.TextWidth(" ")
		}
		return n
	}
	var out []richLine
	for _, b := range bs {
		indent := float64(b.Level) * 5
		marker := b.Marker
		for _, src := range b.Lines {
			cur, used := richLine{indent: indent, marker: marker}, 0.0
			marker = ""
			for _, word := range richWords(src) {
				for {
					need := width(word)
					if used+need <= w-indent {
						break
					}
					if len(cur.words) > 0 {
						out = append(out, cur)
						cur, used = richLine{indent: indent}, 0
						word.space = false
						continue
					}
					// A word wider than the line is cut where the line ends.
					r := []rune(word.text)
					n := len(r) - 1
					for n > 1 && width(richWord{text: string(r[:n]), bold: word.bold}) > w-indent {
						n--
					}
					if n < 1 {
						break
					}
					cur.words = append(cur.words, richWord{text: string(r[:n]), bold: word.bold})
					out = append(out, cur)
					cur, used = richLine{indent: indent}, 0
					word = richWord{text: string(r[n:]), bold: word.bold}
				}
				used += width(word)
				cur.words = append(cur.words, word)
			}
			out = append(out, cur)
		}
	}
	return out
}

// richWords splits runs into words, keeping which of them stand right against the one before ("**15**,00").
func richWords(rs []pagemd.Run) []richWord {
	var out []richWord
	space := false
	for _, r := range rs {
		for i, part := range strings.Split(strings.Map(func(c rune) rune {
			if c == '\t' || c == '\n' {
				return ' '
			}
			return c
		}, r.Text), " ") {
			if i > 0 {
				space = true
			}
			if part == "" {
				continue
			}
			out = append(out, richWord{text: part, bold: r.Bold, space: space && len(out) > 0})
			space = false
		}
	}
	return out
}
