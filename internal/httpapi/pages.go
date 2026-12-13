package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// pageCSP replaces the global policy on page files: the page runs sandboxed
// (an opaque origin, so no cookies or session API), loads only its own files
// and our public data, and only our own pages may frame it.
const pageCSP = "sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox allow-top-navigation-by-user-activation; " +
	"default-src 'self' data: blob:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'self'"

//go:embed frame_nav.js
var frameNavJS string

//go:embed frame_bridge.js
var frameBridgeJS string

// frameBridgeTag goes into the ETag of HTML pages, so a page served with an
// older bridge is not kept by a cache.
var frameBridgeTag = func() string {
	sum := sha256.Sum256([]byte(frameBridgeJS))
	return hex.EncodeToString(sum[:4])
}()

// lastBodyClose finds the last "</body>" in any letter case. It folds only
// ASCII letters, so the offset stays valid for any encoding (bytes.ToLower
// may change the length of non-UTF-8 or some Unicode input).
func lastBodyClose(data []byte) int {
	const tag = "</body>"
	for i := len(data) - len(tag); i >= 0; i-- {
		match := true
		for k := 0; k < len(tag); k++ {
			c := data[i+k]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != tag[k] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// previewNav is the navigation script (frame_nav.js) listing the page paths of
// a version: the draft in a preview, the published one on the site.
func previewNav(pages []domain.SitePage) string {
	paths := make([]string, 0, len(pages))
	for _, p := range pages {
		paths = append(paths, p.Path)
	}
	list, _ := json.Marshal(paths) // page paths are [a-z0-9-/] only
	return strings.Replace(frameNavJS, "__PAGES__", string(list), 1)
}

// injectScripts adds the scripts before the last </body> (or at the end when
// there is none).
func injectScripts(data []byte, scripts ...string) []byte {
	script := []byte("<script>" + strings.Join(scripts, ";\n") + "</script>")
	at := lastBodyClose(data)
	if at < 0 {
		at = len(data)
	}
	out := make([]byte, 0, len(data)+len(script))
	out = append(out, data[:at]...)
	out = append(out, script...)
	return append(out, data[at:]...)
}

// publishedPageURL is where the shell frames the published page.
const publishedPageURL = "/site/index.html"

// SiteHandler serves page files: the published version at /site/{path} and a
// draft at /site/preview/{token}/{path}. Anything missing answers 404.
func SiteHandler(api API) http.Handler {
	bundles := &pageBundles{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/site/")
		var (
			f       domain.PageFile
			err     error
			preview bool
			tag     string // the published page's ETag
		)
		if tail, ok := strings.CutPrefix(rest, "preview/"); ok {
			preview = true
			token, p, found := strings.Cut(tail, "/")
			if !found || token == "" {
				http.NotFound(w, r)
				return
			}
			f, err = api.Pages.PreviewFile(r.Context(), token, indexIfEmpty(p))
			if err == nil && isHTML(f) {
				var v domain.PageVersion
				if v, err = api.Pages.PreviewVersion(r.Context(), token); err == nil {
					f.Data, _ = bundles.page(f, v, func(p string) ([]byte, error) {
						pf, err := api.Pages.PreviewFile(r.Context(), token, p)
						return pf.Data, err
					})
				}
			}
		} else {
			f, err = api.Pages.PublishedFile(r.Context(), indexIfEmpty(rest))
			tag = f.SHA256
			if err == nil && isHTML(f) {
				var (
					v  domain.PageVersion
					ok bool
				)
				if v, ok, err = api.Pages.Published(r.Context()); err == nil && !ok {
					err = domain.ErrNotFound
				}
				if err == nil {
					f.Data, tag = bundles.page(f, v, func(p string) ([]byte, error) {
						pf, err := api.Pages.PublishedFile(r.Context(), p)
						return pf.Data, err
					})
				}
			}
		}
		if errors.Is(err, domain.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", pageCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		if !isHTML(f) {
			// The page runs sandboxed with an opaque origin, so its fonts (always fetched with CORS) and
			// any other CORS request for its own files come from "null": the files are the site's public
			// ones (or a preview's, behind its token), so any origin may read them, never with credentials.
			h.Set("Access-Control-Allow-Origin", "*")
		}
		h.Set("Content-Type", f.ContentType)
		if preview {
			h.Set("Cache-Control", "private, no-store")
		} else {
			h.Set("Cache-Control", "no-cache")
			h.Set("ETag", `"`+tag+`"`)
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.Data))
	})
}

func isHTML(f domain.PageFile) bool { return strings.HasPrefix(f.ContentType, "text/html") }

func indexIfEmpty(p string) string {
	if p == "" {
		return domain.PageIndex
	}
	return p
}

// pageURL is the published page's address for the home page shell, or nil,
// the site paths of the published pages ([] when nothing is published), their
// own titles by path (see pageTitles) and the site's manifest (the zero one
// when nothing is published).
func (h handlerCtx) pageURL(ctx context.Context) (any, []string, map[string]string, domain.SiteManifest, error) {
	paths, titles := []string{}, map[string]string{}
	if h.api.Pages == nil {
		return nil, paths, titles, domain.SiteManifest{}, nil
	}
	v, ok, err := h.api.Pages.Published(ctx)
	if err != nil || !ok {
		return nil, paths, titles, domain.SiteManifest{}, err
	}
	for _, p := range domain.PagesOf(v.Files) {
		paths = append(paths, p.Path)
	}
	m, err := h.api.Pages.Manifest(ctx, v.ID)
	if err != nil {
		return nil, paths, titles, domain.SiteManifest{}, err
	}
	return publishedPageURL, paths, h.pageTitles(ctx, v), m, nil
}

// maxPageUpload caps a page zip upload.
const maxPageUpload = 25 << 20

func registerPages(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/pages"] = adminRoute{domain.PermSiteManage, h.listPages}
	routes["POST /api/v1/admin/pages"] = adminRoute{domain.PermSiteManage, h.uploadPage}
	routes["GET /api/v1/admin/pages/{id}"] = adminRoute{domain.PermSiteManage, h.getPage}
	routes["DELETE /api/v1/admin/pages/{id}"] = adminRoute{domain.PermSiteManage, h.deletePage}
	routes["POST /api/v1/admin/pages/{id}/copy"] = adminRoute{domain.PermSiteManage, h.copyPage}
	routes["POST /api/v1/admin/pages/{id}/publish"] = adminRoute{domain.PermSiteManage, h.publishPage}
	routes["POST /api/v1/admin/pages/{id}/preview"] = adminRoute{domain.PermSiteManage, h.previewPage}
	routes["POST /api/v1/admin/pages/unpublish"] = adminRoute{domain.PermSiteManage, h.unpublishPage}
}

type pageFileDTO struct {
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
}

type sitePageDTO struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func toSitePages(files []domain.PageFile) []sitePageDTO {
	out := []sitePageDTO{}
	for _, p := range domain.PagesOf(files) {
		out = append(out, sitePageDTO{p.Name, p.Path})
	}
	return out
}

type pageVersionDTO struct {
	ID          int64             `json:"id"`
	Status      domain.PageStatus `json:"status"`
	Note        string            `json:"note"`
	Files       []pageFileDTO     `json:"files"`
	Pages       []sitePageDTO     `json:"pages"`
	TotalSize   int               `json:"totalSize"`
	CreatedAt   time.Time         `json:"createdAt"`
	CreatedBy   *userRef          `json:"createdBy"`
	CreatedVia  string            `json:"createdVia"`
	PublishedAt *time.Time        `json:"publishedAt"`
	PublishedBy *userRef          `json:"publishedBy"`
}

func toPageVersion(ctx context.Context, n *namer, v domain.PageVersion) pageVersionDTO {
	d := pageVersionDTO{ID: v.ID, Status: v.Status, Note: v.Note, Files: make([]pageFileDTO, 0, len(v.Files)),
		Pages:     toSitePages(v.Files),
		TotalSize: v.TotalSize, CreatedAt: v.CreatedAt, CreatedVia: v.CreatedVia, PublishedAt: v.PublishedAt}
	for _, f := range v.Files {
		d.Files = append(d.Files, pageFileDTO{f.Path, f.ContentType, f.Size})
	}
	ref := func(id *int64) *userRef {
		if id == nil {
			return nil
		}
		return &userRef{ID: *id, Name: n.userName(ctx, *id)}
	}
	d.CreatedBy, d.PublishedBy = ref(v.CreatedBy), ref(v.PublishedBy)
	return d
}

func (h handlerCtx) writePage(w http.ResponseWriter, r *http.Request, status int, v domain.PageVersion) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, toPageVersion(r.Context(), n, v))
}

func pageID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

func (h handlerCtx) listPages(w http.ResponseWriter, r *http.Request) {
	vs, err := h.api.Pages.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]pageVersionDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, toPageVersion(r.Context(), n, v))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) getPage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Pages.Get(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePage(w, r, http.StatusOK, v)
}

// uploadPage stores a zip from the multipart field "zip" as a new draft.
func (h handlerCtx) uploadPage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPageUpload)
	// Parts past 8 MiB spill to temporary files; the body cap bounds them.
	if err := r.ParseMultipartForm(8 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			h.fail(w, zipErr("zip", "too_large"))
			return
		}
		h.fail(w, errBadRequest)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, hdr, err := r.FormFile("zip")
	if err != nil {
		h.fail(w, zipErr("zip", "required"))
		return
	}
	defer func() { _ = f.Close() }()
	files, err := readZip(f, hdr.Size)
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Pages.CreateDraft(r.Context(), files, r.FormValue("note"), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePage(w, r, http.StatusCreated, v)
}

func (h handlerCtx) copyPage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Pages.CopyToDraft(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writePage(w, r, http.StatusCreated, v)
}

func (h handlerCtx) publishPage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err == nil {
		err = h.api.Pages.Publish(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) unpublishPage(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Pages.Unpublish(r.Context(), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) deletePage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err == nil {
		err = h.api.Pages.Delete(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// previewPage mints a 30-minute link to a version for the admin's preview.
func (h handlerCtx) previewPage(w http.ResponseWriter, r *http.Request) {
	id, err := pageID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Pages.Get(r.Context(), id); err != nil {
		h.fail(w, err)
		return
	}
	layout, err := h.api.Pages.Layout(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"url": "/site/preview/" + h.api.Pages.PreviewToken(id) + "/" + domain.PageIndex,
		"layout": layout})
}
