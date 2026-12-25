package mcpserver_test

import (
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/report"
	"github.com/igorrius/homelander-bot/locales"
)

// An agent prepares a meeting and looks at its sheet; starting it is only a proposal.
func TestMCPMeetings(t *testing.T) {
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	e := newEnvWith(t, func(e *env) {
		m := &domain.MeetingService{R: e.r, Now: time.Now, Modules: e.deps.Modules, I18n: tr, Draw: report.New(tr),
			Files: &domain.FileService{R: e.r, Now: time.Now, Store: docstore.New(t.TempDir()), Secret: []byte("files-test-secret-0123456789abcdef")}}
		def := m.Def()
		def.DefaultEnabled = true
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, def)
		if err := e.deps.Modules.EnsureAll(ctx); err != nil {
			t.Fatal(err)
		}
		e.deps.Meetings = m
		e.deps.Proposals.Kinds = domain.MergeKinds(e.deps.Proposals.Kinds, domain.MeetingProposalKinds(m, nil))
	})
	s := e.session(e.token(e.admin))
	m := ok(t, s, "meeting_create", map[string]any{"title": "Збори"})
	id := m["id"]
	if res := call(t, s, "meeting_start", map[string]any{"id": id}); !res.IsError || !strings.Contains(text(res), "no_organisation") {
		t.Fatalf("an empty draft can be started: %s", text(res))
	}
	got := ok(t, s, "meeting_save", map[string]any{"id": id, "rev": m["rev"], "organisation": "ОСББ «Тест»",
		"questions": []any{map[string]any{"title": "Кошторис", "resolution": "Затвердити."}}})
	q := got["questions"].([]any)[0].(map[string]any)
	if q["counting"] != "area" || q["majority"] != float64(50) || q["not_on_sheet"] == true || got["title"] != "Збори" {
		t.Fatalf("saved = %v", got)
	}
	if res := call(t, s, "meeting_save", map[string]any{"id": id, "rev": m["rev"], "title": "Інша"}); !res.IsError {
		t.Fatal("a stale save went through")
	}
	if res := call(t, s, "meeting_sheet", map[string]any{"id": id}); res.IsError || len(res.Content) == 0 {
		t.Fatalf("sheet = %s", text(res))
	}
	if l := ok(t, s, "meeting_list", nil)["meetings"].([]any); len(l) != 1 {
		t.Fatalf("list = %v", l)
	}
	if res := call(t, s, "meeting_results", map[string]any{"id": id}); !res.IsError {
		t.Fatal("a draft has results")
	}
	if res := call(t, e.session(e.tokenWith(e.admin, strings.Join([]string{domain.ScopeRead, domain.ScopePersonal}, " "), []string{domain.ScopeRead, domain.ScopePersonal})), "meeting_ballot_annul", map[string]any{"id": id, "ballot_id": 1, "reason": "x"}); !res.IsError || !strings.Contains(text(res), "conflict") {
		t.Fatalf("a vote of a draft = %s", text(res))
	}
	if out := ok(t, s, "meeting_sends_get", map[string]any{"id": id}); len(out["rules"].([]any)) != 0 || out["sections"] == nil {
		t.Fatalf("sends = %v", out)
	}
	rule := map[string]any{"report": "public", "at": "10:00"}
	if res := call(t, s, "meeting_sends_save", map[string]any{"id": id, "rules": []any{rule}}); !res.IsError || !strings.Contains(text(res), "labelIds") {
		t.Fatalf("a rule to nowhere = %s", text(res))
	}
	l := domain.Label{Name: "Правління"}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	rule["label_ids"] = []int64{l.ID}
	ok(t, s, "meeting_sends_save", map[string]any{"id": id, "rules": []any{rule}})
	if out := ok(t, s, "meeting_sends_get", map[string]any{"id": id}); len(out["rules"].([]any)) != 0 {
		t.Fatal("an agent changed where reports go")
	}
	if res := call(t, s, "meeting_protocol_save", map[string]any{"id": id, "chair": "Хтось"}); !res.IsError {
		t.Fatal("a draft has a protocol")
	}
	if p := ok(t, s, "meeting_delete", map[string]any{"id": id}); p["id"] == nil && p["proposal_id"] == nil {
		t.Fatalf("delete = %v", p)
	}
	if l := ok(t, s, "meeting_list", nil)["meetings"].([]any); len(l) != 1 {
		t.Fatal("an agent deleted a draft")
	}
	at, err := e.r.Meetings.Get(ctx, int64(id.(float64)))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	at.State, at.StartedAt = domain.MeetingOpen, &now
	if err := e.r.Meetings.Update(ctx, &at); err != nil {
		t.Fatal(err)
	}
	ok(t, s, "meeting_protocol_save", map[string]any{"id": id, "chair": "Олена Тестова", "number": "3"})
	if p := ok(t, s, "meeting_protocol_save", map[string]any{"id": id, "date": "2026-12-24"}); p["chair"] != "Олена Тестова" || p["number"] != "3" || p["date"] != "2026-12-24" {
		t.Fatalf("a field left out changed: %v", p)
	}
	if res := call(t, s, "meeting_protocol_get", map[string]any{"id": id, "format": "pdf"}); res.IsError {
		t.Fatalf("protocol = %s", text(res))
	}
	if res := call(t, s, "meeting_vote_list", map[string]any{"id": id}); !res.IsError {
		t.Fatal("who voted how without the personal scope")
	}
	scopes := []string{domain.ScopeRead, domain.ScopePersonal}
	s = e.session(e.tokenWith(e.admin, strings.Join(scopes, " "), scopes))
	if res := call(t, s, "meeting_vote_list", map[string]any{"id": id}); res.IsError {
		t.Fatalf("vote list = %s", text(res))
	}
}
