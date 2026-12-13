package domain

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// QRNone is the state of a results row whose unit has no response.
const QRNone QResponseState = "none"

// QResultRow is one unit of a questionnaire's results: a premise or a person, with its response (if any).
type QResultRow struct {
	Unit PollUnit
	// The premise: the unit's own or, for a person, the one the answers are about (0: none).
	PremiseID      int64
	HouseName      string
	Number         string
	Type           PremiseType
	EntranceNumber int
	EntranceName   string
	Floor          *int
	// PersonName is the person of a person unit.
	PersonName string
	State      QResponseState
	Response   *QResponse
	ByName     string
	Files      []QFile
	// InAudience is false for a response whose unit no longer fits the audience (someone moved out).
	InAudience bool
}

// QOptionCount is how many submitted responses chose an option.
type QOptionCount struct {
	ID    string
	Text  string
	Count int
}

// QQuestionSummary sums up one question over the submitted responses.
type QQuestionSummary struct {
	ID    string
	Title string
	Type  QType
	// Shown is how many submitted responses had the question shown (conditions apply); Answered of them answered it.
	Shown    int
	Answered int
	// Choice questions; "other" counts the "Other" answers, whose texts are OtherTexts.
	Options    []QOptionCount
	OtherTexts []string
	// Numbers and scales.
	Avg, Min, Max *float64
	// Texts are the text answers (short and long texts, dates); never for residents.
	Texts []string
	// Files is how many files were attached; Checked how many ticked a consent.
	Files   int
	Checked int
}

// QResults is everything admins see of a questionnaire's answers.
type QResults struct {
	Questionnaire Questionnaire
	Rows          []QResultRow
	Summary       []QQuestionSummary
	Audience      int
	Submitted     int
	Drafts        int
}

// maxSummaryTexts caps the texts listed per question.
const maxSummaryTexts = 500

// premiseInfo looks premises and houses up once each.
type premiseInfo struct {
	s      *QuestionnaireService
	prem   map[int64]Premise
	houses map[int64]string
}

func (s *QuestionnaireService) premiseInfo() *premiseInfo {
	return &premiseInfo{s: s, prem: map[int64]Premise{}, houses: map[int64]string{}}
}

// fill sets the premise fields of a row (premise 0: nothing).
func (pi *premiseInfo) fill(ctx context.Context, id int64, r *QResultRow) error {
	if id == 0 {
		return nil
	}
	p, ok := pi.prem[id]
	if !ok {
		var err error
		if p, err = pi.s.R.Premises.Get(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		pi.prem[id] = p
	}
	r.PremiseID, r.Number, r.Type, r.EntranceNumber, r.EntranceName, r.Floor = id, p.Number, p.Type, p.EntranceNumber, p.EntranceName, p.Floor
	if p.HouseID != 0 {
		name, ok := pi.houses[p.HouseID]
		if !ok {
			h, err := pi.s.R.Houses.Get(ctx, p.HouseID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			name = h.Name
			pi.houses[p.HouseID] = name
		}
		r.HouseName = name
	}
	return nil
}

// Results returns a questionnaire's rows (every unit of the audience and every response) and its summary (admins).
func (s *QuestionnaireService) Results(ctx context.Context, id int64) (QResults, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return QResults{}, err
	}
	q, err := s.R.Questionnaires.Get(ctx, id)
	if err != nil {
		return QResults{}, err
	}
	res := QResults{Questionnaire: q, Rows: []QResultRow{}}
	audience := []EligibleUnit{}
	if q.State != QDraft {
		if audience, err = s.Audience(ctx, q); err != nil {
			return QResults{}, err
		}
	}
	res.Audience = len(audience)
	responses, err := s.R.Questionnaires.Responses(ctx, id)
	if err != nil {
		return QResults{}, err
	}
	byUnit := map[PollUnit]*QResponse{}
	for i := range responses {
		byUnit[responses[i].Unit] = &responses[i]
	}
	files := map[PollUnit][]QFile{}
	if s.R.QuestionnaireFiles != nil {
		all, err := s.R.QuestionnaireFiles.QuestionnaireFiles(ctx, id)
		if err != nil {
			return QResults{}, err
		}
		for _, f := range all {
			files[f.Unit] = append(files[f.Unit], f)
		}
	}
	pi, names := s.premiseInfo(), csvNames{}
	add := func(unit PollUnit, premiseID int64, in bool) error {
		row := QResultRow{Unit: unit, State: QRNone, InAudience: in, Files: files[unit]}
		if r := byUnit[unit]; r != nil {
			row.Response, row.State, row.ByName = r, r.State, names.of(ctx, s.R, r.By)
			if r.PremiseID != nil {
				premiseID = *r.PremiseID
			}
			switch r.State {
			case QRSubmitted:
				res.Submitted++
			case QRDraft:
				res.Drafts++
			}
		}
		if unit.UserID != 0 {
			row.PersonName = names.of(ctx, s.R, &unit.UserID)
		}
		if err := pi.fill(ctx, premiseID, &row); err != nil {
			return err
		}
		res.Rows = append(res.Rows, row)
		return nil
	}
	seen := map[PollUnit]bool{}
	for _, e := range audience {
		seen[e.Unit] = true
		if err := add(e.Unit, e.PremiseID, true); err != nil {
			return QResults{}, err
		}
	}
	for _, r := range responses {
		if !seen[r.Unit] {
			if err := add(r.Unit, r.Unit.PremiseID, false); err != nil {
				return QResults{}, err
			}
		}
	}
	slices.SortStableFunc(res.Rows, compareRows)
	res.Summary = summarize(q.Schema, responses)
	return res, nil
}

// compareRows orders rows by house, entrance, floor and number (numbers as numbers where they are), people last.
func compareRows(a, b QResultRow) int {
	if c := strings.Compare(a.HouseName, b.HouseName); c != 0 {
		return c
	}
	if c := a.EntranceNumber - b.EntranceNumber; c != 0 {
		return c
	}
	na, ea := strconv.Atoi(leadingDigits(a.Number))
	nb, eb := strconv.Atoi(leadingDigits(b.Number))
	if ea == nil && eb == nil && na != nb {
		return na - nb
	}
	if c := strings.Compare(a.Number, b.Number); c != 0 {
		return c
	}
	return strings.Compare(a.PersonName, b.PersonName)
}

var digitsRe = regexp.MustCompile(`^[0-9]+`)

func leadingDigits(s string) string { return digitsRe.FindString(s) }

// summarize sums up each question over the submitted responses, as each respondent saw the form.
func summarize(schema QSchema, responses []QResponse) []QQuestionSummary {
	out := []QQuestionSummary{}
	idx := map[string]int{}
	for _, p := range schema.Pages {
		for _, q := range p.Questions {
			if q.Type == QInfo || q.Type == QPremise {
				continue
			}
			sum := QQuestionSummary{ID: q.ID, Title: q.Title, Type: q.Type}
			switch q.Type {
			case QSingle, QMultiple, QDropdown:
				for _, o := range q.Options {
					sum.Options = append(sum.Options, QOptionCount{ID: o.ID, Text: o.Text})
				}
				if q.Other {
					sum.Options = append(sum.Options, QOptionCount{ID: "other"})
				}
			case QYesNo:
				sum.Options = []QOptionCount{{ID: "yes"}, {ID: "no"}}
			}
			idx[q.ID] = len(out)
			out = append(out, sum)
		}
	}
	totals := map[string]float64{}
	for _, r := range responses {
		if r.State != QRSubmitted {
			continue
		}
		shown := schema.Visible(r.Answers)
		for id, i := range idx {
			if !shown[id] {
				continue
			}
			sum := &out[i]
			sum.Shown++
			a, ok := r.Answers[id]
			if !ok || a.empty() {
				continue
			}
			sum.Answered++
			for _, c := range a.Choices {
				for k := range sum.Options {
					if sum.Options[k].ID == c {
						sum.Options[k].Count++
					}
				}
				if c == "other" && a.Other != "" && len(sum.OtherTexts) < maxSummaryTexts {
					sum.OtherTexts = append(sum.OtherTexts, a.Other)
				}
			}
			if a.Number != nil {
				n := *a.Number
				totals[id] += n
				if sum.Min == nil || n < *sum.Min {
					sum.Min = ptrTo(n)
				}
				if sum.Max == nil || n > *sum.Max {
					sum.Max = ptrTo(n)
				}
			}
			switch sum.Type {
			case QShortText, QLongText, QDate, QPhone, QEmail:
				if a.Text != "" && len(sum.Texts) < maxSummaryTexts {
					sum.Texts = append(sum.Texts, a.Text)
				}
			case QFiles:
				sum.Files += len(a.Files)
			case QConsent:
				if a.Checked {
					sum.Checked++
				}
			}
		}
	}
	for id, i := range idx {
		if out[i].Min != nil && out[i].Answered > 0 {
			out[i].Avg = ptrTo(totals[id] / float64(out[i].Answered))
		}
	}
	return out
}

// PublicSummary is the summary residents may see: counts and numbers only, no texts, phones, e-mails or files.
func PublicSummary(in []QQuestionSummary) []QQuestionSummary {
	out := []QQuestionSummary{}
	for _, s := range in {
		switch s.Type {
		case QShortText, QLongText, QDate, QPhone, QEmail, QFiles:
			continue
		}
		s.Texts, s.OtherTexts = nil, nil
		out = append(out, s)
	}
	return out
}

// Summary is a questionnaire's summary for a resident who answers it: only when it shows results, once it is
// closed (results while it runs would steer the answers).
func (s *QuestionnaireService) Summary(ctx context.Context, id, userID int64) ([]QQuestionSummary, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, err
	}
	q, err := s.R.Questionnaires.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !q.ResultsVisible || q.State != QClosed {
		return nil, ErrNotFound
	}
	units, err := s.Units(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if len(units) == 0 {
		return nil, ErrNotFound
	}
	responses, err := s.R.Questionnaires.Responses(ctx, id)
	if err != nil {
		return nil, err
	}
	return PublicSummary(summarize(q.Schema, responses)), nil
}

// Export formats.
const (
	QExportCSV   = "csv"
	QExportXLSX  = "xlsx"
	QExportFiles = "files"
)

var qExportHeaders = map[string][]string{
	"en": {"Building", "Premise", "Type", "Entrance", "Floor", "Person", "State", "Answered by", "Via", "Sent at"},
	"uk": {"Будинок", "Приміщення", "Тип", "Під'їзд", "Поверх", "Людина", "Стан", "Хто відповів", "Як", "Надіслано"},
}

var qExportWords = map[string]map[string]string{
	"en": {"none": "No answer", "draft": "Draft", "submitted": "Sent", "yes": "Yes", "no": "No", "other": "Other",
		"apartment": "Apartment", "nonresidential": "Nonresidential", "technical": "Technical", "parking": "Parking", "storage": "Storage",
		"cabinet": "Cabinet", "telegram": "Telegram", "mcp": "MCP", "left": "(no longer in the audience)"},
	"uk": {"none": "Немає відповіді", "draft": "Чернетка", "submitted": "Надіслано", "yes": "Так", "no": "Ні", "other": "Інше",
		"apartment": "Квартира", "nonresidential": "Нежитлове", "technical": "Технічне", "parking": "Паркомісце", "storage": "Комора",
		"cabinet": "Кабінет", "telegram": "Telegram", "mcp": "MCP", "left": "(уже не серед адресатів)"},
}

// qExportColumns are the questions that get a column: everything but texts to read and the premise.
func qExportColumns(schema QSchema) []QQuestion {
	var out []QQuestion
	for _, p := range schema.Pages {
		for _, q := range p.Questions {
			if q.Type != QInfo && q.Type != QPremise {
				out = append(out, q)
			}
		}
	}
	return out
}

// ExportTable is the results as a table in lang: the fixed columns, then one per question. Names, texts and
// phones are in it: admins only.
func ExportTable(res QResults, lang string, loc *time.Location) (head []string, rows [][]string) {
	lang = csvLang(lang)
	words := qExportWords[lang]
	cols := qExportColumns(res.Questionnaire.Schema)
	head = append([]string{}, qExportHeaders[lang]...)
	for _, q := range cols {
		t := q.Title
		if t == "" {
			t = q.ID
		}
		head = append(head, t)
	}
	if loc == nil {
		loc = time.UTC
	}
	for _, r := range res.Rows {
		floor, entrance := "", ""
		if r.Floor != nil {
			floor = strconv.Itoa(*r.Floor)
		}
		if r.EntranceName != "" {
			entrance = r.EntranceName
		} else if r.EntranceNumber != 0 {
			entrance = strconv.Itoa(r.EntranceNumber)
		}
		person := r.PersonName
		if !r.InAudience {
			person = strings.TrimSpace(person + " " + words["left"])
		}
		sent, via := "", ""
		if r.Response != nil {
			via = words[r.Response.Via]
			if r.Response.SubmittedAt != nil {
				sent = r.Response.SubmittedAt.In(loc).Format("2006-01-02 15:04")
			}
		}
		row := []string{r.HouseName, r.Number, words[string(r.Type)], entrance, floor, person, words[string(r.State)], r.ByName, via, sent}
		var answers map[string]QAnswer
		if r.Response != nil {
			answers = r.Response.Answers
		}
		names := map[string]string{}
		for _, f := range r.Files {
			names[f.StoredName] = f.FileName
		}
		for _, q := range cols {
			row = append(row, exportAnswer(q, answers[q.ID], words, lang, names))
		}
		rows = append(rows, row)
	}
	return head, rows
}

func exportAnswer(q QQuestion, a QAnswer, words map[string]string, lang string, files map[string]string) string {
	switch q.Type {
	case QSingle, QMultiple, QDropdown, QYesNo:
		var parts []string
		for _, c := range a.Choices {
			switch {
			case c == "other":
				parts = append(parts, strings.TrimSpace(words["other"]+": "+a.Other))
			case q.Type == QYesNo:
				parts = append(parts, words[c])
			default:
				text := c
				for _, o := range q.Options {
					if o.ID == c {
						text = o.Text
					}
				}
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "; ")
	case QNumber, QScale:
		if a.Number == nil {
			return ""
		}
		s := strconv.FormatFloat(*a.Number, 'f', -1, 64)
		if lang == "uk" {
			s = strings.Replace(s, ".", ",", 1)
		}
		return s
	case QFiles:
		var parts []string
		for _, n := range a.Files {
			if name, ok := files[n]; ok {
				parts = append(parts, name)
			}
		}
		return strings.Join(parts, ", ")
	case QConsent:
		if a.Checked {
			return words["yes"]
		}
		return ""
	default:
		return a.Text
	}
}

// Export writes a questionnaire's responses in format (csv, xlsx, or files: a ZIP of the attached photos and
// PDFs, a folder per premise) and audits it (admins). The answers are as viewer may see them (QResults.ForViewer).
func (s *QuestionnaireService) Export(ctx context.Context, id int64, format, lang string, loc *time.Location, w io.Writer, viewer User, a Actor) error {
	res, err := s.Results(ctx, id)
	if err != nil {
		return err
	}
	res = res.ForViewer(viewer)
	var rows [][]string
	var head []string
	switch format {
	case QExportCSV, QExportXLSX:
		head, rows = ExportTable(res, lang, loc)
	case QExportFiles:
		if s.Store == nil {
			return ErrNotFound
		}
	default:
		return ErrNotFound
	}
	if err := s.audit(ctx, a, ActQuestionnaireExported, id, map[string]any{"format": format, "rows": len(res.Rows)}); err != nil {
		return err
	}
	switch format {
	case QExportCSV:
		cw, err := NewCSV(w, csvLang(lang))
		if err != nil {
			return err
		}
		for _, r := range append([][]string{head}, rows...) {
			out := make([]string, len(r))
			for i, c := range r {
				out[i] = cell(c)
			}
			if err := cw.Write(out); err != nil {
				return err
			}
		}
		cw.Flush()
		return cw.Error()
	case QExportXLSX:
		return WriteXLSX(w, res.Questionnaire.Title, append([][]string{head}, rows...))
	default:
		return s.exportFiles(res, lang, w)
	}
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}._ -]+`)

// exportFiles writes a ZIP with a folder per unit ("<house> <premise>", or the person) holding its live files.
func (s *QuestionnaireService) exportFiles(res QResults, lang string, w io.Writer) error {
	words := qExportWords[csvLang(lang)]
	zw := zip.NewWriter(w)
	used := map[string]bool{}
	for _, r := range res.Rows {
		if len(r.Files) == 0 {
			continue
		}
		folder := r.PersonName
		if r.Number != "" {
			folder = strings.TrimSpace(r.HouseName + " " + strings.ToLower(words[string(r.Type)]) + " " + r.Number)
		}
		folder = strings.TrimSpace(unsafeName.ReplaceAllString(folder, "_"))
		if folder == "" {
			folder = r.Unit.Key()
		}
		for i, f := range r.Files {
			name := path.Join(folder, strconv.Itoa(i+1)+"-"+unsafeName.ReplaceAllString(f.FileName, "_"))
			for n := 2; used[name]; n++ {
				name = path.Join(folder, strconv.Itoa(i+1)+"-"+strconv.Itoa(n)+"-"+unsafeName.ReplaceAllString(f.FileName, "_"))
			}
			used[name] = true
			body, err := s.Store.Open(f.StoredName)
			if err != nil {
				return err
			}
			fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: f.UploadedAt})
			if err == nil {
				_, err = io.Copy(fw, body)
			}
			_ = body.Close()
			if err != nil {
				return err
			}
		}
	}
	return zw.Close()
}
