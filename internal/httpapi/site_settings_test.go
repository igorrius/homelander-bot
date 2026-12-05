package httpapi_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestSiteSettingsAPI(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380501110001", admin))
	if got := e.do("GET", "/api/v1/admin/site/settings", nil, tok, "").json(); got["published"] != false {
		t.Fatalf("nothing published: %v", got)
	}
	v := e.draft(map[string]string{"index.html": "x", domain.SiteManifestFile: `{"settings": {"fields": [
		{"key": "banner", "type": "text", "label": {"en": "Banner"}, "default": "Hi"},
		{"key": "theme", "type": "period", "label": {"en": "Theme"}}]}}`})
	if err := e.api.Pages.Publish(ctx, v.ID, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	got := e.do("GET", "/api/v1/admin/site/settings", nil, tok, "").json()
	if fields, _ := got["fields"].([]any); len(fields) != 2 || got["values"].(map[string]any)["banner"] != "Hi" {
		t.Fatalf("settings: %v", got)
	}
	r := e.do("PUT", "/api/v1/admin/site/settings", map[string]any{"values": map[string]any{"theme": map[string]any{"mode": "on"}}}, tok, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	pub := e.do("GET", "/api/v1/public/data/"+domain.SiteSettingsKey, nil, "", "").json()
	value, _ := pub["value"].(map[string]any)
	theme, _ := value["theme"].(map[string]any)
	if theme["active"] != true || value["banner"] != "Hi" {
		t.Fatalf("public: %v", pub)
	}
	if r := e.do("PUT", "/api/v1/admin/site/settings", map[string]any{"values": map[string]any{"theme": map[string]any{"mode": "maybe"}}}, tok, ""); r.Code != 422 && r.Code != 400 {
		t.Fatalf("bad value = %d", r.Code)
	}
	resident := e.login(e.mkUser("+380501110002"))
	if r := e.do("GET", "/api/v1/admin/site/settings", nil, resident, ""); r.Code != 403 {
		t.Fatalf("resident = %d", r.Code)
	}
}
