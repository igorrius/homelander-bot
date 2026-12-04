package mcpserver_test

import (
	"slices"
	"strings"
	"testing"
)

func TestMCPSettings(t *testing.T) {
	e := newEnv(t)
	if names := e.toolNames(e.access); !slices.Contains(names, "site_get") || slices.Contains(names, "site_save") {
		t.Errorf("default tools = %v", names)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))

	site := ok(t, s, "site_save", map[string]any{"community_name": map[string]any{"uk": "ЖК Приклад", "en": "Example"},
		"welcome_text": map[string]any{"en": "Welcome"}})
	if site["community_name"].(map[string]any)["uk"] != "ЖК Приклад" || site["default_locale"] != "uk" {
		t.Fatalf("site = %v", site)
	}
	// Only the given language changes.
	site = ok(t, s, "site_save", map[string]any{"community_name": map[string]any{"en": "Example Court"}})
	if n := site["community_name"].(map[string]any); n["uk"] != "ЖК Приклад" || n["en"] != "Example Court" {
		t.Errorf("merged name = %v", n)
	}

	st := ok(t, s, "status_save", map[string]any{"code": "relative", "names": map[string]any{"uk": "Родич", "en": "Relative"}})
	st = ok(t, s, "status_save", map[string]any{"id": st["id"], "archived": true})
	if st["code"] != "relative" || st["archived"] != true || st["names"].(map[string]any)["uk"] != "Родич" {
		t.Errorf("status = %v", st)
	}
	if res := call(t, s, "status_save", map[string]any{"code": "Bad Code", "names": map[string]any{"uk": "x"}}); !res.IsError ||
		!strings.Contains(text(res), "code: invalid") {
		t.Errorf("bad code = %q", text(res))
	}

	mods := ok(t, s, "module_list", nil)["modules"].([]any)
	pages := mods[0].(map[string]any)
	if pages["code"] != "pages" || pages["about"] == "" {
		t.Fatalf("modules = %v", mods)
	}
	if out := ok(t, s, "module_enable", map[string]any{"code": "pages"}); out["module"].(map[string]any)["enabled"] != true {
		t.Fatalf("enable = %v", out)
	}
	prop := ok(t, s, "module_disable", map[string]any{"code": "pages", "note": "not used"})["proposal"].(map[string]any)
	if on, _ := e.deps.Modules.Enabled(ctx, "pages"); !on {
		t.Fatal("module_disable turned the module off before an admin applied it")
	}
	e.applyProposal(int64(prop["id"].(float64)))
	if on, _ := e.deps.Modules.Enabled(ctx, "pages"); on {
		t.Error("module still on after the admin applied the proposal")
	}
	// Turning off a module that is off is refused.
	if res := call(t, s, "module_disable", map[string]any{"code": "pages"}); !res.IsError {
		t.Error("proposed to turn off a module that is off")
	}
}
