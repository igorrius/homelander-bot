package domain

import (
	"context"
	"errors"
	"slices"
)

// The report library (reports design §10) is what an admin's AI model sees of the reports through MCP: the reports
// the community has now, and any of them built at a level in a language. The model makes custom reports from the
// same data the basic reports show; the privacy of each level is the builders' own (steps 1–3).

// ReportFormats are the files a report is drawn as, in the order tools list them; "csv" is the per-flat table.
var ReportFormats = []string{"pdf", "png", "svg", "csv"}

// ReportLevelFiles is one level of a listed report and the files there are at that level.
type ReportLevelFiles struct {
	Level ReportLevel
	// Formats are pdf, png and svg, and csv when the level has the per-flat table.
	Formats []string
	// Table says the level has the per-flat table (and the grids of premises that go with it).
	Table bool
}

// ReportEntry is a report the community has now.
type ReportEntry struct {
	Kind ReportKind
	// ID is the poll's or the project's id; 0 for the register and coverage reports.
	ID    int64
	Title string
	// State is the poll's state (open, closed), the project's status (idea … done, cancelled); "" for the
	// community reports.
	State  string
	Levels []ReportLevelFiles
}

// ReportLibrary lists and builds the community's reports for staff, each kind for the holders of its permission
// (ReportPermission).
type ReportLibrary struct {
	R         Repos
	Now       Clock
	Polls     *PollService
	Projects  *ProjectService
	Community *CommunityReportService
	// Meetings lists the votings of general meetings that started (nil: none).
	Meetings *MeetingService
	// Questionnaires lists the open and closed questionnaires (nil: none).
	Questionnaires *QuestionnaireService
	// DefaultLocale is the community's language: the reports' language unless the caller asks for another.
	DefaultLocale func(ctx context.Context) string
}

// Locale is the community's language.
func (s *ReportLibrary) Locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

// reportAny refuses (ErrForbidden) someone who may read no kind of report (ReportPermission).
func reportAny(u User) error {
	for kind := range reportPerms {
		if canReport(u, kind) {
			return nil
		}
	}
	return ErrForbidden
}

// levelFiles lists both levels with their files; table says which level has the per-flat table.
func levelFiles(table func(closed bool) bool) []ReportLevelFiles {
	out := make([]ReportLevelFiles, 0, 2)
	for _, l := range []ReportLevel{ReportOpen, ReportClosed} {
		t := table(l == ReportClosed)
		f := ReportFormats[:3:3]
		if t {
			f = ReportFormats
		}
		out = append(out, ReportLevelFiles{Level: l, Formats: slices.Clone(f), Table: t})
	}
	return out
}

func moduleOn(ctx context.Context, m *ModuleService, code string) (bool, error) {
	if m == nil {
		return true, nil
	}
	return m.Enabled(ctx, code)
}

// List is the reports the community has now that u may read, each kind by its permission (ReportPermission): the
// open and closed polls (no drafts, no cancelled ones), the published projects of every status, newest first, the
// votings of general meetings that started, then the register (while Property is on) and the coverage report. A module that is off lists nothing.
func (s *ReportLibrary) List(ctx context.Context, u User) ([]ReportEntry, error) {
	if err := reportAny(u); err != nil {
		return nil, err
	}
	out := []ReportEntry{}
	if s.Polls != nil && canReport(u, ReportPoll) {
		on, err := moduleOn(ctx, s.Polls.Modules, PollsCode)
		if err != nil {
			return nil, err
		}
		if on {
			polls, _, err := s.R.Polls.List(ctx, []PollState{PollOpen, PollClosed}, -1, 0)
			if err != nil {
				return nil, err
			}
			for _, p := range polls {
				out = append(out, ReportEntry{Kind: ReportPoll, ID: p.ID, Title: p.Question, State: string(p.State),
					Levels: levelFiles(p.reportPerFlat)})
			}
		}
	}
	if s.Projects != nil && canReport(u, ReportProject) {
		on, err := moduleOn(ctx, s.Projects.Modules, ProjectsCode)
		if err != nil {
			return nil, err
		}
		if on {
			published := true
			ps, _, err := s.R.Projects.List(ctx, ProjectFilter{Published: &published})
			if err != nil {
				return nil, err
			}
			for _, p := range ps {
				out = append(out, ReportEntry{Kind: ReportProject, ID: p.ID, Title: p.Title, State: string(p.Status),
					Levels: levelFiles(p.reportTable)})
			}
		}
	}
	if s.Questionnaires != nil && canReport(u, ReportQuestionnaire) {
		on, err := moduleOn(ctx, s.Questionnaires.Modules, PollsCode)
		if err != nil {
			return nil, err
		}
		if on {
			qs, _, err := s.R.Questionnaires.List(ctx, []QState{QOpen, QClosed}, -1, 0)
			if err != nil {
				return nil, err
			}
			for _, q := range qs {
				out = append(out, ReportEntry{Kind: ReportQuestionnaire, ID: q.ID, Title: q.Title, State: string(q.State),
					Levels: levelFiles(q.reportPerPremise)})
			}
		}
	}
	if s.Meetings != nil && canReport(u, ReportMeeting) {
		on, err := moduleOn(ctx, s.Meetings.Modules, MeetingsCode)
		if err != nil {
			return nil, err
		}
		if on {
			ms, err := s.R.Meetings.List(ctx)
			if err != nil {
				return nil, err
			}
			for _, m := range ms {
				if m.State == MeetingOpen || m.State == MeetingClosed {
					out = append(out, ReportEntry{Kind: ReportMeeting, ID: m.ID, Title: s.Meetings.shownTitle(m, s.Locale(ctx)), State: m.State,
						Levels: levelFiles(m.reportTable)})
				}
			}
		}
	}
	if s.Community != nil {
		kinds, err := s.Community.Kinds(ctx)
		if err != nil {
			return nil, err
		}
		loc := s.Locale(ctx)
		for _, k := range kinds {
			if !canReport(u, k) {
				continue
			}
			title := string(k)
			if s.Community.I18n != nil {
				title = s.Community.I18n.T(loc, "report."+string(k)+".title", nil, nil)
			}
			out = append(out, ReportEntry{Kind: k, Title: title,
				Levels: levelFiles(func(closed bool) bool { return closed })})
		}
	}
	return out, nil
}

// Build is the report of a kind (id: the poll or project; 0 for the community reports) at a level in lang, for a
// holder of the kind's permission (ReportPermission; ErrForbidden otherwise). It fails closed: a kind with no
// permission of its own has no report here (ErrNotFound), for anyone, before anything else is looked at. A draft or
// cancelled poll and a draft project have no report (ErrNotFound / ErrConflict / ErrProjectDraft); a module that is
// off gives ErrModuleOff.
func (s *ReportLibrary) Build(ctx context.Context, kind ReportKind, id int64, level ReportLevel, lang string, u User) (Report, error) {
	return s.BuildPart(ctx, kind, id, MeetingReportScope{}, level, lang, u)
}

// BuildPart is Build for a part of a general meeting's report; no other kind has parts (ErrNotFound).
func (s *ReportLibrary) BuildPart(ctx context.Context, kind ReportKind, id int64, scope MeetingReportScope, level ReportLevel, lang string, u User) (Report, error) {
	p, ok := ReportPermission(kind)
	if !ok {
		return Report{}, ErrNotFound
	}
	if !u.Can(p) {
		return Report{}, ErrForbidden
	}
	if level != ReportOpen && level != ReportClosed {
		return Report{}, &ValidationError{Fields: map[string]string{"level": "invalid"}}
	}
	if scope != (MeetingReportScope{}) && kind != ReportMeeting {
		return Report{}, ErrNotFound
	}
	switch kind {
	case ReportMeeting:
		if s.Meetings == nil {
			return Report{}, ErrNotFound
		}
		return s.Meetings.Report(ctx, id, scope, level, lang)
	case ReportPoll:
		if s.Polls == nil {
			return Report{}, ErrNotFound
		}
		if err := s.Polls.Modules.Require(ctx, PollsCode); err != nil {
			return Report{}, err
		}
		p, err := s.R.Polls.Get(ctx, id)
		if err != nil {
			return Report{}, err
		}
		return s.Polls.Report(ctx, p, level, lang)
	case ReportProject:
		if s.Projects == nil {
			return Report{}, ErrNotFound
		}
		if err := s.Projects.Modules.Require(ctx, ProjectsCode); err != nil {
			return Report{}, err
		}
		p, err := s.R.Projects.Get(ctx, id)
		if err != nil {
			return Report{}, err
		}
		return s.Projects.BuildReport(ctx, p, level, lang)
	case ReportQuestionnaire:
		if s.Questionnaires == nil {
			return Report{}, ErrNotFound
		}
		q, err := s.Questionnaires.Get(ctx, id)
		if err != nil {
			return Report{}, err
		}
		return s.Questionnaires.Report(ctx, q, level, lang)
	case ReportRegister, ReportCoverage:
		if s.Community == nil || id != 0 {
			return Report{}, ErrNotFound
		}
		return s.Community.Build(ctx, kind, level, lang)
	}
	return Report{}, ErrNotFound
}

// Exported writes a report read out of Homelander to the audit log at any level (the caller decides which reads
// are logged): action ActReportExported for a file, ActReportRead for its data.
func (s *ReportLibrary) Exported(ctx context.Context, a Actor, action string, kind ReportKind, id int64, level ReportLevel, format string) error {
	target := PremisesTarget
	switch kind {
	case ReportPoll:
		target = PollTarget(id)
	case ReportMeeting:
		target = MeetingTarget(id)
	case ReportProject:
		target = ProjectTarget(id)
	case ReportQuestionnaire:
		target = QuestionnaireTarget(id)
	case ReportRegister, ReportCoverage:
	default:
		return errors.New("report: unknown kind " + string(kind))
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, IP: a.IP, Details: a.AuditDetails(map[string]any{"kind": string(kind), "level": string(level), "format": format})})
}
