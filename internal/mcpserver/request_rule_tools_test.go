package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The agent tries a rule, saves it turned off, and asks an admin to turn it on.
func TestMCPRequestRules(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, domain.ModuleDef{Code: domain.RequestsCode, DefaultEnabled: true})
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	u := ok(t, s, "requests_urgency_save", map[string]any{"name": "Normal", "color": "blue"})
	c := ok(t, s, "requests_category_save", map[string]any{"name": "Lifts", "icon": "wrench", "default_urgency_id": u["id"], "residents_may_file": false})
	eq := func(f, v string) []any { return []any{map[string]any{"field": f, "op": "eq", "value": v}} }
	rule := map[string]any{"name": "Lifts", "topic": "telemetry.state_changed", "only": eq("kind", "lift"), "when": eq("state", "off"),
		"key": "lift:{{id}}", "category_id": c["id"], "title": "Lift {{id}} has stopped", "hold_minutes": 10}
	got := ok(t, s, "requests_rule_try", map[string]any{"rule": rule, "payload": map[string]any{"kind": "lift", "id": 3, "state": "off"}})
	if got["when"] != true || got["title"] != "Lift 3 has stopped" || got["key"] != "lift:3" {
		t.Fatalf("trial = %v", got)
	}
	saved := ok(t, s, "requests_rule_save", rule)["rule"].(map[string]any)
	if saved["status"] != "off" {
		t.Fatal("an agent turned a rule on")
	}
	rule["id"], rule["enabled"], rule["note"] = saved["id"], true, "as agreed"
	if p := ok(t, s, "requests_rule_save", rule); p["rule"] != nil || p["proposal"] == nil {
		t.Fatalf("turning on = %v", p)
	}
	if r := mustJSON(ok(t, s, "requests_setup_get", nil)["rules"]); !strings.Contains(r, `"Lift {{id}} has stopped"`) || strings.Contains(r, `"enabled":true`) {
		t.Fatalf("rules = %s", r)
	}
	rule["topic"] = "request.created"
	if res := call(t, s, "requests_rule_save", rule); !res.IsError || !strings.Contains(text(res), "topic") {
		t.Fatalf("a rule on requests = %s", text(res))
	}
	ok(t, s, "requests_rule_delete", map[string]any{"id": saved["id"]})
}
