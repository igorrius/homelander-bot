package domain

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// QuestionnairesCode is the questionnaires module's code.
const QuestionnairesCode = "questionnaires"

// QuestionnaireTarget is the audit target of a questionnaire.
func QuestionnaireTarget(id int64) string { return "questionnaire:" + strconv.FormatInt(id, 10) }

// QuestionnaireInput is a questionnaire's settings; nil fields stay as they are.
type QuestionnaireInput struct {
	Title, Description *string
	Schema             *QSchema
	Audience           *QAudience
	HouseIDs           *[]int64
	EntranceIDs        *[]int64
	StatusIDs          *[]int64
	PremiseTypes       *[]PremiseType
	TargetLabelIDs     *[]int64
	LabelIDs           *[]int64
	AllowEdit          *bool
	ResultsVisible     *bool
	AnnounceOnly       *bool
	// EndsAt: a zero time clears the end.
	EndsAt *time.Time
}

// QuestionnaireService runs questionnaires: admins build a form and choose who fills it in,
// residents answer for their premise or for themselves, admins read the responses.
type QuestionnaireService struct {
	R   Repos
	Now Clock
	// Modules says whether the module is on.
	Modules *ModuleService
	// Region is the default phone region, for phone answers.
	Region string
	// Store keeps the photos and files of answers; nil takes no files.
	Store DocumentStore
	// FileAdded wakes the document backup after an upload; may be nil.
	FileAdded func()
	// RemoveBackup removes a deleted file's backup copy where that can be done (S3); may be nil.
	RemoveBackup func(ctx context.Context, d Document) error

	// Messages (#289); a nil Notifier sends nothing.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	PublicURL     string
	// Location is the time zone of dates in messages; nil: the server's.
	Location *time.Location
	// BotURL is the bot's t.me address for the "Fill in" deep link; nil or "": the cabinet address.
	BotURL func() string
	// LoginLink mints a one-time login link to a cabinet path; Messengers send it at once.
	LoginLink  func(ctx context.Context, userID int64, next string) (string, error)
	Messengers Messengers
	// Events hands questionnaire events to the modules (after the transaction); may be nil.
	Events func(ctx context.Context, topic string, payload map[string]any)
}

// Def is the questionnaires module's registry entry.
func (s *QuestionnaireService) Def() ModuleDef {
	return ModuleDef{Code: QuestionnairesCode, NameKey: "modules.questionnaires.name",
		DescriptionKey: "modules.questionnaires.description",
		Nav:            []ModuleNav{{Key: "questionnaires", Path: "/my/questionnaires", LabelKey: "cabinet.nav.questionnaires", Icon: "form"}}}
}

func (s *QuestionnaireService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: QuestionnaireTarget(id), Details: a.AuditDetails(details), IP: a.IP})
}

// apply copies the set fields of in into q and returns their names (the input's JSON names) when they differ.
func (in QuestionnaireInput) apply(q *Questionnaire) []string {
	var changed []string
	set := func(name string, differs bool, do func()) {
		if differs {
			changed = append(changed, name)
			do()
		}
	}
	idsDiffer := func(dst *[]int64, src *[]int64) bool { return src != nil && !slices.Equal(uniqueIDs(*src), *dst) }
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		set("title", t != q.Title, func() { q.Title = t })
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		set("description", d != q.Description, func() { q.Description = d })
	}
	if in.Schema != nil {
		s := normalizeSchema(*in.Schema)
		set("schema", !schemaEqual(s, q.Schema), func() { q.Schema = s })
	}
	if in.Audience != nil {
		set("audience", *in.Audience != q.Audience, func() { q.Audience = *in.Audience })
	}
	for _, f := range []struct {
		name string
		src  *[]int64
		dst  *[]int64
	}{{"houseIds", in.HouseIDs, &q.HouseIDs}, {"entranceIds", in.EntranceIDs, &q.EntranceIDs}, {"statusIds", in.StatusIDs, &q.StatusIDs},
		{"targetLabelIds", in.TargetLabelIDs, &q.TargetLabelIDs}, {"labelIds", in.LabelIDs, &q.LabelIDs}} {
		set(f.name, idsDiffer(f.dst, f.src), func() { *f.dst = uniqueIDs(*f.src) })
	}
	if in.PremiseTypes != nil {
		ts := slices.Compact(slices.Sorted(slices.Values(*in.PremiseTypes)))
		set("premiseTypes", !slices.Equal(ts, q.PremiseTypes), func() { q.PremiseTypes = ts })
	}
	if in.AllowEdit != nil {
		set("allowEdit", *in.AllowEdit != q.AllowEdit, func() { q.AllowEdit = *in.AllowEdit })
	}
	if in.ResultsVisible != nil {
		set("resultsVisible", *in.ResultsVisible != q.ResultsVisible, func() { q.ResultsVisible = *in.ResultsVisible })
	}
	if in.AnnounceOnly != nil {
		set("announceOnly", *in.AnnounceOnly != q.AnnounceOnly, func() { q.AnnounceOnly = *in.AnnounceOnly })
	}
	if in.EndsAt != nil {
		var end *time.Time
		if !in.EndsAt.IsZero() {
			end = ptrTo(in.EndsAt.UTC())
		}
		set("endsAt", !equalTimePtr(end, q.EndsAt), func() { q.EndsAt = end })
	}
	return changed
}

func equalTimePtr(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

// normalizeSchema trims texts and gives empty lists, so equal forms compare equal.
func normalizeSchema(s QSchema) QSchema {
	out := QSchema{Pages: make([]QPage, 0, len(s.Pages))}
	for _, p := range s.Pages {
		p.Title, p.Description = strings.TrimSpace(p.Title), strings.TrimSpace(p.Description)
		qs := make([]QQuestion, 0, len(p.Questions))
		for _, q := range p.Questions {
			q.Title, q.Help, q.Unit = strings.TrimSpace(q.Title), strings.TrimSpace(q.Help), strings.TrimSpace(q.Unit)
			q.MinLabel, q.MaxLabel = strings.TrimSpace(q.MinLabel), strings.TrimSpace(q.MaxLabel)
			opts := make([]QOption, 0, len(q.Options))
			for _, o := range q.Options {
				o.Text = strings.TrimSpace(o.Text)
				opts = append(opts, o)
			}
			q.Options = opts
			if len(opts) == 0 {
				q.Options = nil
			}
			qs = append(qs, q)
		}
		p.Questions = qs
		out.Pages = append(out.Pages, p)
	}
	return out
}

func schemaEqual(a, b QSchema) bool {
	if len(a.Pages) != len(b.Pages) {
		return false
	}
	for i, p := range a.Pages {
		x := b.Pages[i]
		if p.ID != x.ID || p.Title != x.Title || p.Description != x.Description || !sameCondition(p.Show, x.Show) ||
			len(p.Questions) != len(x.Questions) {
			return false
		}
		for j, q := range p.Questions {
			y := x.Questions[j]
			if q.ID != y.ID || q.Type != y.Type || q.Title != y.Title || q.Help != y.Help || q.Required != y.Required ||
				q.Other != y.Other || !sameFloat(q.Min, y.Min) || !sameFloat(q.Max, y.Max) || q.Unit != y.Unit ||
				q.MinLabel != y.MinLabel || q.MaxLabel != y.MaxLabel || !sameCondition(q.Show, y.Show) || !slices.Equal(q.Options, y.Options) {
				return false
			}
		}
	}
	return true
}

// check validates a questionnaire; publishing also asks for a complete form and a future end.
func (s *QuestionnaireService) check(ctx context.Context, q *Questionnaire, publishing bool) error {
	v := validation{}
	switch n := utf8.RuneCountInString(q.Title); {
	case n == 0:
		v.add("title", "required")
	case n > maxQTitle:
		v.add("title", "too_long")
	}
	if utf8.RuneCountInString(q.Description) > maxQDescription {
		v.add("description", "too_long")
	}
	checkForm(q.Schema, publishing, v)
	if !q.Audience.Valid() {
		v.add("audience", "invalid")
	}
	for _, id := range q.HouseIDs {
		if _, err := s.R.Houses.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("houseIds", "invalid")
		} else if err != nil {
			return err
		}
	}
	for _, id := range q.EntranceIDs {
		if _, err := s.R.Entrances.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("entranceIds", "invalid")
		} else if err != nil {
			return err
		}
	}
	for _, id := range q.StatusIDs {
		if _, err := s.R.Statuses.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("statusIds", "invalid")
		} else if err != nil {
			return err
		}
	}
	for _, t := range q.PremiseTypes {
		if !t.Valid() {
			v.add("premiseTypes", "invalid")
		}
	}
	for _, f := range []struct {
		name string
		ids  []int64
	}{{"targetLabelIds", q.TargetLabelIDs}, {"labelIds", q.LabelIDs}} {
		if _, err := checkLabelIDs(ctx, s.R, f.name, f.ids); err != nil {
			var ve *ValidationError
			if !errors.As(err, &ve) {
				return err
			}
			v.add(f.name, ve.Fields[f.name])
		}
	}
	if publishing && q.Audience == QByLabels && len(q.TargetLabelIDs) == 0 {
		v.add("targetLabelIds", "required")
	}
	if publishing && q.AnnounceOnly && len(q.LabelIDs) == 0 {
		v.add("labelIds", "required") // announced nowhere and invited nobody: no one would hear of it
	}
	now := s.Now()
	if q.EndsAt != nil && publishing {
		switch {
		case !q.EndsAt.After(now):
			v.add("endsAt", "past")
		case q.EndsAt.After(now.Add(maxQDuration)):
			v.add("endsAt", "out_of_range")
		}
	}
	return v.err()
}

// Create adds a draft: one response per premise, editable until closing, results for admins only.
func (s *QuestionnaireService) Create(ctx context.Context, in QuestionnaireInput, a Actor) (Questionnaire, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return Questionnaire{}, err
	}
	now := s.Now()
	q := Questionnaire{Audience: QByPremise, AllowEdit: true, State: QDraft, Schema: QSchema{Pages: []QPage{}},
		HouseIDs: []int64{}, EntranceIDs: []int64{}, StatusIDs: []int64{}, PremiseTypes: slices.Clone(DefaultVotingTypes),
		TargetLabelIDs: []int64{}, LabelIDs: []int64{}, CreatedBy: a.UserID, UpdatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
	in.apply(&q)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.check(ctx, &q, false); err != nil {
			return err
		}
		if err := s.R.Questionnaires.Create(ctx, &q); err != nil {
			return err
		}
		return s.audit(ctx, a, ActQuestionnaireCreated, q.ID, map[string]any{"title": q.Title})
	})
	return q, err
}

// qOpenEditable are the fields an open questionnaire may still change; its form only in its texts.
var qOpenEditable = map[string]bool{"title": true, "description": true, "schema": true, "endsAt": true,
	"allowEdit": true, "resultsVisible": true, "labelIds": true}

// Update changes a questionnaire. A draft changes freely; an open one its texts, its end, the
// editing and results switches and where announcements go: who answers and what was asked stays.
func (s *QuestionnaireService) Update(ctx context.Context, id int64, in QuestionnaireInput, a Actor) (Questionnaire, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return Questionnaire{}, err
	}
	var q Questionnaire
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if q, err = s.R.Questionnaires.Get(ctx, id); err != nil {
			return err
		}
		if q.State != QDraft && q.State != QOpen {
			return ErrConflict
		}
		before := q
		changed := in.apply(&q)
		if len(changed) == 0 {
			return nil
		}
		if q.State == QOpen {
			v := validation{}
			for _, f := range changed {
				if !qOpenEditable[f] {
					v.add(f, "frozen")
				}
			}
			if slices.Contains(changed, "schema") && frozenSchemaDiff(before.Schema, q.Schema) {
				v.add("schema", "frozen")
			}
			if err := v.err(); err != nil {
				return err
			}
			if err := s.check(ctx, &q, true); err != nil {
				return err
			}
		} else if err := s.check(ctx, &q, false); err != nil {
			return err
		}
		q.UpdatedBy, q.UpdatedAt = a.UserID, s.Now()
		if err := s.R.Questionnaires.Update(ctx, &q); err != nil {
			return err
		}
		return s.audit(ctx, a, ActQuestionnaireUpdated, id, map[string]any{"fields": changed})
	})
	return q, err
}

// Validate checks a questionnaire as publishing would, without changing it.
func (s *QuestionnaireService) Validate(ctx context.Context, id int64) error {
	q, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.check(ctx, &q, true)
}

// Publish opens a draft for answers.
func (s *QuestionnaireService) Publish(ctx context.Context, id int64, a Actor) error {
	return s.transition(ctx, id, a, func(ctx context.Context, q *Questionnaire) (string, map[string]any, error) {
		if q.State != QDraft {
			return "", nil, ErrConflict
		}
		if err := s.check(ctx, q, true); err != nil {
			return "", nil, err
		}
		now := s.Now()
		q.State, q.PublishedAt = QOpen, &now
		return ActQuestionnairePublished, nil, nil
	})
}

// Close stops taking answers now.
func (s *QuestionnaireService) Close(ctx context.Context, id int64, a Actor) error {
	return s.transition(ctx, id, a, func(ctx context.Context, q *Questionnaire) (string, map[string]any, error) {
		if q.State != QOpen {
			return "", nil, ErrConflict
		}
		now := s.Now()
		q.State, q.ClosedAt = QClosed, &now
		return ActQuestionnaireClosed, nil, nil
	})
}

// Cancel stops an open questionnaire with a reason; its answers stay for admins.
func (s *QuestionnaireService) Cancel(ctx context.Context, id int64, reason string, a Actor) error {
	reason = strings.TrimSpace(reason)
	switch n := utf8.RuneCountInString(reason); {
	case n == 0:
		return &ValidationError{Fields: map[string]string{"reason": "required"}}
	case n > maxQReason:
		return &ValidationError{Fields: map[string]string{"reason": "too_long"}}
	}
	return s.transition(ctx, id, a, func(ctx context.Context, q *Questionnaire) (string, map[string]any, error) {
		if q.State != QOpen {
			return "", nil, ErrConflict
		}
		now := s.Now()
		q.State, q.ClosedAt, q.CancelReason = QCancelled, &now, reason
		return ActQuestionnaireCancelled, map[string]any{"reason": reason}, nil
	})
}

func (s *QuestionnaireService) transition(ctx context.Context, id int64, a Actor,
	do func(ctx context.Context, q *Questionnaire) (string, map[string]any, error)) error {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		q, err := s.R.Questionnaires.Get(ctx, id)
		if err != nil {
			return err
		}
		action, details, err := do(ctx, &q)
		if err != nil {
			return err
		}
		q.UpdatedBy, q.UpdatedAt = a.UserID, s.Now()
		if err := s.R.Questionnaires.Update(ctx, &q); err != nil {
			return err
		}
		if err := s.audit(ctx, a, action, id, details); err != nil {
			return err
		}
		switch action {
		case ActQuestionnairePublished:
			return s.opened(ctx, q)
		case ActQuestionnaireClosed, ActQuestionnaireCancelled:
			return s.ended(ctx, q)
		}
		return nil
	})
}

// Delete removes a draft; a published questionnaire can only be closed or cancelled.
func (s *QuestionnaireService) Delete(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		q, err := s.R.Questionnaires.Get(ctx, id)
		if err != nil {
			return err
		}
		if q.State != QDraft {
			return ErrConflict
		}
		if err := s.R.Questionnaires.Delete(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActQuestionnaireDeleted, id, map[string]any{"title": q.Title})
	})
}

// Duplicate makes a new draft with another questionnaire's form and settings (not its answers or end).
func (s *QuestionnaireService) Duplicate(ctx context.Context, id int64, a Actor) (Questionnaire, error) {
	src, err := s.Get(ctx, id)
	if err != nil {
		return Questionnaire{}, err
	}
	title := src.Title
	if r := []rune(title); len(r) > maxQTitle-2 {
		title = string(r[:maxQTitle-2])
	}
	title += " 2"
	return s.Create(ctx, QuestionnaireInput{Title: &title, Description: &src.Description, Schema: &src.Schema,
		Audience: &src.Audience, HouseIDs: &src.HouseIDs, EntranceIDs: &src.EntranceIDs, StatusIDs: &src.StatusIDs,
		PremiseTypes: &src.PremiseTypes, TargetLabelIDs: &src.TargetLabelIDs, LabelIDs: &src.LabelIDs,
		AllowEdit: &src.AllowEdit, ResultsVisible: &src.ResultsVisible, AnnounceOnly: &src.AnnounceOnly}, a)
}

// Get returns a questionnaire.
func (s *QuestionnaireService) Get(ctx context.Context, id int64) (Questionnaire, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return Questionnaire{}, err
	}
	return s.R.Questionnaires.Get(ctx, id)
}

// QuestionnaireTabStates are the states of each list tab.
var QuestionnaireTabStates = map[string][]QState{
	"drafts":   {QDraft},
	"open":     {QOpen},
	"finished": {QClosed, QCancelled},
	"":         nil,
}

// List returns the questionnaires of a tab (drafts, open, finished, "" = all), newest first.
func (s *QuestionnaireService) List(ctx context.Context, tab string, limit, offset int) ([]Questionnaire, int, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return nil, 0, err
	}
	states, ok := QuestionnaireTabStates[tab]
	if !ok {
		return nil, 0, &ValidationError{Fields: map[string]string{"tab": "invalid"}}
	}
	return s.R.Questionnaires.List(ctx, states, limit, offset)
}

// asPoll is the questionnaire's scope in the shape the polls' eligibility reads.
func (q Questionnaire) asPoll(statuses []int64) Poll {
	p := Poll{HouseIDs: q.HouseIDs, EntranceIDs: q.EntranceIDs, StatusIDs: q.StatusIDs, PremiseTypes: q.PremiseTypes, Count: CountApartment}
	if len(p.StatusIDs) == 0 {
		p.StatusIDs = statuses
	}
	if q.Audience != QByPremise {
		p.Count = CountPerson
	}
	return p
}

// unitsFor are the units a user answers for in q, with the premise each is about.
func (s *QuestionnaireService) unitsFor(q Questionnaire, u User, rs []Residency, labels []int64, statuses []int64) []EligibleUnit {
	if q.Audience == QByLabels {
		if u.Status != StatusActive || !slices.ContainsFunc(labels, func(id int64) bool { return slices.Contains(q.TargetLabelIDs, id) }) {
			return nil
		}
		e := EligibleUnit{Unit: PollUnit{UserID: u.ID}}
		if len(rs) > 0 {
			sorted := slices.Clone(rs)
			slices.SortFunc(sorted, func(a, b Residency) int {
				if a.HouseID != b.HouseID {
					return cmp.Compare(a.HouseID, b.HouseID)
				}
				return cmp.Compare(PremiseSortKey(a.Number), PremiseSortKey(b.Number))
			})
			e.PremiseID = sorted[0].PremiseID
		}
		return []EligibleUnit{e}
	}
	return eligibleIn(q.asPoll(statuses), u, rs)
}

func (s *QuestionnaireService) statusIDs(ctx context.Context) ([]int64, error) {
	sts, err := s.R.Statuses.List(ctx, true)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(sts))
	for _, st := range sts {
		ids = append(ids, st.ID)
	}
	return ids, nil
}

func (s *QuestionnaireService) residencies(ctx context.Context, userID int64) ([]Residency, error) {
	var (
		rs  []Residency
		err error
	)
	if userID == 0 {
		rs, err = s.R.Residencies.List(ctx)
	} else {
		rs, err = s.R.Residencies.ListByUser(ctx, userID)
	}
	if err != nil {
		return nil, err
	}
	return WithProxyRights(ctx, s.R, s.Now(), rs)
}

// Units returns the units this user answers for in q now (none when they are not in its audience).
func (s *QuestionnaireService) Units(ctx context.Context, q Questionnaire, userID int64) ([]EligibleUnit, error) {
	u, err := s.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rs, err := s.residencies(ctx, userID)
	if err != nil {
		return nil, err
	}
	labels, err := s.R.Labels.LabelsOf(ctx, LabelTarget{Type: TargetUser, ID: userID})
	if err != nil {
		return nil, err
	}
	statuses, err := s.statusIDs(ctx)
	if err != nil {
		return nil, err
	}
	return s.unitsFor(q, u, rs, labels, statuses), nil
}

// Audience returns every unit that answers q now, each once, by key.
func (s *QuestionnaireService) Audience(ctx context.Context, q Questionnaire) ([]EligibleUnit, error) {
	f := UserFilter{Status: ptrTo(StatusActive)}
	if q.Audience != QByLabels {
		f.IsResident = ptrTo(true)
	}
	users, _, err := s.R.Users.List(ctx, f)
	if err != nil {
		return nil, err
	}
	all, err := s.residencies(ctx, 0)
	if err != nil {
		return nil, err
	}
	byUser := map[int64][]Residency{}
	for _, r := range all {
		byUser[r.UserID] = append(byUser[r.UserID], r)
	}
	statuses, err := s.statusIDs(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[PollUnit]bool{}
	var out []EligibleUnit
	for _, u := range users {
		var labels []int64
		if q.Audience == QByLabels {
			if labels, err = s.R.Labels.LabelsOf(ctx, LabelTarget{Type: TargetUser, ID: u.ID}); err != nil {
				return nil, err
			}
		}
		for _, e := range s.unitsFor(q, u, byUser[u.ID], labels, statuses) {
			if !seen[e.Unit] {
				seen[e.Unit] = true
				out = append(out, e)
			}
		}
	}
	slices.SortFunc(out, func(a, b EligibleUnit) int { return strings.Compare(a.Unit.Key(), b.Unit.Key()) })
	return out, nil
}

// ResponseInput is what a respondent sends: the unit they answer for and the answers so far.
type ResponseInput struct {
	Unit    PollUnit
	Answers map[string]QAnswer
	// Submit finishes the response (every shown required question answered); false keeps a draft.
	Submit bool
	Via    string
}

// Respond saves a user's answers for one of their units. A submitted response changes only
// while the questionnaire allows editing; a draft can always be saved again until closing.
func (s *QuestionnaireService) Respond(ctx context.Context, qid, userID int64, in ResponseInput) (QResponse, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return QResponse{}, err
	}
	var (
		out  QResponse
		gone []string
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		q, err := s.R.Questionnaires.Get(ctx, qid)
		if err != nil {
			return err
		}
		now := s.Now()
		if q.State != QOpen || (q.EndsAt != nil && !now.Before(*q.EndsAt)) {
			return ErrQuestionnaireClosed
		}
		units, err := s.Units(ctx, q, userID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(units, func(e EligibleUnit) bool { return e.Unit == in.Unit })
		if i < 0 {
			return ErrForbidden
		}
		prev, err := s.R.Questionnaires.Response(ctx, qid, in.Unit)
		switch {
		case errors.Is(err, ErrNotFound):
			prev = QResponse{QuestionnaireID: qid, Unit: in.Unit, CreatedAt: now, State: QRDraft}
		case err != nil:
			return err
		case prev.State == QRSubmitted && !q.AllowEdit:
			return ErrConflict
		}
		files, err := s.unitFiles(ctx, qid, in.Unit)
		if err != nil {
			return err
		}
		known := func(name string) bool {
			return slices.ContainsFunc(files, func(f QFile) bool { return f.StoredName == name })
		}
		answers, err := cleanAnswers(q.Schema, in.Answers, in.Submit, func(raw string) (string, error) {
			return NormalizePhone(raw, s.Region)
		}, known)
		if err != nil {
			return err
		}
		r := prev
		r.Answers, r.By, r.Via, r.UpdatedAt = answers, &userID, in.Via, now
		if p := units[i].PremiseID; p != 0 {
			r.PremiseID = &p
		}
		action := ActQuestionnaireAnswered
		if in.Submit {
			if prev.State == QRSubmitted {
				action = ActQuestionnaireAnswerChanged
			}
			r.State, r.SubmittedAt = QRSubmitted, &now
		} else if prev.State == QRSubmitted {
			// A submitted response stays submitted: saving it again re-checks it as a submission.
			return &ValidationError{Fields: map[string]string{"submit": "required"}}
		}
		if err := s.R.Questionnaires.SaveResponse(ctx, &r); err != nil {
			return err
		}
		if gone, err = s.dropUnused(ctx, files, answers); err != nil {
			return err
		}
		out = r
		if !in.Submit {
			return nil
		}
		if err := s.audit(ctx, Actor{UserID: &userID}, action, qid, map[string]any{"unit": in.Unit.Key()}); err != nil {
			return err
		}
		payload := map[string]any{"id": qid, "unit": in.Unit.Key(), "changed": action == ActQuestionnaireAnswerChanged}
		if r.PremiseID != nil {
			payload["premiseId"] = *r.PremiseID
		}
		s.emit(ctx, QEventResponse, payload)
		return nil
	})
	if err == nil && s.Store != nil {
		for _, n := range gone {
			_ = s.Store.Remove(n)
		}
	}
	return out, err
}

// MyResponse returns a user's response for one of their units; ErrForbidden when the unit isn't theirs.
func (s *QuestionnaireService) MyResponse(ctx context.Context, q Questionnaire, userID int64, unit PollUnit) (QResponse, error) {
	units, err := s.Units(ctx, q, userID)
	if err != nil {
		return QResponse{}, err
	}
	if !slices.ContainsFunc(units, func(e EligibleUnit) bool { return e.Unit == unit }) {
		return QResponse{}, ErrForbidden
	}
	return s.R.Questionnaires.Response(ctx, q.ID, unit)
}

// QStats is how far a questionnaire got.
type QStats struct {
	Audience  int // units that answer it now
	Submitted int
	Drafts    int
}

// Stats counts a questionnaire's audience and responses.
func (s *QuestionnaireService) Stats(ctx context.Context, q Questionnaire) (QStats, error) {
	units, err := s.Audience(ctx, q)
	if err != nil {
		return QStats{}, err
	}
	sub, dr, err := s.R.Questionnaires.CountResponses(ctx, q.ID)
	return QStats{Audience: len(units), Submitted: sub, Drafts: dr}, err
}

// Responses returns a questionnaire's responses (admins).
func (s *QuestionnaireService) Responses(ctx context.Context, id int64) ([]QResponse, error) {
	if err := s.Modules.Require(ctx, QuestionnairesCode); err != nil {
		return nil, err
	}
	return s.R.Questionnaires.Responses(ctx, id)
}

// CloseDue closes the open questionnaires whose end has come and returns how many.
func (s *QuestionnaireService) CloseDue(ctx context.Context) (int, error) {
	if on, err := s.Modules.Enabled(ctx, QuestionnairesCode); err != nil || !on {
		return 0, err
	}
	due, err := s.R.Questionnaires.Due(ctx, s.Now())
	if err != nil {
		return 0, err
	}
	n := 0
	for _, q := range due {
		err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			cur, err := s.R.Questionnaires.Get(ctx, q.ID)
			if err != nil || cur.State != QOpen {
				return err
			}
			now := s.Now()
			cur.State, cur.ClosedAt, cur.UpdatedAt = QClosed, &now, now
			if err := s.R.Questionnaires.Update(ctx, &cur); err != nil {
				return err
			}
			n++
			if err := s.audit(ctx, Actor{}, ActQuestionnaireClosed, q.ID, map[string]any{"reason": "ended"}); err != nil {
				return err
			}
			return s.ended(ctx, cur)
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// RunQuestionnaireTimer closes questionnaires as their end comes, once a minute, until ctx is done.
func RunQuestionnaireTimer(ctx context.Context, s *QuestionnaireService, log *slog.Logger) {
	tk := time.NewTicker(time.Minute)
	defer tk.Stop()
	for {
		if _, err := s.CloseDue(ctx); err != nil && ctx.Err() == nil {
			log.Warn("questionnaires round failed", "err", err)
		}
		if _, err := s.RemindDue(ctx); err != nil && ctx.Err() == nil {
			log.Warn("questionnaire reminders failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
