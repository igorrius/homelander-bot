package domain_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// mkRole stores a role with the given permissions; its name is the key with a capital letter.
func (e *env) mkRole(key string, perms ...domain.Permission) domain.Role {
	e.t.Helper()
	r := domain.Role{Key: key, Name: strings.ToUpper(key[:1]) + key[1:], Permissions: perms}
	if err := e.r.Roles.Create(ctx, &r); err != nil {
		e.t.Fatal(err)
	}
	return r
}

// role returns the role with key.
func (e *env) role(key string) domain.Role {
	e.t.Helper()
	r, err := e.r.Roles.GetByKey(ctx, key)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// holding gives a user made by mkUser the roles with these keys.
func holding(keys ...string) func(*domain.User) {
	return func(u *domain.User) {
		for _, k := range keys {
			u.Roles = append(u.Roles, domain.RoleRef{Key: k})
		}
	}
}

// holds reports whether the stored user holds the role with key.
func (e *env) holds(id int64, key string) bool {
	return slices.ContainsFunc(e.get(id).Roles, func(r domain.RoleRef) bool { return r.Key == key })
}

func (e *env) userRoleRows(id int64) int {
	var n int
	_ = e.db.QueryRow(`SELECT count(*) FROM user_roles WHERE user_id = ?`, id).Scan(&n)
	return n
}

// auditDetails are the details of every entry with action, oldest first.
func (e *env) auditDetails(action string) []string {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT coalesce(details, '') FROM audit_log WHERE action = ? ORDER BY id`, action)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestUserChecks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkRole("news", domain.PermFeedPublish, domain.PermPollsManage)
	adm := e.mkUser("+380500000301", admin, func(u *domain.User) { u.IsMCP = true })
	editor := e.mkResident("+380500000302", e.apt(e.house, 1), holding("news"))
	plain := e.mkUser("+380500000303")
	off := e.mkResident("+380500000304", e.apt(e.house, 2), holding("news"), func(u *domain.User) { u.Status = domain.StatusDisabled })
	off = e.get(off.ID)

	if !adm.IsAdministrator() || !adm.Can(domain.PermPeopleErase) || !adm.HasRole() || !adm.Can(domain.PermStaff) || !adm.MCPEnabled() {
		t.Errorf("administrator: %+v", adm)
	}
	if adm.Resident() {
		t.Error("an administrator without a residency is a resident")
	}
	if editor.IsAdministrator() || !editor.Can(domain.PermFeedPublish) || !editor.Can(domain.PermPollsResultsView) ||
		editor.Can(domain.PermPeopleView) || !editor.HasRole() || !editor.Can(domain.PermStaff) || !editor.Resident() {
		t.Errorf("editor: %+v", editor)
	}
	if plain.HasRole() || plain.Can(domain.PermStaff) || plain.Can(domain.PermFeedPublish) || plain.Resident() {
		t.Errorf("plain: %+v", plain)
	}
	// A disabled person can do nothing and lives nowhere, whatever is stored.
	if off.HasRole() || off.Can(domain.PermFeedPublish) || off.Resident() || len(off.Roles) != 1 {
		t.Errorf("disabled: %+v", off)
	}
	// MCP needs an active Administrator, not only the flag.
	if u := e.mkUser("+380500000306", admin, func(u *domain.User) { u.IsMCP, u.Status = true, domain.StatusDisabled }); u.MCPEnabled() {
		t.Error("MCP enabled for a disabled administrator")
	}
	if u := e.mkUser("+380500000305", holding("news"), func(u *domain.User) { u.IsMCP = true }); u.MCPEnabled() {
		t.Error("MCP enabled without Administrator")
	}
}

func TestAssignNoEscalation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkUser("+380500000310", admin)
	e.mkRole("assigner", domain.PermRolesAssign, domain.PermFeedPublish)
	polls := e.mkRole("polls", domain.PermPollsManage)
	news := e.mkRole("news", domain.PermFeedPublish)
	results := e.mkRole("results", domain.PermPollsResultsView)
	boss := e.mkUser("+380500000311", holding("assigner"))
	target := e.mkUser("+380500000312")

	if err := e.roles.Assign(ctx, target.ID, polls.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("assign a wider role = %v", err)
	}
	if err := e.roles.Assign(ctx, target.ID, news.ID, actor(boss)); err != nil {
		t.Fatalf("assign a covered role = %v", err)
	}
	if !e.holds(target.ID, "news") || e.holds(target.ID, "polls") {
		t.Errorf("roles = %+v", e.get(target.ID).Roles)
	}
	// Unassigning follows the same rule.
	other := e.mkUser("+380500000313", holding("polls"))
	if err := e.roles.Unassign(ctx, other.ID, polls.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) || !e.holds(other.ID, "polls") {
		t.Errorf("unassign a wider role = %v", err)
	}
	if err := e.roles.Unassign(ctx, target.ID, news.ID, actor(boss)); err != nil || e.holds(target.ID, "news") {
		t.Errorf("unassign a covered role = %v", err)
	}
	// Implied permissions count: polls.manage covers polls.results.view.
	pollster := e.mkUser("+380500000314", holding("assigner", "polls"))
	if err := e.roles.Assign(ctx, target.ID, results.ID, actor(pollster)); err != nil {
		t.Errorf("assign an implied role = %v", err)
	}
	// Without roles.assign nobody hands out roles, not even the ones they hold.
	writer := e.mkUser("+380500000315", holding("news"))
	fresh := e.mkUser("+380500000316")
	if err := e.roles.Assign(ctx, fresh.ID, news.ID, actor(writer)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("assign without roles.assign = %v", err)
	}
	// Nor a module acting by itself.
	if err := e.roles.Assign(ctx, target.ID, news.ID, domain.Actor{Service: "mod"}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("assign by a service account = %v", err)
	}
	// A person with more rights than the actor is not theirs to change.
	if err := e.roles.Assign(ctx, other.ID, news.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) || e.holds(other.ID, "news") {
		t.Errorf("assign to a wider person = %v", err)
	}
}

func TestAssignAdministratorOnlyByAdministrator(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var all []domain.Permission
	for _, d := range domain.PermissionCatalog {
		all = append(all, d.Key)
	}
	e.mkRole("everything", all...)
	adminRole := e.role(domain.RoleKeyAdmin)
	boss := e.mkUser("+380500000320", admin)
	second := e.mkUser("+380500000321", admin)
	almighty := e.mkUser("+380500000322", holding("everything"))
	target := e.mkUser("+380500000323")

	if err := e.roles.Assign(ctx, target.ID, adminRole.ID, actor(almighty)); !errors.Is(err, domain.ErrForbidden) || e.holds(target.ID, domain.RoleKeyAdmin) {
		t.Errorf("non-administrator assigns admin = %v", err)
	}
	if err := e.roles.Unassign(ctx, second.ID, adminRole.ID, actor(almighty)); !errors.Is(err, domain.ErrForbidden) || !e.holds(second.ID, domain.RoleKeyAdmin) {
		t.Errorf("non-administrator unassigns admin = %v", err)
	}
	if err := e.roles.Assign(ctx, target.ID, adminRole.ID, actor(boss)); err != nil || !e.get(target.ID).IsAdministrator() {
		t.Errorf("administrator assigns admin = %v", err)
	}
	if err := e.roles.Unassign(ctx, target.ID, adminRole.ID, actor(boss)); err != nil || e.holds(target.ID, domain.RoleKeyAdmin) {
		t.Errorf("administrator unassigns admin = %v", err)
	}
	// Not even a role that somehow holds the "*" sentinel: Administrator itself is needed.
	e.mkRole("star", domain.PermAll)
	star := e.mkUser("+380500000325", holding("star"))
	if err := e.roles.Assign(ctx, target.ID, adminRole.ID, actor(star)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a holder of * who is not an Administrator assigns admin = %v", err)
	}
	// An administrator who is not active can't act as one.
	idle := e.mkUser("+380500000324", admin, func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	if err := e.roles.Assign(ctx, target.ID, adminRole.ID, actor(idle)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("inactive administrator assigns admin = %v", err)
	}
}

func TestNoSelfChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	manager := e.mkRole("manager", domain.PermPeopleManage)
	adminRole := e.role(domain.RoleKeyAdmin)
	boss := e.mkUser("+380500000330", admin)
	e.mkUser("+380500000331", admin)
	if err := e.roles.Assign(ctx, boss.ID, manager.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) || e.holds(boss.ID, "manager") {
		t.Errorf("assign to self = %v", err)
	}
	if err := e.roles.Unassign(ctx, boss.ID, adminRole.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) || !e.holds(boss.ID, domain.RoleKeyAdmin) {
		t.Errorf("unassign from self = %v", err)
	}
}

func TestUnassignLastAdmin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminRole := e.role(domain.RoleKeyAdmin)
	last := e.mkUser("+380500000340", admin)
	// An administrator who is not active does not count.
	e.mkUser("+380500000341", admin, func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	if err := e.roles.Unassign(ctx, last.ID, adminRole.ID, domain.Actor{}); !errors.Is(err, domain.ErrLastAdmin) || !e.holds(last.ID, domain.RoleKeyAdmin) {
		t.Errorf("unassign the last administrator = %v", err)
	}
}

func TestUnassignFirstAdmin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adminRole := e.role(domain.RoleKeyAdmin)
	first := e.mkUser("+380500000350", admin, func(u *domain.User) { u.Source = domain.SourceBootstrap })
	second := e.mkUser("+380500000351", admin)
	if err := e.roles.Unassign(ctx, first.ID, adminRole.ID, actor(second)); !errors.Is(err, domain.ErrFirstAdmin) || !e.holds(first.ID, domain.RoleKeyAdmin) {
		t.Errorf("unassign the first administrator = %v", err)
	}
	// Other roles of the first administrator come and go as anyone's.
	news := e.mkRole("news", domain.PermFeedPublish)
	if err := e.roles.Assign(ctx, first.ID, news.ID, actor(second)); err != nil {
		t.Fatal(err)
	}
	if err := e.roles.Unassign(ctx, first.ID, news.ID, actor(second)); err != nil {
		t.Errorf("unassign another role of the first administrator = %v", err)
	}
}

func TestAdminAlerts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	en := func(ctxT) string { return "en" }
	n := &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en}
	e.roles.Alerts = &domain.AccessAlerts{R: e.r, Notifier: n, I18n: tr, DefaultLocale: en}
	boss := e.mkUser("+380500000360", admin, func(u *domain.User) { u.FirstName, u.LastName = "Boss", "One" })
	e.link(boss, "360")
	res := e.mkUser("+380500000361", func(u *domain.User) { u.FirstName, u.LastName = "New", "Person" })
	adminRole, manager := e.role(domain.RoleKeyAdmin), e.mkRole("manager", domain.PermPeopleManage)

	if err := e.roles.Assign(ctx, res.ID, adminRole.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	texts := e.outboxTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "Boss One") || !strings.Contains(texts[0], "New Person") || !strings.Contains(texts[0], "admin") {
		t.Fatalf("adminGranted alerts = %q", texts)
	}
	if err := e.roles.Unassign(ctx, res.ID, adminRole.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	texts = e.outboxTexts()
	if len(texts) != 2 || !strings.Contains(texts[1], "New Person") || !strings.Contains(texts[1], "no longer") {
		t.Fatalf("adminRemoved alerts = %q", texts)
	}
	if err := e.roles.Assign(ctx, res.ID, manager.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := len(e.outboxTexts()); got != 2 {
		t.Errorf("assigning manager alerted: %d", got)
	}
	if d := e.auditDetails(domain.ActRoleAssigned); len(d) != 2 || d[0] != `{"role":"admin"}` || d[1] != `{"role":"manager"}` {
		t.Errorf("role.assigned details = %q", d)
	}
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 1 || d[0] != `{"role":"admin"}` {
		t.Errorf("role.unassigned details = %q", d)
	}
	// Assigning a role again changes nothing and says nothing.
	if err := e.roles.Assign(ctx, res.ID, manager.ID, actor(boss)); err != nil || e.auditCount(domain.ActRoleAssigned) != 2 {
		t.Errorf("assign again: %v, audits %d", err, e.auditCount(domain.ActRoleAssigned))
	}
}

func TestRemovedAdminLosesSessionsAndAgents(t *testing.T) {
	t.Parallel()
	m := newMCPEnv(t)
	other := m.get(m.mkUser("+380500000370", admin).ID)
	m.tokens()
	m.session(m.admin)
	if gs, _ := m.auth.Grants(ctx, m.admin.ID); len(gs) != 1 {
		t.Fatalf("grants = %d", len(gs))
	}
	revoked := m.auditCount(domain.ActMCPClientRevoked)
	if err := m.roles.Unassign(ctx, m.admin.ID, m.role(domain.RoleKeyAdmin).ID, actor(other)); err != nil {
		t.Fatal(err)
	}
	if m.sessions(m.admin) != 0 {
		t.Error("a removed administrator keeps their sessions")
	}
	if gs, _ := m.auth.Grants(ctx, m.admin.ID); len(gs) != 0 || m.auditCount(domain.ActMCPClientRevoked) != revoked+1 {
		t.Errorf("a removed administrator keeps their agents: %d", len(gs))
	}
	// A role other than Administrator ends the sessions too: the rights shrink at once.
	news := m.mkRole("news", domain.PermFeedPublish)
	if err := m.roles.Assign(ctx, m.admin.ID, news.ID, actor(other)); err != nil {
		t.Fatal(err)
	}
	m.session(m.admin)
	if err := m.roles.Unassign(ctx, m.admin.ID, news.ID, actor(other)); err != nil || m.sessions(m.admin) != 0 {
		t.Errorf("unassign news: %v, sessions %d", err, m.sessions(m.admin))
	}
}

func TestGuardTarget(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkRole("manager", domain.PermPeopleManage)
	e.mkRole("senior", domain.PermPeopleManage, domain.PermPollsManage)
	boss := e.mkUser("+380500000380", admin)
	e.link(boss, "380")
	e.mkUser("+380500000381", admin)
	mgr := e.mkUser("+380500000382", holding("manager"))
	peer := e.mkUser("+380500000383", holding("manager"))
	senior := e.mkUser("+380500000384", holding("senior"))
	res := e.mkResident("+380500000385", e.apt(e.house, 5))

	if _, err := e.users.Update(ctx, boss.ID, domain.UserPatch{FirstName: ptr("X")}, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager edits an administrator = %v", err)
	}
	if err := e.users.Disable(ctx, boss.ID, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager disables an administrator = %v", err)
	}
	if err := e.users.MoveOut(ctx, boss.ID, domain.MoveOutInput{}, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager moves an administrator out = %v", err)
	}
	if err := e.users.UnlinkChannel(ctx, boss.ID, e.onlyChannel(boss), actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager unlinks an administrator = %v", err)
	}
	if _, err := e.users.Update(ctx, boss.ID, domain.UserPatch{IsMCP: ptr(false)}, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager turns MCP off = %v", err)
	}
	if err := e.users.Erase(ctx, boss.ID, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager erases an administrator = %v", err)
	}
	if err := e.users.Disable(ctx, senior.ID, actor(mgr)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager disables a person with more rights = %v", err)
	}
	if got := e.get(boss.ID); got.Status != domain.StatusActive || got.FirstName != "F" || !got.IsAdministrator() {
		t.Errorf("administrator changed: %+v", got)
	}
	if _, err := e.users.Update(ctx, peer.ID, domain.UserPatch{FirstName: ptr("Peer")}, actor(mgr)); err != nil {
		t.Errorf("manager edits a peer = %v", err)
	}
	if err := e.users.Disable(ctx, res.ID, actor(mgr)); err != nil {
		t.Errorf("manager disables a resident = %v", err)
	}
	if err := e.users.Disable(ctx, senior.ID, actor(boss)); err != nil {
		t.Errorf("administrator disables a senior = %v", err)
	}
}

// onlyChannel is the id of u's only messenger account.
func (e *env) onlyChannel(u domain.User) int64 {
	e.t.Helper()
	cs, err := e.r.Channels.ListByUser(ctx, u.ID)
	if err != nil || len(cs) != 1 {
		e.t.Fatalf("channels of %d: %v %v", u.ID, cs, err)
	}
	return cs[0].ID
}

func TestAddUserWithRoles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000390", admin)
	e.mkRole("assigner", domain.PermRolesAssign, domain.PermPeopleManage, domain.PermFeedPublish)
	polls, news := e.mkRole("polls", domain.PermPollsManage), e.mkRole("news", domain.PermFeedPublish)
	adminRole := e.role(domain.RoleKeyAdmin)
	mgr := e.mkUser("+380500000391", holding("assigner"))

	for name, ids := range map[string][]int64{"wider": {news.ID, polls.ID}, "admin": {adminRole.ID}} {
		_, err := e.users.AddUser(ctx, domain.NewUser{Phone: "+380500000392", FirstName: "A", LastName: "B", RoleIDs: ids}, actor(mgr))
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: add = %v", name, err)
		}
		if _, err := e.r.Users.GetByPhone(ctx, "+380500000392"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: the refused user was stored: %v", name, err)
		}
	}
	u, err := e.users.AddUser(ctx, domain.NewUser{Phone: "+380500000392", FirstName: "A", LastName: "B", RoleIDs: []int64{news.ID}}, actor(mgr))
	if err != nil || len(u.Roles) != 1 || u.Roles[0].Key != "news" || !u.Perms.Has(domain.PermFeedPublish) {
		t.Errorf("add with a covered role = %+v %v", u, err)
	}
	u, err = e.users.AddUser(ctx, domain.NewUser{Phone: "+380500000393", FirstName: "A", LastName: "B", RoleIDs: []int64{adminRole.ID}}, actor(boss))
	if err != nil || !e.holds(u.ID, domain.RoleKeyAdmin) || !u.Perms.Has(domain.PermAll) {
		t.Errorf("administrator adds an administrator = %+v %v", u, err)
	}
	if e.auditCount(domain.ActRoleAssigned) != 2 {
		t.Errorf("role.assigned audits = %d", e.auditCount(domain.ActRoleAssigned))
	}
}

func TestDisableStripsRoles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkRole("manager", domain.PermPeopleManage)
	boss := e.mkUser("+380500000400", admin)
	m1 := e.mkUser("+380500000401", holding("manager"))
	m2 := e.mkResident("+380500000402", e.apt(e.house, 4), holding("manager"))
	m3 := e.mkUser("+380500000403", holding("manager"))
	second := e.mkUser("+380500000404", admin)

	if err := e.users.Disable(ctx, m1.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if e.userRoleRows(m1.ID) != 0 {
		t.Error("disabled manager keeps roles")
	}
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 1 || d[0] != `{"reason":"disabled","role":"manager"}` {
		t.Errorf("after disable: %q", d)
	}
	// Enabling gives nothing back.
	if err := e.users.Enable(ctx, m1.ID, actor(boss)); err != nil || len(e.get(m1.ID).Roles) != 0 {
		t.Errorf("enable: %v %+v", err, e.get(m1.ID).Roles)
	}
	if err := e.users.MoveOut(ctx, m2.ID, domain.MoveOutInput{}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if e.userRoleRows(m2.ID) != 0 {
		t.Error("moved-out manager keeps roles")
	}
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 2 || d[1] != `{"reason":"moved_out","role":"manager"}` {
		t.Errorf("after move out: %q", d)
	}
	// An administrator who is disabled loses Administrator, with the alert path.
	if err := e.users.Disable(ctx, second.ID, actor(boss)); err != nil || e.userRoleRows(second.ID) != 0 {
		t.Errorf("disable an administrator: %v, roles %d", err, e.userRoleRows(second.ID))
	}
	// Someone disabled before roles existed may still hold one: Enable takes it (only from an actor who covers it).
	legacy := e.mkUser("+380500000405", admin, func(u *domain.User) { u.Status = domain.StatusDisabled })
	if err := e.users.Enable(ctx, legacy.ID, actor(e.mkUser("+380500000406", holding("manager")))); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("manager enables a disabled administrator = %v", err)
	}
	if err := e.users.Enable(ctx, legacy.ID, actor(boss)); err != nil || e.userRoleRows(legacy.ID) != 0 || e.get(legacy.ID).IsAdministrator() {
		t.Errorf("enable a disabled administrator: %v, roles %d", err, e.userRoleRows(legacy.ID))
	}
	// Erasing a role holder is still refused: the roles go first, by hand.
	err := e.users.Erase(ctx, m3.ID, actor(boss))
	wantFields(t, err, map[string]string{"role": "staff"})
	if e.userRoleRows(m3.ID) != 1 || e.get(m3.ID).ErasedAt != nil {
		t.Error("a refused erase changed the person")
	}
}

func TestMoveOutLastAdmin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	last := e.mkResident("+380500000410", e.apt(e.house, 6), admin)
	if err := e.users.MoveOut(ctx, last.ID, domain.MoveOutInput{}, actor(last)); !errors.Is(err, domain.ErrLastAdmin) {
		t.Errorf("move out the last administrator = %v", err)
	}
	got := e.get(last.ID)
	if got.Status != domain.StatusActive || got.MovedOutAt != nil || !got.IsAdministrator() || !got.Resident() || e.userRoleRows(last.ID) != 1 {
		t.Errorf("the last administrator changed: %+v", got)
	}
	if e.auditCount(domain.ActRoleUnassigned) != 0 || e.auditCount(domain.ActUserMovedOut) != 0 {
		t.Error("a refused move out was audited")
	}
}

// roleLabel is the label the system keeps for the role.
func (e *env) roleLabel(r domain.Role) (domain.Label, []int64) {
	e.t.Helper()
	ls, err := e.r.Labels.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, l := range ls {
		if l.RoleID != nil && *l.RoleID == r.ID {
			ts, err := e.r.Labels.Targets(ctx, l.ID)
			if err != nil {
				e.t.Fatal(err)
			}
			var users []int64
			for _, t := range ts {
				if t.Type == domain.TargetUser {
					users = append(users, t.ID)
				}
			}
			slices.Sort(users)
			return l, users
		}
	}
	e.t.Fatalf("no label for role %s", r.Key)
	return domain.Label{}, nil
}

func TestRoleLabelFollowsHolders(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	manager := e.mkRole("manager", domain.PermPeopleManage)
	boss := e.mkUser("+380500000420", admin)
	m1 := e.mkUser("+380500000421", holding("manager"))
	m2 := e.mkUser("+380500000422", holding("manager"))
	e.mkUser("+380500000423", holding("manager"), func(u *domain.User) { u.Status = domain.StatusDisabled })
	plain := e.mkUser("+380500000424")
	if err := domain.SyncRoleLabels(ctx, e.r, e.clock.Now, "en", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	l, users := e.roleLabel(manager)
	if l.Name != manager.Name || !l.Managed() || !slices.Equal(users, []int64{m1.ID, m2.ID}) {
		t.Errorf("manager label %+v on %v", l, users)
	}
	adminRole := e.role(domain.RoleKeyAdmin)
	if al, users := e.roleLabel(adminRole); al.Name != "Administrator" || !slices.Equal(users, []int64{boss.ID}) {
		t.Errorf("admin label %+v on %v", al, users)
	}
	// Assign and Unassign keep it in step.
	if err := e.roles.Assign(ctx, plain.ID, manager.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if err := e.roles.Unassign(ctx, m1.ID, manager.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, users := e.roleLabel(manager); !slices.Equal(users, []int64{m2.ID, plain.ID}) {
		t.Errorf("after changes the label is on %v", users)
	}
	// So does disabling a holder (StripAll).
	if err := e.users.Disable(ctx, m2.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, users := e.roleLabel(manager); !slices.Equal(users, []int64{plain.ID}) {
		t.Errorf("after disable the label is on %v", users)
	}
	// Admins can't rename, delete or hand it out by hand.
	labels := &domain.LabelService{R: e.r, Now: e.clock.Now}
	if err := labels.Delete(ctx, l.ID, actor(boss)); err == nil {
		t.Error("a role label was deleted")
	}
	if _, err := labels.Update(ctx, l.ID, "Other", "", actor(boss)); err == nil {
		t.Error("a role label was renamed")
	}
	// Syncing again changes nothing.
	before := e.auditCount(domain.ActLabelBound) + e.auditCount(domain.ActLabelUnbound) + e.auditCount(domain.ActLabelCreated)
	if err := domain.SyncRoleLabels(ctx, e.r, e.clock.Now, "en", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if after := e.auditCount(domain.ActLabelBound) + e.auditCount(domain.ActLabelUnbound) + e.auditCount(domain.ActLabelCreated); after != before {
		t.Errorf("a second sync changed labels: %d -> %d", before, after)
	}
}

// TestAdminLabelLocalised: the Administrator role can't be renamed, so its label is named in the community's default
// language (the site's, else the locale given); custom roles keep their stored names.
func TestAdminLabelLocalised(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	manager := e.mkRole("manager", domain.PermPeopleManage)
	adminRole := e.role(domain.RoleKeyAdmin)
	e.mkUser("+380500000450", admin)
	sync := func(locale string) {
		t.Helper()
		if err := domain.SyncRoleLabels(ctx, e.r, e.clock.Now, locale, domain.Actor{}); err != nil {
			t.Fatal(err)
		}
	}
	names := func() (string, string) {
		al, _ := e.roleLabel(adminRole)
		ml, _ := e.roleLabel(manager)
		return al.Name, ml.Name
	}
	// No site language saved: the locale given names it.
	sync("uk")
	if a, m := names(); a != "Адміністратор" || m != "Manager" {
		t.Errorf("uk community: %q, %q", a, m)
	}
	// The site's default language wins over the locale given.
	if err := e.r.Site.Save(ctx, domain.SiteSettings{DefaultLocale: "en"}); err != nil {
		t.Fatal(err)
	}
	sync("uk")
	if a, m := names(); a != "Administrator" || m != "Manager" {
		t.Errorf("en community: %q, %q", a, m)
	}
	if err := e.r.Site.Save(ctx, domain.SiteSettings{DefaultLocale: "uk"}); err != nil {
		t.Fatal(err)
	}
	sync("en")
	if a, _ := names(); a != "Адміністратор" {
		t.Errorf("back to uk: %q", a)
	}
	// A language without a name of its own falls back to English.
	if err := e.r.Site.Save(ctx, domain.SiteSettings{DefaultLocale: "de"}); err != nil {
		t.Fatal(err)
	}
	sync("uk")
	if a, _ := names(); a != "Administrator" {
		t.Errorf("de community: %q", a)
	}
}

// TestEnableStripsLegacyRolesQuietly: a role left on a person disabled before roles existed goes on Enable with
// reason legacy_disabled, and no adminRemoved alert (nobody lost an active role).
func TestEnableStripsLegacyRolesQuietly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	en := func(ctxT) string { return "en" }
	n := &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en}
	e.users.Alerts = &domain.AccessAlerts{R: e.r, Notifier: n, I18n: tr, DefaultLocale: en}
	boss := e.mkUser("+380500000460", admin)
	e.link(boss, "460")
	legacy := e.mkUser("+380500000461", admin, func(u *domain.User) { u.Status = domain.StatusDisabled })
	if err := e.users.Enable(ctx, legacy.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if e.userRoleRows(legacy.ID) != 0 || e.get(legacy.ID).IsAdministrator() {
		t.Error("the legacy Administrator role stayed")
	}
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 1 || d[0] != `{"reason":"legacy_disabled","role":"admin"}` {
		t.Errorf("role.unassigned details = %q", d)
	}
	if texts := e.outboxTexts(); len(texts) != 0 {
		t.Errorf("enable alerted: %q", texts)
	}
	// Disabling an active administrator still alerts.
	second := e.mkUser("+380500000462", admin)
	if err := e.users.Disable(ctx, second.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if texts := e.outboxTexts(); len(texts) != 1 {
		t.Errorf("disable alerts = %q", texts)
	}
}

// TestAssignRefusesClosedAccounts: a disabled or erased person gets no role; a pending applicant or someone yet to
// activate may.
func TestAssignRefusesClosedAccounts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	news := e.mkRole("news", domain.PermFeedPublish)
	boss := e.mkUser("+380500000470", admin)
	erasedAt := e.clock.Now()
	for i, c := range []struct {
		name string
		mod  func(*domain.User)
		want error
	}{
		{"disabled", func(u *domain.User) { u.Status = domain.StatusDisabled }, domain.ErrConflict},
		{"erased", func(u *domain.User) { u.Status, u.ErasedAt = domain.StatusDisabled, &erasedAt }, domain.ErrConflict},
		{"erased applicant", func(u *domain.User) { u.Status, u.ErasedAt = domain.StatusRejected, &erasedAt }, domain.ErrConflict},
		{"pending", func(u *domain.User) { u.Status = domain.StatusPendingApproval }, nil},
		{"awaiting", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation }, nil},
	} {
		u := e.mkUser("+38050000048"+strconv.Itoa(i), c.mod)
		err := e.roles.Assign(ctx, u.ID, news.ID, actor(boss))
		if !errors.Is(err, c.want) || (c.want != nil) == e.holds(u.ID, "news") {
			t.Errorf("%s: assign = %v, holds %v", c.name, err, e.holds(u.ID, "news"))
		}
	}
}

// TestApproveSyncsRoleLabel: a pending applicant given a role gets its label once their approval makes them active.
func TestApproveSyncsRoleLabel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	news := e.mkRole("news", domain.PermFeedPublish)
	boss := e.mkUser("+380500000490", admin)
	p := e.mkUser("+380500000491", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(p, "491")
	if err := e.roles.Assign(ctx, p.ID, news.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, users := e.roleLabel(news); len(users) != 0 {
		t.Fatalf("a pending holder has the label: %v", users)
	}
	if err := e.users.Approve(ctx, p.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if e.get(p.ID).Status != domain.StatusActive {
		t.Fatalf("approved status = %s", e.get(p.ID).Status)
	}
	if _, users := e.roleLabel(news); !slices.Equal(users, []int64{p.ID}) {
		t.Errorf("after approval the label is on %v", users)
	}
}

// TestAssignUnknown: an unknown role or person is not found.
func TestAssignUnknown(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	news := e.mkRole("news", domain.PermFeedPublish)
	boss := e.mkUser("+380500000430", admin)
	target := e.mkUser("+380500000431")
	if err := e.roles.Assign(ctx, target.ID, news.ID+100, actor(boss)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("assign unknown role = %v", err)
	}
	if err := e.roles.Assign(ctx, target.ID+100, news.ID, actor(boss)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("assign to unknown user = %v", err)
	}
}

// TestRoleLabelFollowsActivation: a role holder added before they activate gets the role's label once they link
// their messenger, and loses it when it is unlinked.
func TestRoleLabelFollowsActivation(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	news := a.mkRole("news", domain.PermFeedPublish)
	boss := a.mkUser("+380500000440", admin)
	u, err := a.users.AddUser(ctx, domain.NewUser{Phone: "+380500000441", FirstName: "A", LastName: "B", RoleIDs: []int64{news.ID}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if _, users := a.roleLabel(news); len(users) != 0 {
		t.Errorf("the label is on %v before activation", users)
	}
	if res, _, err := activate(a, "441", "+380500000441"); err != nil || res != domain.Activated {
		t.Fatalf("activate = %s %v", res, err)
	}
	if _, users := a.roleLabel(news); !slices.Equal(users, []int64{u.ID}) {
		t.Errorf("after activation the label is on %v", users)
	}
	if err := a.users.UnlinkChannel(ctx, u.ID, a.onlyChannel(u), actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, users := a.roleLabel(news); len(users) != 0 {
		t.Errorf("after unlink the label is on %v", users)
	}
}
