package httpapi_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// A published page comes in one response: its own stylesheets and plain
// scripts go into it minified, with font links fixed and announced up front.
func TestSiteBundlesPageFiles(t *testing.T) {
	e := newAPIEnv(t)
	page := `<!doctype html><html><head>` +
		`<link rel="stylesheet" href="k7/site.css">` +
		`<link rel="stylesheet" href="k7/print.css" media="print">` +
		`<link rel="stylesheet" href="https://example.com/x.css">` +
		`<link rel="stylesheet" href="k7/import.css">` +
		`</head><body><p>hi</p>` +
		`<script src="k7/app.js"></script>` +
		`<script src="k7/later.js" defer></script>` +
		`<script type="module" src="k7/mod.js"></script>` +
		`<script src="k7/tricky.js"></script>` +
		`<script src="missing.js"></script>` +
		`</body></html>`
	v := e.draft(map[string]string{
		"index.html":       page,
		"k7/site.css":      "body {\n  color: red;\n}\n@font-face { font-family: M; src: url('fonts/m.woff2') format('woff2'); }\n.x { background: url(data:image/png;base64,AAAA); }",
		"k7/print.css":     "p { color: black; }",
		"k7/import.css":    `@import "site.css"; p { margin: 0 }`,
		"k7/app.js":        "var   answer = 40 + 2 ;\nwindow.answer = answer",
		"k7/later.js":      "1",
		"k7/fonts/m.woff2": "wOF2",
		"k7/mod.js":        "export const x = 1",
		"k7/tricky.js":     `document.write("</script>")`,
	})
	if err := e.api.Pages.Publish(ctx, v.ID, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r := e.get("/site/index.html")
	body := r.Body.String()
	for _, want := range []string{
		`<link rel="preload" href="k7/fonts/m.woff2" as="font" type="font/woff2" crossorigin><style>body{color:red}`,
		`url(k7/fonts/m.woff2)`,
		`.x{background:url(data:image/png`,
		`<style media="print">p{color:#000}</style>`,
		`<link rel="stylesheet" href="https://example.com/x.css">`,
		`<link rel="stylesheet" href="k7/import.css">`,
		`<p>hi</p><script>`,
		`window.answer=answer</script><script src="k7/later.js" defer></script>`,
		`<script type="module" src="k7/mod.js"></script>`,
		`<script src="k7/tricky.js"></script>`,
		`<script src="missing.js"></script>`,
		`homelander:ready`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, `src="k7/app.js"`) || strings.Contains(body, `href="k7/site.css"`) {
		t.Fatalf("page still links its own files:\n%s", body)
	}
	// The files themselves are served as uploaded.
	if css := e.get("/site/k7/site.css").Body.String(); !strings.Contains(css, "url('fonts/m.woff2')") {
		t.Fatalf("site.css = %q", css)
	}
	// A changed file makes a new page and a new tag.
	tag := r.Header().Get("ETag")
	v2 := e.draft(map[string]string{"index.html": page, "k7/site.css": "body{color:blue}", "k7/app.js": "1"})
	if err := e.api.Pages.Publish(ctx, v2.ID, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r2 := e.get("/site/index.html")
	if !strings.Contains(r2.Body.String(), "body{color:blue}") || r2.Header().Get("ETag") == tag {
		t.Fatalf("after a change: ETag %q (was %q)\n%s", r2.Header().Get("ETag"), tag, r2.Body)
	}
	// The tag still lets the browser keep what it has.
	if c := e.get("/site/index.html", "If-None-Match", r2.Header().Get("ETag")).Code; c != 304 {
		t.Fatalf("If-None-Match: %d", c)
	}
}

// A page in a folder keeps its links working from there.
func TestSiteBundlesNestedPage(t *testing.T) {
	e := newAPIEnv(t)
	v := e.draft(map[string]string{
		"index.html":      "<p>home</p>",
		"docs/index.html": `<link rel="stylesheet" href="../k7/a.css"><p>docs</p>`,
		"k7/a.css":        "@font-face{src:url(f.woff2)}",
		"k7/f.woff2":      "wOF2",
	})
	tok := e.api.Pages.PreviewToken(v.ID)
	body := e.get("/site/preview/" + tok + "/docs/index.html").Body.String()
	if !strings.Contains(body, `href="../k7/f.woff2"`) || !strings.Contains(body, `url(../k7/f.woff2)`) {
		t.Fatalf("nested page:\n%s", body)
	}
}

// The server compresses text it sends when the client accepts gzip.
func TestResponsesGzipped(t *testing.T) {
	e := newAPIEnv(t)
	big := "body{color:red}\n" + strings.Repeat("/* padding */\n", 200)
	v := e.draft(map[string]string{"index.html": "<p>hi</p>", "a.css": big, "f.woff2": strings.Repeat("x", 4000)})
	if err := e.api.Pages.Publish(ctx, v.ID, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r := e.get("/site/a.css", "Accept-Encoding", "gzip")
	if r.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("a.css: Content-Encoding %q", r.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(bytes.NewReader(r.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(zr); string(got) != big {
		t.Fatalf("a.css unpacked = %q", got)
	}
	if plain := e.get("/site/a.css"); plain.Header().Get("Content-Encoding") != "" || plain.Body.String() != big {
		t.Fatalf("without Accept-Encoding: %q", plain.Header().Get("Content-Encoding"))
	}
	// Fonts are compressed already.
	if f := e.get("/site/f.woff2", "Accept-Encoding", "gzip"); f.Header().Get("Content-Encoding") != "" {
		t.Fatalf("font: Content-Encoding %q", f.Header().Get("Content-Encoding"))
	}
}
