package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPQuestionnaires(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, domain.ModuleDef{Code: domain.PollsCode, DefaultEnabled: true})
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.access)
	if g := text(call(t, s, "questionnaire_guide", nil)); !strings.Contains(g, "## 3. Who fills it in") {
		t.Fatalf("guide = %.80s", g)
	}

	// A draft may be incomplete; validate says what publishing needs.
	q := ok(t, s, "questionnaire_save_draft", map[string]any{"title": "Damage survey", "schema": map[string]any{"pages": []any{
		map[string]any{"id": "p1", "questions": []any{map[string]any{"id": "windows", "type": "yes_no"}}}}}})
	id := q["id"].(float64)
	if q["state"] != "draft" || q["audience"] != "premise" || !strings.HasSuffix(q["admin_url"].(string), "/admin/modules/questionnaires/1") {
		t.Fatalf("draft = %v", q)
	}
	v := ok(t, s, "questionnaire_validate", map[string]any{"id": id})
	if v["ok"] != false || v["errors"].(map[string]any)["pages.0.questions.0.title"] != "required" {
		t.Fatalf("validate = %v", v)
	}
	if res := call(t, s, "questionnaire_save_draft", map[string]any{"title": "x", "schema": map[string]any{"pages": []any{
		map[string]any{"id": "Bad id", "questions": []any{}}}}}); !res.IsError || !strings.Contains(text(res), "pages.0.id: invalid") {
		t.Fatalf("bad id = %q", text(res))
	}
	ok(t, s, "questionnaire_save_draft", map[string]any{"id": id, "schema": map[string]any{"pages": []any{
		map[string]any{"id": "p1", "questions": []any{map[string]any{"id": "windows", "type": "yes_no", "title": "Windows damaged?", "required": true}}}}}})
	if v := ok(t, s, "questionnaire_validate", map[string]any{"id": id}); v["ok"] != true {
		t.Fatalf("validate = %v", v)
	}

	// Publishing is a proposal; nothing opens until an admin applies it.
	p := ok(t, s, "questionnaire_publish", map[string]any{"id": id, "note": "the admin asked"})
	if p["status"] != "pending" {
		t.Fatalf("propose = %v", p)
	}
	if g := ok(t, s, "questionnaire_get", map[string]any{"id": id}); g["state"] != "draft" {
		t.Fatalf("published before the admin applied: %v", g)
	}
	e.applyProposal(int64(p["id"].(float64)))
	g := ok(t, s, "questionnaire_get", map[string]any{"id": id})
	if g["state"] != "open" || len(g["schema"].(map[string]any)["pages"].([]any)) != 1 {
		t.Fatalf("after publish = %v", g)
	}
	if res := call(t, s, "questionnaire_save_draft", map[string]any{"id": id, "title": "y"}); !res.IsError || !strings.Contains(text(res), "only drafts") {
		t.Fatalf("open changed: %q", text(res))
	}
	if res := call(t, s, "questionnaire_publish", map[string]any{"id": id}); !res.IsError {
		t.Fatal("an open questionnaire proposed for publishing")
	}
	if res := call(t, s, "questionnaire_cancel", map[string]any{"id": id}); !res.IsError || !strings.Contains(text(res), "reason") {
		t.Fatalf("cancel without a reason = %q", text(res))
	}
	p = ok(t, s, "questionnaire_close", map[string]any{"id": id})
	e.applyProposal(int64(p["id"].(float64)))
	if l := ok(t, s, "questionnaire_list", map[string]any{"tab": "finished"}); l["total"] != 1.0 {
		t.Fatalf("list = %v", l)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.QuestionnaireTarget(int64(id))})
	if len(entries) < 4 {
		t.Fatalf("audit = %v", entries)
	}
}
