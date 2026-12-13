package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// Public reads of simple pages per IP and minute.
const (
	simplePageLimit  = 120
	simplePageWindow = time.Minute
	maxRenderBody    = 102400
)

func registerSimplePagesAdmin(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/simple-pages"] = adminRoute{domain.PermPagesManage, h.listSimplePages}
	routes["POST /api/v1/admin/simple-pages"] = adminRoute{domain.PermPagesManage, h.createSimplePage}
	routes["GET /api/v1/admin/simple-pages/settings"] = adminRoute{domain.PermPagesManage, h.pagesSettings}
	routes["PUT /api/v1/admin/simple-pages/settings"] = adminRoute{domain.PermPagesManage, h.savePagesSettings}
	routes["POST /api/v1/admin/simple-pages/render"] = adminRoute{domain.PermPagesManage, h.renderMarkdown}
	routes["GET /api/v1/admin/simple-pages/{id}"] = adminRoute{domain.PermPagesManage, h.getSimplePage}
	routes["PATCH /api/v1/admin/simple-pages/{id}"] = adminRoute{domain.PermPagesManage, h.patchSimplePage}
	routes["DELETE /api/v1/admin/simple-pages/{id}"] = adminRoute{domain.PermPagesManage, h.deleteSimplePage}
	routes["POST /api/v1/admin/simple-pages/{id}/drafts"] = adminRoute{domain.PermPagesManage, h.createSimpleDraft}
	routes["POST /api/v1/admin/simple-pages/{id}/unpublish"] = adminRoute{domain.PermPagesManage, h.unpublishSimplePage}
	routes["POST /api/v1/admin/simple-pages/{id}/send"] = adminRoute{domain.PermPagesManage, h.sendSimplePage}
	routes["GET /api/v1/admin/simple-pages/{id}/send/history"] = adminRoute{domain.PermPagesManage, h.simplePageSends}
	routes["GET /api/v1/admin/simple-pages/versions/{vid}"] = adminRoute{domain.PermPagesManage, h.getSimpleVersion}
	routes["PATCH /api/v1/admin/simple-pages/versions/{vid}"] = adminRoute{domain.PermPagesManage, h.patchSimpleVersion}
	routes["DELETE /api/v1/admin/simple-pages/versions/{vid}"] = adminRoute{domain.PermPagesManage, h.deleteSimpleVersion}
	routes["POST /api/v1/admin/simple-pages/versions/{vid}/publish"] = adminRoute{domain.PermPagesManage, h.publishSimpleVersion}
}

// registerSimplePagesPublic adds the reader's routes: a page for anyone (the
// session, when there is one, decides what may be read) and the cabinet's list.
func registerSimplePagesPublic(h handlerCtx) {
	m := h.s.API()
	m.HandleFunc("GET /api/v1/p/{slug}", h.readSimplePage)
	m.Handle("GET /api/v1/simple-pages/visible", RequireUser(http.HandlerFunc(h.visibleSimplePages)))
}

type simplePageDTO struct {
	ID         int64     `json:"id"`
	Slug       string    `json:"slug"`
	Visibility string    `json:"visibility"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func toSimplePage(p domain.SimplePage) simplePageDTO {
	return simplePageDTO{ID: p.ID, Slug: p.Slug, Visibility: string(p.Visibility), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

type liveDTO struct {
	Edition     int        `json:"edition"`
	PublishedAt *time.Time `json:"publishedAt"`
}

type simpleVersionDTO struct {
	ID          int64                `json:"id"`
	PageID      int64                `json:"pageId"`
	Status      string               `json:"status"`
	Edition     *int                 `json:"edition"`
	Note        string               `json:"note"`
	Title       domain.LocalizedText `json:"title"`
	CreatedBy   *userRef             `json:"createdBy"`
	CreatedVia  string               `json:"createdVia"`
	UpdatedBy   *userRef             `json:"updatedBy"`
	PublishedBy *userRef             `json:"publishedBy"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	PublishedAt *time.Time           `json:"publishedAt"`
}

type renderDTO struct {
	HTML     string           `json:"html"`
	Outline  []pagemd.Anchor  `json:"outline"`
	Warnings []pagemd.Warning `json:"warnings"`
}

func toRender(r pagemd.Result) renderDTO { return renderDTO{r.HTML, r.Outline, r.Warnings} }

// simpleVersionFullDTO is a version with its Markdown and rendering per locale.
type simpleVersionFullDTO struct {
	simpleVersionDTO
	Body   domain.LocalizedText `json:"body"`
	Render map[string]renderDTO `json:"render"`
}

func (h handlerCtx) userRef(ctx context.Context, n *namer, id *int64) *userRef {
	if id == nil {
		return nil
	}
	return &userRef{ID: *id, Name: n.userName(ctx, *id)}
}

func (h handlerCtx) toSimpleVersion(ctx context.Context, n *namer, v domain.SimplePageVersion) simpleVersionDTO {
	return simpleVersionDTO{ID: v.ID, PageID: v.PageID, Status: string(v.Status), Edition: v.Edition, Note: v.Note, Title: v.Title,
		CreatedBy: h.userRef(ctx, n, v.CreatedBy), CreatedVia: v.CreatedVia, UpdatedBy: h.userRef(ctx, n, v.UpdatedBy),
		PublishedBy: h.userRef(ctx, n, v.PublishedBy), CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt, PublishedAt: v.PublishedAt}
}

func (h handlerCtx) writeFullVersion(w http.ResponseWriter, r *http.Request, status int, v domain.SimplePageVersion) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := simpleVersionFullDTO{simpleVersionDTO: h.toSimpleVersion(r.Context(), n, v), Body: v.Body, Render: map[string]renderDTO{}}
	for loc, md := range v.Body {
		out.Render[loc] = toRender(pagemd.Render(md))
	}
	WriteJSON(w, status, out)
}

func (h handlerCtx) listSimplePages(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.SimplePages.Pages(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		simplePageDTO
		Title  string   `json:"title"`
		Live   *liveDTO `json:"live"`
		Drafts int      `json:"drafts"`
	}
	out := make([]item, 0, len(list))
	for _, s := range list {
		it := item{simplePageDTO: toSimplePage(s.Page), Title: s.Title, Drafts: s.Drafts}
		if s.Live != nil {
			it.Live = &liveDTO{Edition: *s.Live.Edition, PublishedAt: s.Live.PublishedAt}
		}
		out = append(out, it)
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) createSimplePage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug       string               `json:"slug"`
		Visibility string               `json:"visibility"`
		Title      domain.LocalizedText `json:"title"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, d, err := h.api.SimplePages.CreatePage(r.Context(), domain.NewPageInput{Slug: in.Slug, Visibility: domain.Visibility(in.Visibility), Title: in.Title}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"page": toSimplePage(p), "draftId": d.ID})
}

func (h handlerCtx) getSimplePage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	p, vs, err := h.api.SimplePages.Page(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]simpleVersionDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, h.toSimpleVersion(r.Context(), n, v))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"page": toSimplePage(p), "versions": out})
}

func (h handlerCtx) patchSimplePage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Slug       *string `json:"slug"`
		Visibility *string `json:"visibility"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	var vis *domain.Visibility
	if in.Visibility != nil {
		v := domain.Visibility(*in.Visibility)
		vis = &v
	}
	p, err := h.api.SimplePages.UpdatePage(r.Context(), id, in.Slug, vis, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toSimplePage(p))
}

func (h handlerCtx) deleteSimplePage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.SimplePages.DeletePage(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) createSimpleDraft(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		FromEdition *int `json:"fromEdition"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.SimplePages.CreateDraft(r.Context(), id, in.FromEdition, domain.DraftInput{}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeFullVersion(w, r, http.StatusCreated, v)
}

func (h handlerCtx) unpublishSimplePage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.SimplePages.Unpublish(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) getSimpleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "vid")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.SimplePages.Version(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeFullVersion(w, r, http.StatusOK, v)
}

func (h handlerCtx) patchSimpleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "vid")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Title     *domain.LocalizedText `json:"title"`
		Body      *domain.LocalizedText `json:"body"`
		Note      *string               `json:"note"`
		UpdatedAt *time.Time            `json:"updatedAt"`
	}
	// Two locales of 100 KB each, plus JSON escaping.
	if err := decodeLimit(r, &in, 1<<20); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.SimplePages.UpdateDraft(r.Context(), id, domain.DraftInput{Title: in.Title, Body: in.Body, Note: in.Note, UpdatedAt: in.UpdatedAt}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeFullVersion(w, r, http.StatusOK, v)
}

func (h handlerCtx) deleteSimpleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "vid")
	if err == nil {
		err = h.api.SimplePages.DeleteDraft(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) publishSimpleVersion(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "vid")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.SimplePages.Publish(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeFullVersion(w, r, http.StatusOK, v)
}

func (h handlerCtx) renderMarkdown(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Modules.Require(r.Context(), domain.PagesCode); err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Markdown string `json:"markdown"`
	}
	if err := decodeLimit(r, &in, 1<<20); err != nil {
		h.fail(w, err)
		return
	}
	if len(in.Markdown) > maxRenderBody {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"markdown": "too_long"}})
		return
	}
	WriteJSON(w, http.StatusOK, toRender(pagemd.Render(in.Markdown)))
}

func (h handlerCtx) pagesSettings(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Modules.Require(r.Context(), domain.PagesCode); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.SimplePages.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

func (h handlerCtx) savePagesSettings(w http.ResponseWriter, r *http.Request) {
	var in domain.PagesSettings
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.SimplePages.SaveSettings(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// readSimplePage serves a page to a reader: ?v=<edition> for an older one,
// ?lang=<locale> for a language.
func (h handlerCtx) readSimplePage(w http.ResponseWriter, r *http.Request) {
	if h.api.Limits != nil && !h.api.Limits.Allow("p:"+ClientIP(r, h.api.Cfg.TrustProxy), simplePageLimit, simplePageWindow) {
		h.fail(w, domain.ErrRateLimited)
		return
	}
	if r.PathValue("slug") == "privacy" && h.api.Privacy != nil {
		h.readPolicy(w, r)
		return
	}
	var edition *int
	if raw := r.URL.Query().Get("v"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			h.fail(w, domain.ErrNotFound)
			return
		}
		edition = &n
	}
	var v domain.Viewer
	if u, ok := CurrentUser(r); ok {
		v.User = &u
	}
	res, err := h.api.SimplePages.Read(r.Context(), r.PathValue("slug"), edition, r.URL.Query().Get("lang"), v)
	if err != nil {
		h.fail(w, err)
		return
	}
	cache := "private, no-store"
	if res.Page.Visibility == domain.VisPublic {
		cache = "public, max-age=30"
	}
	var current *liveDTO
	if res.CurrentEdition > 0 {
		current = &liveDTO{Edition: res.CurrentEdition, PublishedAt: res.CurrentPublishedAt}
	}
	writeJSONCached(w, cache, map[string]any{
		"slug": res.Page.Slug, "title": res.Title, "edition": *res.Version.Edition, "publishedAt": res.Version.PublishedAt,
		"current": current, "withdrawn": res.Withdrawn, "lang": res.Lang, "fallback": res.Fallback,
		"visibility": string(res.Page.Visibility), "html": res.Render.HTML, "outline": res.Render.Outline,
	})
}

func (h handlerCtx) visibleSimplePages(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	list, err := h.api.SimplePages.Visible(r.Context(), domain.Viewer{User: &u})
	if err != nil {
		h.fail(w, err)
		return
	}
	type link struct {
		Slug  string `json:"slug"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	out := make([]link, 0, len(list))
	for _, l := range list {
		out = append(out, link{l.Slug, l.Title, "/p/" + l.Slug})
	}
	WriteJSON(w, http.StatusOK, out)
}

// SimplePageMeta is the link-preview title and description of a public page
// at /p/<slug> for the web app's index.html (see Server.SetSPAMeta).
func SimplePageMeta(svc *domain.SimplePageService, locale func(context.Context) string) SPAMeta {
	return func(ctx context.Context, slug string) (string, string, bool) {
		res, err := svc.Read(ctx, slug, nil, locale(ctx), domain.Viewer{})
		if err != nil || res.Page.Visibility != domain.VisPublic {
			return "", "", false
		}
		body, _, _ := svc.PickLocale(ctx, res.Version.Body, res.Lang, res.Version.PublishLocale)
		return res.Title, pagemd.PlainText(body, 160), true
	}
}

// writeJSONCached is WriteJSON (200) with its own Cache-Control.
func writeJSONCached(w http.ResponseWriter, cache string, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", cache)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

func (h handlerCtx) sendSimplePage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		LabelIDs []int64 `json:"labelIds"`
		Text     string  `json:"text"`
		Pin      bool    `json:"pin"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	ids, err := h.api.SimplePages.Send(r.Context(), id, in.LabelIDs, in.Text, in.Pin, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"destinations": len(ids)})
}

func (h handlerCtx) simplePageSends(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	sends, err := h.api.SimplePages.Sends(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	type sendDTO struct {
		At         time.Time     `json:"at"`
		Pin        bool          `json:"pin"`
		Deliveries []deliveryDTO `json:"deliveries"`
	}
	out := make([]sendDTO, 0, len(sends))
	for _, s := range sends {
		out = append(out, sendDTO{At: s.At, Pin: len(s.Items) > 0 && s.Items[0].Msg.Pin, Deliveries: h.deliveryRows(r.Context(), n, s.Items)})
	}
	WriteJSON(w, http.StatusOK, out)
}
