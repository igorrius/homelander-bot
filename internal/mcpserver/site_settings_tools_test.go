package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const themeManifest = `{"settings": {"fields": [
  {"key": "holiday", "type": "period", "label": {"en": "Holiday theme"}, "default": {"mode": "off"}},
  {"key": "banner", "type": "text", "label": {"en": "Banner"}}
]}}`

func TestMCPSiteSettings(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read pages settings", nil))

	// A manifest with a type a site may not use is refused.
	v := ok(t, s, "page_validate", map[string]any{"files": []map[string]any{{"path": "index.html", "text": hello},
		{"path": domain.SiteManifestFile, "text": `{"settings": {"fields": [{"key": "k", "type": "secret", "label": {"en": "K"}}]}}`}}})
	if p, _ := v["problem"].(string); v["ok"] != false || !strings.Contains(p, "not_for_site") || !strings.Contains(p, domain.SiteManifestFile) {
		t.Errorf("secret setting = %v", v)
	}

	got := ok(t, s, "site_settings_get", nil)
	if got["published"] != false {
		t.Errorf("before publishing: %v", got)
	}
	out := ok(t, s, "page_create_draft", map[string]any{"files": []map[string]any{{"path": "index.html", "text": hello},
		{"path": domain.SiteManifestFile, "text": themeManifest}}})
	if err := e.deps.Pages.Publish(ctx, int64(out["id"].(float64)), domain.Actor{UserID: &e.admin.ID}); err != nil {
		t.Fatal(err)
	}
	got = ok(t, s, "site_settings_get", nil)
	if fields, _ := got["fields"].([]any); got["published"] != true || len(fields) != 2 {
		t.Fatalf("published: %v", got)
	}

	got = ok(t, s, "site_settings_save", map[string]any{"values": map[string]any{"holiday": map[string]any{"mode": "on"}}})
	eff, _ := got["effective"].(map[string]any)
	holiday, _ := eff["holiday"].(map[string]any)
	if holiday["active"] != true {
		t.Errorf("effective = %v", eff)
	}
	if res := call(t, s, "site_settings_save", map[string]any{"values": map[string]any{"nope": 1}}); !res.IsError {
		t.Error("saved an unknown setting")
	}
	// Pages read it as a public item the agent cannot write.
	if res := call(t, s, "data_set_value", map[string]any{"key": domain.SiteSettingsKey, "value": map[string]any{}}); !res.IsError {
		t.Error("the agent wrote site.settings")
	}
}
