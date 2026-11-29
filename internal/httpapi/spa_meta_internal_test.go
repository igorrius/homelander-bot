package httpapi

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPAMetaForPublicPage(t *testing.T) {
	static := fstest.MapFS{"index.html": {Data: []byte(`<!doctype html><html><head><title>Homelander</title></head><body></body></html>`)}}
	s, _ := newTestServer(t, static)
	s.SetSPAMeta(func(_ context.Context, slug string) (string, string, bool) {
		switch slug {
		case "rules":
			return "Правила чату", "1. Будьте ввічливі", true
		case "evil":
			return `<b>&"`, `"><script>`, true
		}
		return "", "", false
	})
	body := get(t, s.Handler(), "/p/rules").Body.String()
	if !strings.Contains(body, `<title>Правила чату</title>`) || !strings.Contains(body, `<meta property="og:title" content="Правила чату">`) ||
		!strings.Contains(body, `<meta property="og:description" content="1. Будьте ввічливі">`) || strings.Contains(body, "Homelander</title>") {
		t.Fatalf("rules = %s", body)
	}
	evil := get(t, s.Handler(), "/p/evil").Body.String()
	if strings.Contains(evil, "<b>") || strings.Contains(evil, `"><script>`) {
		t.Fatalf("not escaped: %s", evil)
	}
	other := get(t, s.Handler(), "/p/hidden").Body.String()
	if !strings.Contains(other, "<title>Homelander</title>") || strings.Contains(other, "og:title") {
		t.Fatalf("hidden = %s", other)
	}
	if home := get(t, s.Handler(), "/").Body.String(); strings.Contains(home, "og:title") {
		t.Fatalf("home = %s", home)
	}
}
