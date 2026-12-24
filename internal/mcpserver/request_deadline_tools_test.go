package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The agent sets a deadline and the working hours, reads them back and deletes the deadline.
func TestMCPRequestDeadlines(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, domain.ModuleDef{Code: domain.RequestsCode, DefaultEnabled: true})
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	rule := map[string]any{"process": "basic", "state": "done", "limit_minutes": 4320,
		"steps": []any{map[string]any{"after": -60, "do": "remind"}, map[string]any{"after": 0, "do": "edge", "edge": "close"}}}
	if res := call(t, s, "requests_deadline_save", rule); !res.IsError || !strings.Contains(text(res), "steps.1.text") {
		t.Fatalf("closing without an outcome = %s", text(res))
	}
	rule["steps"].([]any)[1].(map[string]any)["text"] = "No answer in 72 hours"
	saved := ok(t, s, "requests_deadline_save", rule)
	week := []any{map[string]any{"from": "08:00", "to": "20:00"}, nil, nil, nil, nil, nil, nil}
	ok(t, s, "requests_work_hours_save", map[string]any{"days": week, "days_off": []any{"2027-01-01"}})
	if res := call(t, s, "requests_work_hours_save", map[string]any{"days": week[:3]}); !res.IsError {
		t.Fatal("a week of three days was saved")
	}
	setup := ok(t, s, "requests_setup_get", nil)
	if d := mustJSON(setup["deadlines"]); !strings.Contains(d, `"limit_minutes":4320`) || !strings.Contains(d, "No answer in 72 hours") {
		t.Fatalf("deadlines = %s", d)
	}
	if h := mustJSON(setup["work_hours"]); !strings.Contains(h, "2027-01-01") || !strings.Contains(h, "08:00") {
		t.Fatalf("hours = %s", h)
	}
	ok(t, s, "requests_deadline_delete", map[string]any{"id": saved["id"]})
	if n := len(ok(t, s, "requests_setup_get", nil)["deadlines"].([]any)); n != 0 {
		t.Fatalf("left %d", n)
	}
	if res := call(t, e.session(e.tokenWith(e.admin, "read", nil)), "requests_deadline_save", rule); !res.IsError {
		t.Fatal("saved without the settings scope")
	}
}
