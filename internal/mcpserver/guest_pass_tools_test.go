package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// An agent sets up types of guest passes: what only narrows happens at once, what widens waits for an admin, and no
// answer names a person.
func TestMCPGuestPassTypes(t *testing.T) {
	e := newEnv(t)
	e.deps.Modules.Defs = append(e.deps.Modules.Defs, domain.GuestPassesDef())
	s := e.rolesSession()
	if res := call(t, s, "guest_pass_type_list", nil); !res.IsError || !strings.Contains(text(res), "module_off") {
		t.Fatalf("list while the module is off = %s", text(res))
	}
	if _, err := e.deps.Modules.SetEnabled(ctx, domain.GuestPassesCode, true, domain.Actor{UserID: &e.admin.ID}); err != nil {
		t.Fatal(err)
	}
	gate := domain.ModuleManifest{Code: "gate", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Gate"},
		Events: []string{"install"}, Data: domain.ModuleData{Own: []string{"gate.*"}},
		Permissions: []domain.ModuleRolePermission{{Key: "open", Name: map[string]string{"en": "Open"}},
			{Key: "cams", Name: map[string]string{"en": "Cameras"}, Risk: true}}}
	e.must(e.r.InstalledModules.Save(ctx, domain.InstalledModule{Code: "gate", Version: "1.0.0", Manifest: gate,
		Source: `export function on_event() {}`, Enabled: true, InstalledAt: e.deps.Now(), UpdatedAt: e.deps.Now()}))

	// Off: nobody gains anything, so it is made at once, with the default limits.
	in := map[string]any{"name": "Visitor", "enabled": false, "permissions": []string{"module:gate.open"}}
	typ, _ := ok(t, s, "guest_pass_type_save", in)["type"].(map[string]any)
	if typ == nil || typ["max_active"] != float64(3) || typ["max_hours"] != float64(24) || typ["active"] != float64(0) {
		t.Fatalf("new type off = %v", typ)
	}
	// Turning it on is a proposal; applied, it is on.
	in["id"], in["enabled"] = typ["id"], true
	out := ok(t, s, "guest_pass_type_save", in)
	prop, _ := out["proposal"].(map[string]any)
	if out["type"] != nil || prop == nil {
		t.Fatalf("turning on = %v", out)
	}
	e.applyProposal(int64(prop["id"].(float64)))
	list := ok(t, s, "guest_pass_type_list", nil)["types"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["enabled"] != true {
		t.Fatalf("list = %v", list)
	}
	// Fewer hours: at once. Letting residents issue it: a proposal.
	in["max_hours"] = 5
	if out := ok(t, s, "guest_pass_type_save", in); out["type"] == nil || out["proposal"] != nil {
		t.Errorf("narrow = %v", out)
	}
	in["residents"] = true
	if out := ok(t, s, "guest_pass_type_save", in); out["proposal"] == nil {
		t.Errorf("more issuers = %v", out)
	}
	// Sensitive and core permissions are refused.
	for _, p := range []string{"module:gate.cams", "feed.publish"} {
		if res := call(t, s, "guest_pass_type_save", map[string]any{"name": "X", "enabled": true, "permissions": []string{p}}); !res.IsError {
			t.Errorf("a type with %s was taken: %s", p, text(res))
		}
	}
	if out := ok(t, s, "guest_pass_type_delete", map[string]any{"id": typ["id"]}); out["deleted"] != true {
		t.Errorf("delete = %v", out)
	}
}
