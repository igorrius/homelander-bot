package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ReportQuestionnaire is the report of a questionnaire: who answered, the answers to its choice questions and, for
// admins, the grid of premises.
const ReportQuestionnaire ReportKind = "questionnaire"

// The questionnaire report (#288), drawn by the same renderer as the poll report. A report is about premises, never
// people: it has no texts, phones, e-mails, files or names, at either level. The open level (residents, chats) shows
// how many answered, by entrance (small entrances folded as in polls) and, once the questionnaire is closed with
// "Show the summary to residents" on, the choice answers. The closed level (admins) always shows the choice answers,
// and for a premise questionnaire the grid of premises and a row per premise.

// reportPerPremise says whether the questionnaire's report has the grid of premises and the per-premise table at a
// level: admins only, and only when one response stands for a premise.
func (q Questionnaire) reportPerPremise(closed bool) bool { return closed && q.Audience == QByPremise }

// reportAnswers says whether a level shows the answers: admins always, residents once it closed with results on.
func (q Questionnaire) reportAnswers(closed bool) bool {
	return closed || (q.State == QClosed && q.ResultsVisible)
}

// Report builds q's report at a level, with every text in lang. A draft has no report (ErrNotFound), nor a
// cancelled questionnaire (ErrConflict).
func (s *QuestionnaireService) Report(ctx context.Context, q Questionnaire, level ReportLevel, lang string) (Report, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return Report{}, err
	}
	switch q.State {
	case QDraft:
		return Report{}, ErrNotFound
	case QCancelled:
		return Report{}, ErrConflict
	}
	res, err := s.Results(ctx, q.ID)
	if err != nil {
		return Report{}, err
	}
	q = res.Questionnaire
	closed := level == ReportClosed
	site, err := s.R.Site.Get(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Report{}, err
	}
	b := qReport{s: s, lang: lang, q: q}
	r := Report{Kind: ReportQuestionnaire, Title: q.Title, Subtitle: b.subtitle(), Community: reportCommunity(site, lang),
		Generated: s.Now(), Level: level, Lang: lang, Location: b.zone()}

	// Who answered: the audience as it is (or was, once closed) and the responses sent from it.
	answered, drafts := 0, 0
	for _, row := range res.Rows {
		if !row.InAudience {
			continue
		}
		switch row.State {
		case QRSubmitted:
			answered++
		case QRDraft:
			drafts++
		}
	}
	r.KPIs = []KPI{{Label: b.t("report.questionnaire.answered."+string(q.Audience), nil), Value: Count(answered),
		Of: &Amount{V: int64(res.Audience)}, Tone: ToneDone}}
	parts := []DonutPart{{Label: b.t("report.questionnaire.sent", nil), Value: int64(answered), Tone: ToneDone}}
	if closed && drafts > 0 {
		parts = append(parts, DonutPart{Label: b.t("report.questionnaire.draft", nil), Value: int64(drafts), Tone: TonePending})
	} else {
		drafts = 0
	}
	parts = append(parts, DonutPart{Label: b.t("report.questionnaire.notAnswered", nil),
		Value: int64(max(res.Audience-answered-drafts, 0)), Tone: ToneNone})
	r.Donut = &Donut{Title: b.t("report.questionnaire.turnout", nil), Parts: parts}
	folded := b.ranking(&r, res.Rows, closed)
	answers := q.reportAnswers(closed)
	if answers {
		r.Bars = b.bars(res.Summary)
	}
	if q.reportPerPremise(closed) {
		b.grids(&r, res.Rows)
		b.table(&r, res.Rows)
	}

	note := func(key string) { r.Notes = append(r.Notes, b.t("report.questionnaire.note."+key, nil)) }
	if !answers {
		if q.ResultsVisible {
			note("answersLater")
		} else {
			note("answersAdmins")
		}
	}
	if closed {
		note("noTexts")
	}
	if q.Audience == QByPerson {
		note("person")
	}
	if folded {
		note("folded")
	}
	return r, nil
}

// ReportExported writes a closed-level download of q's report to the audit log; the open level is what residents
// may see anyway and is not logged.
func (s *QuestionnaireService) ReportExported(ctx context.Context, a Actor, id int64, level ReportLevel, format string) error {
	if level != ReportClosed {
		return nil
	}
	return s.audit(ctx, a, ActReportExported, id, map[string]any{"kind": string(ReportQuestionnaire), "level": string(level),
		"format": format})
}

// qReport builds one questionnaire report.
type qReport struct {
	s    *QuestionnaireService
	lang string
	q    Questionnaire
}

func (b *qReport) t(key string, data map[string]any) string { return tr(b.s.I18n, b.lang, key, data) }

func (b *qReport) zone() *time.Location {
	if b.s.Location != nil {
		return b.s.Location
	}
	return time.Local
}

func (b *qReport) when(t time.Time) string {
	if b.lang == "en" {
		return t.In(b.zone()).Format("2 Jan 2006, 15:04")
	}
	return t.In(b.zone()).Format("02.01.2006, 15:04")
}

// subtitle is the state with its date and what one response stands for.
func (b *qReport) subtitle() string {
	var parts []string
	switch {
	case b.q.State == QOpen && b.q.EndsAt != nil:
		parts = append(parts, b.t("report.poll.open", map[string]any{"Until": b.when(*b.q.EndsAt)}))
	case b.q.State == QOpen:
		parts = append(parts, b.t("report.questionnaire.running", nil))
	case b.q.ClosedAt != nil:
		parts = append(parts, b.t("report.poll.closed", map[string]any{"At": b.when(*b.q.ClosedAt)}))
	}
	parts = append(parts, b.t("report.questionnaire.audience."+string(b.q.Audience), nil))
	return strings.Join(parts, " · ")
}

// qSection is one entrance (or a house without entrances) of the audience.
type qSection struct {
	name     string
	done, of int
}

// ranking sets who answered by entrance; the open level folds entrances with fewer than minOpenSection units into
// "Other", or leaves them out when even together they are fewer (reports true either way). Units without a premise
// (people of a labels questionnaire) are not in it.
func (b *qReport) ranking(r *Report, rows []QResultRow, closed bool) bool {
	houses := map[string]bool{}
	for _, row := range rows {
		if row.InAudience && row.PremiseID != 0 {
			houses[row.HouseName] = true
		}
	}
	var order []string
	secs := map[string]*qSection{}
	withEntrance := false
	for _, row := range rows {
		if !row.InAudience || row.PremiseID == 0 {
			continue
		}
		name := row.HouseName
		if row.EntranceNumber != 0 || row.EntranceName != "" {
			withEntrance = true
			label := upperFirst(EntranceLabel(b.s.I18n, b.lang, row.EntranceNumber, row.EntranceName))
			if len(houses) > 1 && name != "" {
				label = name + ", " + EntranceLabel(b.s.I18n, b.lang, row.EntranceNumber, row.EntranceName)
			}
			name = label
		}
		if name == "" {
			name = b.t("report.poll.common", nil)
		}
		sec, ok := secs[name]
		if !ok {
			sec = &qSection{name: name}
			secs[name] = sec
			order = append(order, name)
		}
		sec.of++
		if row.State == QRSubmitted {
			sec.done++
		}
	}
	if len(order) == 0 {
		return false
	}
	title := "report.questionnaire.byHouse"
	if withEntrance {
		title = "report.questionnaire.byEntrance"
		if len(houses) > 1 {
			title = "report.questionnaire.bySection"
		}
	}
	rk := &Ranking{Title: b.t(title, nil)}
	other := RankRow{Section: b.t("report.poll.otherSections", nil)}
	folded := false
	for _, name := range order {
		sec := secs[name]
		if !closed && sec.of < minOpenSection {
			other.Done += sec.done
			other.Of += sec.of
			folded = true
			continue
		}
		rk.Rows = append(rk.Rows, RankRow{Section: sec.name, Done: sec.done, Of: sec.of})
	}
	SortRanking(rk.Rows)
	if folded && other.Of >= minOpenSection {
		rk.Rows = append(rk.Rows, other)
	}
	if len(rk.Rows) > 0 {
		r.Ranking = rk
	}
	return folded
}

// bars is one list of bars per choice and yes/no question, against the responses it was shown in.
func (b *qReport) bars(summary []QQuestionSummary) []Bars {
	var out []Bars
	for _, sum := range summary {
		if len(sum.Options) == 0 {
			continue
		}
		bars := Bars{Title: sum.Title}
		for i, o := range sum.Options {
			label := o.Text
			switch o.ID {
			case QYes, QNo:
				if sum.Type == QYesNo {
					label = b.t("report.questionnaire."+o.ID, nil)
				}
			case QOther:
				if label == "" {
					label = b.t("report.questionnaire.otherOption", nil)
				}
			}
			bars.Rows = append(bars.Rows, Bar{Label: label, Value: int64(o.Count), Of: int64(sum.Shown), Tone: ToneOption(i + 1)})
		}
		out = append(out, bars)
	}
	return out
}

// tone paints a premise by its response.
func qTone(st QResponseState) Tone {
	switch st {
	case QRSubmitted:
		return ToneDone
	case QRDraft:
		return TonePending
	}
	return ToneNone
}

// grids paints each house's premises of the audience by response.
func (b *qReport) grids(r *Report, rows []QResultRow) {
	legend := []Legend{{Tone: ToneDone, Label: b.t("report.questionnaire.sent", nil)},
		{Tone: TonePending, Label: b.t("report.questionnaire.draft", nil)},
		{Tone: ToneNone, Label: b.t("report.questionnaire.notAnswered", nil)}}
	var order []string
	cells := map[string][]GridPremise{}
	for _, row := range rows {
		if !row.InAudience || row.PremiseID == 0 {
			continue
		}
		name := row.HouseName
		if name == "" {
			name = b.t("report.poll.common", nil)
		}
		if _, ok := cells[name]; !ok {
			order = append(order, name)
		}
		gp := GridPremise{Number: row.Number, Floor: row.Floor, Entrance: row.EntranceNumber, Tone: qTone(row.State)}
		if row.EntranceNumber != 0 || row.EntranceName != "" {
			gp.EntranceName = upperFirst(EntranceLabel(b.s.I18n, b.lang, row.EntranceNumber, row.EntranceName))
		}
		cells[name] = append(cells[name], gp)
	}
	for _, name := range order {
		r.Grids = append(r.Grids, BuildGrid(name, cells[name], legend))
	}
}

// table is a row per premise: the premise, its state and when it was sent.
func (b *qReport) table(r *Report, rows []QResultRow) {
	t := &Table{Columns: []Column{{Title: b.t("report.poll.col.premise", nil), Wide: true},
		{Title: b.t("report.questionnaire.col.state", nil)}, {Title: b.t("report.poll.col.when", nil)},
		{Title: b.t("report.poll.col.channel", nil)}}, Rows: [][]TableCell{}}
	for _, row := range rows {
		if row.PremiseID == 0 {
			continue
		}
		label := PremiseLabel(b.s.I18n, b.lang, row.Type, row.Number)
		if row.HouseName != "" {
			label = row.HouseName + ", " + label
		}
		state := map[QResponseState]string{QRSubmitted: "sent", QRDraft: "draft"}[row.State]
		if state == "" {
			state = "notAnswered"
		}
		cell := TableCell{Text: b.t("report.questionnaire."+state, nil), Tone: qTone(row.State)}
		if !row.InAudience {
			cell.Text += " " + b.t("report.questionnaire.left", nil)
		}
		when, via := "", ""
		if rp := row.Response; rp != nil {
			if rp.SubmittedAt != nil && rp.State == QRSubmitted {
				when = b.when(*rp.SubmittedAt)
			}
			if rp.Via == "cabinet" || rp.Via == "telegram" {
				via = b.t("report.poll.via."+rp.Via, nil)
			}
		}
		t.Rows = append(t.Rows, []TableCell{TextCell(label), cell, TextCell(when), TextCell(via)})
	}
	r.Table = t
}
