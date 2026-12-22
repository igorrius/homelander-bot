package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Module pages (docs/superpowers/specs/2026-12-14-module-pages-design.md): the pages and forms of modules a model
// builds, for the admin panel and the cabinet, and for forms opened from the bot as a Telegram Mini App. The core checks
// the person's module permission on every request, whatever the menu showed.
func registerModulePages(h handlerCtx) {
	if h.api.Runtime == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/pages", RequireUser(http.HandlerFunc(h.myPages)))
	m.Handle("GET /api/v1/me/pages/{module}/{page}", RequireUser(http.HandlerFunc(h.openPage)))
	m.Handle("POST /api/v1/me/pages/{module}/{page}/call", RequireUser(http.HandlerFunc(h.callPage)))
	m.Handle("POST /api/v1/me/forms/{module}/{form}/open", RequireUser(http.HandlerFunc(h.openForm)))
	m.Handle("POST /api/v1/me/forms/{module}/{form}", RequireUser(http.HandlerFunc(h.submitForm)))
	m.HandleFunc("POST /api/v1/miniapp/forms/{key}", h.miniAppForm)
	m.HandleFunc("POST /api/v1/miniapp/pages/{key}", h.miniAppPage)
}

var pageLangRe = regexp.MustCompile(`^[a-z]{2}$`)

// pageLocale is the language the module is asked to answer in: the page's own, or the person's.
func pageLocale(lang string, u domain.User) string {
	if pageLangRe.MatchString(lang) {
		return lang
	}
	return u.Locale
}

// pageSurface is where a page is opened: cabinet, card, or a place in the admin panel (staff only).
func pageSurface(s string, u domain.User) (string, bool) {
	switch s {
	case domain.PageSurfaceCabinet, domain.PageSurfaceCard:
		return s, true
	case domain.PageSurfaceAdmin, domain.PageSurfaceOverview, domain.PageSurfacePremise, domain.PageSurfaceOwner, domain.PageSurfacePerson:
		return s, u.HasRole()
	}
	return "", false
}

// pageError writes why a page, a call or a form was refused.
func (h handlerCtx) pageError(w http.ResponseWriter, err error) {
	var failed *domain.PageFailedError
	switch {
	case errors.Is(err, domain.ErrActionForbidden):
		WriteError(w, http.StatusForbidden, "page_forbidden")
	case errors.Is(err, domain.ErrActionUnavailable):
		WriteError(w, http.StatusNotFound, "page_unavailable")
	case errors.Is(err, domain.ErrPageLimited):
		WriteError(w, http.StatusTooManyRequests, "page_limited")
	case errors.As(err, &failed):
		WriteError(w, http.StatusBadGateway, "page_"+failed.Code)
	default:
		h.fail(w, err)
	}
}

// myPages lists the pages the signed-in person may open, for the panel's and the cabinet's menus.
func (h handlerCtx) myPages(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	views, err := h.api.Runtime.PagesFor(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, views)
}

// openPage runs a page for the signed-in person: its title and blocks.
func (h handlerCtx) openPage(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	q := r.URL.Query()
	surface, ok := pageSurface(q.Get("surface"), u)
	if !ok {
		WriteError(w, http.StatusForbidden, "page_forbidden")
		return
	}
	rec, _ := strconv.ParseInt(q.Get("record"), 10, 64)
	c, err := h.api.Runtime.OpenPage(domain.WithPageRecord(r.Context(), rec), r.PathValue("module"), r.PathValue("page"), q.Get("arg"), u.ID, surface,
		pageLocale(q.Get("lang"), u))
	if err != nil {
		h.pageError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

type pageCallIn struct {
	Call    string `json:"call"`
	Arg     string `json:"arg"`
	Surface string `json:"surface"`
	Lang    string `json:"lang"`
	// Record is the record whose card the page is drawn on (record surfaces).
	Record int64 `json:"record"`
}

// callPage runs a call button of a page.
func (h handlerCtx) callPage(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in pageCallIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	surface, ok := pageSurface(in.Surface, u)
	if !ok {
		WriteError(w, http.StatusForbidden, "page_forbidden")
		return
	}
	rep, err := h.api.Runtime.CallPage(domain.WithPageRecord(r.Context(), in.Record), r.PathValue("module"), r.PathValue("page"), in.Call, in.Arg, u.ID, surface,
		pageLocale(in.Lang, u))
	if err != nil {
		h.pageError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, rep)
}

type formIn struct {
	Values  json.RawMessage `json:"values"`
	Arg     string          `json:"arg"`
	Surface string          `json:"surface"`
	Lang    string          `json:"lang"`
	Record  int64           `json:"record"`
}

// openForm returns a form's fields, the choices of its person fields, and the values a button prefilled (checked).
func (h handlerCtx) openForm(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in formIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	view, values, err := h.api.Runtime.FormFor(r.Context(), r.PathValue("module"), r.PathValue("form"), u.ID, in.Values)
	if err != nil {
		h.pageError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"form": view, "values": values})
}

// submitForm sends a form: invalid values come back as the reply's errors (reason codes, by field).
func (h handlerCtx) submitForm(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in formIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	surface, ok := pageSurface(in.Surface, u)
	if !ok {
		WriteError(w, http.StatusForbidden, "page_forbidden")
		return
	}
	rep, err := h.api.Runtime.SubmitForm(domain.WithPageRecord(r.Context(), in.Record), r.PathValue("module"), r.PathValue("form"), in.Arg, in.Values, u.ID,
		surface, pageLocale(in.Lang, u))
	if err != nil {
		h.pageError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, rep)
}

// miniAppForm opens or submits a form shown under a page in the bot, as a Telegram Mini App: the launch data proves
// the Telegram account, which must be the person the key was shown to. After a submit the bot sends the page the form
// returns to, with its answer.
func (h handlerCtx) miniAppForm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		InitData string          `json:"initData"`
		Op       string          `json:"op"`
		Values   json.RawMessage `json:"values"`
		Lang     string          `json:"lang"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("key"), 10, 64)
	if err != nil || h.api.ModuleBot == nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return
	}
	acct, err := h.miniAppAccount(in.InitData)
	if err != nil {
		WriteError(w, http.StatusUnauthorized, "miniapp_invalid")
		return
	}
	u, k, err := h.api.ModuleBot.FormKey(r.Context(), acct.Type, acct.ExternalID, id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return
	}
	switch in.Op {
	case "open":
		view, values, err := h.api.Runtime.FormFor(r.Context(), k.Module, k.Name, u.ID, k.Values)
		if err != nil {
			h.pageError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"form": view, "values": values})
	case "submit":
		rep, err := h.api.Runtime.SubmitForm(r.Context(), k.Module, k.Name, k.Arg, in.Values, u.ID, domain.PageSurfaceBot,
			pageLocale(in.Lang, u))
		if err != nil {
			h.pageError(w, err)
			return
		}
		if len(rep.Errors) == 0 && rep.Error == "" {
			if err := h.api.ModuleBot.AfterForm(r.Context(), acct.Type, acct.ExternalID, u, k, rep); err != nil {
				h.s.deps.Log.Warn("the page after a form was not sent", "module", k.Module, "err", err)
			}
		}
		WriteJSON(w, http.StatusOK, rep)
	default:
		WriteError(w, http.StatusBadRequest, "invalid_op")
	}
}

// miniAppPage shows a page of the bot in full, as a Telegram Mini App (/tg/page/<key>): the launch data proves the
// Telegram account, which must be the person the key was shown to. The key names the module; within it the Mini App
// opens pages (op open), presses call buttons (op call) and fills forms (ops form_open, form_submit), each checked
// again like in the bot.
func (h handlerCtx) miniAppPage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		InitData string          `json:"initData"`
		Op       string          `json:"op"`
		Page     string          `json:"page"`
		Arg      *string         `json:"arg"`
		Call     string          `json:"call"`
		Form     string          `json:"form"`
		Values   json.RawMessage `json:"values"`
		Lang     string          `json:"lang"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("key"), 10, 64)
	if err != nil || h.api.ModuleBot == nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return
	}
	acct, err := h.miniAppAccount(in.InitData)
	if err != nil {
		WriteError(w, http.StatusUnauthorized, "miniapp_invalid")
		return
	}
	u, k, err := h.api.ModuleBot.PageAppKey(r.Context(), acct.Type, acct.ExternalID, id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return
	}
	page, arg := in.Page, ""
	if page == "" {
		page, arg = k.Page, k.Arg
	}
	if in.Arg != nil {
		arg = *in.Arg
	}
	lang := pageLocale(in.Lang, u)
	switch in.Op {
	case "open":
		c, err := h.api.Runtime.OpenPage(r.Context(), k.Module, page, arg, u.ID, domain.PageSurfaceBot, lang)
		if err != nil {
			h.pageError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"module": k.Module, "page": page, "arg": arg, "content": c})
	case "call":
		rep, err := h.api.Runtime.CallPage(r.Context(), k.Module, page, in.Call, arg, u.ID, domain.PageSurfaceBot, lang)
		if err != nil {
			h.pageError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, rep)
	case "form_open":
		view, values, err := h.api.Runtime.FormFor(r.Context(), k.Module, in.Form, u.ID, in.Values)
		if err != nil {
			h.pageError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"form": view, "values": values})
	case "form_submit":
		rep, err := h.api.Runtime.SubmitForm(r.Context(), k.Module, in.Form, arg, in.Values, u.ID, domain.PageSurfaceBot, lang)
		if err != nil {
			h.pageError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, rep)
	default:
		WriteError(w, http.StatusBadRequest, "invalid_op")
	}
}
