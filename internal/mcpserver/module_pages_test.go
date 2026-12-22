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

// An answer's button carries the form's prefilled values: an object of any values, for actions and message actions alike.
func TestMCPModuleTestFormButton(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read modules", nil))
	label := map[string]any{"en": "Question"}
	manifest := map[string]any{"code": "board", "version": "1.0.0", "api": "homelander/v1", "name": label,
		"description": label, "events": []any{"install"},
		"permissions": []any{map[string]any{"key": "propose", "name": label}},
		"forms": []any{map[string]any{"name": "question", "title": label, "permission": "propose",
			"fields": []any{map[string]any{"key": "text", "type": "textarea", "label": label}}}},
		"message_actions": []any{map[string]any{"name": "ask", "title": label, "permission": "propose"}}}
	src := `export function on_event(e) {
  if (e.type === "message:ask") return {ok: true, text: "Check it", buttons: [{label: "Open", form: "question", values: {text: e.data.text}}]};
}`
	ok(t, s, "module_draft_save", map[string]any{"manifest": manifest, "source": src})
	res := ok(t, s, "module_test", map[string]any{"code": "board", "events": []any{map[string]any{"type": "message:ask",
		"data": map[string]any{"text": "An invoice"}}}})
	answer, _ := res["runs"].([]any)[0].(map[string]any)["answer"].(map[string]any)
	buttons, _ := answer["buttons"].([]any)
	if len(buttons) != 1 || buttons[0].(map[string]any)["values"].(map[string]any)["text"] != "An invoice" || res["passed"] != true {
		t.Errorf("module_test = %v", res)
	}
}
