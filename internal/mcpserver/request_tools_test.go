package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestMCPRequestProcesses: the agent reads the guide, saves a draft with a problem, fixes it, and asks to publish it;
// nothing changes until the admin applies the proposal.
func TestMCPRequestProcesses(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, domain.ModuleDef{Code: domain.RequestsCode, DefaultEnabled: true})
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	if g := text(call(t, s, "requests_guide", nil)); !strings.Contains(g, "## 2. Drafts and versions") {
		t.Fatalf("guide = %.80s", g)
	}
	setup := ok(t, s, "requests_setup_get", nil)
	procs := setup["processes"].([]any)
	if len(procs) != 1 || procs[0].(map[string]any)["key"] != "basic" || procs[0].(map[string]any)["version"].(float64) != 1 {
		t.Fatalf("processes = %v", procs)
	}
	var graph map[string]any
	raw, _ := json.Marshal(domain.BasicProcess)
	_ = json.Unmarshal(raw, &graph)
	graph["nodes"] = append(graph["nodes"].([]any), map[string]any{"id": "waiting", "name": map[string]any{"en": "Waiting for parts"}})
	edges := graph["edges"].([]any)
	graph["edges"] = append(edges, map[string]any{"id": "parts", "from": "in_work", "to": "waiting",
		"who": []any{"role:ghosts"}, "label": map[string]any{"en": "Wait for parts"}})
	saved := ok(t, s, "requests_process_save", map[string]any{"key": "basic", "graph": graph})
	if saved["version"].(float64) != 2 || !strings.Contains(mustJSON(saved["problems"]), "unknown_role") {
		t.Fatalf("saved = %v", saved)
	}
	if res := call(t, s, "requests_process_publish", map[string]any{"key": "basic"}); !res.IsError || !strings.Contains(text(res), "unknown_role") {
		t.Fatalf("publish broken = %s", text(res))
	}
	graph["edges"] = append(edges, map[string]any{"id": "parts", "from": "in_work", "to": "waiting",
		"who": []any{"assignee"}, "label": map[string]any{"en": "Wait for parts"}},
		map[string]any{"id": "arrived", "from": "waiting", "to": "in_work", "who": []any{"assignee"}, "label": map[string]any{"en": "Parts arrived"}})
	if v := ok(t, s, "requests_process_validate", map[string]any{"graph": graph}); v["ok"] != true {
		t.Fatalf("validate = %v", v)
	}
	ok(t, s, "requests_process_save", map[string]any{"key": "basic", "graph": graph})
	p := ok(t, s, "requests_process_publish", map[string]any{"key": "basic", "note": "parts"})
	if got := ok(t, s, "requests_process_get", map[string]any{"key": "basic"}); got["version"].(float64) != 1 || got["has_draft"] != true {
		t.Fatalf("before apply = %v", got)
	}
	e.applyProposal(int64(p["id"].(float64)))
	got := ok(t, s, "requests_process_get", map[string]any{"key": "basic"})
	if got["version"].(float64) != 2 || got["has_draft"] != false || !strings.Contains(mustJSON(got["published"]), "waiting") {
		t.Fatalf("after apply = %v", got)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
