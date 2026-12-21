package httpapi

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The one file store (#499): uploads into a files field of a module's form (in the panel and the cabinet with the
// session, in the bot's Mini App with its launch data) and the signed links that open a file.
func registerFiles(h handlerCtx) {
	m := h.s.API()
	m.HandleFunc("GET /api/v1/files/{id}", h.signedFile)
	if h.api.Runtime == nil {
		return
	}
	m.Handle("POST /api/v1/me/forms/{module}/{form}/files", RequireUser(http.HandlerFunc(h.uploadFormFile)))
	m.HandleFunc("POST /api/v1/miniapp/forms/{key}/files", h.miniAppFormFile)
	m.HandleFunc("POST /api/v1/miniapp/pages/{key}/files", h.miniAppPageFile)
}

// signedFile serves a file through the link the core signed for one viewer; the view goes to the audit log.
func (h handlerCtx) signedFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || h.api.Runtime == nil || h.api.Runtime.Files == nil {
		WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	q := r.URL.Query()
	f, body, err := h.api.Runtime.Files.OpenSigned(r.Context(), id, q.Get("v"), q.Get("exp"), q.Get("sig"))
	if err != nil {
		h.fail(w, err)
		return
	}
	defer func() { _ = body.Close() }()
	disposition := "inline"
	if q.Get("download") != "" {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", f.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.FileName}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}

// uploadFormFile stores a photo or PDF for a files field of a module's form the signed-in person may open.
func (h handlerCtx) uploadFormFile(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	h.formUpload(w, r, r.PathValue("module"), r.PathValue("form"), u.ID)
}

func (h handlerCtx) formUpload(w http.ResponseWriter, r *http.Request, module, form string, userID int64) {
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	ref, err := h.api.Runtime.UploadFormFile(r.Context(), module, form, r.FormValue("field"), userID,
		domain.UploadFile{Name: name, Data: data})
	if err != nil {
		h.pageError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, ref)
}

// miniAppUser reads a Mini App upload's launch data and key; false when it was answered.
func (h handlerCtx) miniAppUpload(w http.ResponseWriter, r *http.Request) (domain.MessengerAccount, int64, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxDocumentSize+64<<10)
	id, err := strconv.ParseInt(r.PathValue("key"), 10, 64)
	if err != nil || h.api.ModuleBot == nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return domain.MessengerAccount{}, 0, false
	}
	// The launch data comes as a form value before the file; reading it parses the form (the file stays for later).
	acct, err := h.miniAppAccount(r.FormValue("initData"))
	if err != nil {
		WriteError(w, http.StatusUnauthorized, "miniapp_invalid")
		return domain.MessengerAccount{}, 0, false
	}
	return acct, id, true
}

// miniAppFormFile uploads a file for a form opened in the bot as a Mini App (a form key).
func (h handlerCtx) miniAppFormFile(w http.ResponseWriter, r *http.Request) {
	acct, id, ok := h.miniAppUpload(w, r)
	if !ok {
		return
	}
	u, k, err := h.api.ModuleBot.FormKey(r.Context(), acct.Type, acct.ExternalID, id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return
	}
	h.formUpload(w, r, k.Module, k.Name, u.ID)
}

// miniAppPageFile uploads a file for a form of the module whose page is open in the bot's Mini App (a page key).
func (h handlerCtx) miniAppPageFile(w http.ResponseWriter, r *http.Request) {
	acct, id, ok := h.miniAppUpload(w, r)
	if !ok {
		return
	}
	u, k, err := h.api.ModuleBot.PageAppKey(r.Context(), acct.Type, acct.ExternalID, id)
	if err != nil {
		WriteError(w, http.StatusNotFound, "page_unavailable")
		return
	}
	h.formUpload(w, r, k.Module, r.FormValue("form"), u.ID)
}
