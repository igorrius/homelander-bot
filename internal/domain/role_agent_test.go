package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// agent is u acting through a connected agent (MCP), as the MCP server builds the actor.
func agent(u domain.User) domain.Actor {
	return domain.Actor{UserID: &u.ID, Via: domain.ViaMCP, Client: "agent", GrantID: 7}
}

// auditTotal counts every audit entry.
func (e *env) auditTotal() int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// inviteToRole makes an open invitation, by boss, naming the role.
func (e *env) inviteToRole(boss domain.User, roleID int64) domain.Invitation {
	e.t.Helper()
	inv, _, err := e.invitations().Create(ctx, domain.NewInvitation{FirstName: "Guest", RoleIDs: []int64{roleID}}, actor(boss))
	if err != nil {
		e.t.Fatal(err)
	}
	return inv
}

func TestAgentNeverGivesRoles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000901", admin, func(u *domain.User) { u.IsMCP = true })
	other := e.mkUser("+380500000902", admin)
	news := e.mkRole("news", domain.PermFeedPublish)
	target := e.mkUser("+380500000903")
	holder := e.mkUser("+380500000904", holding("news"))
	adminRole := e.role(domain.RoleKeyAdmin)

	if err := e.roles.Assign(ctx, target.ID, news.ID, nil, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("agent assigns = %v", err)
	}
	if e.userRoleRows(target.ID) != 0 {
		t.Error("the agent gave a role")
	}
	if err := e.roles.Unassign(ctx, holder.ID, news.ID, agent(boss)); err != nil || e.holds(holder.ID, "news") {
		t.Errorf("agent unassigns = %v", err)
	}
	want := `{"client":"agent","grant":7,"role":"news","via":"mcp"}`
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 1 || d[0] != want {
		t.Errorf("role.unassigned details = %q", d)
	}
	if err := e.roles.Unassign(ctx, other.ID, adminRole.ID, agent(boss)); !errors.Is(err, domain.ErrForbidden) || !e.holds(other.ID, domain.RoleKeyAdmin) {
		t.Errorf("agent takes Administrator = %v", err)
	}
	// The same Administrator in the panel may.
	if err := e.roles.Unassign(ctx, other.ID, adminRole.ID, actor(boss)); err != nil {
		t.Errorf("panel takes Administrator = %v", err)
	}
}

func TestAgentRoleEditRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000911", admin, func(u *domain.User) { u.IsMCP = true })
	held := e.mkRole("held", domain.PermFeedPublish, domain.PermPollsManage)
	e.mkUser("+380500000912", holding("held"))
	free := e.mkRole("free", domain.PermFeedPublish)
	invited := e.mkRole("invited", domain.PermFeedPublish)
	e.inviteToRole(boss, invited.ID)
	perms := func(ps ...domain.Permission) []domain.Permission { return ps }

	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Fresh", Permissions: perms(domain.PermFeedPublish)}, agent(boss)); err != nil {
		t.Errorf("agent creates = %v", err)
	}
	if _, err := e.roles.Update(ctx, held.ID, domain.RoleInput{Name: "Held", Permissions: perms(domain.PermFeedPublish)}, agent(boss)); err != nil {
		t.Errorf("agent narrows a held role = %v", err)
	}
	if _, err := e.roles.Update(ctx, held.ID, domain.RoleInput{Name: "Held", Permissions: perms(domain.PermFeedPublish, domain.PermPeopleView)}, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("agent widens a held role = %v", err)
	}
	if got := e.role("held").Permissions; len(got) != 1 || got[0] != domain.PermFeedPublish {
		t.Errorf("held role = %v", got)
	}
	if _, err := e.roles.Update(ctx, free.ID, domain.RoleInput{Name: "Free", Permissions: perms(domain.PermFeedPublish, domain.PermPeopleView)}, agent(boss)); err != nil {
		t.Errorf("agent widens a role nobody holds = %v", err)
	}
	if _, err := e.roles.Update(ctx, invited.ID, domain.RoleInput{Name: "Invited", Permissions: perms(domain.PermFeedPublish, domain.PermPeopleView)}, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("agent widens a role an open invitation names = %v", err)
	}
	if _, err := e.roles.Update(ctx, held.ID, domain.RoleInput{Name: "Renamed", Permissions: perms(domain.PermFeedPublish)}, agent(boss)); err != nil {
		t.Errorf("agent renames a held role = %v", err)
	}
	if got := e.role("held").Name; got != "Renamed" {
		t.Errorf("name = %q", got)
	}

	// Delete: any holder counts, a disabled one too.
	sleeper := e.mkRole("sleeper", domain.PermFeedPublish)
	e.mkUser("+380500000913", holding("sleeper"), func(u *domain.User) { u.Status = domain.StatusDisabled })
	if err := e.roles.Delete(ctx, sleeper.ID, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("agent deletes a held role = %v", err)
	}
	if _, err := e.r.Roles.Get(ctx, sleeper.ID); err != nil {
		t.Errorf("held role gone: %v", err)
	}
	if err := e.roles.Delete(ctx, free.ID, agent(boss)); err != nil {
		t.Errorf("agent deletes an unheld role = %v", err)
	}
}

func TestNeedsApproval(t *testing.T) {
	t.Parallel()
	base := []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}
	changes := []struct {
		name  string
		in    domain.RoleInput
		wider bool
	}{
		{"wider", domain.RoleInput{Name: "R", Permissions: append([]domain.Permission{domain.PermPeopleView}, base...)}, true},
		{"narrower", domain.RoleInput{Name: "R", Permissions: []domain.Permission{domain.PermPollsManage}}, false},
		{"renamed", domain.RoleInput{Name: "Another name", Permissions: base}, false},
		{"implied", domain.RoleInput{Name: "R", Permissions: append([]domain.Permission{domain.PermPollsResultsView}, base...)}, false},
	}
	for _, use := range []string{"held", "unheld", "invited"} {
		for _, c := range changes {
			t.Run(use+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				e := newEnv(t)
				boss := e.mkUser("+380500000921", admin)
				r := e.mkRole("r", base...)
				switch use {
				case "held":
					e.mkUser("+380500000922", holding("r"))
				case "invited":
					e.inviteToRole(boss, r.ID)
				}
				got, err := e.roles.NeedsApproval(ctx, r.ID, c.in)
				if err != nil {
					t.Fatal(err)
				}
				if want := c.wider && use != "unheld"; got != want {
					t.Errorf("NeedsApproval = %v, want %v", got, want)
				}
				inUse, err := e.roles.InUse(ctx, r.ID)
				if err != nil || inUse != (use != "unheld") {
					t.Errorf("InUse = %v, %v", inUse, err)
				}
			})
		}
	}
}

func TestUnassignByPhone(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.roles.Region = "UA"
	boss := e.mkUser("+380500000931", admin, func(u *domain.User) { u.IsMCP = true })
	e.mkUser("+380500000932", admin)
	news := e.mkRole("news", domain.PermFeedPublish)
	holder := e.mkUser("+380500000933", holding("news"))
	plain := e.mkUser("+380500000934")
	before := e.auditTotal()

	if err := e.roles.UnassignByPhone(ctx, "+380500000999", news.ID, agent(boss)); err != nil {
		t.Errorf("unknown phone = %v", err)
	}
	if err := e.roles.UnassignByPhone(ctx, plain.Phone, news.ID, agent(boss)); err != nil {
		t.Errorf("a person without the role = %v", err)
	}
	if n := e.auditTotal(); n != before {
		t.Errorf("audit entries %d -> %d with nothing to take", before, n)
	}
	// Written as people type it, without the country code.
	if err := e.roles.UnassignByPhone(ctx, "050 000 0933", news.ID, agent(boss)); err != nil || e.holds(holder.ID, "news") {
		t.Errorf("a holder = %v", err)
	}
	if err := e.roles.UnassignByPhone(ctx, "12", news.ID, agent(boss)); fieldReason(err, "phone") != "invalid" {
		t.Errorf("a bad phone = %v", err)
	}
	if err := e.roles.UnassignByPhone(ctx, plain.Phone, 9999, agent(boss)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("an unknown role = %v", err)
	}
	// Administrator is refused before anyone is looked up: an unknown phone gets the same answer.
	adminRole := e.role(domain.RoleKeyAdmin)
	for _, phone := range []string{"+380500000932", "+380500000998"} {
		if err := e.roles.UnassignByPhone(ctx, phone, adminRole.ID, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("Administrator from %s = %v", phone, err)
		}
	}
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 1 || !strings.Contains(d[0], `"via":"mcp"`) {
		t.Errorf("role.unassigned details = %q", d)
	}
}

// A role keeps a gone module's key through an agent's edit (D1), and keeping it widens nothing.
func TestAgentKeepsHiddenModulePermission(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	boss := e.mkUser("+380500000941", admin, func(u *domain.User) { u.IsMCP = true })
	gone := domain.ModulePermission("gone", "x")
	r := e.mkRole("keeper", domain.PermFeedPublish, domain.PermPollsManage, gone)
	e.mkUser("+380500000942", holding("keeper"))
	in := domain.RoleInput{Name: "Keeper", Permissions: []domain.Permission{domain.PermFeedPublish}}

	if needs, err := e.roles.NeedsApproval(ctx, r.ID, in); err != nil || needs {
		t.Errorf("NeedsApproval = %v, %v", needs, err)
	}
	got, err := e.roles.Update(ctx, r.ID, in, agent(boss))
	if err != nil || !slices.Contains(got.Permissions, gone) || slices.Contains(got.Permissions, domain.PermPollsManage) {
		t.Errorf("agent narrows a role with a hidden key = %v, %v", got.Permissions, err)
	}
}

// TestPendingAssignMakesRoleInUse: a pending role.assign naming a role makes it in use (D2), so an agent cannot
// propose giving a narrow role and then widen it directly; once the proposal is decided, the role is free again.
func TestPendingAssignMakesRoleInUse(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	r := p.mkRole("r", domain.PermFeedPublish)
	other := p.mkRole("other", domain.PermFeedPublish)
	wider := domain.RoleInput{Name: "R", Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPeopleView}}

	pr := p.mustPropose(p.assign(r.ID, "+380500001091"))
	if inUse, err := p.roles.InUse(ctx, r.ID); err != nil || !inUse {
		t.Errorf("InUse with a pending role.assign = %v, %v", inUse, err)
	}
	if needs, err := p.roles.NeedsApproval(ctx, r.ID, wider); err != nil || !needs {
		t.Errorf("NeedsApproval = %v, %v", needs, err)
	}
	if _, err := p.roles.Update(ctx, r.ID, wider, p.agent); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("agent widens a role a pending role.assign names = %v", err)
	}
	if got := p.role("r").Permissions; !slices.Equal(got, []domain.Permission{domain.PermFeedPublish}) {
		t.Errorf("role r = %v", got)
	}
	// Another role is not touched by that proposal.
	if inUse, err := p.roles.InUse(ctx, other.ID); err != nil || inUse {
		t.Errorf("InUse of another role = %v, %v", inUse, err)
	}
	// Rejected, it no longer counts.
	if _, err := p.svc.Reject(ctx, pr.ID, "", actor(p.other)); err != nil {
		t.Fatal(err)
	}
	if inUse, err := p.roles.InUse(ctx, r.ID); err != nil || inUse {
		t.Errorf("InUse after the proposal was rejected = %v, %v", inUse, err)
	}
}
