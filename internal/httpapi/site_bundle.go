package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/js"
	"golang.org/x/net/html"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// A site page runs in a sandboxed frame with an opaque origin. Browsers keep
// such a frame's network traffic apart from everything else (its own cache
// partition and connection pool), so each page a visitor opens fetches its
// stylesheets and scripts again, over a new connection, after the HTML has
// arrived. To spare those round trips the server puts the page's own small
// stylesheets and plain scripts into the HTML itself, minified, and tells the
// browser up front about the fonts those stylesheets use. The page's files stay
// as they were uploaded: this happens only to what is sent.

// bundleVersion goes into the ETag and cache key: raise it when the bundling
// output changes.
const bundleVersion = "1"

// maxInlineFile caps a stylesheet or script put into a page; a bigger one is
// left as a link.
const maxInlineFile = 128 << 10

// maxFontPreloads caps the fonts announced to the browser per page.
const maxFontPreloads = 4

var siteMinifier = func() *minify.M {
	m := minify.New()
	m.AddFunc("text/css", css.Minify)
	m.AddFunc("text/javascript", js.Minify)
	return m
}()

// minifyOr returns data minified as mediatype, or data itself when the
// minifier fails.
func minifyOr(mediatype string, data []byte) []byte {
	out, err := siteMinifier.Bytes(mediatype, data)
	if err != nil || len(out) == 0 && len(data) > 0 {
		return data
	}
	return out
}

// inlineRef is a stylesheet or script of the page that may go into it.
type inlineRef struct {
	file  string // the file's path in the version
	style bool   // a stylesheet (else a script)
	media string // the stylesheet's media attribute
}

// localFile resolves ref, written in the page at pagePath, to a file path of
// the version; ok is false for anything that is not a plain relative path to
// one of its files (another site, an absolute path, a query, data: …).
func localFile(pagePath, ref string, files map[string]domain.PageFile) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.ContainsAny(ref, ":?#\\") || strings.HasPrefix(ref, "/") {
		return "", false
	}
	p := path.Join(path.Dir(pagePath), ref)
	if p == "." || strings.HasPrefix(p, "../") || p == ".." {
		return "", false
	}
	_, ok := files[p]
	return p, ok
}

// relativeTo writes file (a version path) as a reference from a page at pagePath.
func relativeTo(pagePath, file string) string {
	dir := path.Dir(pagePath)
	if dir == "." {
		return file
	}
	return strings.Repeat("../", strings.Count(dir, "/")+1) + file
}

func attrMap(z *html.Tokenizer) map[string]string {
	attrs := map[string]string{}
	for {
		k, v, more := z.TagAttr()
		attrs[string(k)] = string(v)
		if !more {
			return attrs
		}
	}
}

func isJSType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "text/javascript", "application/javascript":
		return true
	}
	return false
}

// pageRef reports whether the tag the tokenizer stands on (a start tag named
// name) is a stylesheet link or a plain script of the page that can be put
// into it.
func pageRef(z *html.Tokenizer, name, pagePath string, files map[string]domain.PageFile) (inlineRef, bool) {
	switch name {
	case "link":
		a := attrMap(z)
		if strings.ToLower(strings.TrimSpace(a["rel"])) != "stylesheet" {
			return inlineRef{}, false
		}
		if _, ok := a["disabled"]; ok {
			return inlineRef{}, false
		}
		if _, ok := a["title"]; ok { // a named (possibly alternate) style set
			return inlineRef{}, false
		}
		p, ok := localFile(pagePath, a["href"], files)
		if !ok || !strings.HasPrefix(files[p].ContentType, "text/css") || files[p].Size > maxInlineFile {
			return inlineRef{}, false
		}
		return inlineRef{file: p, style: true, media: a["media"]}, true
	case "script":
		a := attrMap(z)
		// async, defer, modules and the rest run differently inline: leave them as they are.
		for _, k := range []string{"async", "defer", "nomodule", "integrity", "crossorigin", "referrerpolicy", "fetchpriority", "blocking", "charset"} {
			if _, ok := a[k]; ok {
				return inlineRef{}, false
			}
		}
		if !isJSType(a["type"]) {
			return inlineRef{}, false
		}
		p, ok := localFile(pagePath, a["src"], files)
		if !ok || !strings.Contains(files[p].ContentType, "javascript") || files[p].Size > maxInlineFile {
			return inlineRef{}, false
		}
		return inlineRef{file: p}, true
	}
	return inlineRef{}, false
}

// pageRefs lists, in order, the files a page may take in.
func pageRefs(page []byte, pagePath string, files map[string]domain.PageFile) []inlineRef {
	var refs []inlineRef
	z := html.NewTokenizer(bytes.NewReader(page))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return refs
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if hasAttr {
				if r, ok := pageRef(z, string(name), pagePath, files); ok {
					refs = append(refs, r)
				}
			}
		}
	}
}

var cssURL = regexp.MustCompile(`url\(\s*(['"]?)([^'")\s]+)(['"]?)\s*\)`)

// inlineCSS rewrites the relative url()s of a stylesheet at cssPath so they
// work from the page at pagePath, and returns the font files it uses.
func inlineCSS(data []byte, cssPath, pagePath string, files map[string]domain.PageFile) ([]byte, []string) {
	var fonts []string
	cssDoc := cssPath
	out := cssURL.ReplaceAllFunc(data, func(m []byte) []byte {
		sub := cssURL.FindSubmatch(m)
		q, ref := string(sub[1]), string(sub[2])
		p, ok := localFile(cssDoc, ref, files)
		if !ok {
			return m
		}
		if strings.HasSuffix(p, ".woff2") {
			fonts = append(fonts, p)
		}
		return []byte("url(" + q + relativeTo(pagePath, p) + q + ")")
	})
	return out, fonts
}

// unsafeInline tells whether text cannot sit inside the element safely.
func unsafeInline(data []byte, style bool) bool {
	l := bytes.ToLower(data)
	if style {
		return bytes.Contains(l, []byte("</style")) || bytes.Contains(l, []byte("@import"))
	}
	return bytes.Contains(l, []byte("</script")) || bytes.Contains(l, []byte("<!--"))
}

// bundlePage puts the page's stylesheets and plain scripts (load reads them)
// into it, minified, and announces the fonts they use. Anything it cannot
// take in safely stays a link.
func bundlePage(page []byte, pagePath string, files map[string]domain.PageFile, load func(string) ([]byte, error)) []byte {
	type body struct {
		data []byte
		ok   bool
	}
	cache := map[string]body{}
	get := func(r inlineRef) ([]byte, bool) {
		if b, seen := cache[r.file]; seen {
			return b.data, b.ok
		}
		data, err := load(r.file)
		b := body{ok: err == nil && !unsafeInline(data, r.style)}
		if b.ok {
			if r.style {
				b.data = minifyOr("text/css", data)
			} else {
				b.data = minifyOr("text/javascript", data)
			}
			b.ok = !unsafeInline(b.data, r.style)
		}
		cache[r.file] = b
		return b.data, b.ok
	}

	var (
		out       bytes.Buffer
		fonts     []string
		preloadAt = -1 // where the font hints go: before the first inlined stylesheet
		skipEnd   bool // drop the </script> of a script taken in
	)
	out.Grow(len(page) * 2)
	z := html.NewTokenizer(bytes.NewReader(page))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if !errors.Is(z.Err(), io.EOF) {
				return page
			}
			break
		}
		raw := z.Raw()
		if skipEnd {
			// A script element's content is one text token (ignored when it has src), then its end tag.
			if tt == html.TextToken {
				continue
			}
			skipEnd = false
			if tt == html.EndTagToken {
				if name, _ := z.TagName(); string(name) == "script" {
					continue
				}
			}
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			out.Write(raw)
			continue
		}
		raw = append([]byte(nil), raw...) // TagName/TagAttr may reuse the buffer
		name, hasAttr := z.TagName()
		tag := string(name)
		if !hasAttr {
			out.Write(raw)
			continue
		}
		r, ok := pageRef(z, tag, pagePath, files)
		if !ok || tag == "script" && tt == html.SelfClosingTagToken {
			out.Write(raw)
			continue
		}
		data, ok := get(r)
		if !ok {
			out.Write(raw)
			continue
		}
		if r.style {
			cssData, used := inlineCSS(data, r.file, pagePath, files)
			fonts = append(fonts, used...)
			if preloadAt < 0 {
				preloadAt = out.Len()
			}
			out.WriteString("<style")
			if r.media != "" {
				out.WriteString(` media="` + html.EscapeString(r.media) + `"`)
			}
			out.WriteString(">")
			out.Write(cssData)
			out.WriteString("</style>")
			continue
		}
		out.WriteString("<script>")
		out.Write(data)
		out.WriteString("</script>")
		skipEnd = tt == html.StartTagToken
	}
	res := out.Bytes()
	if preloadAt >= 0 && len(fonts) > 0 {
		var hints strings.Builder
		seen := map[string]bool{}
		for _, f := range fonts {
			if seen[f] || len(seen) == maxFontPreloads {
				continue
			}
			seen[f] = true
			hints.WriteString(`<link rel="preload" href="` + html.EscapeString(relativeTo(pagePath, f)) +
				`" as="font" type="font/woff2" crossorigin>`)
		}
		res = append(res[:preloadAt:preloadAt], append([]byte(hints.String()), res[preloadAt:]...)...)
	}
	return res
}

// pageBundles keeps bundled pages by everything that goes into them, so a
// page is put together once per version, not on every visit.
type pageBundles struct {
	mu sync.Mutex
	m  map[string][]byte
}

// maxPageBundles caps the kept pages; the store starts over when full.
const maxPageBundles = 256

// key names a bundle: the page, the files it takes in and the injected scripts.
func bundleKey(f domain.PageFile, refs []inlineRef, files map[string]domain.PageFile, scripts string) string {
	h := sha256.New()
	h.Write([]byte(bundleVersion + "\x00" + f.Path + "\x00" + f.SHA256 + "\x00" + scripts))
	for _, r := range refs {
		h.Write([]byte("\x00" + r.file + "\x00" + files[r.file].SHA256))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (b *pageBundles) get(key string) ([]byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v, ok := b.m[key]
	return v, ok
}

func (b *pageBundles) put(key string, v []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil || len(b.m) >= maxPageBundles {
		b.m = map[string][]byte{}
	}
	b.m[key] = v
}

// frameBridgeMin is the bridge script as it goes into pages.
var frameBridgeMin = string(minifyOr("text/javascript", []byte(frameBridgeJS)))

// page is HTML page f of version v as served: its own files taken in (load
// reads them), then the bridge and navigation scripts; tag is its ETag.
func (b *pageBundles) page(f domain.PageFile, v domain.PageVersion, load func(string) ([]byte, error)) ([]byte, string) {
	files := make(map[string]domain.PageFile, len(v.Files))
	for _, vf := range v.Files {
		files[vf.Path] = vf
	}
	nav := previewNav(domain.PagesOf(v.Files))
	refs := pageRefs(f.Data, f.Path, files)
	key := bundleKey(f, refs, files, frameBridgeTag+"\x00"+nav)
	tag := key[:32]
	if out, ok := b.get(key); ok {
		return out, tag
	}
	out := injectScripts(bundlePage(f.Data, f.Path, files, load), frameBridgeMin, string(minifyOr("text/javascript", []byte(nav))))
	b.put(key, out)
	return out, tag
}
