package httpapi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// spaSiteID is the id of the script element in index.html that carries the
// answer of GET /api/v1/site.
const spaSiteID = "homelander-site"

// spaSite is the SPAHead of the web app: the site's settings as JSON for the
// app to start from, and, on an address where a full-layout site page shows,
// the colours its manifest gives the loading screen. Without this the app
// would show its own home (or its own header) until /api/v1/site answered,
// and then swap it for the site's page.
func (h handlerCtx) spaSite(ctx context.Context, path string) string {
	st, err := h.api.Catalog.Site(ctx)
	if err != nil {
		h.s.deps.Log.Warn("site not read for index.html", "err", err)
		return ""
	}
	body, err := h.siteBody(ctx, st)
	if err != nil {
		h.s.deps.Log.Warn("site not read for index.html", "err", err)
		return ""
	}
	// json.Marshal escapes <, > and &, so nothing in it can close the script element.
	data, err := json.Marshal(body)
	if err != nil {
		return ""
	}
	out := `<script id="` + spaSiteID + `" type="application/json">` + string(data) + `</script>`
	if loading, ok := body["pageLoading"].(*domain.SiteLoading); ok && loading != nil &&
		body["pageLayout"] == domain.PageLayoutFull && showsSitePage(path, body) {
		out += bootStyle(loading)
	}
	return out
}

// showsSitePage reports whether the site's page takes the window at path: the
// home page while a site is published, or one of its other pages.
func showsSitePage(path string, body map[string]any) bool {
	if body["pageUrl"] == nil {
		return false
	}
	if path == "/" || path == "" {
		return true
	}
	pages, _ := body["pages"].([]string)
	return slices.Contains(pages, strings.TrimSuffix(path, "/"))
}

// bootStyle sets the loading screen's colours. They are "#rrggbb" or empty
// (domain.ParseSiteManifest checks them), so nothing else reaches the CSS.
func bootStyle(l *domain.SiteLoading) string {
	var vars []string
	if domain.IsHexColor(l.Background) {
		vars = append(vars, "--hl-boot-bg:"+l.Background)
	}
	if domain.IsHexColor(l.Color) {
		vars = append(vars, "--hl-boot-color:"+l.Color)
	}
	if len(vars) == 0 {
		return ""
	}
	return `<style>:root{` + strings.Join(vars, ";") + `}</style>`
}
