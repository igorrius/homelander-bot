package httpapi

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// maxPageTitle caps a page's title in runes.
const maxPageTitle = 200

// pageTitleCache keeps the titles of page files by their content hash, so
// index.html need not read and parse the site's pages on every request.
var pageTitleCache sync.Map // sha256 → string

// pageTitles gives the <title> of each published page by its site path ("/",
// "/contacts"); a page without one is left out.
func (h handlerCtx) pageTitles(ctx context.Context, v domain.PageVersion) map[string]string {
	out := map[string]string{}
	sha := map[string]string{}
	for _, f := range v.Files {
		sha[f.Path] = f.SHA256
	}
	for _, p := range domain.PagesOf(v.Files) {
		key := sha[p.File]
		title, ok := "", false
		if key != "" {
			var cached any
			if cached, ok = pageTitleCache.Load(key); ok {
				title, _ = cached.(string)
			}
		}
		if !ok {
			f, err := h.api.Pages.PublishedFile(ctx, p.File)
			if err != nil {
				h.s.deps.Log.Warn("page title not read", "page", p.File, "err", err)
				continue
			}
			title = htmlTitle(f.Data)
			if key != "" {
				pageTitleCache.Store(key, title)
			}
		}
		if title != "" {
			out[p.Path] = title
		}
	}
	return out
}

// htmlTitle is the text of the document's first <title>, its white space
// collapsed, or "".
func htmlTitle(doc []byte) string {
	z := html.NewTokenizer(bytes.NewReader(doc))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			name, _ := z.TagName()
			if atom.Lookup(name) == atom.Body {
				return ""
			}
			if atom.Lookup(name) != atom.Title {
				continue
			}
			// The tokenizer reads <title> as raw text up to </title>.
			var b strings.Builder
			for z.Next() == html.TextToken {
				b.Write(z.Text())
			}
			t := strings.Join(strings.Fields(b.String()), " ")
			if utf8.RuneCountInString(t) > maxPageTitle {
				t = string([]rune(t)[:maxPageTitle])
			}
			return t
		}
	}
}

// siteName is the community's name in its default language, else in any
// language, else "".
func siteName(st domain.SiteSettings) string {
	if v := strings.TrimSpace(st.CommunityName[st.DefaultLocale]); v != "" {
		return v
	}
	for _, k := range slices.Sorted(maps.Keys(st.CommunityName)) {
		if v := strings.TrimSpace(st.CommunityName[k]); v != "" {
			return v
		}
	}
	return ""
}
