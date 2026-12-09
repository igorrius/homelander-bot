package httpapi

import (
	"context"
	"html"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// staticTypes covers extensions missing from Go's built-in MIME table; the
// distroless image has no /etc/mime.types to fill the gap.
var staticTypes = map[string]string{
	".ico":         "image/x-icon",
	".webmanifest": "application/manifest+json",
}

// fileExts are extensions of files a browser asks for; a missing one is a 404,
// not the web app.
var fileExts = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".map": true, ".json": true, ".webmanifest": true, ".html": true, ".txt": true,
	".xml": true, ".ico": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true,
	".avif": true, ".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".pdf": true, ".php": true, ".env": true,
}

// newSPA serves files of the built web app. Paths that match no file and do
// not look like a file get index.html, so client-side routes survive a reload;
// its icon links point at the community's icon while one is set.
// head gives what goes into the head of index.html for a path (see SPAHead).
func newSPA(static fs.FS, meta func() SPAMeta, icon func() func(context.Context) string, head func() SPAHead) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if static == nil {
			notBuilt(w)
			return
		}
		index, err := fs.ReadFile(static, "index.html")
		if err != nil {
			notBuilt(w)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != "index.html" && fs.ValidPath(name) {
			if st, err := fs.Stat(static, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				if ct, ok := staticTypes[path.Ext(name)]; ok {
					w.Header().Set("Content-Type", ct)
				}
				// name is cleaned, rooted and checked by fs.ValidPath; an fs.FS cannot
				// reach outside its root anyway.
				http.ServeFileFS(w, r, static, name) //nolint:gosec // G703: see above

				return
			}
			// A missing file is 404. Dotted paths of the admin panel and the
			// cabinet are app routes whatever they end with (a data key such
			// as /admin/data/rules.txt); elsewhere only file-like ones are 404.
			appRoute := strings.HasPrefix(name, "admin/") || strings.HasPrefix(name, "my/")
			if !appRoute && (fileExts[strings.ToLower(path.Ext(name))] || strings.HasPrefix(name, "assets/")) {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		titled := false
		if m := simplePageSlug.FindStringSubmatch(r.URL.Path); m != nil && meta != nil {
			if f := meta(); f != nil {
				if title, desc, ok := f(r.Context(), m[1]); ok {
					index = withMeta(index, title, desc)
					titled = true
				}
			}
		}
		if icon != nil {
			if f := icon(); f != nil {
				if v := f(r.Context()); v != "" {
					index = withIcon(index, v)
				}
			}
		}
		if head != nil {
			if f := head(); f != nil {
				tags, title := f(r.Context(), r.URL.Path)
				if title != "" && !titled {
					index = withTitle(index, title)
				}
				if tags != "" {
					index = withHead(index, tags)
				}
			}
		}
		_, _ = w.Write(index)
	})
}

// SPAHead gives the tags index.html carries in its head at path: the site's
// settings, so the web app knows at its first paint whether a site page
// replaces the built-in one, and the colours of the loading screen. "" adds
// nothing (the app then asks the API). title, unless "", replaces the
// document's title, so the browser tab shows the site's own name from the
// start (a simple page's title from SPAMeta wins over it).
type SPAHead func(ctx context.Context, path string) (tags, title string)

// withTitle sets index.html's title.
func withTitle(index []byte, title string) []byte {
	t := "<title>" + html.EscapeString(title) + "</title>"
	out := string(index)
	if titleTag.MatchString(out) {
		return []byte(titleTag.ReplaceAllLiteralString(out, t))
	}
	return withHead(index, t)
}

// withHead puts tags at the end of index.html's head.
func withHead(index []byte, tags string) []byte {
	out := string(index)
	if i := strings.Index(out, "</head>"); i >= 0 {
		return []byte(out[:i] + tags + out[i:])
	}
	return []byte(tags + out)
}

func notBuilt(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte("web app is not built: run `make web`\n"))
}

// SPAMeta gives a simple page's link-preview title and description; ok is
// false for pages that keep the generic ones (not public, missing).
type SPAMeta func(ctx context.Context, slug string) (title, desc string, ok bool)

var (
	simplePageSlug = regexp.MustCompile(`^/p/([a-z0-9][a-z0-9-]{0,62})$`)
	titleTag       = regexp.MustCompile(`(?s)<title>.*?</title>`)
)

// withMeta puts a page's title and Open Graph tags into index.html.
func withMeta(index []byte, title, desc string) []byte {
	t, d := html.EscapeString(title), html.EscapeString(desc)
	tags := `<meta property="og:title" content="` + t + `"><meta property="og:description" content="` + d + `">` +
		`<meta name="description" content="` + d + `">`
	out := string(index)
	if titleTag.MatchString(out) {
		out = titleTag.ReplaceAllLiteralString(out, "<title>"+t+"</title>")
	} else {
		tags = "<title>" + t + "</title>" + tags
	}
	if i := strings.Index(out, "</head>"); i >= 0 {
		return []byte(out[:i] + tags + out[i:])
	}
	return []byte(tags + out)
}
