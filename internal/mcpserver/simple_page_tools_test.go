package mcpserver_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// newPagesEnv is newEnv with the Pages module's data item created.
func newPagesEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.deps.Data.Modules = e.deps.SimplePages.Modules
	if err := e.deps.SimplePages.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSimplePageToolsListed(t *testing.T) {
	e := newPagesEnv(t)
	res, err := e.session(e.access).ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		if strings.HasPrefix(tl.Name, "simple_page_") {
			names = append(names, tl.Name)
			for _, bad := range []string{"publish", "delete", "visibility"} {
				if strings.Contains(tl.Name, bad) {
					t.Errorf("tool %s lets the agent %s", tl.Name, bad)
				}
			}
		}
	}
	for _, want := range []string{"simple_page_guide", "simple_page_list", "simple_page_get", "simple_page_list_versions",
		"simple_page_create", "simple_page_create_draft", "simple_page_update_draft"} {
		if !slices.Contains(names, want) {
			t.Errorf("tools/list lacks %s", want)
		}
	}
	g := text(call(t, e.session(e.access), "simple_page_guide", nil))
	for _, w := range []string{"## 3. Parking", "3.1", "an admin publishes", "uk"} {
		if !strings.Contains(g, w) {
			t.Errorf("guide lacks %q", w)
		}
	}
}

func TestSimplePageCreateAndDraft(t *testing.T) {
	e := newPagesEnv(t)
	s := e.session(e.access)
	created := ok(t, s, "simple_page_create", map[string]any{"slug": "rules", "title": map[string]string{"uk": "Правила"}})
	if created["visibility"] != "residents" {
		t.Fatalf("created = %v", created)
	}
	vid := created["version_id"]
	out := ok(t, s, "simple_page_update_draft", map[string]any{"version_id": vid, "updated_at": created["updated_at"],
		"body": map[string]string{"uk": "1. Будьте ввічливі"}, "note": "first"})
	if !strings.HasPrefix(fmt.Sprint(out["admin_url"]), "https://example.com/admin/modules/pages/") {
		t.Fatalf("admin_url = %v", out["admin_url"])
	}
	outline := out["outline"].([]any)
	if len(outline) != 1 || outline[0].(map[string]any)["id"] != "1" {
		t.Fatalf("outline = %v", outline)
	}
	var details string
	_ = e.db.QueryRow(`SELECT details FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`, domain.ActPagesDraftUpdated).Scan(&details)
	if !strings.Contains(details, `"via":"mcp"`) {
		t.Fatalf("audit = %s", details)
	}
	list := ok(t, s, "simple_page_list", nil)
	if p := list["pages"].([]any)[0].(map[string]any); p["slug"] != "rules" || p["open_drafts"].(float64) != 1 {
		t.Fatalf("list = %v", list)
	}
}

func TestSimplePageUpdateConflict(t *testing.T) {
	e := newPagesEnv(t)
	s := e.session(e.access)
	created := ok(t, s, "simple_page_create", map[string]any{"slug": "rules", "visibility": "public", "title": map[string]string{"uk": "П"}})
	res := call(t, s, "simple_page_update_draft", map[string]any{"version_id": created["version_id"], "updated_at": "2020-01-01T00:00:00Z",
		"body": map[string]string{"uk": "x"}})
	if !res.IsError || !strings.Contains(text(res), "conflict") {
		t.Fatalf("stale = %v %q", res.IsError, text(res))
	}
}

func TestSimplePageModuleOff(t *testing.T) {
	e := newPagesEnv(t)
	if _, err := e.deps.SimplePages.Modules.SetEnabled(ctx, domain.PagesCode, false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res := call(t, e.session(e.access), "simple_page_list", nil)
	if !res.IsError || !strings.Contains(text(res), "module_off") {
		t.Fatalf("off = %v %q", res.IsError, text(res))
	}
}

func TestSimplePageGetByEdition(t *testing.T) {
	e := newPagesEnv(t)
	s := e.session(e.access)
	created := ok(t, s, "simple_page_create", map[string]any{"slug": "rules", "visibility": "public", "title": map[string]string{"uk": "П"}})
	ok(t, s, "simple_page_update_draft", map[string]any{"version_id": created["version_id"], "updated_at": created["updated_at"],
		"body": map[string]string{"uk": "## 2. Шум\n1. Тиша після 22:00"}})
	vid := int64(created["version_id"].(float64))
	if _, err := e.deps.SimplePages.Publish(ctx, vid, domain.Actor{UserID: &e.admin.ID}); err != nil {
		t.Fatal(err)
	}
	got := ok(t, s, "simple_page_get", map[string]any{"slug": "rules", "edition": 1})
	if got["edition"].(float64) != 1 || got["status"] != "published" || !strings.Contains(fmt.Sprint(got["body"]), "Тиша") {
		t.Fatalf("get = %v", got)
	}
	ids := []string{}
	for _, a := range got["outline"].([]any) {
		ids = append(ids, a.(map[string]any)["id"].(string))
	}
	if strings.Join(ids, ",") != "2,2.1" {
		t.Fatalf("outline = %v", ids)
	}
	if res := call(t, s, "simple_page_get", map[string]any{"slug": "rules", "version_id": vid}); !res.IsError {
		t.Fatal("slug and version_id together accepted")
	}
	vs := ok(t, s, "simple_page_list_versions", map[string]any{"slug": "rules"})
	if len(vs["versions"].([]any)) != 1 {
		t.Fatalf("versions = %v", vs)
	}
	d := ok(t, s, "simple_page_create_draft", map[string]any{"slug": "rules", "note": "add 2.2"})
	if d["version_id"] == nil || d["updated_at"] == nil {
		t.Fatalf("draft = %v", d)
	}
}
