package domain_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func gatePermsManifest() domain.ModuleManifest {
	m := manifest("gate", []string{"install"}, []string{"gate.*"}, nil)
	m.Permissions = []domain.ModuleRolePermission{
		{Key: "open", Name: map[string]string{"en": "Open the barrier"}},
		{Key: "cameras.view", Name: map[string]string{"en": "See the cameras"}, Risk: true},
	}
	return m
}

func validationFields(t *testing.T, err error) map[string]string {
	t.Helper()
	var v *domain.ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("err = %v, want a validation error", err)
	}
	return v.Fields
}

func TestManifestPermissions(t *testing.T) {
	t.Parallel()
	m := gatePermsManifest()
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	if p, ok := m.RolePermission("cameras.view"); !ok || !p.Risk || p.Name["en"] != "See the cameras" {
		t.Errorf("RolePermission(cameras.view) = %+v, %v", p, ok)
	}
	if _, ok := m.RolePermission("nope"); ok {
		t.Error("an undeclared key is not a permission")
	}
	for _, key := range []string{"Open", "1open", "open.", "", strings.Repeat("a", 33), "open..x", "open-x"} {
		bad := gatePermsManifest()
		bad.Permissions[0].Key = key
		if f := validationFields(t, bad.Validate(nil)); f["permissions.0.key"] != "invalid" {
			t.Errorf("key %q: %v", key, f)
		}
	}
	ok := gatePermsManifest()
	ok.Permissions[0].Key = strings.Repeat("a", 32)
	if err := ok.Validate(nil); err != nil {
		t.Errorf("a 32-character key: %v", err)
	}
	dup := gatePermsManifest()
	dup.Permissions[1].Key = "open"
	if f := validationFields(t, dup.Validate(nil)); f["permissions.1.key"] != "duplicate" {
		t.Errorf("duplicate: %v", f)
	}
	noName := gatePermsManifest()
	noName.Permissions[0].Name = nil
	if f := validationFields(t, noName.Validate(nil)); f["permissions.0.name"] != "required" {
		t.Errorf("no name: %v", f)
	}
	long := gatePermsManifest()
	long.Permissions[0].Name = map[string]string{"en": strings.Repeat("x", 61)}
	long.Permissions[1].Description = map[string]string{"en": strings.Repeat("x", 301)}
	if f := validationFields(t, long.Validate(nil)); f["permissions.0.name.en"] != "invalid" || f["permissions.1.description.en"] != "invalid" {
		t.Errorf("too long: %v", f)
	}
	many := gatePermsManifest()
	many.Permissions = nil
	for i := range 21 {
		many.Permissions = append(many.Permissions, domain.ModuleRolePermission{Key: "p" + strconv.Itoa(i), Name: map[string]string{"en": "P"}})
	}
	if f := validationFields(t, many.Validate(nil)); f["permissions"] != "too_many" {
		t.Errorf("21 entries: %v", f)
	}
}

func TestActionGuard(t *testing.T) {
	t.Parallel()
	label := map[string]string{"en": "Open"}
	m := gatePermsManifest()
	m.Actions = []domain.ModuleAction{{Name: "open", Label: label, Permission: "open"}}
	if err := m.Validate(nil); err != nil {
		t.Fatalf("an action guarded by a permission: %v", err)
	}
	neither := gatePermsManifest()
	neither.Actions = []domain.ModuleAction{{Name: "open", Label: label}}
	if f := validationFields(t, neither.Validate(nil)); f["actions.0.permission"] != "required" {
		t.Errorf("no permission: %v", f)
	}
	unknown := gatePermsManifest()
	unknown.Actions = []domain.ModuleAction{{Name: "open", Label: label, Permission: "nope"}}
	if f := validationFields(t, unknown.Validate(nil)); f["actions.0.permission"] != "unknown_permission" {
		t.Errorf("unknown: %v", f)
	}
	// Labels never guard an action: a manifest still naming an access setting is refused, and so is the setting.
	var old domain.ModuleManifest
	if err := json.Unmarshal([]byte(`{"code":"gate","version":"1.0.0","api":"`+domain.ModuleAPI+`","name":{"en":"Gate"},
		"settings":{"fields":[{"key":"users","type":"access","label":{"en":"Who may open"}}]},
		"actions":[{"name":"open","label":{"en":"Open"},"access":"users"}]}`), &old); err != nil {
		t.Fatal(err)
	}
	f := validationFields(t, old.Validate(nil))
	if f["actions.0.permission"] != "required" || f["settings.fields.0.type"] != "invalid" {
		t.Errorf("access by labels: %v", f)
	}
}

func TestModulePermissionKey(t *testing.T) {
	t.Parallel()
	p := domain.ModulePermission("gate", "cameras.view")
	if p != "module:gate.cameras.view" {
		t.Fatalf("ModulePermission = %q", p)
	}
	if code, key, ok := domain.ParseModulePermission(p); code != "gate" || key != "cameras.view" || !ok {
		t.Errorf("ParseModulePermission = %q, %q, %v", code, key, ok)
	}
	for _, p := range []domain.Permission{domain.PermFeedPublish, "module:gate", "module:", "module:.open", "module:gate."} {
		if code, key, ok := domain.ParseModulePermission(p); ok {
			t.Errorf("ParseModulePermission(%q) = %q, %q, true", p, code, key)
		}
	}
}

// A manifest without permissions marshals, and so hashes, exactly as before stage 3: installed modules keep their
// ModuleHash.
func TestManifestWithoutPermissionsUnchanged(t *testing.T) {
	t.Parallel()
	m := manifest("gate", []string{"install"}, []string{"gate.*"}, nil)
	m.Settings = domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
		{Key: "users", Type: domain.SettingLabels, Label: map[string]string{"en": "Who hears"}}}}
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, `"permissions"`) || strings.Contains(s, `"permission"`) || strings.Contains(s, `"actions"`) {
		t.Errorf("manifest JSON = %s", s)
	}
	const src = "export function on_event() {}"
	var back domain.ModuleManifest
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	h := domain.ModuleHash(m, src)
	if got := domain.ModuleHash(back, src); got != h {
		t.Errorf("hash after a round trip = %s, want %s", got, h)
	}
	// Pinned from the code before module permissions existed (the manifest has no actions: they need permissions now).
	if h != "64389d5d467f9052f2c82a98e9713701" {
		t.Errorf("ModuleHash = %s, changed from before module permissions", h)
	}
}

// gateVersion is the gate module at version declaring the keys (short form; cameras.view is risky); with data, its
// install event writes gate.state.
func gateVersion(version string, keys ...string) domain.ModuleManifest {
	m := manifest("gate", []string{"install", "upgrade"}, []string{"gate.*"}, nil)
	m.Version = version
	for _, k := range keys {
		m.Permissions = append(m.Permissions, domain.ModuleRolePermission{Key: k, Name: map[string]string{"en": k}, Risk: k == "cameras.view"})
	}
	return m
}

const (
	quietSource = `export function on_event() {}`
	gateData    = `export function on_event() { homelander.data.set("gate.state", "on", {type: "text"}); }`
)

// lifecycleEnv is a module env with role r {feed.publish, module:gate.open, module:gate.cameras.view} held by H,
// who has a messenger.
func lifecycleEnv(t *testing.T) (*env, *domain.ModuleRuntime, domain.User) {
	t.Helper()
	e, rt := moduleEnv(t)
	e.mkRole("r", domain.PermFeedPublish, domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "cameras.view"))
	h := e.mkUser("+380500000900", holding("r"))
	e.link(h, "900")
	return e, rt, h
}

// rolePerms are the permissions of the role with key, in the store's key order.
func (e *env) rolePerms(key string) []domain.Permission { return e.role(key).Permissions }

func perms(ps ...domain.Permission) []domain.Permission { return slices.Sorted(slices.Values(ps)) }

func TestModuleUpgradeDropsPermission(t *testing.T) {
	t.Parallel()
	e, rt, h := lifecycleEnv(t)
	open, cams := domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "cameras.view")
	install(t, rt, gateVersion("1.0.0", "open", "cameras.view"), quietSource)
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish, open, cams)) {
		t.Fatalf("after installing v1.0.0 = %v", got)
	}
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 0 {
		t.Fatalf("v1.0.0 touched a role: %q", d)
	}
	e.clearQueue()

	install(t, rt, gateVersion("1.1.0", "open"), quietSource)
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish, open)) {
		t.Errorf("after v1.1.0 = %v", got)
	}
	want := `{"name":"R","reason":"module_upgrade","removed":["module:gate.cameras.view"],"role":"r"}`
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 1 || d[0] != want {
		t.Errorf("role.updated = %q, want %q", d, want)
	}
	if got := e.queued(); got[h.ID] != "900" {
		t.Errorf("menu queue = %v, want H", got)
	}
	e.clearQueue()

	if _, err := rt.Rollback(ctx, "gate", "1.0.0", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish, open)) {
		t.Errorf("after the rollback = %v", got)
	}
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 1 {
		t.Errorf("the rollback removed more: %q", d)
	}
	if got := e.queued(); len(got) != 0 {
		t.Errorf("the rollback queued menus: %v", got)
	}

	// A rollback prunes too: the role gains a key that only v1.0.0 declares, then v1.1.0 is rolled back to.
	if err := e.r.Roles.Update(ctx, &domain.Role{ID: e.role("r").ID, Key: "r", Name: "R", Permissions: perms(domain.PermFeedPublish, open, cams)}); err != nil {
		t.Fatal(err)
	}
	e.clearQueue()
	if _, err := rt.Rollback(ctx, "gate", "1.1.0", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish, open)) {
		t.Errorf("after the rollback to v1.1.0 = %v", got)
	}
	want = `{"name":"R","reason":"module_upgrade","removed":["module:gate.cameras.view"],"role":"r"}`
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 2 || d[1] != want {
		t.Errorf("role.updated = %q, want a second %q", d, want)
	}
	if got := e.queued(); got[h.ID] != "900" {
		t.Errorf("the pruning rollback queued %v, want H", got)
	}

	install(t, rt, gateVersion("1.2.0", "cameras.view"), quietSource)
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish)) {
		t.Errorf("after v1.2.0 = %v", got)
	}
	want = `{"name":"R","reason":"module_upgrade","removed":["module:gate.open"],"role":"r"}`
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 3 || d[2] != want {
		t.Errorf("role.updated = %q, want a third %q", d, want)
	}
}

func TestModuleRemoveWithoutDataDropsPermissions(t *testing.T) {
	t.Parallel()
	e, rt, h := lifecycleEnv(t)
	other := e.mkRole("other", domain.PermFeedPublish)
	install(t, rt, gateVersion("1.0.0", "open", "cameras.view"), quietSource)
	e.clearQueue()
	if rec, err := rt.Remove(ctx, "gate", domain.Actor{}); err != nil || rec != nil {
		t.Fatalf("remove = %+v, %v", rec, err)
	}
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish)) {
		t.Errorf("r = %v", got)
	}
	if got := e.rolePerms("other"); !slices.Equal(got, other.Permissions) {
		t.Errorf("other = %v", got)
	}
	want := `{"name":"R","reason":"module_removed","removed":["module:gate.cameras.view","module:gate.open"],"role":"r"}`
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 1 || d[0] != want {
		t.Errorf("role.updated = %q, want %q", d, want)
	}
	if got := e.queued(); got[h.ID] != "900" {
		t.Errorf("menu queue = %v, want H", got)
	}
}

func TestModuleReinstallKeepsDeclaredPermissions(t *testing.T) {
	t.Parallel()
	e, rt, _ := lifecycleEnv(t)
	open, cams := domain.ModulePermission("gate", "open"), domain.ModulePermission("gate", "cameras.view")
	install(t, rt, gateVersion("1.0.0", "open", "cameras.view"), gateData)
	drain(t, rt)
	if rec, err := rt.Remove(ctx, "gate", domain.Actor{}); err != nil || rec == nil {
		t.Fatalf("remove = %+v, %v", rec, err)
	}
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish, open, cams)) {
		t.Errorf("after removing with data = %v", got)
	}
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 0 {
		t.Errorf("removing with data touched a role: %q", d)
	}

	if _, err := rt.SaveDraft(ctx, gateVersion("1.1.0", "open"), quietSource, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.TestDraft(ctx, "gate", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{{Type: "install"}}}); err != nil {
		t.Fatal(err)
	}
	kind := domain.InstalledModuleProposalKinds(rt, nil)[domain.ProposalModuleInstall]
	payload := json.RawMessage(`{"code":"gate"}`)
	got, _, err := kind.Check(ctx, payload, "en")
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(got.(domain.ModuleInstallPreview).RolePermissions)
	if err != nil {
		t.Fatal(err)
	}
	if want := `[{"key":"open","name":{"en":"open"},"risk":false,"roles":1}]`; string(b) != want {
		t.Errorf("rolePermissions = %s, want %s", b, want)
	}
	if _, err := kind.Apply(ctx, payload, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish, open)) {
		t.Errorf("after installing again = %v", got)
	}
}

func TestModuleDataGoneDropsPermissions(t *testing.T) {
	t.Parallel()
	e, rt, _ := lifecycleEnv(t)
	install(t, rt, gateVersion("1.0.0", "open", "cameras.view"), gateData)
	lamp := manifest("lamp", []string{"install"}, []string{"lamp.*"}, nil)
	lamp.Permissions = []domain.ModuleRolePermission{{Key: "switch", Name: map[string]string{"en": "Switch"}}}
	install(t, rt, lamp, `export function on_event() { homelander.data.set("lamp.state", "on", {type: "text"}); }`)
	drain(t, rt)
	lampSwitch := domain.ModulePermission("lamp", "switch")
	e.mkRole("l", domain.PermFeedPublish, lampSwitch)
	for _, code := range []string{"gate", "lamp"} {
		if rec, err := rt.Remove(ctx, code, domain.Actor{}); err != nil || rec == nil {
			t.Fatalf("remove %s = %+v, %v", code, rec, err)
		}
	}

	if _, err := rt.DeleteData(ctx, "gate", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.rolePerms("r"); !slices.Equal(got, perms(domain.PermFeedPublish)) {
		t.Errorf("r after DeleteData = %v", got)
	}
	if got := e.rolePerms("l"); !slices.Equal(got, perms(domain.PermFeedPublish, lampSwitch)) {
		t.Errorf("l after gate's DeleteData = %v", got)
	}
	if _, err := rt.KeepData(ctx, "lamp", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.rolePerms("l"); !slices.Equal(got, perms(domain.PermFeedPublish)) {
		t.Errorf("l after KeepData = %v", got)
	}
	want := []string{
		`{"name":"R","reason":"module_removed","removed":["module:gate.cameras.view","module:gate.open"],"role":"r"}`,
		`{"name":"L","reason":"module_removed","removed":["module:lamp.switch"],"role":"l"}`,
	}
	if d := e.auditDetails(domain.ActRoleUpdated); !slices.Equal(d, want) {
		t.Errorf("role.updated = %q, want %q", d, want)
	}
}

// A manifest without permissions (every module before stage 3) never touches a role or queues a menu.
func TestManifestWithoutPermissionsTouchesNoRole(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	e.mkRole("plain", domain.PermFeedPublish)
	h := e.mkUser("+380500000901", holding("plain"))
	e.link(h, "901")
	e.clearQueue()
	install(t, rt, gateVersion("1.0.0"), quietSource)
	install(t, rt, gateVersion("1.1.0"), quietSource)
	if d := e.auditDetails(domain.ActRoleUpdated); len(d) != 0 {
		t.Errorf("role.updated = %q", d)
	}
	if got := e.queued(); len(got) != 0 {
		t.Errorf("menu queue = %v", got)
	}
}

// A module that is off or paused still offers its permissions to roles.
func TestModulePermissionCatalogOffAndPaused(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gatePermsManifest(), quietSource)
	lamp := manifest("lamp", []string{"install"}, []string{"lamp.*"}, nil)
	lamp.Permissions = []domain.ModuleRolePermission{{Key: "switch", Name: map[string]string{"en": "Switch"}}}
	install(t, rt, lamp, quietSource)
	if _, err := rt.SetEnabled(ctx, "gate", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	m, err := e.r.InstalledModules.Get(ctx, "lamp")
	if err != nil {
		t.Fatal(err)
	}
	now := e.clock.Now()
	m.PausedAt, m.PauseReason = &now, "js_error"
	if err := e.r.InstalledModules.Save(ctx, m); err != nil {
		t.Fatal(err)
	}
	catalog, err := domain.ModulePermissionCatalog(ctx, e.r)
	if err != nil {
		t.Fatal(err)
	}
	var keys []domain.Permission
	for _, p := range catalog {
		keys = append(keys, p.Key)
	}
	want := []domain.Permission{"module:gate.open", "module:gate.cameras.view", "module:lamp.switch"}
	if !slices.Equal(keys, want) {
		t.Errorf("catalog = %v, want %v", keys, want)
	}
}
