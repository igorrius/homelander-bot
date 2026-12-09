package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type qEnv struct {
	*pollEnv
	qs *domain.QuestionnaireService
}

func newQEnv(t *testing.T) *qEnv {
	t.Helper()
	p := newPollEnv(t)
	q := &qEnv{pollEnv: p, qs: &domain.QuestionnaireService{R: p.r, Now: p.clock.Now, Modules: p.modules, Region: "UA"}}
	p.modules.Defs = append(p.modules.Defs, on(q.qs.Def()))
	return q
}

// damageForm is a small multi-page survey: windows (with a follow-up when damaged), photos, a phone, a comment.
func damageForm() domain.QSchema {
	return domain.QSchema{Pages: []domain.QPage{
		{ID: "about", Title: "About the premise", Questions: []domain.QQuestion{
			{ID: "premise", Type: domain.QPremise},
			{ID: "phone", Type: domain.QPhone, Title: "Contact phone", Required: true},
			{ID: "windows", Type: domain.QYesNo, Title: "Are the windows damaged?", Required: true},
		}},
		{ID: "windows_page", Title: "Damaged windows", Show: &domain.QCondition{Question: "windows", Op: domain.QOpEquals, Values: []string{"yes"}},
			Questions: []domain.QQuestion{
				{ID: "covered", Type: domain.QYesNo, Title: "Did you cover them yourself?", Required: true},
				{ID: "count", Type: domain.QNumber, Title: "How many?", Min: ptr(1.0), Max: ptr(20.0)},
			}},
		{ID: "more", Questions: []domain.QQuestion{
			{ID: "rooms", Type: domain.QMultiple, Title: "Rooms", Options: []domain.QOption{{ID: "kitchen", Text: "Kitchen"}, {ID: "bedroom", Text: "Bedroom"}}, Other: true},
			{ID: "rate", Type: domain.QScale, Title: "How bad?"},
			{ID: "comment", Type: domain.QLongText, Title: "Comment"},
		}},
	}}
}

func (q *qEnv) create(mod ...func(*domain.QuestionnaireInput)) domain.Questionnaire {
	q.t.Helper()
	in := domain.QuestionnaireInput{Title: ptr("Damage survey"), Schema: ptr(damageForm())}
	for _, m := range mod {
		m(&in)
	}
	x, err := q.qs.Create(ctx, in, q.a)
	q.must(err)
	return x
}

func (q *qEnv) publish(mod ...func(*domain.QuestionnaireInput)) domain.Questionnaire {
	q.t.Helper()
	x := q.create(mod...)
	q.must(q.qs.Publish(ctx, x.ID, q.a))
	got, err := q.qs.Get(ctx, x.ID)
	q.must(err)
	return got
}

func qFieldErr(t *testing.T, err error, field, reason string) {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want a validation error on %s, got %v", field, err)
	}
	if ve.Fields[field] != reason {
		t.Fatalf("%s: want %q, got %v", field, reason, ve.Fields)
	}
}

func TestQuestionnaireDraftMayBeIncompleteButNotPublished(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	s := domain.QSchema{Pages: []domain.QPage{{ID: "p1", Questions: []domain.QQuestion{{ID: "a", Type: domain.QSingle}}}}}
	x := q.create(func(in *domain.QuestionnaireInput) { in.Schema = &s })
	err := q.qs.Publish(ctx, x.ID, q.a)
	qFieldErr(t, err, "pages.0.questions.0.title", "required")
	qFieldErr(t, err, "pages.0.questions.0.options", "required")
}

func TestQuestionnaireSchemaChecks(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	cases := []struct {
		name   string
		schema domain.QSchema
		field  string
		reason string
	}{
		{"bad id", domain.QSchema{Pages: []domain.QPage{{ID: "P 1"}}}, "pages.0.id", "invalid"},
		{"unknown type", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{{ID: "a", Type: "slider"}}}}}, "pages.0.questions.0.type", "invalid"},
		{"duplicate question", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QShortText}, {ID: "a", Type: domain.QShortText}}}}}, "pages.0.questions.1.id", "duplicate"},
		{"condition on a later question", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QShortText, Show: &domain.QCondition{Question: "b", Op: domain.QOpAnswered}},
			{ID: "b", Type: domain.QShortText}}}}}, "pages.0.questions.0.show.question", "invalid"},
		{"condition value not an option", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QYesNo},
			{ID: "b", Type: domain.QShortText, Show: &domain.QCondition{Question: "a", Op: domain.QOpEquals, Values: []string{"maybe"}}}}}}},
			"pages.0.questions.1.show.values", "invalid"},
		{"options on a text", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QShortText, Options: []domain.QOption{{ID: "x", Text: "x"}}}}}}}, "pages.0.questions.0.options", "invalid"},
		{"reserved option id", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QSingle, Options: []domain.QOption{{ID: "other", Text: "x"}}}}}}}, "pages.0.questions.0.options.0.id", "invalid"},
		{"required info", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QInfo, Help: "Read me", Required: true}}}}}, "pages.0.questions.0.required", "invalid"},
		{"too many files", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QFiles, Max: ptr(11.0)}}}}}, "pages.0.questions.0.max", "out_of_range"},
		{"scale too wide", domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
			{ID: "a", Type: domain.QScale, Min: ptr(0.0), Max: ptr(11.0)}}}}}, "pages.0.questions.0.max", "out_of_range"},
	}
	for _, c := range cases {
		_, err := q.qs.Create(ctx, domain.QuestionnaireInput{Title: ptr("T"), Schema: ptr(c.schema)}, q.a)
		if err == nil {
			t.Fatalf("%s: accepted", c.name)
		}
		qFieldErr(t, err, c.field, c.reason)
	}
}

func TestQuestionnaireVisibility(t *testing.T) {
	t.Parallel()
	s := damageForm()
	on := s.Visible(map[string]domain.QAnswer{"windows": {Choices: []string{"yes"}}})
	if !on["covered"] || !on["count"] || !on["comment"] {
		t.Fatalf("windows page hidden: %v", on)
	}
	off := s.Visible(map[string]domain.QAnswer{"windows": {Choices: []string{"no"}}, "covered": {Choices: []string{"yes"}}})
	if off["covered"] || off["count"] || !off["comment"] {
		t.Fatalf("windows page shown: %v", off)
	}
}

func TestQuestionnaireByPremise(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	olena := q.resident("+380501000001", q.house, 5, q.owner)
	petro := q.resident("+380501000002", q.house, 5, q.tenant)
	other := q.resident("+380501000003", q.houseB, 1, q.owner)
	x := q.publish(func(in *domain.QuestionnaireInput) { in.HouseIDs = ptr([]int64{q.house.ID}) })

	units, err := q.qs.Units(ctx, x, olena.ID)
	q.must(err)
	flat := q.unit(q.house, 5)
	if len(units) != 1 || units[0].Unit != flat {
		t.Fatalf("units = %+v", units)
	}
	if u, _ := q.qs.Units(ctx, x, other.ID); len(u) != 0 {
		t.Fatalf("a resident of another house may answer: %+v", u)
	}
	st, err := q.qs.Stats(ctx, x)
	q.must(err)
	if st.Audience != 1 {
		t.Fatalf("audience = %d, want the one flat", st.Audience)
	}

	// Missing required answers are refused on submit, kept in a draft.
	_, err = q.qs.Respond(ctx, x.ID, olena.ID, domain.ResponseInput{Unit: flat, Submit: true,
		Answers: map[string]domain.QAnswer{"windows": {Choices: []string{"yes"}}}})
	qFieldErr(t, err, "answers.phone", "required")
	qFieldErr(t, err, "answers.covered", "required")
	d, err := q.qs.Respond(ctx, x.ID, olena.ID, domain.ResponseInput{Unit: flat,
		Answers: map[string]domain.QAnswer{"windows": {Choices: []string{"yes"}}}})
	q.must(err)
	if d.State != domain.QRDraft {
		t.Fatalf("state = %s", d.State)
	}

	// A co-resident finishes it; hidden answers are dropped and the phone is normalised.
	r, err := q.qs.Respond(ctx, x.ID, petro.ID, domain.ResponseInput{Unit: flat, Submit: true, Via: "cabinet",
		Answers: map[string]domain.QAnswer{"phone": {Text: "050 123 45 67"}, "windows": {Choices: []string{"no"}},
			"covered": {Choices: []string{"yes"}}, "rooms": {Choices: []string{"kitchen", "other"}, Other: "Hall"},
			"rate": {Number: ptr(4.0)}}})
	q.must(err)
	if r.State != domain.QRSubmitted || *r.By != petro.ID || r.Answers["phone"].Text != "+380501234567" {
		t.Fatalf("response = %+v", r)
	}
	if _, ok := r.Answers["covered"]; ok {
		t.Fatal("an answer to a hidden question was kept")
	}
	if r.PremiseID == nil || *r.PremiseID != flat.PremiseID {
		t.Fatalf("premise = %v", r.PremiseID)
	}
	if q.auditCount(domain.ActQuestionnaireAnswered) != 1 {
		t.Fatal("submission not audited")
	}
	st, _ = q.qs.Stats(ctx, x)
	if st.Submitted != 1 || st.Drafts != 0 {
		t.Fatalf("stats = %+v", st)
	}
	mine, err := q.qs.MyResponse(ctx, x, olena.ID, flat)
	q.must(err)
	if mine.ID != r.ID {
		t.Fatal("the co-resident does not see the flat's response")
	}

	// Not someone else's flat.
	_, err = q.qs.Respond(ctx, x.ID, other.ID, domain.ResponseInput{Unit: flat})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("err = %v", err)
	}
}

func TestQuestionnaireAnswerChecks(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	u := q.resident("+380501000001", q.house, 5, q.owner)
	x := q.publish()
	flat := q.unit(q.house, 5)
	bad := []struct {
		a      map[string]domain.QAnswer
		field  string
		reason string
	}{
		{map[string]domain.QAnswer{"phone": {Text: "call me"}}, "answers.phone", "invalid"},
		{map[string]domain.QAnswer{"windows": {Choices: []string{"maybe"}}}, "answers.windows", "invalid"},
		{map[string]domain.QAnswer{"windows": {Choices: []string{"yes"}}, "count": {Number: ptr(21.0)}}, "answers.count", "out_of_range"},
		{map[string]domain.QAnswer{"rooms": {Choices: []string{"garage"}}}, "answers.rooms", "invalid"},
		{map[string]domain.QAnswer{"rooms": {Choices: []string{"other"}}}, "answers.rooms", "other_required"},
		{map[string]domain.QAnswer{"rate": {Number: ptr(2.5)}}, "answers.rate", "out_of_range"},
	}
	for _, b := range bad {
		_, err := q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: flat, Answers: b.a})
		qFieldErr(t, err, b.field, b.reason)
	}
}

func TestQuestionnaireEditingAndClosing(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	u := q.resident("+380501000001", q.house, 5, q.owner)
	x := q.publish(func(in *domain.QuestionnaireInput) {
		in.AllowEdit = ptr(false)
		in.EndsAt = ptr(q.clock.t.Add(48 * time.Hour))
	})
	flat := q.unit(q.house, 5)
	answers := map[string]domain.QAnswer{"phone": {Text: "+380501234567"}, "windows": {Choices: []string{"no"}}}
	_, err := q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: flat, Answers: answers, Submit: true})
	q.must(err)
	if _, err := q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: flat, Answers: answers, Submit: true}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a submitted response changed without editing allowed: %v", err)
	}

	q.clock.Advance(49 * time.Hour)
	if _, err := q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: q.unit(q.house, 5)}); !errors.Is(err, domain.ErrQuestionnaireClosed) {
		t.Fatalf("answered after the end: %v", err)
	}
	n, err := q.qs.CloseDue(ctx)
	q.must(err)
	got, _ := q.qs.Get(ctx, x.ID)
	if n != 1 || got.State != domain.QClosed {
		t.Fatalf("closed %d, state %s", n, got.State)
	}
}

func TestQuestionnaireOpenFormKeepsItsShape(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	x := q.publish()
	s := damageForm()
	s.Pages[0].Questions[1].Title = "Phone of someone who can let us in"
	if _, err := q.qs.Update(ctx, x.ID, domain.QuestionnaireInput{Schema: &s}, q.a); err != nil {
		t.Fatalf("a text change refused: %v", err)
	}
	s.Pages[0].Questions[1].Required = false
	_, err := q.qs.Update(ctx, x.ID, domain.QuestionnaireInput{Schema: &s}, q.a)
	qFieldErr(t, err, "schema", "frozen")
	_, err = q.qs.Update(ctx, x.ID, domain.QuestionnaireInput{Audience: ptr(domain.QByPerson)}, q.a)
	qFieldErr(t, err, "audience", "frozen")
	if err := q.qs.Delete(ctx, x.ID, q.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("an open questionnaire deleted: %v", err)
	}
	dup, err := q.qs.Duplicate(ctx, x.ID, q.a)
	q.must(err)
	if dup.State != domain.QDraft || len(dup.Schema.Pages) != 3 {
		t.Fatalf("duplicate = %+v", dup)
	}
}

func TestQuestionnaireByLabelsAndPerson(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	board := q.mkLabel("board")
	a := q.resident("+380501000001", q.house, 5, q.owner)
	b := q.resident("+380501000002", q.house, 6, q.owner)
	q.bind(board, domain.LabelTarget{Type: domain.TargetUser, ID: b.ID})

	byLabel := q.publish(func(in *domain.QuestionnaireInput) {
		in.Audience = ptr(domain.QByLabels)
		in.TargetLabelIDs = ptr([]int64{board.ID})
	})
	if u, _ := q.qs.Units(ctx, byLabel, a.ID); len(u) != 0 {
		t.Fatalf("someone without the label answers: %+v", u)
	}
	u, err := q.qs.Units(ctx, byLabel, b.ID)
	q.must(err)
	if len(u) != 1 || u[0].Unit != (domain.PollUnit{UserID: b.ID}) || u[0].PremiseID != q.apt(q.house, 6) {
		t.Fatalf("units = %+v", u)
	}

	byPerson := q.publish(func(in *domain.QuestionnaireInput) { in.Audience = ptr(domain.QByPerson) })
	st, err := q.qs.Stats(ctx, byPerson)
	q.must(err)
	if st.Audience != 2 {
		t.Fatalf("audience = %d, want both residents", st.Audience)
	}

	_, err = q.qs.Create(ctx, domain.QuestionnaireInput{Title: ptr("T"), Schema: ptr(damageForm()), Audience: ptr(domain.QByLabels)}, q.a)
	q.must(err)
	x, _, _ := q.qs.List(ctx, "drafts", 10, 0)
	err = q.qs.Publish(ctx, x[0].ID, q.a)
	qFieldErr(t, err, "targetLabelIds", "required")
}
