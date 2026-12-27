package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// An agent sees the methods of the installed modules and tests a draft that calls one, for real or with its own answer.
func TestMCPModuleCalls(t *testing.T) {
	e := newEnv(t)
	gate := domain.ModuleManifest{Code: "gate", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Gate"},
		Data:    domain.ModuleData{Own: []string{"gate.*"}},
		Methods: []domain.ModuleMethod{{Name: "open", Input: domain.ModuleSchema{"why": "string"}, Output: domain.ModuleSchema{"opened": "bool"}}}}
	if _, err := e.deps.Runtime.Install(ctx, gate, `export function on_event(e) {
  console.log("asked by", e.data.from);
  homelander.data.set("gate.why", e.data.input.why);
  return {opened: true};
}`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read modules", nil))
	list, _ := json.Marshal(ok(t, s, "module_list", nil))
	if !strings.Contains(string(list), `"call":"gate.open"`) || !strings.Contains(string(list), `"input":{"why":"string"}`) {
		t.Errorf("module_list = %s", list)
	}

	m, _ := json.Marshal(ok(t, s, "module_map", nil))
	if !strings.Contains(string(m), `"code":"gate"`) || !strings.Contains(string(m), `"links":[]`) {
		t.Errorf("module_map = %s", m)
	}

	ok(t, s, "module_draft_save", map[string]any{"manifest": map[string]any{"code": "night", "version": "1.0.0", "api": "homelander/v1",
		"name": map[string]any{"en": "Night"}, "events": []any{"install"}, "calls": []any{"gate.open"}, "data": map[string]any{}},
		"source": `export function on_event() {
  try { console.log("opened", homelander.modules.call("gate.open", {why: "test"}).opened); } catch (err) { console.log("code", err.code); }
}`})
	install := map[string]any{"type": "install"}
	mocked := map[string]any{"type": "install", "calls": []any{map[string]any{"method": "gate.open", "error": "refused"}}}
	res := ok(t, s, "module_test", map[string]any{"code": "night", "events": []any{install, mocked}})
	b, _ := json.Marshal(res["log"])
	if res["passed"] != true || !strings.Contains(string(b), "opened true") || !strings.Contains(string(b), "code refused") ||
		!strings.Contains(string(b), `"module":"gate"`) {
		t.Errorf("module_test = %v", res)
	}
	if _, err := e.deps.Data.Get(ctx, "gate.why"); err == nil {
		t.Error("a test of the caller wrote the called module's data")
	}
}
