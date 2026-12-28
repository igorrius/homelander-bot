package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPDoorbell(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, e.deps.Doors.Def())
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings stock pages", nil))
	if res := call(t, s, "sign_template_list", map[string]any{}); !res.IsError {
		t.Fatalf("off = %q", text(res))
	}
	if _, err := e.deps.Modules.SetEnabled(ctx, domain.DoorbellCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}

	id := ok(t, s, "doorbell_point_save", map[string]any{"name": "Main gate"})["id"]
	ok(t, s, "doorbell_point_save", map[string]any{"id": id, "name": "Yard gate"})
	p := ok(t, s, "doorbell_point_list", map[string]any{"qr": true})["points"].([]any)[0].(map[string]any)
	if p["title"] != "Yard gate" || !strings.HasPrefix(p["qr_svg"].(string), "<svg") || !strings.Contains(p["link"].(string), domain.VehicleQRPath) {
		t.Fatalf("point = %v", p)
	}
	if p["rings"] != true {
		t.Fatalf("renaming changed what the code does: %v", p)
	}
	if r := call(t, s, "doorbell_point_save", map[string]any{"id": id, "rings": false}); !r.IsError {
		t.Fatal("a code that neither rings nor offers an action was saved")
	}
	ok(t, s, "doorbell_point_remove", map[string]any{"id": id})
	if n := len(ok(t, s, "doorbell_point_list", map[string]any{})["points"].([]any)); n != 1 {
		t.Fatal("doorbell_point_remove took the code away before an admin applied it")
	}
	if st := ok(t, s, "doorbell_stats", map[string]any{}); st["calls"].(float64) != 0 {
		t.Fatalf("stats = %v", st)
	}
	ok(t, s, "module_settings_save", map[string]any{"code": "doorbell", "settings": map[string]any{"callsPerDay": 7}})

	// The guide's own example passes its own rules.
	guide := text(call(t, s, "sign_guide", map[string]any{}))
	_, rest, _ := strings.Cut(guide, "```svg\n")
	example, _, found := strings.Cut(rest, "```")
	if !found {
		t.Fatal("the guide has no example")
	}
	for _, ph := range domain.SignPlaceholders {
		if !strings.Contains(guide, "{{"+ph+"}}") {
			t.Errorf("the guide does not name {{%s}}", ph)
		}
	}
	if res := call(t, s, "sign_template_save", map[string]any{"name": "Ours", "kind": "flat", "svg": "<svg/>"}); !res.IsError || !strings.Contains(text(res), "xmlns") {
		t.Fatalf("bad template = %q", text(res))
	}
	own := ok(t, s, "sign_template_save", map[string]any{"name": "Ours", "kind": "flat", "svg": example})
	if own["enabled"] != true || !strings.Contains(own["admin_url"].(string), "/admin/modules/doorbell") {
		t.Fatalf("saved = %v", own)
	}
	ok(t, s, "sign_template_save", map[string]any{"id": own["id"], "enabled": false})
	got := ok(t, s, "sign_template_get", map[string]any{"key": own["key"]})
	if got["enabled"] != false || got["name"] != "Ours" || strings.TrimSpace(got["svg"].(string)) != strings.TrimSpace(example) {
		t.Fatalf("after a partial save = %v", got)
	}
	if b := ok(t, s, "sign_template_get", map[string]any{"key": "enamel", "kind": "flat"}); b["kind"] != "flat" {
		t.Fatalf("shipped = %v", b)
	}
	ok(t, s, "sign_template_delete", map[string]any{"id": own["id"]})
	if n := len(ok(t, s, "sign_template_list", map[string]any{})["templates"].([]any)); n != 8 {
		t.Fatalf("designs = %d", n)
	}

	r := e.session(e.tokenWith(e.admin, "read", nil))
	if res := call(t, r, "sign_template_save", map[string]any{"name": "x"}); !res.IsError || !strings.Contains(text(res), "insufficient_scope") {
		t.Fatalf("read only = %q", text(res))
	}
}
