package httpapi_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestDocumentsHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	e.static = fstest.MapFS{"index.html": {Data: []byte("<html><head></head><body>app</body></html>")}}
	e.api.Runtime = &domain.ModuleRuntime{Files: e.api.Documents.Files}
	e.rebuild()
	o := e.login(e.mkResident("+380500000001", e.apt(e.house, 1)))
	const docs = "/api/v1/admin/documents"
	want := func(code int, method, path string, body any, who string) resp {
		t.Helper()
		r := e.do(method, path, body, who, "")
		if r.Code != code {
			t.Fatalf("%s %s = %d %s, want %d", method, path, r.Code, r.Body, code)
		}
		return r
	}
	want(404, "GET", "/api/v1/documents", nil, "")
	want(200, "PUT", "/api/v1/admin/modules/documents", map[string]any{"enabled": true}, tok)
	want(403, "GET", docs, nil, o)

	// An agent's upload link needs neither a cookie nor the CSRF header, and works once.
	id := e.mkUser("+380500000009", admin).ID
	token, _, err := e.api.Documents.UploadLink(ctx, domain.Actor{UserID: &id})
	if err != nil {
		t.Fatal(err)
	}
	send := func() (int, map[string]any) {
		r := httptest.NewRequest(http.MethodPut, "/api/v1/document-uploads/"+token+"/scan%200001.pdf", strings.NewReader("%PDF-1.4\nhello"))
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		return w.Code, resp{w, t}.json()
	}
	code, up := send()
	if code != 201 || up["fileName"] != "scan 0001.pdf" {
		t.Fatalf("upload = %d %v", code, up)
	}
	if code, _ := send(); code != 404 {
		t.Fatalf("the second upload = %d", code)
	}

	d := want(201, "POST", docs, map[string]any{"title": "Статут", "section": "Основне", "visibility": "public", "fileId": up["fileId"]}, tok).json()
	link := strings.TrimPrefix(d["link"].(string), "https://example.com")
	path := fmt.Sprintf("%s/%v", docs, d["id"])
	r := want(200, "GET", link, nil, "")
	h := r.Header()
	if r.Body.String() != "%PDF-1.4\nhello" || h.Get("Content-Type") != "application/pdf" || h.Get("X-Robots-Tag") != "noindex" ||
		h.Get("Cache-Control") != "no-cache" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
		t.Fatalf("public file = %q %v", r.Body, h)
	}
	again := httptest.NewRequest(http.MethodGet, link, nil)
	again.Header.Set("If-None-Match", h.Get("ETag"))
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, again)
	if w.Code != http.StatusNotModified {
		t.Fatalf("the same file again = %d", w.Code)
	}

	// For residents: the link gives the web app, which asks with the session.
	want(200, "PATCH", path, map[string]any{"visibility": "residents"}, tok)
	if r := want(200, "GET", link, nil, ""); !strings.Contains(r.Body.String(), "app") {
		t.Fatalf("link = %q", r.Body)
	}
	want(404, "GET", "/api/v1"+link+"/file", nil, "")
	want(401, "GET", "/api/v1"+link, nil, "")
	open := want(200, "GET", "/api/v1"+link, nil, o).json()["open"].(string)
	if r := want(200, "GET", open, nil, ""); r.Body.String() != "%PDF-1.4\nhello" {
		t.Fatalf("signed = %q", r.Body)
	}
	if s := want(200, "GET", "/api/v1/documents", nil, "").Body.String(); !strings.Contains(s, `"signIn":true`) || strings.Contains(s, "Статут") {
		t.Fatalf("a guest's list = %s", s)
	}
	if s := want(200, "GET", "/api/v1/documents", nil, o).Body.String(); !strings.Contains(s, "Статут") {
		t.Fatalf("a resident's list = %s", s)
	}

	// A link to another site opens it.
	x := want(201, "POST", docs, map[string]any{"title": "Реєстр", "visibility": "public", "url": "https://example.net/a"}, tok).json()
	if r := want(302, "GET", strings.TrimPrefix(x["link"].(string), "https://example.com"), nil, ""); r.Header().Get("Location") != "https://example.net/a" {
		t.Fatalf("link = %v", r.Header())
	}
	want(422, "PUT", docs+"/sections", map[string]any{"sections": []map[string]any{{"name": ""}}}, tok)
	want(204, "DELETE", path, nil, tok)
	want(404, "GET", "/api/v1"+link, nil, o)
	want(404, "GET", open, nil, "")
}
