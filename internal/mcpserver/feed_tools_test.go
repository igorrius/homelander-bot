package mcpserver_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPFeedDrafts(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, e.deps.Feed.Def())
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	label, err := e.deps.Labels.Create(ctx, "Everyone", "", domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	s := e.session(e.access) // the default scopes include pages

	p := ok(t, s, "feed_create_draft", map[string]any{"body": "Water off on Monday", "important": true,
		"relevant_until": "2099-01-01T10:00:00Z", "label_ids": []any{label.ID}})
	id := int64(p["id"].(float64))
	if p["state"] != "draft" || !strings.HasSuffix(p["admin_url"].(string), "/admin/modules/feed/posts/"+strconv.FormatInt(id, 10)) {
		t.Fatalf("draft = %v", p)
	}
	p = ok(t, s, "feed_update_draft", map[string]any{"id": id, "body": "Water off on Tuesday"})
	if p["body"] != "Water off on Tuesday" || p["important"] != true || len(p["label_ids"].([]any)) != 1 {
		t.Errorf("updated = %v", p)
	}
	if res := call(t, s, "feed_create_draft", map[string]any{"body": ""}); !res.IsError || !strings.Contains(text(res), "body") {
		t.Errorf("empty body = %q", text(res))
	}

	// Only an admin publishes; then the agent cannot change the post.
	post, _ := e.r.Feed.Get(ctx, id)
	now := e.deps.Now()
	post.State, post.PublishedAt = domain.PostPublished, &now
	if err := e.r.Feed.Update(ctx, &post); err != nil {
		t.Fatal(err)
	}
	if res := call(t, s, "feed_update_draft", map[string]any{"id": id, "body": "x"}); !res.IsError || !strings.Contains(text(res), "published") {
		t.Errorf("update published = %q", text(res))
	}
	list := ok(t, s, "feed_list", nil)
	if list["total"].(float64) != 1 || list["posts"].([]any)[0].(map[string]any)["state"] != "published" {
		t.Errorf("list = %v", list)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActFeedPostCreated}})
	if len(entries) != 1 || entries[0].Details["via"] != domain.ViaMCP {
		t.Errorf("audit = %v", entries)
	}
}
