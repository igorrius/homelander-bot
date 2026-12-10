package domain

import (
	"context"
	"fmt"
	"math"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrQuestionnaireClosed says the questionnaire takes no answers (any more); it is an ErrConflict.
var ErrQuestionnaireClosed = fmt.Errorf("questionnaire_closed: %w", ErrConflict)

// QState is where a questionnaire is in its life.
type QState string

// Questionnaire states.
const (
	QDraft     QState = "draft"
	QOpen      QState = "open"
	QClosed    QState = "closed"
	QCancelled QState = "cancelled"
)

// QAudience says who fills a questionnaire in and what one response stands for.
type QAudience string

// Audiences.
const (
	// QByPremise: one response per premise in scope; any eligible resident of it answers for it.
	QByPremise QAudience = "premise"
	// QByPerson: one response per eligible resident.
	QByPerson QAudience = "person"
	// QByLabels: one response per active person who carries one of the chosen labels.
	QByLabels QAudience = "labels"
)

// Valid says a is a known audience.
func (a QAudience) Valid() bool { return a == QByPremise || a == QByPerson || a == QByLabels }

// QType is a question's kind.
type QType string

// Question types.
const (
	QInfo      QType = "info"       // a text block, no answer
	QShortText QType = "short_text" // one line
	QLongText  QType = "long_text"  // a paragraph
	QSingle    QType = "single"     // one of the options (radio)
	QMultiple  QType = "multiple"   // several options (checkboxes), Min/Max choices
	QDropdown  QType = "dropdown"   // one of the options, as a list
	QYesNo     QType = "yes_no"     // "yes" or "no"
	QNumber    QType = "number"     // a number within Min/Max, with a Unit
	QDate      QType = "date"       // YYYY-MM-DD
	QPhone     QType = "phone"      // a phone number, normalised
	QEmail     QType = "email"      // an e-mail address
	QScale     QType = "scale"      // a whole number from Min to Max (default 1..5)
	QFiles     QType = "files"      // photos or PDF files, at most Max (default 5)
	QPremise   QType = "premise"    // the premise the response is about, shown from the housing stock
	QConsent   QType = "consent"    // a box that has to be ticked
)

var qTypes = []QType{QInfo, QShortText, QLongText, QSingle, QMultiple, QDropdown, QYesNo, QNumber, QDate, QPhone,
	QEmail, QScale, QFiles, QPremise, QConsent}

// Valid says t is a known question type.
func (t QType) Valid() bool { return slices.Contains(qTypes, t) }

// hasOptions says the type's answer is one or more of its options.
func (t QType) hasOptions() bool { return t == QSingle || t == QMultiple || t == QDropdown }

// answered says the type takes an answer at all.
func (t QType) answered() bool { return t != QInfo && t != QPremise }

// The answers of a yes/no question.
const (
	QYes = "yes"
	QNo  = "no"
)

// QOther is the choice that stands for the "Other: …" option of a choice question.
const QOther = "other"

// Condition operators: when a question or a page is shown.
const (
	QOpEquals      = "equals"       // the answer is the value (a choice's option id, yes/no, a text, a number)
	QOpNotEquals   = "not_equals"   // answered with something else
	QOpAnyOf       = "any_of"       // one of the values (one choice) or contains one of them (several)
	QOpAnswered    = "answered"     // answered at all
	QOpNotAnswered = "not_answered" // left empty
)

// QCondition shows a question or a page only when an earlier question's answer matches.
type QCondition struct {
	Question string   `json:"question"`
	Op       string   `json:"op"`
	Values   []string `json:"values,omitempty"`
}

// QOption is one choice of a choice question; ID is stable, Text may change.
type QOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// QQuestion is one question (or text block) of a page.
type QQuestion struct {
	ID       string      `json:"id"`
	Type     QType       `json:"type"`
	Title    string      `json:"title"`
	Help     string      `json:"help,omitempty"`
	Required bool        `json:"required,omitempty"`
	Options  []QOption   `json:"options,omitempty"`
	Other    bool        `json:"other,omitempty"` // choice questions: an "Other: …" option with a text
	Min      *float64    `json:"min,omitempty"`   // number: lowest; multiple: fewest choices; scale: from
	Max      *float64    `json:"max,omitempty"`   // number: highest; multiple: most choices; scale: to; files: most files
	Unit     string      `json:"unit,omitempty"`  // number: shown after it
	MinLabel string      `json:"minLabel,omitempty"`
	MaxLabel string      `json:"maxLabel,omitempty"`
	Show     *QCondition `json:"show,omitempty"`
}

// QPage is one page (section) of a form: respondents move with Back and Next.
type QPage struct {
	ID          string      `json:"id"`
	Title       string      `json:"title,omitempty"`
	Description string      `json:"description,omitempty"`
	Show        *QCondition `json:"show,omitempty"`
	Questions   []QQuestion `json:"questions"`
}

// QSchema is a questionnaire's form.
type QSchema struct {
	Pages []QPage `json:"pages"`
}

// Questionnaire is a form residents or premises fill in.
type Questionnaire struct {
	ID          int64
	Title       string
	Description string
	Schema      QSchema
	Audience    QAudience
	// Scope of the premise and person audiences, as in polls: houses or entrances (either; none = all),
	// residency statuses (none = all) and, for premises, their types (none = the voting types).
	HouseIDs     []int64
	EntranceIDs  []int64
	StatusIDs    []int64
	PremiseTypes []PremiseType
	// TargetLabelIDs are the labels whose people fill it in (labels audience).
	TargetLabelIDs []int64
	// LabelIDs are where the announcements go.
	LabelIDs []int64
	// AnnounceOnly sends only the announcement to LabelIDs: no personal invitation when it opens and no automatic
	// reminder (an admin can still remind by hand).
	AnnounceOnly bool
	// AllowEdit lets a response change after it was submitted, until closing.
	AllowEdit bool
	// ResultsVisible shows the summary (never others' answers) to residents.
	ResultsVisible bool
	EndsAt         *time.Time
	State          QState
	PublishedAt    *time.Time
	ClosedAt       *time.Time
	CancelReason   string
	// RemindedAt is when those who hadn't answered were last reminded.
	RemindedAt *time.Time
	CreatedBy  *int64
	UpdatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Question finds a question by id.
func (q Questionnaire) Question(id string) (QQuestion, bool) {
	for _, p := range q.Schema.Pages {
		for _, x := range p.Questions {
			if x.ID == id {
				return x, true
			}
		}
	}
	return QQuestion{}, false
}

// QAnswer is the answer to one question; which fields are used depends on its type.
type QAnswer struct {
	Text    string   `json:"text,omitempty"`    // short/long text, phone, email, date
	Choices []string `json:"choices,omitempty"` // single, multiple, dropdown (option ids or "other"), yes_no
	Other   string   `json:"other,omitempty"`   // the text of the "Other" choice
	Number  *float64 `json:"number,omitempty"`  // number, scale
	Files   []string `json:"files,omitempty"`   // the response's stored file names
	Checked bool     `json:"checked,omitempty"` // consent
}

// empty says nothing was answered.
func (a QAnswer) empty() bool {
	return strings.TrimSpace(a.Text) == "" && len(a.Choices) == 0 && a.Number == nil && len(a.Files) == 0 && !a.Checked
}

// QResponseState is where a response is.
type QResponseState string

// Response states.
const (
	QRDraft     QResponseState = "draft"
	QRSubmitted QResponseState = "submitted"
)

// QResponse is one unit's answers: a premise's ("p<id>") or a person's ("u<id>").
type QResponse struct {
	ID              int64
	QuestionnaireID int64
	Unit            PollUnit
	// PremiseID is the premise the answers are about: the unit's own, or the person's first residency in scope.
	PremiseID   *int64
	Answers     map[string]QAnswer
	State       QResponseState
	By          *int64 // who saved it last
	Via         string // "cabinet", "telegram", "mcp"
	CreatedAt   time.Time
	UpdatedAt   time.Time
	SubmittedAt *time.Time
}

// QuestionnaireRepo stores questionnaires and their responses.
type QuestionnaireRepo interface {
	Create(ctx context.Context, q *Questionnaire) error
	Update(ctx context.Context, q *Questionnaire) error
	Get(ctx context.Context, id int64) (Questionnaire, error)
	// List returns questionnaires in the given states (all when empty), newest first, and their number.
	List(ctx context.Context, states []QState, limit, offset int) ([]Questionnaire, int, error)
	// Due returns open questionnaires whose end has come.
	Due(ctx context.Context, now time.Time) ([]Questionnaire, error)
	Delete(ctx context.Context, id int64) error
	// Response returns a unit's response; ErrNotFound when it has none.
	Response(ctx context.Context, qid int64, unit PollUnit) (QResponse, error)
	// SaveResponse inserts or replaces a unit's response and sets its ID.
	SaveResponse(ctx context.Context, r *QResponse) error
	// Responses returns every response of a questionnaire, by unit.
	Responses(ctx context.Context, qid int64) ([]QResponse, error)
	// CountResponses returns how many responses are submitted and how many are drafts.
	CountResponses(ctx context.Context, qid int64) (submitted, drafts int, err error)
}

// Limits of a form.
const (
	maxQTitle       = 300
	maxQDescription = 4000
	maxQPages       = 50
	maxQQuestions   = 200 // in the whole form
	maxQOptions     = 50
	maxQOptionText  = 300
	maxQShortText   = 500
	maxQLongText    = 5000
	maxQFiles       = 10
	defaultQFiles   = 5
	maxQReason      = 500
	maxQDuration    = 366 * 24 * time.Hour
)

// qID is the shape of page, question and option ids.
var qID = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

var qDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// checkForm validates a form. complete also asks for what a published form must have (titles,
// options, at least one question); a draft may still miss them. Fields are named by path:
// "pages.0.questions.2.title".
func checkForm(s QSchema, complete bool, v validation) {
	if len(s.Pages) > maxQPages {
		v.add("pages", "out_of_range")
		return
	}
	if complete && len(s.Pages) == 0 {
		v.add("pages", "required")
	}
	pageIDs := map[string]bool{}
	seen := map[string]QQuestion{} // the questions before the current one, for conditions
	total, answerable := 0, 0
	for pi, p := range s.Pages {
		pp := "pages." + strconv.Itoa(pi)
		if !qID.MatchString(p.ID) || pageIDs[p.ID] {
			v.add(pp+".id", "invalid")
		}
		pageIDs[p.ID] = true
		if utf8.RuneCountInString(p.Title) > maxQTitle {
			v.add(pp+".title", "too_long")
		}
		if utf8.RuneCountInString(p.Description) > maxQDescription {
			v.add(pp+".description", "too_long")
		}
		if p.Show != nil {
			checkCondition(*p.Show, seen, pp+".show", v)
		}
		if complete && len(p.Questions) == 0 {
			v.add(pp+".questions", "required")
		}
		for qi, q := range p.Questions {
			total++
			qp := pp + ".questions." + strconv.Itoa(qi)
			checkQuestion(q, complete, qp, v)
			if q.Show != nil {
				checkCondition(*q.Show, seen, qp+".show", v)
			}
			if _, dup := seen[q.ID]; dup {
				v.add(qp+".id", "duplicate")
			}
			if q.Type.answered() {
				answerable++
			}
			seen[q.ID] = q
		}
	}
	if total > maxQQuestions {
		v.add("pages", "too_long")
	}
	if complete && answerable == 0 && len(s.Pages) > 0 {
		v.add("pages", "no_questions")
	}
}

func checkQuestion(q QQuestion, complete bool, qp string, v validation) {
	if !qID.MatchString(q.ID) {
		v.add(qp+".id", "invalid")
	}
	if !q.Type.Valid() {
		v.add(qp+".type", "invalid")
		return
	}
	switch n := utf8.RuneCountInString(q.Title); {
	case n == 0 && complete && q.Type != QInfo && q.Type != QPremise:
		v.add(qp+".title", "required")
	case n > maxQTitle:
		v.add(qp+".title", "too_long")
	}
	if utf8.RuneCountInString(q.Help) > maxQDescription {
		v.add(qp+".help", "too_long")
	}
	if q.Type == QInfo && complete && q.Title == "" && q.Help == "" {
		v.add(qp+".help", "required")
	}
	if q.Required && !q.Type.answered() {
		v.add(qp+".required", "invalid")
	}
	if q.Type.hasOptions() {
		if len(q.Options) > maxQOptions {
			v.add(qp+".options", "out_of_range")
		}
		if complete && len(q.Options) == 0 {
			v.add(qp+".options", "required")
		}
		ids := map[string]bool{}
		for oi, o := range q.Options {
			op := qp + ".options." + strconv.Itoa(oi)
			if !qID.MatchString(o.ID) || o.ID == QOther || ids[o.ID] {
				v.add(op+".id", "invalid")
			}
			ids[o.ID] = true
			switch n := utf8.RuneCountInString(o.Text); {
			case n == 0 && complete:
				v.add(op+".text", "required")
			case n > maxQOptionText:
				v.add(op+".text", "too_long")
			}
		}
	} else {
		if len(q.Options) > 0 {
			v.add(qp+".options", "invalid")
		}
		if q.Other {
			v.add(qp+".other", "invalid")
		}
	}
	whole := func(f *float64) bool { return f == nil || (*f == math.Trunc(*f) && *f >= 0) }
	switch q.Type {
	case QNumber:
		if q.Min != nil && q.Max != nil && *q.Min > *q.Max {
			v.add(qp+".max", "out_of_range")
		}
	case QMultiple:
		n := float64(len(q.Options))
		if q.Other {
			n++
		}
		if !whole(q.Min) || !whole(q.Max) || (q.Min != nil && q.Max != nil && *q.Min > *q.Max) ||
			(complete && q.Max != nil && *q.Max > n) {
			v.add(qp+".max", "out_of_range")
		}
	case QScale:
		lo, hi := scaleRange(q)
		if !whole(q.Min) || !whole(q.Max) || lo > 1 || hi < lo+1 || hi > 10 {
			v.add(qp+".max", "out_of_range")
		}
	case QFiles:
		if !whole(q.Max) || (q.Max != nil && (*q.Max < 1 || *q.Max > maxQFiles)) {
			v.add(qp+".max", "out_of_range")
		}
	default:
		if q.Min != nil || q.Max != nil {
			v.add(qp+".max", "invalid")
		}
	}
	if q.Type != QNumber && q.Unit != "" {
		v.add(qp+".unit", "invalid")
	}
	for _, s := range []string{q.Unit, q.MinLabel, q.MaxLabel} {
		if utf8.RuneCountInString(s) > maxQOptionText {
			v.add(qp+".unit", "too_long")
		}
	}
}

// scaleRange is a scale question's lowest and highest value.
func scaleRange(q QQuestion) (lo, hi int) {
	lo, hi = 1, 5
	if q.Min != nil {
		lo = int(*q.Min)
	}
	if q.Max != nil {
		hi = int(*q.Max)
	}
	return lo, hi
}

// filesMax is how many files a files question takes.
func filesMax(q QQuestion) int {
	if q.Max != nil {
		return int(*q.Max)
	}
	return defaultQFiles
}

// checkCondition makes sure a condition names an earlier question that takes an answer, and values fit it.
func checkCondition(c QCondition, earlier map[string]QQuestion, path string, v validation) {
	q, ok := earlier[c.Question]
	if !ok || !q.Type.answered() || q.Type == QFiles {
		v.add(path+".question", "invalid")
		return
	}
	switch c.Op {
	case QOpAnswered, QOpNotAnswered:
		if len(c.Values) > 0 {
			v.add(path+".values", "invalid")
		}
	case QOpEquals, QOpNotEquals, QOpAnyOf:
		if len(c.Values) == 0 || (c.Op != QOpAnyOf && len(c.Values) != 1) {
			v.add(path+".values", "invalid")
			return
		}
		for _, val := range c.Values {
			if !conditionValueFits(q, val) {
				v.add(path+".values", "invalid")
				return
			}
		}
	default:
		v.add(path+".op", "invalid")
	}
}

func conditionValueFits(q QQuestion, val string) bool {
	switch {
	case q.Type.hasOptions():
		return (q.Other && val == QOther) || slices.ContainsFunc(q.Options, func(o QOption) bool { return o.ID == val })
	case q.Type == QYesNo:
		return val == QYes || val == QNo
	case q.Type == QNumber || q.Type == QScale:
		_, err := strconv.ParseFloat(val, 64)
		return err == nil
	case q.Type == QConsent:
		return val == "true" || val == "false"
	}
	return utf8.RuneCountInString(val) <= maxQOptionText
}

// answerValues are an answer's values as a condition compares them.
func answerValues(q QQuestion, a QAnswer) []string {
	switch {
	case q.Type.hasOptions() || q.Type == QYesNo:
		return a.Choices
	case q.Type == QNumber || q.Type == QScale:
		if a.Number == nil {
			return nil
		}
		return []string{strconv.FormatFloat(*a.Number, 'f', -1, 64)}
	case q.Type == QConsent:
		return []string{strconv.FormatBool(a.Checked)}
	}
	if t := strings.TrimSpace(a.Text); t != "" {
		return []string{t}
	}
	return nil
}

// met says whether a condition holds for the answers given so far (shown ones only).
func (c QCondition) met(q QQuestion, a QAnswer, shown bool) bool {
	if !shown {
		a = QAnswer{}
	}
	vals := answerValues(q, a)
	if q.Type == QConsent && !a.Checked {
		vals = nil
	}
	switch c.Op {
	case QOpAnswered:
		return len(vals) > 0
	case QOpNotAnswered:
		return len(vals) == 0
	case QOpEquals:
		return len(vals) == 1 && sameValue(q, vals[0], c.Values[0])
	case QOpNotEquals:
		return len(vals) > 0 && (len(vals) != 1 || !sameValue(q, vals[0], c.Values[0]))
	case QOpAnyOf:
		for _, x := range vals {
			for _, y := range c.Values {
				if sameValue(q, x, y) {
					return true
				}
			}
		}
	}
	return false
}

func sameValue(q QQuestion, a, b string) bool {
	if q.Type == QNumber || q.Type == QScale {
		x, e1 := strconv.ParseFloat(a, 64)
		y, e2 := strconv.ParseFloat(b, 64)
		return e1 == nil && e2 == nil && x == y
	}
	if q.Type == QShortText || q.Type == QLongText || q.Type == QEmail {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	return a == b
}

// Visible returns the ids of the questions shown for the given answers, in order: a question is
// shown when its page and its own condition hold, and conditions only look at shown questions.
func (s QSchema) Visible(answers map[string]QAnswer) map[string]bool {
	shown := map[string]bool{}
	all := map[string]QQuestion{}
	cond := func(c *QCondition) bool {
		if c == nil {
			return true
		}
		q, ok := all[c.Question]
		return ok && c.met(q, answers[c.Question], shown[c.Question])
	}
	for _, p := range s.Pages {
		pageOn := cond(p.Show)
		for _, q := range p.Questions {
			if pageOn && cond(q.Show) {
				shown[q.ID] = true
			}
			all[q.ID] = q
		}
	}
	return shown
}

// PhoneNormalizer turns a typed phone number into its stored form; an error means it is not a phone.
type PhoneNormalizer func(string) (string, error)

// cleanAnswers checks answers against the form: unknown questions and hidden ones are dropped,
// values are checked and tidied, files must be among the response's own. submit also asks for
// every shown required question. Fields are "answers.<question id>".
func cleanAnswers(s QSchema, in map[string]QAnswer, submit bool, phone PhoneNormalizer, files func(string) bool) (map[string]QAnswer, error) {
	v := validation{}
	shown := s.Visible(in)
	out := map[string]QAnswer{}
	for _, p := range s.Pages {
		for _, q := range p.Questions {
			if !q.Type.answered() || !shown[q.ID] {
				continue
			}
			f := "answers." + q.ID
			a, ok := in[q.ID]
			if !ok || a.empty() {
				if submit && q.Required {
					v.add(f, "required")
				}
				continue
			}
			clean, reason := cleanAnswer(q, a, phone, files)
			if reason != "" {
				v.add(f, reason)
				continue
			}
			if clean.empty() {
				if submit && q.Required {
					v.add(f, "required")
				}
				continue
			}
			out[q.ID] = clean
		}
	}
	return out, v.err()
}

func cleanAnswer(q QQuestion, a QAnswer, phone PhoneNormalizer, files func(string) bool) (QAnswer, string) {
	text := strings.TrimSpace(a.Text)
	only := func(ok bool) string {
		if !ok {
			return "invalid"
		}
		return ""
	}
	switch q.Type {
	case QShortText, QLongText:
		max := maxQShortText
		if q.Type == QLongText {
			max = maxQLongText
		}
		if utf8.RuneCountInString(text) > max {
			return QAnswer{}, "too_long"
		}
		return QAnswer{Text: text}, only(len(a.Choices) == 0 && a.Number == nil && len(a.Files) == 0)
	case QPhone:
		if text == "" {
			return QAnswer{}, ""
		}
		n, err := phone(text)
		if err != nil {
			return QAnswer{}, "invalid"
		}
		return QAnswer{Text: n}, ""
	case QEmail:
		if text == "" {
			return QAnswer{}, ""
		}
		addr, err := mail.ParseAddress(text)
		if err != nil || addr.Address != text || len(text) > 254 {
			return QAnswer{}, "invalid"
		}
		return QAnswer{Text: text}, ""
	case QDate:
		if text == "" {
			return QAnswer{}, ""
		}
		if _, err := time.Parse(time.DateOnly, text); err != nil || !qDate.MatchString(text) {
			return QAnswer{}, "invalid"
		}
		return QAnswer{Text: text}, ""
	case QSingle, QDropdown, QMultiple:
		out := QAnswer{}
		for _, c := range a.Choices {
			if slices.Contains(out.Choices, c) {
				continue
			}
			if (c != QOther || !q.Other) && !slices.ContainsFunc(q.Options, func(o QOption) bool { return o.ID == c }) {
				return QAnswer{}, "invalid"
			}
			out.Choices = append(out.Choices, c)
		}
		if q.Type != QMultiple && len(out.Choices) > 1 {
			return QAnswer{}, "invalid"
		}
		if slices.Contains(out.Choices, QOther) {
			out.Other = strings.TrimSpace(a.Other)
			if out.Other == "" {
				return QAnswer{}, "other_required"
			}
			if utf8.RuneCountInString(out.Other) > maxQShortText {
				return QAnswer{}, "too_long"
			}
		}
		if q.Type == QMultiple && len(out.Choices) > 0 {
			n := float64(len(out.Choices))
			if (q.Min != nil && n < *q.Min) || (q.Max != nil && n > *q.Max) {
				return QAnswer{}, "out_of_range"
			}
		}
		return out, ""
	case QYesNo:
		if len(a.Choices) == 0 {
			return QAnswer{}, ""
		}
		return QAnswer{Choices: a.Choices[:1]}, only(len(a.Choices) == 1 && (a.Choices[0] == QYes || a.Choices[0] == QNo))
	case QNumber:
		if a.Number == nil {
			return QAnswer{}, ""
		}
		n := *a.Number
		if math.IsNaN(n) || math.IsInf(n, 0) || (q.Min != nil && n < *q.Min) || (q.Max != nil && n > *q.Max) {
			return QAnswer{}, "out_of_range"
		}
		return QAnswer{Number: &n}, ""
	case QScale:
		if a.Number == nil {
			return QAnswer{}, ""
		}
		n := *a.Number
		lo, hi := scaleRange(q)
		if n != math.Trunc(n) || n < float64(lo) || n > float64(hi) {
			return QAnswer{}, "out_of_range"
		}
		return QAnswer{Number: &n}, ""
	case QFiles:
		out := QAnswer{}
		for _, f := range a.Files {
			if slices.Contains(out.Files, f) {
				continue
			}
			if files == nil || !files(f) {
				return QAnswer{}, "invalid"
			}
			out.Files = append(out.Files, f)
		}
		if len(out.Files) > filesMax(q) {
			return QAnswer{}, "out_of_range"
		}
		return out, ""
	case QConsent:
		return QAnswer{Checked: a.Checked}, ""
	}
	return QAnswer{}, "invalid"
}

// frozenSchemaDiff says whether next changes more than texts of an open questionnaire's form: the
// pages, questions, types, options, limits and conditions were promised to those who answered.
func frozenSchemaDiff(prev, next QSchema) bool {
	if len(prev.Pages) != len(next.Pages) {
		return true
	}
	for i, p := range prev.Pages {
		n := next.Pages[i]
		if p.ID != n.ID || !sameCondition(p.Show, n.Show) || len(p.Questions) != len(n.Questions) {
			return true
		}
		for j, q := range p.Questions {
			x := n.Questions[j]
			if q.ID != x.ID || q.Type != x.Type || q.Required != x.Required || q.Other != x.Other ||
				!sameFloat(q.Min, x.Min) || !sameFloat(q.Max, x.Max) || !sameCondition(q.Show, x.Show) || len(q.Options) != len(x.Options) {
				return true
			}
			for k, o := range q.Options {
				if o.ID != x.Options[k].ID {
					return true
				}
			}
		}
	}
	return false
}

func sameFloat(a, b *float64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func sameCondition(a, b *QCondition) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Question == b.Question && a.Op == b.Op && slices.Equal(a.Values, b.Values)
}
