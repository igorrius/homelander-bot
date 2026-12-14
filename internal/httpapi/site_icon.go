package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// SiteIconPrefix is where the community's own icon is served, one file per
// size: /site-icon/192.png.
const SiteIconPrefix = "/site-icon/"

// registerSiteIcon serves the community's icon and, while one is set, puts
// it into the web app's pages and the browser's /favicon.ico.
func registerSiteIcon(h handlerCtx) {
	h.s.MountPrefix(SiteIconPrefix, http.HandlerFunc(h.siteIconFile))
	h.s.Mount("/favicon.ico", http.HandlerFunc(h.favicon))
	// iPhones and iPads also ask for these fixed addresses on their own
	// (bookmarks, Favorites, pages that have not loaded their links yet).
	h.s.Mount("/apple-touch-icon.png", http.HandlerFunc(h.appleTouchIcon))
	h.s.Mount("/apple-touch-icon-precomposed.png", http.HandlerFunc(h.appleTouchIcon))
	h.s.spaIcon = func(ctx context.Context) string {
		icon, err := h.api.Catalog.SiteIcon(ctx)
		if err != nil {
			h.s.deps.Log.Warn("site icon not read", "err", err)
			return ""
		}
		return icon.Version
	}
}

// siteIconURL is the address of one size of the icon, with its version; "" for the default icon.
func siteIconURL(icon domain.SiteIcon, size int) string {
	if !icon.Set() {
		return ""
	}
	return SiteIconPrefix + strconv.Itoa(size) + ".png?v=" + icon.Version
}

// siteIconFile serves /site-icon/<size>.png: 404 while the default icon is used.
func (h handlerCtx) siteIconFile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, SiteIconPrefix)
	size, err := strconv.Atoi(strings.TrimSuffix(name, ".png"))
	if err != nil || !strings.HasSuffix(name, ".png") {
		http.NotFound(w, r)
		return
	}
	h.writeSiteIcon(w, r, size, func() { http.NotFound(w, r) })
}

// favicon serves the community's icon at /favicon.ico (a PNG: browsers take
// it), and the default file while none is set.
func (h handlerCtx) favicon(w http.ResponseWriter, r *http.Request) {
	h.writeSiteIcon(w, r, 32, func() { h.s.spa.ServeHTTP(w, r) })
}

// appleTouchIcon serves the community's home-screen icon (180, on white) at
// the addresses Apple devices ask for without a link, and the default house
// icon of the web app while none is set.
func (h handlerCtx) appleTouchIcon(w http.ResponseWriter, r *http.Request) {
	h.writeSiteIcon(w, r, 180, func() {
		def := r.Clone(r.Context())
		def.URL.Path = "/apple-touch-icon.png"
		h.s.spa.ServeHTTP(w, def)
	})
}

func (h handlerCtx) writeSiteIcon(w http.ResponseWriter, r *http.Request, size int, none func()) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	data, version, err := h.api.Catalog.SiteIconPNG(r.Context(), size)
	if errors.Is(err, domain.ErrNotFound) {
		none()
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if v := r.URL.Query().Get("v"); v != "" && v == version {
		// The address changes with the icon.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	w.Header().Set("ETag", `"`+version+"-"+strconv.Itoa(size)+`"`)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

// uploadSiteIcon makes the uploaded picture the community's icon and answers with the site settings.
func (h handlerCtx) uploadSiteIcon(w http.ResponseWriter, r *http.Request) {
	data, ok := h.readUpload(w, r, "file")
	if !ok {
		return
	}
	if _, err := h.api.Catalog.SetSiteIcon(r.Context(), data, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.adminSite(w, r)
}

// resetSiteIcon goes back to the default icon and answers with the site settings.
func (h handlerCtx) resetSiteIcon(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Catalog.ResetSiteIcon(r.Context(), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.adminSite(w, r)
}

// iconLinks are the web app's own icon links, replaced while the community has its own icon.
var iconLinks = regexp.MustCompile(`<link\s+rel="(?:icon|apple-touch-icon)"[^>]*>\s*`)

// withIcon points index.html's icon links at the community's icon of this version.
func withIcon(index []byte, version string) []byte {
	icon := domain.SiteIcon{AssetID: 1, Version: version}
	tags := `<link rel="icon" href="` + siteIconURL(icon, 32) + `" type="image/png" sizes="32x32" />` +
		`<link rel="icon" href="` + siteIconURL(icon, 192) + `" type="image/png" sizes="192x192" />` +
		`<link rel="apple-touch-icon" href="` + siteIconURL(icon, 180) + `" />`
	out := iconLinks.ReplaceAllLiteralString(string(index), "")
	if i := strings.Index(out, "</head>"); i >= 0 {
		return []byte(out[:i] + tags + out[i:])
	}
	return []byte(tags + out)
}
