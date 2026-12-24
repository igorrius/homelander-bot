package report

import (
	"bytes"
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/tdewolff/canvas"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// The protocol of a general meeting and the list of who voted how: plain documents, black on white, like the voting
// sheet, whose drawing they share.

// ProtocolPDF draws the protocol, or with Votes the list, as an A4 PDF.
func (r *Renderer) ProtocolPDF(ctx context.Context, p domain.ProtocolDoc) ([]byte, error) {
	title := "meeting.protocol.title"
	if p.Votes != nil {
		title = "meeting.protocol.votes.title"
	}
	rep := domain.Report{Title: r.tr.T(p.Lang, title, nil, nil), Subtitle: p.Organisation, Community: p.Organisation, Lang: p.Lang, Generated: p.Made}
	out := &bytes.Buffer{}
	err := r.run(ctx, out, rep, func(d *doc, buf *bytes.Buffer) error {
		pages, err := d.protocol(p)
		if err != nil {
			return err
		}
		return writePDF(buf, pages, rep)
	})
	return out.Bytes(), err
}

// ProtocolTexts is the texts on each page (for tests).
func (r *Renderer) ProtocolTexts(ctx context.Context, p domain.ProtocolDoc) ([][]string, error) {
	var out [][]string
	err := r.run(ctx, &bytes.Buffer{}, domain.Report{Lang: p.Lang}, func(d *doc, _ *bytes.Buffer) error {
		pages, err := d.protocol(p)
		for _, s := range pages {
			out = append(out, s.texts)
		}
		return err
	})
	return out, err
}

type protocolFlow struct {
	sheetFlow
	p domain.ProtocolDoc
}

func (f *protocolFlow) t(key string, data map[string]any) string {
	return f.d.t("meeting.protocol."+key, data)
}

func (d *doc) protocol(p domain.ProtocolDoc) ([]*sheet, error) {
	f := &protocolFlow{sheetFlow: sheetFlow{d: d, v: domain.VotingSheet{Lang: p.Lang}}, p: p}
	f.newPage()
	if p.Votes != nil {
		if err := f.votes(); err != nil {
			return nil, err
		}
	} else {
		f.head()
		f.general()
		f.agenda()
		for _, q := range p.Questions {
			if err := d.check(); err != nil {
				return nil, err
			}
			f.decided(q)
		}
		f.attached()
		f.signatures()
	}
	for i, s := range f.pages {
		f.pageEdge(s, i+1)
	}
	return f.pages, d.check()
}

func (f *protocolFlow) pageEdge(s *sheet, n int) {
	const y = 11.5
	fn := s.face(8.5, false, colInk)
	label := f.t("title", nil)
	if f.p.Number != "" {
		label += " № " + f.p.Number
	}
	if f.p.Organisation != "" {
		label += ", " + f.p.Organisation
	}
	pw := s.text(margin+contentW, y, fn, f.d.t("meeting.sheet.page", map[string]any{"N": n, "Of": len(f.pages)}), alignRight, 0)
	end := contentW - pw - 6
	if f.p.Draft || f.p.Trial {
		mark := f.t("draft", nil)
		if f.p.Trial {
			mark = f.d.t("meeting.sheet.trial", nil)
		}
		fd := s.face(8.5, true, colDraft)
		s.text(pageW/2, y, fd, mark, alignCenter, 0)
		end = contentW/2 - fd.TextWidth(mark)/2 - 4
	}
	s.text(margin, y, fn, label, alignLeft, end)
	s.hline(margin, y+3, contentW, vsRule, colInk)
}

func (f *protocolFlow) head() {
	title := strings.ToUpper(f.t("title", nil))
	if f.p.Number != "" {
		title += " № " + f.p.Number
	}
	f.centred(13, true, title)
	f.centred(10, true, f.t("of", nil))
	if f.p.Organisation != "" {
		f.centred(10, true, f.p.Organisation)
	}
	f.y += 8
	s, fn := f.cur, f.cur.face(vsTextPt, false, colInk)
	date := f.day(f.p.Date)
	if f.p.Date == "" {
		date = f.t("dateLine", nil)
	}
	dw := s.text(margin+contentW, f.y, fn, date, alignRight, 0)
	s.text(margin, f.y, fn, f.p.Place, alignLeft, contentW-dw-8)
	f.y += 3
}

// heading starts a part of the protocol, never at the very end of a page.
func (f *protocolFlow) heading(key string) {
	f.need(26)
	f.y += 9
	f.cur.text(margin, f.y, f.cur.face(10.5, true, colInk), f.t("part."+key, nil), alignLeft, contentW)
	f.y += 1.5
}

func (f *protocolFlow) text(bs []pagemd.Block, x, w float64) {
	for _, l := range f.lines(bs, w) {
		f.need(vsLineH)
		f.y += vsLineH
		l.draw(f.cur, x, f.y)
	}
}

func plain(s string, bold bool) []pagemd.Block {
	return []pagemd.Block{{Lines: [][]pagemd.Run{{{Text: s, Bold: bold}}}}}
}

func (f *protocolFlow) general() {
	f.heading("general")
	if f.p.HeldOn != "" {
		held := f.day(f.p.HeldOn)
		if f.p.HeldAt != "" {
			held += ", " + f.p.HeldAt
		}
		f.fact(f.t("fact.held", nil), held, 0)
	}
	if f.p.SurveyFrom != "" && f.p.SurveyTo != "" {
		f.fact(f.t("fact.survey", nil), f.t("days", map[string]any{"From": f.day(f.p.SurveyFrom), "To": f.day(f.p.SurveyTo)}), 0)
	}
	for _, x := range f.p.Facts {
		f.fact(x.Name, x.Value, 0)
	}
	f.fact(f.t("chair", nil), f.p.Chair, 0)
	f.fact(f.t("secretary", nil), f.p.Secretary, 0)
}

func (f *protocolFlow) agenda() {
	f.heading("agenda")
	for _, q := range f.p.Questions {
		f.y += 1
		f.text(plain(strconv.Itoa(q.Number)+". "+q.Title, false), margin, contentW)
	}
	if len(f.p.CourseText) > 0 {
		f.heading("course")
		f.y += 1
		f.text(f.p.CourseText, margin, contentW)
	}
	f.heading("questions")
}

// decided writes one question: the decision proposed, the count and what came of it.
func (f *protocolFlow) decided(q domain.ProtocolQuestion) {
	title := plain(strconv.Itoa(q.Number)+". "+q.Title, true)
	f.need(float64(len(f.lines(title, contentW))+3)*vsLineH + 4)
	f.y += 4
	f.text(title, margin, contentW)
	if len(q.Resolution) > 0 {
		f.y += 1
		f.text(append(plain(f.d.t("meeting.sheet.resolution", nil), true), q.Resolution...), margin, contentW)
	}
	f.y += 2.5
	const row = 6.2
	rule := f.lines(plain(q.Rule, false), contentW)
	if q.Withdrawn {
		rule = nil
	}
	// The count, its rule and the verdict stay together.
	f.need(float64(len(q.Rows)+1)*row + float64(len(rule)+1)*vsLineH + 5)
	if len(q.Rows) > 0 {
		words := f.p.Answers.Words()
		const first = 48.0
		w := (contentW - first) / float64(len(words))
		h := float64(len(q.Rows)+1) * row
		s, top := f.cur, f.y
		s.rect(margin, top, contentW, row, 0, colZebra)
		fb := s.face(8.5, true, colInk)
		for i, x := range words {
			s.textMid(margin+first+w*(float64(i)+0.5), top+row/2, fb, x, alignCenter, w-2)
		}
		for i, r := range q.Rows {
			y := top + float64(i+1)*row
			fn := s.face(8.5, r.Total, colInk)
			s.textMid(margin+vsPad, y+row/2, fn, r.Name, alignLeft, first-2*vsPad)
			for j, c := range r.Cells {
				s.textMid(margin+first+w*(float64(j)+0.5), y+row/2, fn, c, alignCenter, w-2)
			}
			s.hline(margin, y, contentW, vsRule, colInk)
		}
		f.box(margin, top, contentW, h)
		for i := range words {
			s.rect(margin+first+w*float64(i)-vsRule/2, top, vsRule, h, 0, colInk)
		}
		f.y += h + 1
	}
	for _, l := range rule {
		f.y += vsLineH
		l.draw(f.cur, margin, f.y)
	}
	f.y += 0.6
	f.text(plain(q.Verdict, true), margin, contentW)
	f.y += 1.5
}

func (f *protocolFlow) attached() {
	if len(f.p.Attached) == 0 {
		return
	}
	f.heading("attached")
	for i, x := range f.p.Attached {
		f.y += 1
		f.text(plain(strconv.Itoa(i+1)+". "+x, false), margin, contentW)
	}
}

// signatures ends the document with lines to sign on, all on one page.
func (f *protocolFlow) signatures() {
	who := [][2]string{{f.t("chair", nil), f.p.Chair}, {f.t("secretary", nil), f.p.Secretary}}
	if f.p.SurveyFrom != "" || f.p.Surveyor != "" {
		who = append(who, [2]string{f.d.t("meeting.sheet.surveyor", nil), f.p.Surveyor})
	}
	const step = 13.0
	f.need(float64(len(who))*step + 6)
	f.y += 5
	s := f.cur
	fl, fv := s.face(vsTextPt, false, colInk), s.face(vsTextPt, true, colInk)
	const signX, signW, nameX = margin + 50.0, 48.0, margin + 102.0
	for _, x := range who {
		f.y += step - 3
		s.text(margin, f.y, fl, x[0], alignLeft, signX-margin-2)
		s.hline(signX, f.y+0.8, signW, vsRule, colInk)
		if x[1] != "" {
			ls := wrap(fv, x[1], margin+contentW-nameX, 2)
			for i, l := range ls {
				s.text(nameX, f.y+float64(i)*vsLineH, fv, l, alignLeft, 0)
			}
		} else {
			s.hline(nameX, f.y+0.8, margin+contentW-nameX, vsRule, colInk)
		}
		s.text(signX+signW/2, f.y+4, s.face(6.5, false, colMuted), f.t("signHere", nil), alignCenter, 0)
		f.y += 3
	}
}

// ---- who voted how ----

const (
	pvNumW     = 9.0
	pvPremiseW = 27.0
	pvAreaW    = 21.0
	pvHowW     = 28.0
	pvAnswerW  = 6.6
	pvMax      = 8 // questions side by side; more go on in the next table
)

// votes draws the list as a table of the premises by the questions, a table for each pvMax questions.
func (f *protocolFlow) votes() error {
	f.centred(13, true, strings.ToUpper(f.t("votes.title", nil)))
	f.centred(10, true, f.p.Title)
	if f.p.Organisation != "" {
		f.centred(10, true, f.p.Organisation)
	}
	f.y += 3
	marks := map[string]string{domain.AnswerFor: "+", domain.AnswerAgainst: "−", domain.AnswerAbstain: "○"}
	legend := []string{"+ " + f.p.Answers.For, "− " + f.p.Answers.Against}
	if f.p.Answers.Abstain != "" {
		legend = append(legend, "○ "+f.p.Answers.Abstain)
	}
	f.text(plain(f.t("votes.legend", map[string]any{"Marks": strings.Join(legend, ", ")}), false), margin, contentW)
	var asked []domain.ProtocolQuestion
	for _, q := range f.p.Questions {
		if !q.Withdrawn {
			asked = append(asked, q)
		}
	}
	for from := 0; from < len(asked); from += pvMax {
		qs := asked[from:min(from+pvMax, len(asked))]
		f.y += 5
		if err := f.voteTable(qs, marks); err != nil {
			return err
		}
	}
	f.signatures()
	return nil
}

func (f *protocolFlow) voteTable(qs []domain.ProtocolQuestion, marks map[string]string) error {
	voterW := contentW - pvNumW - pvPremiseW - pvAreaW - pvHowW - pvAnswerW*float64(len(qs))
	widths := []float64{pvNumW, pvPremiseW, pvAreaW, voterW, pvHowW}
	for range qs {
		widths = append(widths, pvAnswerW)
	}
	const pad, lh, pt = 1.2, 3.5, 7.4
	frame := func(h float64) {
		f.box(margin, f.y, contentW, h)
		x := margin
		for _, w := range widths[:len(widths)-1] {
			x += w
			f.cur.rect(x-vsRule/2, f.y, vsRule, h, 0, colInk)
		}
	}
	head := func() {
		const h = 7.5
		fb := f.cur.face(pt, true, colInk)
		f.cur.rect(margin, f.y, contentW, h, 0, colZebra)
		x := margin
		names := []string{"№", f.t("votes.premise", nil), f.t("votes.area", nil), f.t("votes.voter", nil), f.t("votes.how", nil)}
		for _, q := range qs {
			names = append(names, strconv.Itoa(q.Number))
		}
		for i, n := range names {
			f.cur.textMid(x+widths[i]/2, f.y+h/2, fb, n, alignCenter, widths[i]-1)
			x += widths[i]
		}
		frame(h)
		f.y += h
	}
	f.need(30)
	head()
	for n, v := range f.p.Votes {
		if n%50 == 0 {
			if err := f.d.check(); err != nil {
				return err
			}
		}
		fn := f.cur.face(pt, false, colInk)
		cells := [][]string{{strconv.Itoa(n + 1)}}
		most := 1
		for i, c := range []string{v.Premise, v.Area, v.Voter, v.How} {
			ls := wrap(fn, c, widths[i+1]-2*pad, 0)
			cells = append(cells, ls)
			most = max(most, len(ls))
		}
		h := math.Max(float64(most)*lh+2*pad, 6)
		if f.y+h > vsBottom {
			f.newPage()
			head()
		}
		x := margin
		at := func(ls []string, w float64, a textAlign, fn *canvas.FontFace) {
			y := f.y + h/2 - float64(len(ls)-1)*lh/2
			ax := x + pad
			if a == alignCenter {
				ax = x + w/2
			}
			for _, l := range ls {
				f.cur.textMid(ax, y, fn, l, a, 0)
				y += lh
			}
			x += w
		}
		fn = f.cur.face(pt, false, colInk)
		for i, c := range cells {
			a := alignLeft
			if i == 0 {
				a = alignCenter
			}
			at(c, widths[i], a, fn)
		}
		for _, q := range qs {
			m := marks[v.Answers[q.Number]]
			if m == "" {
				m = "·"
			}
			at([]string{m}, pvAnswerW, alignCenter, f.cur.face(9, true, colInk))
		}
		frame(h)
		f.y += h
	}
	return nil
}
