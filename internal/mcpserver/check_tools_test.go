package mcpserver_test

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
)

func TestMCPPageValidate(t *testing.T) {
	e := newPagesEnv(t)
	s := e.session(e.access)
	if out := ok(t, s, "page_validate", map[string]any{"files": []map[string]any{{"path": "index.html", "text": hello}}}); out["ok"] != true {
		t.Errorf("valid page = %v", out)
	}
	out := ok(t, s, "page_validate", map[string]any{"files": []map[string]any{
		{"path": "index.html", "text": `<script src="https://cdn.example.com/lib.js"></script>` + hello}}})
	if out["ok"] != false || !strings.Contains(out["problem"].(string), "external_resource") ||
		!strings.Contains(out["problem"].(string), "cdn.example.com") {
		t.Errorf("external script = %v", out)
	}
	// The same refusal when saving, and nothing saved by validating.
	if res := call(t, s, "page_create_draft", map[string]any{"files": []map[string]any{
		{"path": "index.html", "text": `<link rel="stylesheet" href="https://fonts.example.com/css">` + hello}}}); !res.IsError ||
		!strings.Contains(text(res), "external_resource") {
		t.Errorf("draft with a web font = %q", text(res))
	}
	if n := len(ok(t, s, "page_list_versions", nil)["versions"].([]any)); n != 0 {
		t.Errorf("versions = %d", n)
	}

	sp := ok(t, s, "simple_page_validate", map[string]any{"body": map[string]any{"uk": "## 3. Паркування\n1. Лише на розмітці"}})
	if sp["ok"] != true || len(sp["outline"].([]any)) != 2 || sp["missing_to_publish"].([]any)[0] != "title.uk" {
		t.Errorf("simple page = %v", sp)
	}
}

func TestMCPAssets(t *testing.T) {
	e := newPagesEnv(t)
	s := e.session(e.access)
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89"))
	used := ok(t, s, "asset_upload", map[string]any{"filename": "a.png", "base64": png})["id"].(float64)
	spare := ok(t, s, "asset_upload", map[string]any{"filename": "b.png", "base64": png})["id"].(float64)
	created := ok(t, s, "simple_page_create", map[string]any{"slug": "map", "title": map[string]string{"uk": "Мапа"}})
	ok(t, s, "simple_page_update_draft", map[string]any{"version_id": created["version_id"], "updated_at": created["updated_at"],
		"body": map[string]string{"uk": "[Мапа](/api/v1/assets/" + strconv.Itoa(int(used)) + ")"}})

	list := ok(t, s, "asset_list", nil)
	if list["unused"].(float64) != 1 {
		t.Fatalf("assets = %v", list)
	}
	if res := call(t, s, "asset_delete", map[string]any{"id": used}); !res.IsError || !strings.Contains(text(res), "in use") {
		t.Errorf("deleted a used asset: %q", text(res))
	}
	ok(t, s, "asset_delete", map[string]any{"id": spare})
	if n := len(ok(t, s, "asset_list", nil)["assets"].([]any)); n != 1 {
		t.Errorf("assets left = %d", n)
	}
	if entries := ok(t, s, "audit_list", map[string]any{"action": "asset.deleted", "this_agent": true})["entries"].([]any); len(entries) != 1 {
		t.Errorf("audit = %v", entries)
	}
}
