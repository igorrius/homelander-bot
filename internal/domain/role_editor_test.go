package domain_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// fieldReason returns the reason a validation error gives for field, or "" when err is not one.
func fieldReason(err error, field string) string {
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		return ""
	}
	return ve.Fields[field]
}

// roleCount counts the stored roles.
func (e *env) roleCount() int {
	e.t.Helper()
	rs, err := e.r.Roles.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	return len(rs)
}

// withAlerts makes the role service alert the administrators, in English.
func (e *env) withAlerts() {
	e.t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		e.t.Fatal(err)
	}
	en := func(ctxT) string { return "en" }
	n := &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en}
	e.roles.Alerts = &domain.AccessAlerts{R: e.r, Notifier: n, I18n: tr, DefaultLocale: en}
}

func TestRoleCreateNoEscalation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkUser("+380500000600", admin)
	e.mkRole("editor", domain.PermRolesManage, domain.PermFeedPublish)
	ed := e.mkUser("+380500000601", holding("editor"))

	r, err := e.roles.Create(ctx, domain.RoleInput{Name: " News ", Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(ed))
	if err != nil {
		t.Fatalf("create a covered role = %v", err)
	}
	if !regexp.MustCompile(`^r_[a-z2-7]{8}$`).MatchString(r.Key) || r.Name != "News" || r.System {
		t.Errorf("role = %+v", r)
	}
	if got, err := e.r.Roles.Get(ctx, r.ID); err != nil || got.Key != r.Key || !slices.Equal(got.Permissions, []domain.Permission{domain.PermFeedPublish}) {
		t.Errorf("stored = %+v, %v", got, err)
	}
	want := `{"name":"News","permissions":["feed.publish"],"role":"` + r.Key + `"}`
	if d := e.auditDetails(domain.ActRoleCreated); len(d) != 1 || d[0] != want {
		t.Errorf("role.created details = %q, want %q", d, want)
	}
	// The new role has its label at once.
	if l, _ := e.roleLabel(r); l.Name != "News" {
		t.Errorf("label = %+v", l)
	}

	n := e.roleCount()
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Polls", Permissions: []domain.Permission{domain.PermPollsManage}}, actor(ed)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("create a wider role = %v", err)
	}
	if e.roleCount() != n {
		t.Error("a refused role was stored")
	}
	// Without roles.manage nobody makes roles, nor does a module by itself.
	writer := e.mkUser("+380500000602", holding(r.Key))
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Mine", Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(writer)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("create without roles.manage = %v", err)
	}
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Bot"}, domain.Actor{Service: "mod"}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("create by a service = %v", err)
	}
	if e.roleCount() != n {
		t.Error("a refused role was stored")
	}
}

func TestRoleRefusesSentinels(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000610", admin)
	n := e.roleCount()
	for _, p := range []domain.Permission{domain.PermAll, domain.PermStaff, "nope"} {
		_, err := e.roles.Create(ctx, domain.RoleInput{Name: "Bad " + string(p), Permissions: []domain.Permission{p}}, actor(boss))
		if fieldReason(err, "permissions") != "invalid" {
			t.Errorf("create with %q = %v", p, err)
		}
	}
	if e.roleCount() != n {
		t.Error("a role with a sentinel was stored")
	}
	// Nor through an update.
	r, err := e.roles.Create(ctx, domain.RoleInput{Name: "Fine", Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Fine", Permissions: []domain.Permission{domain.PermAll}}, actor(boss)); fieldReason(err, "permissions") != "invalid" {
		t.Errorf("update with * = %v", err)
	}
	if got := e.role(r.Key); !slices.Equal(got.Permissions, []domain.Permission{domain.PermFeedPublish}) {
		t.Errorf("permissions = %v", got.Permissions)
	}
}

func TestRoleNameRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000620", admin)
	create := func(name, desc string) error {
		_, err := e.roles.Create(ctx, domain.RoleInput{Name: name, Description: desc}, actor(boss))
		return err
	}
	for _, name := range []string{"", "   "} {
		if err := create(name, ""); fieldReason(err, "name") != "required" {
			t.Errorf("name %q = %v", name, err)
		}
	}
	if err := create(strings.Repeat("я", domain.MaxRoleName+1), ""); fieldReason(err, "name") != "too_long" {
		t.Errorf("long name = %v", err)
	}
	if err := create(strings.Repeat("я", domain.MaxRoleName), ""); err != nil {
		t.Errorf("name at the limit = %v", err)
	}
	if err := create("manager", ""); err != nil {
		t.Fatal(err)
	}
	if err := create("Manager", ""); fieldReason(err, "name") != "taken" {
		t.Errorf("taken name = %v", err)
	}
	if err := create("Administrator", ""); fieldReason(err, "name") != "taken" {
		t.Errorf("the system role's name = %v", err)
	}
	if err := create("Clerk", strings.Repeat("я", domain.MaxRoleDescription+1)); fieldReason(err, "description") != "too_long" {
		t.Errorf("long description = %v", err)
	}
	// A role keeps its own name on update, in another case too.
	clerk, err := e.roles.Create(ctx, domain.RoleInput{Name: "Clerk"}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.roles.Update(ctx, clerk.ID, domain.RoleInput{Name: "CLERK", Description: "desk"}, actor(boss)); err != nil {
		t.Errorf("update keeping the name = %v", err)
	}
	if _, err := e.roles.Update(ctx, clerk.ID, domain.RoleInput{Name: "MANAGER"}, actor(boss)); fieldReason(err, "name") != "taken" {
		t.Errorf("rename to a taken name = %v", err)
	}
}

func TestSystemRoleNotEditable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000630", admin)
	adm := e.role(domain.RoleKeyAdmin)
	if _, err := e.roles.Update(ctx, adm.ID, domain.RoleInput{Name: "Boss"}, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("update admin = %v", err)
	}
	if err := e.roles.Delete(ctx, adm.ID, actor(boss)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("delete admin = %v", err)
	}
	if got := e.role(domain.RoleKeyAdmin); got.Name != adm.Name || !slices.Equal(got.Permissions, []domain.Permission{domain.PermAll}) {
		t.Errorf("admin = %+v", got)
	}
	if !e.holds(boss.ID, domain.RoleKeyAdmin) {
		t.Error("administrator lost the role")
	}
}

func TestRoleUpdateNeedsCoverage(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkUser("+380500000640", admin)
	wide := e.mkRole("wide", domain.PermFeedPublish, domain.PermPollsManage)
	e.mkRole("editor", domain.PermRolesManage, domain.PermFeedPublish)
	ed := e.mkUser("+380500000641", holding("editor"))

	_, err := e.roles.Update(ctx, wide.ID, domain.RoleInput{Name: wide.Name, Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(ed))
	if !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("narrow a role the editor doesn't cover = %v", err)
	}
	if got := e.role("wide"); len(got.Permissions) != 2 {
		t.Errorf("permissions = %v", got.Permissions)
	}
	// A covered role the editor may change, but not widen past their own rights.
	news := e.mkRole("news", domain.PermFeedPublish)
	if _, err := e.roles.Update(ctx, news.ID, domain.RoleInput{Name: "News", Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}}, actor(ed)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("widen past the editor = %v", err)
	}
	if _, err := e.roles.Update(ctx, news.ID, domain.RoleInput{Name: "Newsroom", Description: "posts"}, actor(ed)); err != nil {
		t.Errorf("update a covered role = %v", err)
	}
	got := e.role("news")
	if got.Name != "Newsroom" || got.Description != "posts" || len(got.Permissions) != 0 {
		t.Errorf("updated = %+v", got)
	}
	want := `{"name":"Newsroom","permissions":[],"role":"news"}`
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 1 || d[0] != want {
		t.Errorf("role.updated details = %q, want %q", d, want)
	}
	if _, err := e.roles.Update(ctx, 999999, domain.RoleInput{Name: "Ghost"}, actor(ed)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update a missing role = %v", err)
	}
}

func TestRiskPermissionAlert(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.withAlerts()
	boss := e.mkUser("+380500000650", admin, func(u *domain.User) { u.FirstName, u.LastName = "Boss", "One" })
	e.link(boss, "650")

	r, err := e.roles.Create(ctx, domain.RoleInput{Name: "Concierge", Permissions: []domain.Permission{domain.PermPeopleContacts}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	texts := e.outboxTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "Concierge") || !strings.Contains(texts[0], "Boss One") {
		t.Fatalf("riskPermissionAdded alerts = %q", texts)
	}
	update := func(perms ...domain.Permission) {
		t.Helper()
		if _, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Concierge", Permissions: perms}, actor(boss)); err != nil {
			t.Fatal(err)
		}
	}
	update(domain.PermPeopleContacts, domain.PermFeedPublish)
	if got := len(e.outboxTexts()); got != 1 {
		t.Errorf("adding feed.publish alerted: %d", got)
	}
	// D1: modules.manage is risky. Two risky keys at once are one alert.
	update(domain.PermPeopleContacts, domain.PermFeedPublish, domain.PermModulesManage, domain.PermPeopleErase)
	if got := len(e.outboxTexts()); got != 2 {
		t.Errorf("adding modules.manage and people.erase: %d alerts", got)
	}
	update(domain.PermPeopleContacts, domain.PermFeedPublish, domain.PermModulesManage, domain.PermPeopleErase)
	if got := len(e.outboxTexts()); got != 2 {
		t.Errorf("re-saving the same risky set alerted: %d", got)
	}
	// A role without risky keys says nothing.
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Writer", Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := len(e.outboxTexts()); got != 2 {
		t.Errorf("a plain role alerted: %d", got)
	}
}

func TestRoleStoresCatalogKeysOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000655", admin)
	r, err := e.roles.Create(ctx, domain.RoleInput{Name: "Mixed", Permissions: []domain.Permission{
		domain.PermAuditView, domain.PermFeedPublish, domain.PermPeopleView, domain.PermFeedPublish}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Permission{domain.PermPeopleView, domain.PermFeedPublish, domain.PermAuditView}
	if !slices.Equal(r.Permissions, want) {
		t.Errorf("permissions = %v, want %v (catalog order, no duplicates)", r.Permissions, want)
	}
}

func TestRoleRenameRenamesLabel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000660", admin)
	r, err := e.roles.Create(ctx, domain.RoleInput{Name: "Manager", Permissions: []domain.Permission{domain.PermPeopleView}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Caretaker", Permissions: r.Permissions}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if l, _ := e.roleLabel(r); l.Name != "Caretaker" {
		t.Errorf("label = %q", l.Name)
	}
	if got := e.role(r.Key); got.Key != r.Key || got.Name != "Caretaker" {
		t.Errorf("role = %+v", got)
	}
}

func TestRoleDeleteRemovesHoldersAndLabel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000670", admin)
	r := e.mkRole("manager", domain.PermPeopleView)
	h1 := e.mkUser("+380500000671", holding("manager"))
	h2 := e.mkUser("+380500000672", holding("manager"), func(u *domain.User) { u.Status = domain.StatusDisabled })
	if err := domain.SyncRoleLabels(ctx, e.r, e.clock.Now, "en", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	l, _ := e.roleLabel(r)
	if err := e.r.Notifications.Save(ctx, domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{
		domain.NoticeApplications: {To: domain.NoticeToLabels, LabelIDs: []int64{l.ID}},
	}}); err != nil {
		t.Fatal(err)
	}
	e.session(h1)
	e.session(h2)

	if err := e.roles.Delete(ctx, r.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.Roles.Get(ctx, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("role still there: %v", err)
	}
	if e.userRoleRows(h1.ID) != 0 || e.userRoleRows(h2.ID) != 0 {
		t.Error("holders keep the role")
	}
	if _, err := e.r.Labels.Get(ctx, l.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("label still there: %v", err)
	}
	n, err := e.r.Notifications.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rt := n.Route(domain.NoticeApplications); slices.Contains(rt.LabelIDs, l.ID) {
		t.Errorf("the notice route still names the label: %+v", rt)
	}
	want := `{"reason":"role_deleted","role":"manager"}`
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 2 || d[0] != want || d[1] != want {
		t.Errorf("role.unassigned details = %q", d)
	}
	if d := e.auditDetails(domain.ActRoleDeleted); len(d) != 1 || d[0] != `{"name":"Manager","permissions":["people.view"],"role":"manager"}` {
		t.Errorf("role.deleted details = %q", d)
	}
	if e.sessions(h1) != 0 || e.sessions(h2) != 0 {
		t.Error("holders keep their sessions")
	}
	if err := e.roles.Delete(ctx, r.ID, actor(boss)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete again = %v", err)
	}
}

func TestRoleDeleteOwnRoleRefused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkUser("+380500000680", admin)
	r := e.mkRole("editor", domain.PermRolesManage, domain.PermFeedPublish)
	ed := e.mkUser("+380500000681", holding("editor"))
	if err := e.roles.Delete(ctx, r.ID, actor(ed)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("delete own role = %v", err)
	}
	if !e.holds(ed.ID, "editor") {
		t.Error("the editor lost their role")
	}
	// A role they don't hold but cover they may delete.
	news := e.mkRole("news", domain.PermFeedPublish)
	if err := e.roles.Delete(ctx, news.ID, actor(ed)); err != nil {
		t.Errorf("delete a covered role = %v", err)
	}
	// One they don't cover they may not.
	polls := e.mkRole("polls", domain.PermPollsManage)
	if err := e.roles.Delete(ctx, polls.ID, actor(ed)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("delete a wider role = %v", err)
	}
}

func TestRoleViewsAndHolders(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000690", admin)
	zeta := e.mkRole("zeta", domain.PermFeedPublish)
	alpha := e.mkRole("alpha", domain.PermPeopleView)
	a1 := e.mkUser("+380500000691", holding("alpha"), func(u *domain.User) { u.LastName = "Bravo" })
	a2 := e.mkUser("+380500000692", holding("alpha"), func(u *domain.User) { u.LastName, u.Status = "Alpha", domain.StatusDisabled })
	if err := domain.SyncRoleLabels(ctx, e.r, e.clock.Now, "en", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	vs, err := e.roles.Views(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, v := range vs {
		keys = append(keys, v.Key)
	}
	if !slices.Equal(keys, []string{domain.RoleKeyAdmin, domain.RoleKeyResident, "alpha", "zeta"}) {
		t.Fatalf("views = %v", keys)
	}
	vs = slices.Delete(vs, 1, 2) // Residents: TestResidentsRoleHolders
	al, _ := e.roleLabel(alpha)
	if vs[0].Holders != 1 || vs[1].Holders != 1 || vs[2].Holders != 0 {
		t.Errorf("holders = %d %d %d", vs[0].Holders, vs[1].Holders, vs[2].Holders)
	}
	if vs[1].LabelID == nil || *vs[1].LabelID != al.ID || vs[2].LabelID == nil {
		t.Errorf("label ids = %v %v", vs[1].LabelID, vs[2].LabelID)
	}
	hs, err := e.roles.Holders(ctx, alpha.ID)
	if err != nil || len(hs) != 2 || hs[0].ID != a2.ID || hs[1].ID != a1.ID {
		t.Errorf("holders = %+v, %v", hs, err)
	}
	if hs, err := e.roles.Holders(ctx, zeta.ID); err != nil || len(hs) != 0 {
		t.Errorf("zeta holders = %+v, %v", hs, err)
	}
	if _, err := e.roles.Holders(ctx, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing role holders = %v", err)
	}
	_ = boss
}

// gateRoleEnv is an env with the gate module installed: open, and cameras.view (risky).
func gateRoleEnv(t *testing.T) *env {
	t.Helper()
	e, rt := moduleEnv(t)
	install(t, rt, gatePermsManifest(), "export function on_event() {}")
	return e
}

func TestRoleEditorModulePermission(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	boss := e.mkUser("+380500000660", admin)
	open := domain.ModulePermission("gate", "open")

	r, err := e.roles.Create(ctx, domain.RoleInput{Name: "Guard", Permissions: []domain.Permission{open, domain.PermFeedPublish}}, actor(boss))
	if err != nil {
		t.Fatalf("create with module:gate.open = %v", err)
	}
	if got := e.role(r.Key); !slices.Equal(got.Permissions, []domain.Permission{domain.PermFeedPublish, open}) {
		t.Errorf("stored = %v", got.Permissions)
	}
	for _, p := range []domain.Permission{"module:gate.nope", "module:other.open", "module:gate", "module:"} {
		_, err := e.roles.Create(ctx, domain.RoleInput{Name: "Bad " + string(p), Permissions: []domain.Permission{p}}, actor(boss))
		if fieldReason(err, "permissions") != "invalid" {
			t.Errorf("create with %q = %v", p, err)
		}
	}

	e.mkRole("editor", domain.PermRolesManage, domain.PermFeedPublish)
	ed := e.mkUser("+380500000661", holding("editor"))
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Opener", Permissions: []domain.Permission{open}}, actor(ed)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("editor without module:gate.open = %v", err)
	}
	e.mkRole("gatekeeper", domain.PermRolesManage, open)
	gk := e.mkUser("+380500000662", holding("gatekeeper"))
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Opener", Permissions: []domain.Permission{open}}, actor(gk)); err != nil {
		t.Errorf("editor holding module:gate.open = %v", err)
	}
}

func TestModuleRiskPermissionAlert(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	e.withAlerts()
	boss := e.mkUser("+380500000670", admin, func(u *domain.User) { u.FirstName, u.LastName = "Boss", "One" })
	e.link(boss, "670")
	r, err := e.roles.Create(ctx, domain.RoleInput{Name: "Guard", Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	update := func(perms ...domain.Permission) {
		t.Helper()
		if _, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Guard", Permissions: perms}, actor(boss)); err != nil {
			t.Fatal(err)
		}
	}
	update(domain.PermFeedPublish, domain.ModulePermission("gate", "open"))
	if texts := e.outboxTexts(); len(texts) != 0 {
		t.Errorf("adding module:gate.open alerted: %q", texts)
	}
	update(domain.PermFeedPublish, domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "cameras.view"))
	if texts := e.outboxTexts(); len(texts) != 1 || !strings.Contains(texts[0], "Guard") {
		t.Errorf("adding module:gate.cameras.view: alerts = %q", texts)
	}
}

// Creating a role with a risky module permission alerts once, as an update does.
func TestModuleRiskPermissionAlertOnCreate(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	e.withAlerts()
	boss := e.mkUser("+380500000675", admin, func(u *domain.User) { u.FirstName, u.LastName = "Boss", "One" })
	e.link(boss, "675")
	if _, err := e.roles.Create(ctx, domain.RoleInput{Name: "Watcher", Permissions: []domain.Permission{
		domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "cameras.view")}}, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if texts := e.outboxTexts(); len(texts) != 1 || !strings.Contains(texts[0], "Watcher") {
		t.Errorf("alerts = %q", texts)
	}
}

// D1: a module: key whose module is gone stays in the role through an edit, and the editor must still hold it.
func TestRoleUpdateKeepsHiddenModulePermission(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	boss := e.mkUser("+380500000680", admin)
	gone := domain.ModulePermission("gone", "x")
	r := e.mkRole("keeper", domain.PermFeedPublish, gone)

	got, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Keeper 2",
		Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage, gone}
	if !slices.Equal(got.Permissions, want) {
		t.Errorf("returned = %v, want %v", got.Permissions, want)
	}
	// The store reads a role's permissions back in key order.
	sorted := slices.Sorted(slices.Values(want))
	if s := e.role("keeper"); s.Name != "Keeper 2" || !slices.Equal(s.Permissions, sorted) {
		t.Errorf("stored = %+v, want %v", s, sorted)
	}
	if _, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Keeper 2", Permissions: []domain.Permission{gone}}, actor(boss)); fieldReason(err, "permissions") != "invalid" {
		t.Errorf("sending %s = %v", gone, err)
	}

	e.mkRole("editor", domain.PermRolesManage, domain.PermFeedPublish, domain.PermPollsManage)
	ed := e.mkUser("+380500000681", holding("editor"))
	if _, err := e.roles.Update(ctx, r.ID, domain.RoleInput{Name: "Keeper 3",
		Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(ed)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("editor without %s = %v", gone, err)
	}
	if s := e.role("keeper"); s.Name != "Keeper 2" || !slices.Equal(s.Permissions, sorted) {
		t.Errorf("after a refused update = %+v", s)
	}
}
