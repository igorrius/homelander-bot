package domain

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// MeetingService is the general meetings module.
type MeetingService struct {
	R       Repos
	Now     func() time.Time
	Modules *ModuleService
	Files   *FileService
	// Draw draws the sheets; nil: none.
	Draw SheetDrawer
	// Cards draws the pictures of the reports sent to chats; nil: none are sent.
	Cards         ReportDrawer
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// Signatures signs the sheets made in the cabinet; nil, or its module off: only paper sheets.
	Signatures *SignatureService
	// Notifier sends the voters the bot's messages (nil: none); PublicURL makes their links.
	Notifier  *Notifier
	PublicURL string
	// Location is the community's time zone (nil: the server's); it says which day today is.
	Location *time.Location
}

// Def is the module's registry entry: off by default.
func (s *MeetingService) Def() ModuleDef {
	return ModuleDef{Code: MeetingsCode, NameKey: "modules.meetings.name", DescriptionKey: "modules.meetings.description",
		Nav: []ModuleNav{{Key: "meetings", Path: "/my/meetings", LabelKey: "cabinet.nav.meetings", Icon: "ballot"}}}
}

// meetingFilesQuota caps the files of all meetings together.
var meetingFilesQuota = FileUsage{Files: 1000, Bytes: 1 << 30}

func (s *MeetingService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: MeetingTarget(id), Details: a.AuditDetails(details), IP: a.IP})
}

func (s *MeetingService) lang(ctx context.Context, want string) string {
	def := "en"
	if s.DefaultLocale != nil {
		def = s.DefaultLocale(ctx)
	}
	if want == "" {
		want = def
	}
	if s.I18n == nil {
		return want
	}
	return s.I18n.Pick(want, def)
}

func (s *MeetingService) t(loc, id string) string {
	if s.I18n == nil {
		return id
	}
	return s.I18n.T(loc, id, nil, nil)
}

func (s *MeetingService) local(t time.Time) time.Time {
	if s.Location == nil {
		return t.In(time.Local)
	}
	return t.In(s.Location)
}

func (s *MeetingService) today() string { return Day(s.local(s.Now())) }

// ---- reading ----

// List returns every meeting, newest first.
func (s *MeetingService) List(ctx context.Context) ([]Meeting, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return nil, err
	}
	return s.R.Meetings.List(ctx)
}

// View returns a meeting with who votes and what is left to do.
func (s *MeetingService) View(ctx context.Context, id int64) (MeetingView, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return MeetingView{}, err
	}
	m, err := s.R.Meetings.Get(ctx, id)
	if err != nil {
		return MeetingView{}, err
	}
	v, _, err := s.view(ctx, m)
	return v, err
}

func (s *MeetingService) view(ctx context.Context, m Meeting) (MeetingView, []MeetingVoter, error) {
	out := MeetingView{Meeting: m, Issues: []MeetingIssue{}}
	vs, roll, propertyOn, err := s.roll(ctx, m)
	if err != nil {
		return out, nil, err
	}
	out.Roll = roll
	if m.State == MeetingDraft {
		out.Issues = meetingIssues(m, roll, propertyOn)
		on, err := s.signingOn(ctx)
		if err != nil {
			return out, nil, err
		}
		if propertyOn && !on {
			out.Issues = append(out.Issues, MeetingIssue{Code: IssueSigningOff, Names: []string{}})
		}
		if out.Tell, err = s.willTell(ctx, m, vs); err != nil {
			return out, nil, err
		}
	}
	return out, vs, nil
}

// Voters returns the votes whose premise or owner matches q ("" for all), in the order of the premises, and how many
// there are.
func (s *MeetingService) Voters(ctx context.Context, id int64, q string, limit, offset int) ([]MeetingVoter, int, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return nil, 0, err
	}
	m, err := s.R.Meetings.Get(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	vs, _, _, err := s.roll(ctx, m)
	if err != nil {
		return nil, 0, err
	}
	if q = strings.ToLower(cleanText(q)); q != "" {
		vs = slices.DeleteFunc(vs, func(v MeetingVoter) bool {
			return !strings.HasPrefix(strings.ToLower(v.Number), q) && !strings.Contains(strings.ToLower(v.OwnerName), q) &&
				!strings.Contains(strings.ToLower(v.RepName), q)
		})
	}
	n := len(vs)
	offset = min(max(offset, 0), n)
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	return vs[offset:min(offset+limit, n)], n, nil
}

// votingPremises returns the premises that vote under set, with their houses' names, in display order.
func (s *MeetingService) votingPremises(ctx context.Context, set MeetingSettings) ([]Premise, map[int64]string, error) {
	hs, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return nil, nil, err
	}
	names, ids := map[int64]string{}, []int64{}
	for _, h := range hs {
		names[h.ID] = h.Name
		ids = append(ids, h.ID)
	}
	if len(set.HouseIDs) == 0 {
		ids = append(ids, 0) // the community's own premises
	} else {
		ids = slices.DeleteFunc(ids, func(id int64) bool { return !slices.Contains(set.HouseIDs, id) })
	}
	var out []Premise
	for _, id := range ids {
		ps, err := s.R.Premises.ByHouse(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		slices.SortStableFunc(ps, func(a, b Premise) int { return strings.Compare(a.SortKey, b.SortKey) })
		for _, p := range ps {
			if slices.Contains(set.Types, p.Type) {
				out = append(out, p)
			}
		}
	}
	return out, names, nil
}

// roll returns who votes: the frozen list once the voting started, else today's register.
func (s *MeetingService) roll(ctx context.Context, m Meeting) ([]MeetingVoter, MeetingRoll, bool, error) {
	var r MeetingRoll
	if m.StartedAt != nil {
		vs, err := s.R.Meetings.Voters(ctx, m.ID)
		if err != nil {
			return nil, r, true, err
		}
		if m.TotalArea != nil {
			r.Area = *m.TotalArea
		}
		if m.VotingPremises != nil {
			r.Premises = int(*m.VotingPremises)
		}
		sumVoters(&r, vs)
		return vs, r, true, nil
	}
	if m.Settings.Trial {
		vs, err := s.trialVoters(ctx, m)
		return vs, trialRoll(vs), true, err
	}
	ps, houses, err := s.votingPremises(ctx, m.Settings)
	if err != nil {
		return nil, r, false, err
	}
	byID := make(map[int64]Premise, len(ps))
	for _, p := range ps {
		byID[p.ID] = p
		r.Premises++
		if p.AreaTotal == nil || *p.AreaTotal <= 0 {
			r.NoAreaCount++
			if len(r.NoArea) < rollNames {
				r.NoArea = append(r.NoArea, p.Number)
			}
			continue
		}
		r.Area += *p.AreaTotal
	}
	on, err := propertyOn(ctx, s.R)
	if err != nil || !on {
		return nil, r, false, err
	}
	day := s.today()
	all, err := s.R.Property.ExportOwnerships(ctx, nil)
	if err != nil {
		return nil, r, true, err
	}
	held := map[int64][]Ownership{}
	owners := []int64{}
	for _, o := range all {
		if _, ok := byID[o.PremiseID]; !ok || !o.HeldOn(day) {
			continue
		}
		switch o.State {
		case StatePending:
			r.Pending++
		case StateVerified:
			held[o.PremiseID] = append(held[o.PremiseID], o)
			owners = append(owners, o.OwnerID)
		}
	}
	cards, err := s.R.Property.OwnersByID(ctx, owners)
	if err != nil {
		return nil, r, true, err
	}
	poas, err := s.R.Property.ExportPOAs(ctx, nil)
	if err != nil {
		return nil, r, true, err
	}
	type key struct{ premise, owner int64 }
	reps := map[key]PowerOfAttorney{}
	for _, p := range poas { // the latest one that acts today
		if p.State == StateVerified && p.HeldOn(day) {
			reps[key{p.PremiseID, p.OwnerID}] = p
		}
	}
	var vs []MeetingVoter
	for _, p := range ps {
		one := new(big.Rat)
		for _, o := range held[p.ID] {
			one.Add(one, o.Share.Rat())
			v := MeetingVoter{OwnershipID: o.ID, OwnerID: o.OwnerID, PremiseID: p.ID, OwnerName: cards[o.OwnerID].Name,
				House: houses[p.HouseID], Number: p.Number, Type: p.Type, SortKey: p.SortKey, Share: o.Share, Fields: []MeetingField{}}
			if p.AreaTotal != nil {
				v.Area = *p.AreaTotal
			}
			if a, ok := reps[key{p.ID, o.OwnerID}]; ok {
				v.RepName, v.RepFrom = a.RepName, a.ValidFrom
				if a.ValidTo != nil {
					v.RepTo = *a.ValidTo
				}
			}
			vs = append(vs, v)
		}
		if one.Cmp(big.NewRat(1, 1)) > 0 {
			r.OverCount++
			if len(r.Over) < rollNames {
				r.Over = append(r.Over, p.Number)
			}
		}
	}
	if err := s.fillFields(ctx, m.Settings.FieldIDs, vs); err != nil {
		return nil, r, true, err
	}
	sumVoters(&r, vs)
	return vs, r, true, nil
}

func sumVoters(r *MeetingRoll, vs []MeetingVoter) {
	owners, premises := map[int64]bool{}, map[int64]bool{}
	for _, v := range vs {
		owners[v.OwnerID], premises[v.PremiseID] = true, true
	}
	r.Votes, r.Owners, r.Confirmed, r.Weight = len(vs), len(owners), len(premises), VotersWeight(vs)
}

// sheetFields returns the ownership fields a sheet may print, by id: sealed ones never leave their record.
func (s *MeetingService) sheetFields(ctx context.Context) (map[int64]FieldDef, error) {
	if s.R.Fields == nil {
		return nil, nil
	}
	defs, err := s.R.Fields.Defs(ctx, FieldOnOwnership, false)
	if err != nil {
		return nil, err
	}
	out := map[int64]FieldDef{}
	for _, d := range defs {
		if !d.Sensitive {
			out[d.ID] = d
		}
	}
	return out, nil
}

// fillFields adds the values of the chosen fields to the votes; a record without a value has an empty one, so the
// sheet leaves a line for it.
func (s *MeetingService) fillFields(ctx context.Context, ids []int64, vs []MeetingVoter) error {
	if len(ids) == 0 || len(vs) == 0 {
		return nil
	}
	defs, err := s.sheetFields(ctx)
	if err != nil {
		return err
	}
	records := make([]int64, len(vs))
	for i, v := range vs {
		records[i] = v.OwnershipID
	}
	vals, err := s.R.Fields.Values(ctx, ids, records)
	if err != nil {
		return err
	}
	type key struct{ field, record int64 }
	by := map[key]string{}
	for _, v := range vals {
		by[key{v.FieldID, v.EntityID}] = v.Value
	}
	loc := s.lang(ctx, "")
	for i := range vs {
		for _, id := range ids {
			d, ok := defs[id]
			if !ok {
				continue
			}
			f := MeetingField{Name: d.Name(loc)}
			if x := by[key{id, vs[i].OwnershipID}]; x != "" {
				f.Value = d.Display(x, loc, s.t(loc, "meeting.sheet.yes"), s.t(loc, "meeting.sheet.no"))
			}
			vs[i].Fields = append(vs[i].Fields, f)
		}
	}
	return nil
}

// placeholderRe finds a template's mark nobody filled in: ${name}, {{name}}.
var placeholderRe = regexp.MustCompile(`\$\{[^}\n]*\}|\{\{[^}\n]*\}\}`)

func meetingIssues(m Meeting, r MeetingRoll, propertyOn bool) []MeetingIssue {
	out := []MeetingIssue{}
	add := func(code string, blocks bool, question, count int, names []string) {
		if names == nil {
			names = []string{}
		}
		out = append(out, MeetingIssue{Code: code, Blocks: blocks, Question: question, Count: count, Names: names})
	}
	if m.Organisation == "" {
		add(IssueNoOrganisation, true, 0, 0, nil)
	}
	if m.HeldOn == "" {
		add(IssueNoDate, true, 0, 0, nil)
	}
	if m.SurveyFrom == "" || m.SurveyTo == "" {
		add(IssueNoSurvey, true, 0, 0, nil)
	}
	if !slices.ContainsFunc(m.Questions, MeetingQuestion.Voted) {
		add(IssueNoQuestions, true, 0, 0, nil)
	}
	marked := func(texts ...string) []string {
		var found []string
		for _, t := range texts {
			found = append(found, placeholderRe.FindAllString(t, rollNames)...)
		}
		return found
	}
	if f := marked(m.Organisation, m.Intro, m.Surveyor, m.Place); len(f) > 0 {
		add(IssuePlaceholder, true, 0, len(f), f[:min(len(f), rollNames)])
	}
	for i, q := range m.Questions {
		if q.Title == "" {
			add(IssueNoTitle, true, i+1, 0, nil)
		}
		if q.Voted() && q.Resolution == "" {
			add(IssueNoResolution, true, i+1, 0, nil)
		}
		if f := marked(q.Title, q.Resolution); len(f) > 0 {
			add(IssuePlaceholder, true, i+1, len(f), f[:min(len(f), rollNames)])
		}
	}
	set := m.Settings
	switch {
	case len(set.LabelIDs) == 0 && (set.Trial || set.Tell == TellLabels):
		add(IssueNoLabels, true, 0, 0, nil)
	case set.Trial && r.Votes == 0:
		add(IssueTrialNobody, true, 0, 0, nil)
	}
	switch {
	case set.Trial:
	case r.Premises == 0:
		add(IssueNoPremises, true, 0, 0, nil)
	case r.NoAreaCount > 0:
		add(IssueNoArea, true, 0, r.NoAreaCount, r.NoArea)
	}
	if r.OverCount > 0 {
		add(IssueSharesOver, true, 0, r.OverCount, r.Over)
	}
	if n := surveyDays(m); n > SurveyDaysByLaw {
		add(IssueLongSurvey, false, 0, n, nil)
	}
	if m.Surveyor == "" {
		add(IssueNoSurveyor, false, 0, 0, nil)
	}
	switch {
	case !propertyOn:
		add(IssuePropertyOff, false, 0, 0, nil)
	case r.Premises > r.Confirmed:
		add(IssueUnconfirmed, false, 0, r.Premises-r.Confirmed, nil)
	}
	if r.Pending > 0 {
		add(IssuePending, false, 0, r.Pending, nil)
	}
	return out
}

// surveyDays is how many days the survey runs, both ends included; 0 when a day is not set.
func surveyDays(m Meeting) int {
	from, err1 := ParseDay(m.SurveyFrom)
	to, err2 := ParseDay(m.SurveyTo)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(to.Sub(from).Hours()/24) + 1
}

// ---- writing ----

// Create makes a draft. from copies the texts, the questions and the settings of an earlier meeting (0: none); its
// dates and files stay behind.
func (s *MeetingService) Create(ctx context.Context, title string, from int64, a Actor) (MeetingView, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return MeetingView{}, err
	}
	v := validation{}
	title = checkLine(v, "title", title, MaxMeetingTitle, true)
	if err := v.err(); err != nil {
		return MeetingView{}, err
	}
	loc := s.lang(ctx, "")
	now := s.Now()
	m := Meeting{State: MeetingDraft, Settings: MeetingSettings{
		Answers: MeetingAnswers{For: s.t(loc, "meeting.answer.for"), Against: s.t(loc, "meeting.answer.against")},
		Sheet:   SheetEach, Results: SeenByResidents, Turnout: SeenByResidents, Tell: TellVoters, Types: slices.Clone(RegistrationTypes)}}
	details := map[string]any{"title": title}
	if from != 0 {
		old, err := s.R.Meetings.Get(ctx, from)
		if err != nil {
			return MeetingView{}, err
		}
		m.Organisation, m.Place, m.Intro, m.Surveyor, m.Settings = old.Organisation, old.Place, old.Intro, old.Surveyor, old.Settings
		if m.Settings.Trial { // the real voting often starts as a copy of its rehearsal
			m.Settings.Trial, m.Settings.Tell, m.Settings.LabelIDs = false, TellVoters, nil
		}
		for _, q := range old.Questions {
			q.ID, q.Files, q.Withdrawn = 0, nil, false
			m.Questions = append(m.Questions, q)
		}
		details["from"] = from
	} else {
		defs, err := s.sheetFields(ctx)
		if err != nil {
			return MeetingView{}, err
		}
		for id, d := range defs { // the fields the register's exports carry identify the record on paper too
			if d.Export {
				m.Settings.FieldIDs = append(m.Settings.FieldIDs, id)
			}
		}
		slices.SortFunc(m.Settings.FieldIDs, func(x, y int64) int { return defs[x].SortOrder - defs[y].SortOrder })
		m.Settings.FieldIDs = m.Settings.FieldIDs[:min(len(m.Settings.FieldIDs), MaxMeetingFields)]
	}
	m.Title, m.CreatedBy, m.CreatedAt, m.UpdatedAt = title, a.UserID, now, now
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Meetings.Create(ctx, &m); err != nil {
			return err
		}
		if err := s.R.Meetings.SaveQuestions(ctx, m.ID, m.Questions); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingCreate, m.ID, details)
	})
	if err != nil {
		return MeetingView{}, err
	}
	return s.View(ctx, m.ID)
}

// checkLine cleans a one-line text and checks its length.
func checkLine(v validation, field, s string, limit int, required bool) string {
	s = cleanText(s)
	switch {
	case s == "" && required:
		v.add(field, "required")
	case utf8.RuneCountInString(s) > limit:
		v.add(field, "too_long")
	}
	return s
}

func checkMeetingText(v validation, field, s string, limit int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if utf8.RuneCountInString(s) > limit {
		v.add(field, "too_long")
	}
	return s
}

func checkMeetingDay(v validation, field, s string) string {
	if s = strings.TrimSpace(s); s != "" {
		if _, err := ParseDay(s); err != nil {
			v.add(field, "invalid")
		}
	}
	return s
}

func (s *MeetingService) clean(ctx context.Context, m *Meeting) error {
	v := validation{}
	m.Title = checkLine(v, "title", m.Title, MaxMeetingTitle, true)
	m.Organisation = checkLine(v, "organisation", m.Organisation, MaxMeetingTitle, false)
	m.Place = checkLine(v, "place", m.Place, MaxMeetingTitle, false)
	m.Surveyor = checkLine(v, "surveyor", m.Surveyor, MaxMeetingTitle, false)
	m.Intro = checkMeetingText(v, "intro", m.Intro, MaxMeetingText)
	m.HeldOn = checkMeetingDay(v, "heldOn", m.HeldOn)
	m.SurveyFrom = checkMeetingDay(v, "surveyFrom", m.SurveyFrom)
	m.SurveyTo = checkMeetingDay(v, "surveyTo", m.SurveyTo)
	if m.HeldAt = strings.TrimSpace(m.HeldAt); m.HeldAt != "" {
		if t, err := time.Parse("15:04", m.HeldAt); err != nil || t.Format("15:04") != m.HeldAt {
			v.add("heldAt", "invalid")
		}
	}
	if m.SurveyFrom != "" && m.SurveyTo != "" && m.SurveyTo < m.SurveyFrom {
		v.add("surveyTo", "before_start")
	}
	if m.HeldOn != "" && m.SurveyFrom != "" && m.SurveyFrom < m.HeldOn {
		v.add("surveyFrom", "before_meeting") // the survey asks those who did not vote at the meeting
	}
	if err := s.cleanSettings(ctx, v, &m.Settings); err != nil {
		return err
	}
	if len(m.Questions) > MaxMeetingQuestions {
		v.add("questions", "too_many_questions")
		return v.err()
	}
	for i := range m.Questions {
		q := &m.Questions[i]
		at := "questions." + strconv.Itoa(i) + "."
		q.Title = checkLine(v, at+"title", q.Title, MaxQuestionTitle, false)
		q.Resolution = checkMeetingText(v, at+"resolution", q.Resolution, MaxQuestionText)
		if q.Counting != CountByArea && q.Counting != CountByOwner {
			v.add(at+"counting", "invalid")
		}
		if q.Majority < MinMajority || q.Majority > MaxMajority {
			v.add(at+"majority", "out_of_range")
		}
		if len(q.Files) > MaxQuestionFiles {
			v.add(at+"files", "too_many_files")
		}
	}
	return v.err()
}

func (s *MeetingService) cleanSettings(ctx context.Context, v validation, x *MeetingSettings) error {
	x.Answers.For = checkLine(v, "settings.answers.for", x.Answers.For, MaxAnswerWord, true)
	x.Answers.Against = checkLine(v, "settings.answers.against", x.Answers.Against, MaxAnswerWord, true)
	x.Answers.Abstain = checkLine(v, "settings.answers.abstain", x.Answers.Abstain, MaxAnswerWord, false)
	seen := map[string]bool{}
	for i, w := range x.Answers.Words() {
		k := strings.ToLower(w)
		if k != "" && seen[k] {
			v.add("settings.answers."+[]string{"for", "against", "abstain"}[i], "same_word")
		}
		seen[k] = true
	}
	if x.Sheet != SheetEach && x.Sheet != SheetOne {
		v.add("settings.sheet", "invalid")
	}
	if x.Results != SeenByResidents && x.Results != SeenByStaff {
		v.add("settings.results", "invalid")
	}
	if x.Turnout != SeenByResidents && x.Turnout != SeenByStaff {
		v.add("settings.turnout", "invalid")
	}
	if x.Tell == "" {
		x.Tell = TellVoters
	}
	if x.Tell != TellVoters && x.Tell != TellLabels && x.Tell != TellNobody {
		v.add("settings.tell", "invalid")
	}
	var labels []int64
	for _, id := range x.LabelIDs { // a label deleted since then just leaves the list
		if _, err := s.R.Labels.Get(ctx, id); errors.Is(err, ErrNotFound) || slices.Contains(labels, id) {
			continue
		} else if err != nil {
			return err
		}
		labels = append(labels, id)
	}
	x.LabelIDs = labels
	if len(x.Types) == 0 {
		v.add("settings.types", "required")
	}
	if slices.ContainsFunc(x.Types, func(t PremiseType) bool { return !t.Valid() }) {
		v.add("settings.types", "invalid")
	}
	for _, id := range x.HouseIDs {
		if _, err := s.R.Houses.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("settings.houseIds", "invalid")
		} else if err != nil {
			return err
		}
	}
	defs, err := s.sheetFields(ctx)
	if err != nil {
		return err
	}
	// A field archived or sealed since then just leaves the sheet.
	x.FieldIDs = slices.DeleteFunc(x.FieldIDs, func(id int64) bool { _, ok := defs[id]; return !ok })
	if len(x.FieldIDs) > MaxMeetingFields {
		v.add("settings.fieldIds", "too_many_fields")
	}
	return nil
}

// Save replaces a draft's texts, agenda and settings. in.Rev is the revision it was made from: ErrConflict when
// someone saved since. Each question's Files carry only ids.
func (s *MeetingService) Save(ctx context.Context, in Meeting, a Actor) (MeetingView, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return MeetingView{}, err
	}
	if err := s.clean(ctx, &in); err != nil {
		return MeetingView{}, err
	}
	var gone []int64
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.R.Meetings.Get(ctx, in.ID)
		if err != nil {
			return err
		}
		if old.State != MeetingDraft {
			return ErrConflict
		}
		have := map[int64]bool{}
		known := map[int64]bool{}
		for _, q := range old.Questions {
			known[q.ID] = true
			for _, f := range q.Files {
				have[f.ID] = true
			}
		}
		v := validation{}
		kept, fresh := map[int64]bool{}, []int64{}
		ids := map[int64]bool{}
		for i, q := range in.Questions {
			at := "questions." + strconv.Itoa(i) + "."
			if q.ID != 0 && (!known[q.ID] || ids[q.ID]) {
				v.add(at+"id", "invalid")
			}
			ids[q.ID] = true
			for _, f := range q.Files {
				if kept[f.ID] {
					v.add(at+"files", "invalid")
				}
				kept[f.ID] = true
				if have[f.ID] {
					continue
				}
				// A new file: this person's own upload that nothing took yet.
				sf, err := s.Files.Live(ctx, FileOwnerMeeting, f.ID)
				if errors.Is(err, ErrNotFound) || (err == nil && (sf.AttachedAt != nil || !samePerson(sf.UploadedBy, a.UserID))) {
					v.add(at+"files", "invalid")
					continue
				}
				if err != nil {
					return err
				}
				fresh = append(fresh, f.ID)
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		m := old
		m.Title, m.Organisation, m.HeldOn, m.HeldAt, m.Place = in.Title, in.Organisation, in.HeldOn, in.HeldAt, in.Place
		m.SurveyFrom, m.SurveyTo, m.Intro, m.Surveyor, m.Settings = in.SurveyFrom, in.SurveyTo, in.Intro, in.Surveyor, in.Settings
		m.Rev, m.UpdatedAt = in.Rev, s.Now()
		if err := s.R.Meetings.Update(ctx, &m); err != nil {
			return err
		}
		if err := s.R.Meetings.SaveQuestions(ctx, m.ID, in.Questions); err != nil {
			return err
		}
		if err := s.Files.Attach(ctx, fresh); err != nil {
			return err
		}
		for id := range have {
			if !kept[id] {
				gone = append(gone, id)
			}
		}
		return s.audit(ctx, a, ActMeetingUpdate, m.ID, map[string]any{"title": m.Title, "questions": len(in.Questions)})
	})
	if err != nil {
		return MeetingView{}, err
	}
	s.dropFiles(ctx, gone, a)
	return s.View(ctx, in.ID)
}

func samePerson(x, y *int64) bool { return x != nil && y != nil && *x == *y }

// dropFiles deletes files no question has any more; one that can't go now stays in the store, tied to nothing.
func (s *MeetingService) dropFiles(ctx context.Context, ids []int64, a Actor) {
	for _, id := range ids {
		_ = s.Files.Delete(ctx, FileOwnerMeeting, id, AuditEntry{ActorUserID: a.UserID, IP: a.IP})
	}
}

// Upload stores a photo or PDF for a question, before the draft that takes it is saved.
func (s *MeetingService) Upload(ctx context.Context, in UploadFile, a Actor) (StoredFile, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return StoredFile{}, err
	}
	if a.UserID == nil {
		return StoredFile{}, ErrForbidden
	}
	return s.Files.Upload(ctx, FileOwnerMeeting, *a.UserID, in, nil, meetingFilesQuota)
}

// Delete removes a draft with its files. A voting that started is cancelled instead: what was asked is a record.
func (s *MeetingService) Delete(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return err
	}
	var files []int64
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.R.Meetings.Get(ctx, id)
		if err != nil {
			return err
		}
		if m.State != MeetingDraft {
			return ErrConflict
		}
		for _, q := range m.Questions {
			for _, f := range q.Files {
				files = append(files, f.ID)
			}
		}
		if err := s.R.Meetings.Delete(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingDelete, id, map[string]any{"title": m.Title})
	})
	if err == nil {
		s.dropFiles(ctx, files, a)
	}
	return err
}

// Start freezes the agenda, the settings and the voters with their weights. rev is the revision the person looked at.
// A draft with something missing is refused: ValidationError "issues" with the first code.
func (s *MeetingService) Start(ctx context.Context, id int64, rev int, a Actor) (MeetingView, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return MeetingView{}, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.R.Meetings.Get(ctx, id)
		if err != nil {
			return err
		}
		if m.State != MeetingDraft || m.Rev != rev {
			return ErrConflict
		}
		v, vs, err := s.view(ctx, m)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(v.Issues, func(i MeetingIssue) bool { return i.Blocks }); i >= 0 {
			return &ValidationError{Fields: map[string]string{"issues": v.Issues[i].Code}}
		}
		now := s.Now()
		m.State, m.StartedAt, m.StartedBy, m.UpdatedAt, m.TotalArea = MeetingOpen, &now, a.UserID, now, &v.Roll.Area
		m.VotingPremises = ptrTo(int64(v.Roll.Premises))
		if err := s.R.Meetings.Update(ctx, &m); err != nil {
			return err
		}
		if err := s.R.Meetings.AddVoters(ctx, id, vs); err != nil {
			return err
		}
		ps := trialPremises(vs)
		if !m.Settings.Trial {
			if ps, err = s.meetingPremises(ctx, m.Settings); err != nil {
				return err
			}
		}
		if err := s.R.Meetings.AddPremises(ctx, id, ps); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingStart, id, map[string]any{"title": m.Title, "votes": len(vs), "area": v.Roll.Area, "trial": m.Settings.Trial})
	})
	if err != nil {
		return MeetingView{}, err
	}
	return s.View(ctx, id)
}

// Cancel stops a voting that started; the reason stays with it.
func (s *MeetingService) Cancel(ctx context.Context, id int64, reason string, a Actor) (MeetingView, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return MeetingView{}, err
	}
	v := validation{}
	reason = checkLine(v, "reason", reason, maxMeetingReason, true)
	if err := v.err(); err != nil {
		return MeetingView{}, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.R.Meetings.Get(ctx, id)
		if err != nil {
			return err
		}
		if m.State != MeetingOpen {
			return ErrConflict
		}
		now := s.Now()
		m.State, m.CancelledAt, m.CancelledBy, m.CancelReason, m.UpdatedAt = MeetingCancelled, &now, a.UserID, reason, now
		if err := s.R.Meetings.Update(ctx, &m); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingCancel, id, map[string]any{"title": m.Title, "reason": reason})
	})
	if err != nil {
		return MeetingView{}, err
	}
	return s.View(ctx, id)
}

// ---- the sheet ----

// sheet builds the sheet; ownership 0 leaves the owner's part to be written by hand.
func (s *MeetingService) sheet(ctx context.Context, id, ownership int64, lang string) (Meeting, VotingSheet, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return Meeting{}, VotingSheet{}, err
	}
	if s.Draw == nil {
		return Meeting{}, VotingSheet{}, errors.New("meetings: nothing draws the sheets")
	}
	m, err := s.R.Meetings.Get(ctx, id)
	if err != nil {
		return m, VotingSheet{}, err
	}
	loc := s.lang(ctx, lang)
	out := VotingSheet{Lang: loc, Draft: m.State != MeetingOpen && m.State != MeetingClosed, Trial: m.Settings.Trial, Organisation: m.Organisation, HeldOn: m.HeldOn,
		SurveyFrom: m.SurveyFrom, SurveyTo: m.SurveyTo, Intro: pagemd.Blocks(m.Intro), Answers: m.Settings.Answers,
		Surveyor: m.Surveyor, Made: s.Now()}
	defs, err := s.sheetFields(ctx)
	if err != nil {
		return m, out, err
	}
	for _, id := range m.Settings.FieldIDs {
		if d, ok := defs[id]; ok {
			out.Fields = append(out.Fields, d.Name(loc))
		}
	}
	for i, q := range m.Questions {
		if !q.OnSheet {
			continue
		}
		sq := SheetQuestion{Number: i + 1, Title: q.Title, Resolution: pagemd.Blocks(q.Resolution), Withdrawn: q.Withdrawn}
		for _, f := range q.Files {
			sq.Files = append(sq.Files, f.FileName)
		}
		out.Questions = append(out.Questions, sq)
	}
	if ownership == 0 {
		return m, out, nil
	}
	vs, _, _, err := s.roll(ctx, m)
	if err != nil {
		return m, out, err
	}
	i := slices.IndexFunc(vs, func(v MeetingVoter) bool { return v.OwnershipID == ownership })
	if i < 0 {
		return m, out, ErrNotFound
	}
	mine := vs[i : i+1]
	if m.Settings.Sheet == SheetOne {
		// A representative acts for the premises their power of attorney names, so those go on a sheet of their own.
		owner, rep := vs[i].OwnerID, vs[i].RepName
		mine = slices.DeleteFunc(slices.Clone(vs), func(v MeetingVoter) bool { return v.OwnerID != owner || v.RepName != rep })
	}
	out.Voter = s.sheetVoter(loc, vs, mine)
	return m, out, nil
}

// sheetVoter fills a sheet in for one voter's shares; all is the whole list of voters.
func (s *MeetingService) sheetVoter(loc string, all, mine []MeetingVoter) *SheetVoter {
	houses := map[string]bool{}
	for _, v := range all {
		houses[v.House] = true
	}
	w := &SheetVoter{Name: mine[0].OwnerName, RepName: mine[0].RepName, RepFrom: mine[0].RepFrom, RepTo: mine[0].RepTo,
		Weight: VotersWeight(mine)}
	for _, v := range mine {
		p := SheetPremise{Label: PremiseLabel(s.I18n, loc, v.Type, v.Number), Number: v.Number, Area: v.Area, Share: v.Share,
			Fields: v.Fields}
		if len(houses) > 1 {
			p.House = v.House
		}
		w.Premises = append(w.Premises, p)
	}
	return w
}

// SheetPDF draws the sheet to print: blank (ownership 0) or filled in for one vote, which is written to the audit log.
func (s *MeetingService) SheetPDF(ctx context.Context, id, ownership int64, lang string, a Actor) ([]byte, error) {
	m, sh, err := s.sheet(ctx, id, ownership, lang)
	if err != nil {
		return nil, err
	}
	b, err := s.Draw.SheetPDF(ctx, sh)
	if err != nil {
		return nil, err
	}
	if ownership != 0 {
		if err := s.audit(ctx, a, ActMeetingSheet, m.ID, map[string]any{"title": m.Title, "ownership": ownership}); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// SheetPreview draws the pages of the blank sheet as pictures. In a sample it fills the owner's part with an invented owner.
func (s *MeetingService) SheetPreview(ctx context.Context, id int64, sample bool, lang string) ([][]byte, error) {
	_, sh, err := s.sheet(ctx, id, 0, lang)
	if err != nil {
		return nil, err
	}
	if sample {
		sh.Voter = s.sampleVoter(sh)
	}
	return s.Draw.SheetPreview(ctx, sh)
}

// sampleVoter is an invented owner of half a flat.
func (s *MeetingService) sampleVoter(sh VotingSheet) *SheetVoter {
	p := SheetPremise{Label: PremiseLabel(s.I18n, sh.Lang, PremiseApartment, "12"), Number: "12", Area: 6240, Share: Share{Num: 1, Den: 2}}
	for _, name := range sh.Fields {
		p.Fields = append(p.Fields, MeetingField{Name: name, Value: "1234567890"})
	}
	return &SheetVoter{Name: s.t(sh.Lang, "meeting.sample.owner"), Premises: []SheetPremise{p}, Weight: 3120}
}
