package httpapi_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// siteInIndex is the site settings index.html carries at path, or nil.
func siteInIndex(t *testing.T, e *apiEnv, path string) (map[string]any, string) {
	t.Helper()
	r := e.do("GET", path, nil, "", "")
	if r.Code != 200 {
		t.Fatalf("GET %s = %d", path, r.Code)
	}
	body := r.Body.String()
	m := regexp.MustCompile(`<script id="homelander-site" type="application/json">(.*?)</script>`).FindStringSubmatch(body)
	if m == nil {
		return nil, body
	}
	var site map[string]any
	if err := json.Unmarshal([]byte(m[1]), &site); err != nil {
		t.Fatalf("site in index.html: %v (%s)", err, m[1])
	}
	return site, body
}

func TestIndexCarriesSite(t *testing.T) {
	e := newAPIEnv(t)
	e.static = fstest.MapFS{"index.html": {Data: []byte(`<!doctype html><html><head><title>x</title></head><body></body></html>`)}}
	e.rebuild()

	// Nothing published: the app knows at once it draws the built-in home.
	site, body := siteInIndex(t, e, "/")
	if site == nil || site["pageUrl"] != nil || site["pageLayout"] != domain.PageLayoutFramed {
		t.Fatalf("nothing published: site = %v", site)
	}
	if strings.Contains(body, "--hl-boot") {
		t.Fatalf("nothing published: boot colours in %s", body)
	}

	// A full-window site with its own loading colours; a name that tries to close the script stays inside it.
	if _, err := e.api.Catalog.SaveSite(ctx, domain.SiteSettings{CommunityName: domain.LocalizedText{"uk": "</script><b>K7"},
		DefaultLocale: "uk", Languages: []string{"uk"}}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	v := e.draft(map[string]string{"index.html": "<homelander-account></homelander-account>", "contacts.html": "<homelander-account></homelander-account>",
		domain.SiteManifestFile: `{"layout": "full", "loading": {"background": "#0B1E33", "color": "#f5c518"}}`})
	if err := e.api.Pages.Publish(ctx, v.ID, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	site, body = siteInIndex(t, e, "/")
	if site["pageUrl"] != "/site/index.html" || site["pageLayout"] != domain.PageLayoutFull {
		t.Fatalf("published: site = %v", site)
	}
	if name := site["communityName"].(map[string]any)["uk"]; name != "</script><b>K7" || strings.Contains(body, "</script><b>") {
		t.Fatalf("community name = %v; body %s", name, body)
	}
	loading, _ := site["pageLoading"].(map[string]any)
	if loading["background"] != "#0b1e33" || loading["color"] != "#f5c518" {
		t.Fatalf("pageLoading = %v", site["pageLoading"])
	}
	if api := e.do("GET", "/api/v1/site", nil, "", "").json(); api["pageLoading"] == nil {
		t.Fatalf("/api/v1/site pageLoading = %v", api["pageLoading"])
	}
	const colours = `<style>:root{--hl-boot-bg:#0b1e33;--hl-boot-color:#f5c518}</style>`
	for path, want := range map[string]bool{"/": true, "/contacts": true, "/my": false, "/admin/site": false, "/register": false} {
		if _, body := siteInIndex(t, e, path); strings.Contains(body, colours) != want {
			t.Fatalf("%s: boot colours %v, want %v (%s)", path, !want, want, body)
		}
	}
}

func TestSiteManifestLoading(t *testing.T) {
	for in, ok := range map[string]bool{
		`{"loading": {"background": "#ffffff"}}`:           true,
		`{"loading": {"color": "#ABCDEF"}}`:                true,
		`{"loading": {}}`:                                  true,
		`{"loading": {"background": "red"}}`:               false,
		`{"loading": {"color": "#fff"}}`:                   false,
		`{"loading": {"background": "#000000;}body{x:y"}}`: false,
		`{"loading": {"html": "<div>"}}`:                   false,
	} {
		if _, err := domain.ParseSiteManifest([]byte(in)); (err == nil) != ok {
			t.Errorf("%s: err = %v, want ok %v", in, err, ok)
		}
	}
}
