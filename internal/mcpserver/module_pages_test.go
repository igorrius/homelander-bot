package mcpserver_test

import (
	"testing"
)

// A page's answer in module_test is an object; the tool's output schema must accept it (it once declared bytes).
func TestMCPModuleTestPage(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read modules", nil))
	label := map[string]any{"en": "Journal"}
	manifest := map[string]any{"code": "board", "version": "1.0.0", "api": "homelander/v1", "name": label,
		"description": label, "events": []any{"install"},
		"permissions": []any{map[string]any{"key": "read", "name": label}},
		"pages": []any{map[string]any{"name": "journal", "title": label, "icon": "gavel", "permission": "read",
			"surfaces": []any{"cabinet"}}}}
	src := `export function on_event(e) {
  if (e.type === "view:journal") return {title: "Journal", blocks: [{type: "heading", text: "Open"}]};
}`
	ok(t, s, "module_draft_save", map[string]any{"manifest": manifest, "source": src})
	res := ok(t, s, "module_test", map[string]any{"code": "board", "events": []any{map[string]any{"type": "view:journal",
		"data": map[string]any{"page": "journal", "arg": "", "surface": "cabinet", "user": 1, "permissions": []any{"read"}}}}})
	runs, _ := res["runs"].([]any)
	if len(runs) != 1 {
		t.Fatalf("runs = %v", res)
	}
	page, _ := runs[0].(map[string]any)["page"].(map[string]any)
	if page["title"] != "Journal" || res["passed"] != true {
		t.Errorf("module_test = %v", res)
	}
}
