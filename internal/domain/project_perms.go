package domain

import (
	"context"
	"fmt"
	"slices"
)

// ErrProjectFinished says the project is Done or Cancelled, so only an admin may change it (§4.1).
var ErrProjectFinished = fmt.Errorf("project_finished: %w", ErrConflict)

// ProjectOp is what someone wants to do with a project. Every project call checks one
// through ProjectAccess.Can, the single permission check of the module (§8), so the team
// can later move to a core "rights on an object" feature.
type ProjectOp int

// Project operations.
const (
	// OpProjectView: see the project (a draft only admins and the team).
	OpProjectView ProjectOp = iota
	// OpProjectEdit: the "Project" tick — details, scope, ways to pay, switches, polls, status, stages.
	OpProjectEdit
	// OpStageStatus: a stage's status — the "Work" or "Project" tick.
	OpStageStatus
	// OpProjectMoney: record, confirm, reject, edit and cancel contributions — the
	// "Money" tick.
	OpProjectMoney
	// OpMoneyView: see who gave how much, pending money and history — the "Money" or "Project" tick (§6).
	// Unlike the other team operations it works on a finished project too.
	OpMoneyView
	// OpExpenses: record, edit and delete expenses — the "Money" or "Project" tick.
	OpExpenses
	// OpProjectAdmin: team, publish, delete, reopen — admins only.
	OpProjectAdmin
)

// ProjectAccess is what one person is to one project.
type ProjectAccess struct {
	// UserID is the person (0: nobody, as for the site).
	UserID   int64
	Admin    bool
	Resident bool
	// Perms are the person's ticks in the project's team; zero when not in it.
	Perms ProjectPerms
}

// InTeam reports whether the person is in the project's team.
func (a ProjectAccess) InTeam() bool { return a.Perms.Any() }

// CanView reports whether the person may see the project at all: admins and the team
// always, residents once it is published.
func (a ProjectAccess) CanView(p Project) bool {
	return a.Admin || a.InTeam() || (a.Resident && p.Published())
}

// Can returns nil when the person may do op on p: ErrNotFound when they may not even see it,
// ErrForbidden without the permission, ErrProjectFinished when a team member would change a
// Done or Cancelled project.
func (a ProjectAccess) Can(p Project, op ProjectOp) error {
	if !a.CanView(p) {
		return ErrNotFound
	}
	if op == OpProjectView || a.Admin {
		return nil
	}
	var ok bool
	switch op {
	case OpProjectEdit:
		ok = a.Perms.Manage
	case OpStageStatus:
		ok = a.Perms.Manage || a.Perms.Work
	case OpProjectMoney:
		ok = a.Perms.Money
	case OpExpenses:
		ok = a.Perms.Money || a.Perms.Manage
	case OpMoneyView:
		if a.Perms.Money || a.Perms.Manage {
			return nil
		}
	}
	if !ok {
		return ErrForbidden
	}
	if p.Status.Finished() {
		return ErrProjectFinished
	}
	return nil
}

// SeesMoney reports whether the person sees who gave how much in the project (§6).
func (a ProjectAccess) SeesMoney(p Project) bool { return a.Can(p, OpMoneyView) == nil }

// SeesExpenseLines reports whether the person sees the project's expense lines and receipts (§6): admins and the
// Money and Project team always, everyone else who sees the project only with "Show expense lines" on.
func (a ProjectAccess) SeesExpenseLines(p Project) bool {
	if !p.ExpensesOn || a.UserID == 0 || !a.CanView(p) {
		return false
	}
	return a.SeesMoney(p) || p.ShowExpenses
}

// Manages reports whether the person may open the project's management view.
func (a ProjectAccess) Manages(p Project) bool {
	return a.Admin || (a.CanView(p) && a.InTeam())
}

// CabinetUser is u as the resident cabinet sees them (owner, 2026-12-03): staff manage projects in the admin
// panel (projects.manage), so in the cabinet the roles of an active holder of any role are dropped and they count
// as a resident (roles Q6: staff read the resident cabinet) — they see published projects as residents do, and a
// project of their own team with exactly their ticks. The cabinet's project routes pass every call through it;
// ProjectAccess.Can stays the only check, and nobody manages a project there through a role.
func CabinetUser(u User) User {
	if u.HasRole() {
		u.Roles, u.Perms, u.HasResidency = nil, nil, true
	}
	return u
}

// access works out what u is to project p. A user who is not active has no rights.
func (s *ProjectService) access(ctx context.Context, p Project, u User) (ProjectAccess, error) {
	if u.ID == 0 || u.Status != StatusActive {
		return ProjectAccess{}, nil
	}
	a := ProjectAccess{UserID: u.ID, Admin: u.Can(PermProjectsManage), Resident: u.Resident()}
	team, err := s.R.Projects.Team(ctx, p.ID)
	if err != nil {
		return a, err
	}
	for _, m := range team {
		if m.UserID == u.ID {
			a.Perms = m.Perms
		}
	}
	return a, nil
}

// authorize loads project id and checks that u may do op on it; it is how every
// project call starts.
func (s *ProjectService) authorize(ctx context.Context, id int64, u User, op ProjectOp) (Project, ProjectAccess, error) {
	if err := s.Modules.Require(ctx, ProjectsCode); err != nil {
		return Project{}, ProjectAccess{}, err
	}
	p, err := s.R.Projects.Get(ctx, id)
	if err != nil {
		return p, ProjectAccess{}, err
	}
	a, err := s.access(ctx, p, u)
	if err != nil {
		return p, a, err
	}
	return p, a, a.Can(p, op)
}

// ReportLevels are the levels of the project's report the person may get (reports design §6): none for a draft or
// someone who cannot see the project; the open level for everyone who sees it (residents, the Work tick); the
// closed level too for admins and the Money and Project team, finished projects included.
func (a ProjectAccess) ReportLevels(p Project) []ReportLevel {
	if !p.Published() || !a.CanView(p) {
		return nil
	}
	if a.UserID != 0 && a.SeesMoney(p) {
		return []ReportLevel{ReportOpen, ReportClosed}
	}
	return []ReportLevel{ReportOpen}
}

// ReportFormats are the files of the report the person may get: admins every one (the PNG card is for chats);
// the Money and Project team the PDF, the CSV and the SVG preview; everyone else the PDF. Without the collection
// the report (the progress report) has no per-flat table, so no CSV.
func (a ProjectAccess) ReportFormats(p Project) []string {
	var out []string
	switch levels := a.ReportLevels(p); {
	case len(levels) == 0:
		return nil
	case a.Admin:
		out = []string{"svg", "pdf", "png", "csv"}
	case len(levels) > 1:
		out = []string{"svg", "pdf", "csv"}
	default:
		return []string{"pdf"}
	}
	if !p.CollectionOn {
		out = out[:len(out)-1]
	}
	return out
}

// CanReport returns nil when the person may get the project's report at level as format: ErrNotFound when they
// may not see the project, ErrProjectDraft for a draft, ErrForbidden for a level or file that is not theirs.
func (a ProjectAccess) CanReport(p Project, level ReportLevel, format string) error {
	if !a.CanView(p) {
		return ErrNotFound
	}
	if !p.Published() {
		return ErrProjectDraft
	}
	if !slices.Contains(a.ReportLevels(p), level) || !slices.Contains(a.ReportFormats(p), format) {
		return ErrForbidden
	}
	return nil
}

// CanPostReport returns nil when the person may post the project's report card to the chats (reports design §8):
// admins and the Project tick, also on a Done or Cancelled project (its final report); ErrNotFound when they may
// not see the project, ErrProjectDraft for a draft, ErrForbidden otherwise.
func (a ProjectAccess) CanPostReport(p Project) error {
	if !a.CanView(p) {
		return ErrNotFound
	}
	if !p.Published() {
		return ErrProjectDraft
	}
	if a.Admin || (a.UserID != 0 && a.Perms.Manage) {
		return nil
	}
	return ErrForbidden
}

// SeesCabinet reports whether the resident cabinet is shown to the person: a resident, or a role holder without
// residency (who sees it read-only, owner Q6). Single source for the cabinet menus.
func SeesCabinet(u User) bool { return u.Resident() || u.HasRole() }
