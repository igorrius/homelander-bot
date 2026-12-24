package mcpserver_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestMCPProjectEstimate: an agent makes an estimate from a quote and sorts a bill onto its lines (#460).
func TestMCPProjectEstimate(t *testing.T) {
	var projects *domain.ProjectService
	e := newEnvWith(t, func(e *env) {
		projects = &domain.ProjectService{R: e.r, Now: e.deps.Now, Modules: e.deps.Modules, Data: e.deps.Data, Catalog: e.deps.Catalog,
			Store: docstore.New(t.TempDir())}
		e.deps.Projects = projects
		def := projects.Def()
		def.DefaultEnabled = true
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, def)
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	title := "Yard lights"
	p, err := projects.Create(ctx, domain.ProjectInput{Title: &title}, e.admin, domain.Actor{UserID: &e.admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	reader := e.session(e.tokenWith(e.admin, "read data", nil))
	if res := call(t, reader, "project_expense_save", map[string]any{"project_id": p.ID, "expenses": []any{}}); !res.IsError {
		t.Fatal("money written without the settings scope")
	}
	if got := ok(t, reader, "project_list", nil); got["total"].(float64) != 1 {
		t.Fatalf("list = %v", got)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	line := func(what string, qty, price float64) map[string]any {
		return map[string]any{"what": what, "quantity": qty, "unit": "pcs", "unit_price": price}
	}
	if res := call(t, s, "project_estimate_save", map[string]any{"project_id": p.ID, "lines": []any{line("Lamp", 4, 350.5)}}); !res.IsError ||
		!strings.Contains(text(res), "estimate_on") {
		t.Fatalf("estimate off = %s", text(res))
	}
	est := ok(t, s, "project_estimate_save", map[string]any{"project_id": p.ID, "estimate_on": true, "lines": []any{line("Lamp", 4, 350.5), line("Cable, m", 12.5, 20)}})
	lines := est["lines"].([]any)
	if est["plan"].(float64) != 1652 || len(lines) != 2 {
		t.Fatalf("estimate = %v", est)
	}
	lamp := lines[0].(map[string]any)["id"]
	// A change of one field keeps the others.
	est = ok(t, s, "project_estimate_save", map[string]any{"project_id": p.ID, "lines": []any{map[string]any{"id": lamp, "quantity": 5}}})
	if got := est["lines"].([]any)[0].(map[string]any); got["what"] != "Lamp" || got["plan"].(float64) != 1752.5 {
		t.Fatalf("changed line = %v", got)
	}
	bill := map[string]any{"name": "bill.pdf", "base64": base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n%%EOF"))}
	expenses := []any{
		map[string]any{"line_id": lamp, "what": "5 lamps", "amount": 1800, "files": []any{bill}},
		map[string]any{"what": "Delivery", "amount": 120.25},
		map[string]any{"what": "Broken row", "amount": 1.001},
	}
	in := map[string]any{"project_id": p.ID, "expenses": expenses}
	if res := call(t, s, "project_expense_save", in); !res.IsError || !strings.Contains(text(res), "expenses_on") {
		t.Fatalf("expenses off = %s", text(res))
	}
	ok(t, s, "project_estimate_save", map[string]any{"project_id": p.ID, "expenses_on": true})
	saved := ok(t, s, "project_expense_save", in)
	res := saved["results"].([]any)
	if saved["saved"].(float64) != 2 || len(res) != 3 || !strings.Contains(res[2].(map[string]any)["error"].(string), "amount") {
		t.Fatalf("saved = %v", saved)
	}
	est = ok(t, s, "project_estimate_get", map[string]any{"project_id": p.ID})
	st := est["stages"].([]any)[0].(map[string]any)
	if est["fact"].(float64) != 1920.25 || st["outside_estimate"].(float64) != 120.25 || est["lines"].([]any)[0].(map[string]any)["fact"].(float64) != 1800 {
		t.Fatalf("plan and fact = %v", est)
	}
	// Correcting: only the named field changes, and a reason is needed.
	delivery := res[1].(map[string]any)["id"]
	fix := map[string]any{"id": delivery, "line_id": lamp}
	if got := ok(t, s, "project_expense_save", map[string]any{"project_id": p.ID, "expenses": []any{fix}}); got["saved"].(float64) != 0 {
		t.Fatalf("corrected without a reason: %v", got)
	}
	fix["reason"] = "part of the lamps"
	if got := ok(t, s, "project_expense_save", map[string]any{"project_id": p.ID, "expenses": []any{fix}}); got["saved"].(float64) != 1 {
		t.Fatalf("correct = %v", got)
	}
	est = ok(t, s, "project_expense_delete", map[string]any{"project_id": p.ID, "expense_id": res[0].(map[string]any)["id"], "reason": "twice"})
	if est["fact"].(float64) != 120.25 || est["lines"].([]any)[0].(map[string]any)["fact"].(float64) != 120.25 {
		t.Fatalf("after delete = %v", est)
	}
}
