package domain_test

import (
	"encoding/json"
	"errors"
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
	both := gatePermsManifest()
	both.Settings = domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
		{Key: "users", Type: domain.SettingAccess, Label: map[string]string{"en": "Who may open"}}}}
	both.Actions = []domain.ModuleAction{{Name: "open", Label: label, Permission: "open", Access: "users"}}
	if f := validationFields(t, both.Validate(nil)); f["actions.0.permission"] != "access_and_permission" {
		t.Errorf("both: %v", f)
	}
	neither := gatePermsManifest()
	neither.Actions = []domain.ModuleAction{{Name: "open", Label: label}}
	if f := validationFields(t, neither.Validate(nil)); f["actions.0.access"] != "no_access_setting" {
		t.Errorf("neither: %v", f)
	}
	unknown := gatePermsManifest()
	unknown.Actions = []domain.ModuleAction{{Name: "open", Label: label, Permission: "nope"}}
	if f := validationFields(t, unknown.Validate(nil)); f["actions.0.permission"] != "unknown_permission" {
		t.Errorf("unknown: %v", f)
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
		{Key: "users", Type: domain.SettingAccess, Label: map[string]string{"en": "Who may open"}}}}
	m.Actions = []domain.ModuleAction{{Name: "open", Label: map[string]string{"en": "Open"}, Access: "users"}}
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"access":"users"`) || strings.Contains(s, `"permissions"`) || strings.Contains(s, `"permission"`) {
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
	// Pinned from the code before module permissions existed.
	if h != "4515a493e674d88d786446286f5df258" {
		t.Errorf("ModuleHash = %s, changed from before module permissions", h)
	}
}
