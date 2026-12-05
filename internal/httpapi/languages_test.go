package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLanguagePacksInThePanel(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()

	r := e.do("POST", "/api/v1/admin/languages", map[string]any{"code": "pl"}, tok, "")
	if r.Code != 201 || r.json()["name"] != "polski" || r.json()["complete"] != false {
		t.Fatalf("add = %d %s", r.Code, r.Body)
	}
	list := e.do("GET", "/api/v1/admin/languages", nil, tok, "").jsonList()
	if len(list) != 3 || list[2].(map[string]any)["code"] != "pl" {
		t.Fatalf("list = %v", list)
	}
	// The site offers it to turn on, but not while it is incomplete.
	site := e.do("GET", "/api/v1/admin/site", nil, tok, "").json()
	if !strings.Contains(strings.Join(anyStrings(site["availableLanguages"]), ","), "pl") || site["languageNames"].(map[string]any)["pl"] != "polski" {
		t.Errorf("site = %v", site)
	}
	r = e.do("PUT", "/api/v1/admin/site", map[string]any{"defaultLocale": "uk", "languages": []string{"uk", "pl"}}, tok, "")
	if r.Code != 422 || !strings.Contains(r.Body.String(), "incomplete") {
		t.Errorf("enable incomplete = %d %s", r.Code, r.Body)
	}

	// A file with a broken text is refused as a whole, saying what is wrong.
	file := map[string]any{"code": "pl", "name": "Polski", "bot": map[string]any{}, "web": map[string]any{"home": map[string]any{"title": "Witamy {{who}}"}}}
	r = e.do("PUT", "/api/v1/admin/languages/pl/file", file, tok, "")
	if r.Code != 422 || !strings.Contains(r.Body.String(), "web home.title: placeholders") {
		t.Fatalf("bad import = %d %s", r.Code, r.Body)
	}
	file["web"] = map[string]any{"home": map[string]any{"title": "Witamy"}}
	if r = e.do("PUT", "/api/v1/admin/languages/pl/file", file, tok, ""); r.Code != 200 || r.json()["name"] != "Polski" {
		t.Fatalf("import = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", "/api/v1/admin/languages/pl/file", nil, tok, "")
	if r.Code != 200 || !strings.Contains(r.Header().Get("Content-Disposition"), "homelander-pl.json") || !strings.Contains(r.Body.String(), "Witamy") {
		t.Errorf("export = %d %s", r.Code, r.Body)
	}
	// Anyone's browser loads the site texts of a pack.
	if r = e.do("GET", "/api/v1/i18n/pl", nil, "", ""); r.Code != 200 || r.json()["home"].(map[string]any)["title"] != "Witamy" {
		t.Errorf("texts = %d %s", r.Code, r.Body)
	}
	if r = e.do("GET", "/api/v1/i18n/xx", nil, "", ""); r.Code != 404 {
		t.Errorf("unknown texts = %d", r.Code)
	}
	if r = e.do("DELETE", "/api/v1/admin/languages/pl", nil, tok, ""); r.Code != 204 {
		t.Fatalf("delete = %d %s", r.Code, r.Body)
	}
	if list := e.do("GET", "/api/v1/admin/languages", nil, tok, "").jsonList(); len(list) != 2 {
		t.Errorf("after delete = %v", list)
	}
}

func (r resp) jsonList() []any {
	r.t.Helper()
	var v []any
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		r.t.Fatalf("body %q: %v", r.Body.String(), err)
	}
	return v
}

func anyStrings(v any) []string {
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return out
}
