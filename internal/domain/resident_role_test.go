package domain_test

import (
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// residents returns the Residents role, the automatic one every resident holds.
func (e *env) residents() domain.Role { return e.role(domain.RoleKeyResident) }

// setResidents gives the Residents role exactly perms, as boss in the editor.
func (e *env) setResidents(boss domain.User, perms ...domain.Permission) error {
	_, err := e.roles.Update(ctx, e.residents().ID, domain.RoleInput{Permissions: perms}, actor(boss))
	return err
}

func TestResidentsRoleSeeded(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.residents()
	if !r.System || !r.Automatic() || r.Name != "Residents" || len(r.Permissions) != 0 {
		t.Errorf("Residents = %+v", r)
	}
	if e.role(domain.RoleKeyAdmin).Automatic() {
		t.Error("Administrator is not automatic")
	}
	e.mkRole("aaa", domain.PermFeedPublish) // sorts before both by name
	roles, err := e.r.Roles.List(ctx)
	if err != nil || len(roles) != 3 || roles[0].Key != domain.RoleKeyAdmin || roles[1].Key != domain.RoleKeyResident {
		t.Errorf("List = %+v, %v", roles, err)
	}
}

// A resident holds the Residents role's permissions; nobody else does, and the role never makes anyone staff.
func TestResidentsRoleGivesModulePermission(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	boss := e.mkUser("+380500002000", admin)
	install(t, rt, gateManifest(), gateSource)
	use := domain.ModulePermission("gates", "use")
	alice := e.mkResident("+380500002001", e.apt(e.house, 1))
	bob := e.mkUser("+380500002002") // no residency
	carol := e.mkResident("+380500002003", e.apt(e.house, 2), func(u *domain.User) { u.Status = domain.StatusDisabled })

	if _, err := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Fatalf("before the role has it: %v", err)
	}
	if err := e.setResidents(boss, use); err != nil {
		t.Fatal(err)
	}
	alice, bob, carol = e.get(alice.ID), e.get(bob.ID), e.get(carol.ID)
	if !alice.Can(use) || bob.Can(use) || carol.Can(use) {
		t.Errorf("Can(use): alice %v, bob %v, carol %v", alice.Can(use), bob.Can(use), carol.Can(use))
	}
	// The role is not one of the person's roles: no staff, no panel, nothing for the no-escalation rules.
	if len(alice.Roles) != 0 || alice.HasRole() || alice.Can(domain.PermStaff) || len(alice.Perms) != 0 {
		t.Errorf("alice: roles %+v, perms %v", alice.Roles, alice.Perms)
	}
	if res, err := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); err != nil || !res.OK {
		t.Errorf("alice runs the action: %+v, %v", res, err)
	}
	if views, _ := rt.ActionsFor(ctx, alice.ID); len(views) == 0 {
		t.Error("alice sees no action")
	}
	for _, u := range []domain.User{bob, carol} {
		if _, err := rt.RunAction(ctx, "gates", "status", u.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
			t.Errorf("%s runs the action: %v", u.Phone, err)
		}
	}
	// Moving out takes the residencies, and the permission with them.
	if err := e.r.Residencies.Delete(ctx, e.residencyOf(alice.ID)); err != nil {
		t.Fatal(err)
	}
	if e.get(alice.ID).Can(use) {
		t.Error("a person without a residency keeps the permission")
	}
}

// residencyOf returns the id of the person's first residency.
func (e *env) residencyOf(userID int64) int64 {
	e.t.Helper()
	rs, err := e.r.Residencies.ListByUser(ctx, userID)
	if err != nil || len(rs) == 0 {
		e.t.Fatalf("residencies of %d = %v, %v", userID, rs, err)
	}
	return rs[0].ID
}

// Nobody gives or takes the Residents role by hand: not in the panel, not by invitation, not through an agent.
func TestResidentsRoleNotAssignable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500002010", admin)
	e.mkUser("+380500002011", admin)
	res := e.residents()
	alice := e.mkResident("+380500002012", e.apt(e.house, 1))
	bob := e.mkUser("+380500002013")
	for _, u := range []domain.User{alice, bob} {
		if err := e.roles.Assign(ctx, u.ID, res.ID, nil, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("assign to %s = %v", u.Phone, err)
		}
		if err := e.roles.Unassign(ctx, u.ID, res.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("unassign from %s = %v", u.Phone, err)
		}
		if err := e.roles.Assign(ctx, u.ID, res.ID, nil, domain.Actor{}); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("the system assigns to %s = %v", u.Phone, err)
		}
		if e.userRoleRows(u.ID) != 0 {
			t.Errorf("%s has a role row", u.Phone)
		}
	}
	if err := e.roles.UnassignByPhone(ctx, alice.Phone, res.ID, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an agent unassigns = %v", err)
	}
	if err := e.roles.UnassignByPhone(ctx, alice.Phone, res.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("unassign by phone = %v", err)
	}
	if _, _, err := e.invitations().Create(ctx, domain.NewInvitation{FirstName: "Guest", RoleIDs: []int64{res.ID}}, actor(boss)); fieldReason(err, "roleIds") != "invalid" {
		t.Errorf("an invitation to the Residents role = %v", err)
	}
	if e.auditCount(domain.ActRoleAssigned)+e.auditCount(domain.ActRoleUnassigned) != 0 {
		t.Error("a refused change was audited")
	}
}

// The Residents role holds only modules' ordinary permissions; its name and description are fixed; it can't go.
func TestResidentsRoleEditorRules(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gateVersion("1.0.0", "open", "cameras.view"), quietSource)
	open, cams := domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "cameras.view")
	boss := e.mkUser("+380500002020", admin)
	res := e.residents()

	for _, p := range []domain.Permission{domain.PermFeedPublish, domain.PermPeopleView, cams} {
		if err := e.setResidents(boss, open, p); fieldReason(err, "permissions") != "residents_role" {
			t.Errorf("Residents with %s = %v", p, err)
		}
	}
	if len(e.residents().Permissions) != 0 {
		t.Fatalf("a refused change was stored: %v", e.residents().Permissions)
	}
	// Name and description are fixed: what is sent for them is ignored.
	r, err := e.roles.Update(ctx, res.ID, domain.RoleInput{Name: "Everyone", Description: "x", Permissions: []domain.Permission{open}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.residents(); got.Name != "Residents" || got.Description != res.Description || !slices.Equal(got.Permissions, []domain.Permission{open}) || r.Name != "Residents" {
		t.Errorf("after the edit = %+v", got)
	}
	want := `{"name":"Residents","permissions":["module:gate.open"],"role":"resident"}`
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 1 || d[0] != want {
		t.Errorf("role.updated = %q, want %q", d, want)
	}
	// The usual rules hold: roles.manage, and the editor holds what they add.
	e.mkRole("roles", domain.PermRolesManage)
	ed := e.mkUser("+380500002021", holding("roles"))
	if err := e.setResidents(ed); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an editor without the module's permission = %v", err)
	}
	clerk := e.mkResident("+380500002022", e.apt(e.house, 1)) // holds open as a resident, has no role
	if err := e.setResidents(clerk); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a resident without roles.manage = %v", err)
	}
	if err := e.roles.Delete(ctx, res.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("delete = %v", err)
	}
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Gate", Permissions: []domain.Permission{open}}, actor(boss)); err != nil {
		t.Errorf("another role still takes module permissions: %v", err)
	}
}

// The Residents role is held by every resident: counted, never listed, and with no label of its own.
func TestResidentsRoleHolders(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500002030", admin)
	res := e.residents()
	// Always in use: anyone may become a resident at any moment, so an agent's widening is always a proposal.
	if in, err := e.roles.InUse(ctx, res.ID); err != nil || !in {
		t.Errorf("InUse with no resident = %v, %v", in, err)
	}
	e.mkResident("+380500002031", e.apt(e.house, 1))
	e.mkResident("+380500002032", e.apt(e.house, 2))
	e.mkResident("+380500002033", e.apt(e.house, 3), func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.mkUser("+380500002034")
	views, err := e.roles.Views(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(views, func(v domain.RoleView) bool { return v.Key == domain.RoleKeyResident })
	if i != 1 || views[i].Holders != 2 || views[i].LabelID != nil {
		t.Errorf("Residents view = %+v at %d", views[i], i)
	}
	if n, err := e.r.Roles.CountHolders(ctx, res.ID, false); err != nil || n != 2 {
		t.Errorf("CountHolders = %d, %v", n, err)
	}
	if in, err := e.roles.InUse(ctx, res.ID); err != nil || !in {
		t.Errorf("InUse = %v, %v", in, err)
	}
	if hs, err := e.roles.Holders(ctx, res.ID); err != nil || hs == nil || len(hs) != 0 {
		t.Errorf("Holders = %v, %v", hs, err)
	}
	if err := domain.SyncRoleLabels(ctx, e.r, e.clock.Now, "en", actor(boss)); err != nil {
		t.Fatal(err)
	}
	labels, err := e.r.Labels.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range labels {
		if l.RoleID != nil && *l.RoleID == res.ID {
			t.Errorf("the Residents role has a label: %+v", l)
		}
	}
}

// Every resident's menu follows the role's permissions, and a person's follows their residencies.
func TestCustomRoleMayShareResidentsStoredName(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500002035", admin)
	// The panel names system roles in the viewer's language, so their stored English names don't block a custom role.
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "residents"}, actor(boss)); err != nil {
		t.Fatalf("Create named like Residents: %v", err)
	}
}

func TestResidentsRoleMenus(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gateVersion("1.0.0", "open"), quietSource)
	open := domain.ModulePermission("gate", "open")
	boss := e.mkUser("+380500002040", admin)
	alice := e.mkResident("+380500002041", e.apt(e.house, 1))
	bob := e.mkUser("+380500002042")
	e.link(alice, "2041")
	e.link(bob, "2042")
	e.clearQueue()
	if err := e.setResidents(boss, open); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); len(got) != 1 || got[alice.ID] != "2041" {
		t.Errorf("after a widening = %v, want alice's", got)
	}
	e.clearQueue()
	if err := e.setResidents(boss, open); err != nil { // nothing changes
		t.Fatal(err)
	}
	if got := e.queued(); len(got) != 0 {
		t.Errorf("an unchanged role queued %v", got)
	}
	if _, err := e.users.AddResidency(ctx, bob.ID, domain.Residency{PremiseID: e.apt(e.house, 2), StatusID: e.owner.ID}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); got[bob.ID] != "2042" {
		t.Errorf("a new residency queued %v, want bob's", got)
	}
	e.clearQueue()
	if err := e.users.RemoveResidency(ctx, e.residencyOf(bob.ID), actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); got[bob.ID] != "2042" {
		t.Errorf("a removed residency queued %v, want bob's", got)
	}
}

// A module's upgrade or removal prunes the Residents role like any role, and a permission an upgrade makes risky
// leaves it.
func TestResidentsRolePrune(t *testing.T) {
	t.Parallel()
	e, rt, _ := lifecycleEnv(t)
	install(t, rt, gateVersion("1.0.0", "open", "extra"), quietSource)
	open, extra := domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "extra")
	boss := e.mkUser("+380500002050", admin)
	alice := e.mkResident("+380500002051", e.apt(e.house, 1))
	e.link(alice, "2051")
	if err := e.setResidents(boss, open, extra); err != nil {
		t.Fatal(err)
	}
	e.clearQueue()
	install(t, rt, gateVersion("1.1.0", "open"), quietSource)
	if got := e.rolePerms(domain.RoleKeyResident); !slices.Equal(got, []domain.Permission{open}) {
		t.Errorf("after the upgrade = %v", got)
	}
	if got := e.queued(); got[alice.ID] != "2051" {
		t.Errorf("menus = %v, want alice's", got)
	}
	// v1.2.0 makes open risky: it leaves the Residents role, and stays in the ordinary role r.
	risky := gateVersion("1.2.0", "open")
	risky.Permissions[0].Risk = true
	install(t, rt, risky, quietSource)
	if got := e.rolePerms(domain.RoleKeyResident); len(got) != 0 {
		t.Errorf("a risky permission stayed with the residents: %v", got)
	}
	if got := e.rolePerms("r"); !slices.Contains(got, open) {
		t.Errorf("r lost open: %v", got)
	}
	install(t, rt, gateVersion("1.3.0", "open"), quietSource)
	if err := e.setResidents(boss, open); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Remove(ctx, "gate", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.rolePerms(domain.RoleKeyResident); len(got) != 0 {
		t.Errorf("after the removal = %v", got)
	}
}

// An agent narrows the Residents role at once; a widening is always a proposal.
func TestResidentsRoleAgent(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gateVersion("1.0.0", "open", "close"), quietSource)
	open, closeP := domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "close")
	boss := e.mkUser("+380500002060", admin)
	res := e.residents()
	// Even with nobody living here yet a widening needs approval: anyone may become a resident at any moment.
	if need, err := e.roles.NeedsApproval(ctx, res.ID, domain.RoleInput{Permissions: []domain.Permission{open}}); err != nil || !need {
		t.Errorf("NeedsApproval with no resident = %v, %v", need, err)
	}
	if _, err := e.roles.Update(ctx, res.ID, domain.RoleInput{Permissions: []domain.Permission{open}}, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("agent widens an empty Residents role = %v", err)
	}
	if _, err := e.roles.Update(ctx, res.ID, domain.RoleInput{Permissions: []domain.Permission{open}}, actor(boss)); err != nil {
		t.Fatalf("admin widens Residents: %v", err)
	}
	e.mkResident("+380500002061", e.apt(e.house, 1))
	in := domain.RoleInput{Permissions: []domain.Permission{open, closeP}}
	if need, err := e.roles.NeedsApproval(ctx, res.ID, in); err != nil || !need {
		t.Errorf("NeedsApproval = %v, %v", need, err)
	}
	if _, err := e.roles.Update(ctx, res.ID, in, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("agent widens = %v", err)
	}
	if need, err := e.roles.NeedsApproval(ctx, res.ID, domain.RoleInput{}); err != nil || need {
		t.Errorf("NeedsApproval of a narrowing = %v, %v", need, err)
	}
	if _, err := e.roles.Update(ctx, res.ID, domain.RoleInput{}, agent(boss)); err != nil {
		t.Errorf("agent narrows = %v", err)
	}
	if got := e.residents().Permissions; len(got) != 0 {
		t.Errorf("after narrowing = %v", got)
	}
}

// An agent's widening of the Residents role is a role.save proposal an Administrator applies; the role is never
// proposed for deletion or to a person.
func TestResidentsRoleProposals(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	mods := &domain.ModuleService{R: p.r, Now: p.clock.Now}
	rt := &domain.ModuleRuntime{R: p.r, Now: p.clock.Now, Engine: testEngine(), Data: p.data, Modules: mods,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Random: func() float64 { return 0.25 }}
	mods.Installed = rt.Reserved
	install(t, rt, gateVersion("1.0.0", "open"), quietSource)
	open := domain.ModulePermission("gate", "open")
	res := p.residents()
	alice := p.mkResident("+380500002071", p.apt(p.house, 1))

	pr := p.mustPropose(p.save(domain.RoleSavePayload{RoleID: res.ID, Permissions: []domain.Permission{open}}))
	if _, err := p.apply(pr, p.other); err != nil {
		t.Fatalf("apply = %v", err)
	}
	if got := p.residents(); !slices.Equal(got.Permissions, []domain.Permission{open}) || got.Name != "Residents" {
		t.Errorf("after the proposal = %+v", got)
	}
	if !p.get(alice.ID).Can(open) {
		t.Error("the resident did not get the permission")
	}
	if _, err := p.remove(res.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("propose deleting = %v", err)
	}
	if _, err := p.assign(res.ID, "+380500002072"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("propose assigning = %v", err)
	}
}
