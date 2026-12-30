package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	// DocumentUploadsPath starts the one-time links an agent sends a file to: the link's token is the only key, so no
	// cookie is read and no CSRF header asked for.
	DocumentUploadsPath = "/api/v1/document-uploads/"

	// Reads of documents per IP and minute.
	documentLimit  = 120
	documentWindow = time.Minute
	// documentTransfer is how long a file of 25 MB may take on a slow phone connection.
	documentTransfer = 10 * time.Minute
)

// registerDocumentsPublic adds what readers use: the list, a document by its permanent link, and everyone's files.
func registerDocumentsPublic(h handlerCtx) {
	if h.api.Documents == nil {
		return
	}
	m := h.s.API()
	m.HandleFunc("GET /api/v1/documents", h.documentShelf)
	m.HandleFunc("GET /api/v1/documents/{code}", h.openDocument)
	m.HandleFunc("GET /api/v1/documents/{code}/file", func(w http.ResponseWriter, r *http.Request) {
		if d, e, ok := h.publicDocument(r, r.PathValue("code")); ok && h.allowDocument(w, r) {
			h.servePublicDocument(w, r, d, e)
		} else if !ok {
			WriteError(w, http.StatusNotFound, "not_found")
		}
	})
	m.HandleFunc("PUT "+DocumentUploadsPath+"{token}/{name}", h.uploadByLink)
	m.HandleFunc("POST "+DocumentUploadsPath+"{token}/{name}", h.uploadByLink)
	h.s.MountPrefix(domain.DocumentsPath, http.HandlerFunc(h.documentLink))
}

func registerDocumentsAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Documents == nil {
		return
	}
	const base = "/api/v1/admin/documents"
	add := func(pattern string, fn http.HandlerFunc) {
		routes[pattern] = adminRoute{domain.PermDocumentsManage, fn}
	}
	add("GET "+base, h.adminDocuments)
	add("POST "+base, h.saveLibraryDoc)
	add("POST "+base+"/files", h.uploadLibraryFile)
	add("PUT "+base+"/sections", h.saveDocumentSections)
	add("PATCH "+base+"/{id}", h.saveLibraryDoc)
	add("DELETE "+base+"/{id}", h.deleteLibraryDoc)
	add("DELETE "+base+"/{id}/editions/{edition}", h.deleteDocumentEdition)
}

func (h handlerCtx) viewer(r *http.Request) domain.Viewer {
	if u, ok := CurrentUser(r); ok {
		return domain.Viewer{User: &u}
	}
	return domain.Viewer{}
}

func (h handlerCtx) allowDocument(w http.ResponseWriter, r *http.Request) bool {
	if h.api.Limits != nil && !h.api.Limits.Allow("documents:"+ClientIP(r, h.api.Cfg.TrustProxy), documentLimit, documentWindow) {
		h.fail(w, domain.ErrRateLimited)
		return false
	}
	return true
}

type libraryDocDTO struct {
	Link        string `json:"link"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Date        string `json:"date"`
	Kind        string `json:"kind"`
	Size        int64  `json:"size,omitempty"`
	Visibility  string `json:"visibility"`
}

func (h handlerCtx) toLibraryDoc(d domain.CommunityDocument, e domain.DocumentEdition) libraryDocDTO {
	out := libraryDocDTO{Link: domain.DocumentsPath + d.Code, Title: d.Title, Description: d.Description, Date: d.Date, Kind: e.Kind(),
		Visibility: string(d.Visibility)}
	if e.File != nil {
		out.Size = e.File.Size
	}
	return out
}

// documentShelf lists what this reader may open, by section.
func (h handlerCtx) documentShelf(w http.ResponseWriter, r *http.Request) {
	if !h.allowDocument(w, r) {
		return
	}
	shelf, err := h.api.Documents.Shelf(r.Context(), h.viewer(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	type group struct {
		Section   string          `json:"section"`
		Documents []libraryDocDTO `json:"documents"`
	}
	groups := make([]group, 0, len(shelf.Groups))
	for _, g := range shelf.Groups {
		x := group{Section: g.Section.Name, Documents: make([]libraryDocDTO, 0, len(g.Documents))}
		for _, d := range g.Documents {
			e, _ := d.Current()
			x.Documents = append(x.Documents, h.toLibraryDoc(d, e))
		}
		groups = append(groups, x)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"groups": groups, "signIn": shelf.SignIn})
}

// openDocument says what a permanent link opens for this reader: "open" is the file's address (signed for the reader
// unless the document is for everyone) or the other site's.
func (h handlerCtx) openDocument(w http.ResponseWriter, r *http.Request) {
	if !h.allowDocument(w, r) {
		return
	}
	d, e, err := h.api.Documents.Open(r.Context(), r.PathValue("code"), h.viewer(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	open := e.URL
	if e.File != nil {
		open = "/api/v1/documents/" + d.Code + "/file"
		if d.Visibility != domain.VisPublic {
			u, _ := CurrentUser(r)
			open = h.api.Documents.Files.FileURL(e.File.ID, u.ID)
		}
	}
	WriteJSON(w, http.StatusOK, struct {
		libraryDocDTO
		Open string `json:"open"`
	}{h.toLibraryDoc(d, e), open})
}

func (h handlerCtx) publicDocument(r *http.Request, code string) (domain.CommunityDocument, domain.DocumentEdition, bool) {
	d, e, err := h.api.Documents.Open(r.Context(), code, domain.Viewer{})
	return d, e, err == nil
}

// documentLink answers a permanent link (/documents/<code>). Everyone's document opens at once; for any other the web
// app takes over: only a request it makes itself carries the session when the link was opened from another site or a
// messenger (the cookie is SameSite=Strict).
func (h handlerCtx) documentLink(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if d, e, ok := h.publicDocument(r, strings.TrimPrefix(r.URL.Path, domain.DocumentsPath)); ok {
			if h.allowDocument(w, r) {
				h.servePublicDocument(w, r, d, e)
			}
			return
		}
	}
	w.Header().Set("X-Robots-Tag", "noindex")
	h.s.spa.ServeHTTP(w, r)
}

func (h handlerCtx) servePublicDocument(w http.ResponseWriter, r *http.Request, d domain.CommunityDocument, e domain.DocumentEdition) {
	hd := w.Header()
	hd.Set("X-Robots-Tag", "noindex")
	// Asked again on every opening, so a document that is no longer for everyone closes at once.
	hd.Set("Cache-Control", "no-cache")
	if e.File == nil {
		http.Redirect(w, r, e.URL, http.StatusFound) //nolint:gosec // G710: an admin chose the address; it is checked to be http(s)
		return
	}
	etag := `"` + e.File.SHA256 + `"`
	hd.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	f, body, err := h.api.Documents.Bytes(r.Context(), e)
	if err != nil {
		hd.Del("ETag")
		h.fail(w, err)
		return
	}
	defer func() { _ = body.Close() }()
	f.FileName = documentFileName(d.Title, f)
	writeStoredFile(w, r, f, body, false)
}

// documentFileName names a downloaded file by the document's title: scans are often called "scan0001.pdf".
func documentFileName(title string, f domain.StoredFile) string {
	name := strings.Map(func(c rune) rune {
		if c < ' ' || strings.ContainsRune(`/\:*?"<>|`, c) {
			return '-'
		}
		return c
	}, title)
	return strings.Trim(name, " .") + "." + f.Ext()
}

// writeStoredFile sends a file of the store. A Word or Excel file is always downloaded, never shown.
func writeStoredFile(w http.ResponseWriter, r *http.Request, f domain.StoredFile, body io.Reader, download bool) {
	disposition := "inline"
	if k := f.Kind(); download || k == domain.FileKindWord || k == domain.FileKindExcel {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", f.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.FileName}))
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	// The server's own limit is too short for a big file on a phone.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(documentTransfer))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, body)
	}
}

type documentEditionDTO struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	FileName  string    `json:"fileName,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Open      string    `json:"open"` // signed for this admin, or the other site's address
	AddedAt   time.Time `json:"addedAt"`
	Current   bool      `json:"current"`
	Published bool      `json:"published"` // false: an agent's, waiting for an admin
}

type adminLibraryDocDTO struct {
	libraryDocDTO
	ID        int64                `json:"id"`
	SectionID *int64               `json:"sectionId"`
	Editions  []documentEditionDTO `json:"editions"`
}

func (h handlerCtx) toAdminLibraryDoc(r *http.Request, d domain.CommunityDocument) adminLibraryDocDTO {
	u, _ := CurrentUser(r)
	cur, _ := d.Current()
	out := adminLibraryDocDTO{libraryDocDTO: h.toLibraryDoc(d, cur), ID: d.ID, SectionID: d.SectionID, Editions: []documentEditionDTO{}}
	out.Link = h.api.Documents.Link(d)
	for _, e := range d.Editions {
		x := documentEditionDTO{ID: e.ID, Kind: e.Kind(), Open: e.URL, AddedAt: e.AddedAt, Current: e.ID == cur.ID, Published: e.PublishedAt != nil}
		if e.File != nil {
			x.FileName, x.Size, x.Open = e.File.FileName, e.File.Size, h.api.Documents.Files.FileURL(e.File.ID, u.ID)
		}
		out.Editions = append(out.Editions, x)
	}
	return out
}

type documentSectionDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toDocumentSections(list []domain.DocumentSection) []documentSectionDTO {
	out := make([]documentSectionDTO, 0, len(list))
	for _, x := range list {
		out = append(out, documentSectionDTO(x))
	}
	return out
}

func (h handlerCtx) adminDocuments(w http.ResponseWriter, r *http.Request) {
	secs, docs, err := h.api.Documents.All(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]adminLibraryDocDTO, 0, len(docs))
	for _, d := range docs {
		out = append(out, h.toAdminLibraryDoc(r, d))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"sections": toDocumentSections(secs), "documents": out})
}

// uploadLibraryFile keeps a file for a document being written; nothing shows it until the document is saved.
func (h handlerCtx) uploadLibraryFile(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(documentTransfer))
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxStoredFile)
	if !ok {
		return
	}
	f, err := h.api.Documents.UploadFile(r.Context(), domain.UploadFile{Name: name, Data: data}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, uploadedDocument(f))
}

func uploadedDocument(f domain.StoredFile) map[string]any {
	return map[string]any{"fileId": f.ID, "fileName": f.FileName, "size": f.Size, "kind": f.Kind()}
}

// uploadByLink takes the one file of an agent's upload link: curl -T file.pdf <link>.
func (h handlerCtx) uploadByLink(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !h.allowDocument(w, r) {
		return
	}
	if !h.api.Documents.UploadLinkOpen(token) {
		WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(documentTransfer))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, domain.MaxStoredFile))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			err = &domain.ValidationError{Fields: map[string]string{"file": "size"}}
		} else {
			err = errBadRequest
		}
		h.fail(w, err)
		return
	}
	f, err := h.api.Documents.UploadByLink(r.Context(), token, domain.UploadFile{Name: r.PathValue("name"), Data: data}, ClientIP(r, h.api.Cfg.TrustProxy))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, uploadedDocument(f))
}

// saveLibraryDoc creates a document (POST) or changes the given fields of one (PATCH).
func (h handlerCtx) saveLibraryDoc(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       *string            `json:"title"`
		Section     *string            `json:"section"`
		Description *string            `json:"description"`
		Date        *string            `json:"date"`
		Visibility  *domain.Visibility `json:"visibility"`
		FileID      int64              `json:"fileId"`
		URL         string             `json:"url"`
	}
	id, status := int64(0), http.StatusCreated
	var err error
	if r.Method == http.MethodPatch {
		id, err = pathID(r, "id")
		status = http.StatusOK
	}
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Documents.Save(r.Context(), id, domain.DocumentInput(in), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, h.toAdminLibraryDoc(r, d))
}

func (h handlerCtx) saveDocumentSections(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Sections []documentSectionDTO `json:"sections"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	list := make([]domain.DocumentSection, 0, len(in.Sections))
	for _, x := range in.Sections {
		list = append(list, domain.DocumentSection(x))
	}
	list, err := h.api.Documents.SaveSections(r.Context(), list, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"sections": toDocumentSections(list)})
}

func (h handlerCtx) deleteLibraryDoc(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Documents.Delete(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) deleteDocumentEdition(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	var edition int64
	if err == nil {
		edition, err = pathID(r, "edition")
	}
	if err == nil {
		err = h.api.Documents.DeleteEdition(r.Context(), id, edition, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
