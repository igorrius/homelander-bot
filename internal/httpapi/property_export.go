package httpapi

import (
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The export of the register for an audit (design §10.5): a bulk export of personal data, so privacy.manage, like
// every route registered here.
func registerPropertyExport(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/property/export/estimate"] = adminRoute{domain.PermPrivacyManage, h.exportEstimate}
	routes["GET /api/v1/admin/property/export.zip"] = adminRoute{domain.PermPrivacyManage, h.exportDownload}
	routes["POST /api/v1/admin/property/exports"] = adminRoute{domain.PermPrivacyManage, h.startExport}
	routes["GET /api/v1/admin/property/exports"] = adminRoute{domain.PermPrivacyManage, h.listExports}
	routes["GET /api/v1/admin/property/exports/{token}/file"] = adminRoute{domain.PermPrivacyManage, h.exportFile}
	routes["DELETE /api/v1/admin/property/exports/{token}"] = adminRoute{domain.PermPrivacyManage, h.deleteExport}
}

// exportDownloadTime is how long a ZIP may take to reach the browser (the server's write timeout is a minute).
const exportDownloadTime = 30 * time.Minute

// exportHouse reads the scope: "" = all, "common" = community premises, else a house id.
func exportHouse(raw string) (*int64, error) {
	switch raw {
	case "", "all":
		return nil, nil
	case "common":
		return new(int64), nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, &domain.ValidationError{Fields: map[string]string{"house": "invalid"}}
	}
	return &id, nil
}

func exportRequest(r *http.Request) (domain.ExportRequest, error) {
	q := r.URL.Query()
	house, err := exportHouse(q.Get("house"))
	return domain.ExportRequest{HouseID: house, Day: q.Get("date"), Lang: q.Get("lang")}, err
}

type exportCountsDTO struct {
	Premises         int `json:"premises"`
	Ownerships       int `json:"ownerships"`
	POAs             int `json:"poas"`
	DeletedRecords   int `json:"deletedRecords"`
	Documents        int `json:"documents"`
	DeletedDocuments int `json:"deletedDocuments"`
	MissingFiles     int `json:"missingFiles"`
	TaxIDs           int `json:"taxIds,omitempty"`
	SensitiveValues  int `json:"sensitiveValues,omitempty"`
}

func countsDTO(c domain.ExportCounts) exportCountsDTO { return exportCountsDTO(c) }

type exportEstimateDTO struct {
	exportCountsDTO
	Date          string `json:"date"`
	DocumentBytes int64  `json:"documentBytes"`
	Size          int64  `json:"size"`
	Limit         int64  `json:"limit"`
	Background    bool   `json:"background"`
}

func (h handlerCtx) exportEstimate(w http.ResponseWriter, r *http.Request) {
	req, err := exportRequest(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	e, err := h.api.Property.EstimateExport(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, exportEstimateDTO{exportCountsDTO: countsDTO(e.ExportCounts), Date: e.Day, DocumentBytes: e.DocumentBytes,
		Size: e.Size, Limit: e.Limit, Background: e.Background})
}

// zipHeaders marks a response as a private ZIP download.
func zipHeaders(w http.ResponseWriter, name string) {
	hd := w.Header()
	hd.Set("Content-Type", "application/zip")
	hd.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(exportDownloadTime))
}

// exportDownload streams a small export straight to the browser; a large one is refused (size: too_large).
func (h handlerCtx) exportDownload(w http.ResponseWriter, r *http.Request) {
	req, err := exportRequest(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	started := false
	_, err = h.api.Property.DownloadExport(r.Context(), req, h.actor(r), func(name string) io.Writer {
		started = true
		zipHeaders(w, name)
		w.WriteHeader(http.StatusOK)
		return w
	})
	switch {
	case err == nil:
	case !started:
		h.fail(w, err)
	default: // the headers are out: the browser sees a broken download
		h.s.deps.Log.Error("register export download failed", "err", err)
	}
}

type registerExportDTO struct {
	Token      string          `json:"token"`
	Scope      string          `json:"scope"`
	HouseID    *int64          `json:"houseId"`
	HouseName  string          `json:"houseName"`
	Date       string          `json:"date"`
	Status     string          `json:"status"`
	Size       int64           `json:"size"`
	Error      string          `json:"error"`
	Counts     exportCountsDTO `json:"counts"`
	CreatedBy  *userRef        `json:"createdBy"`
	CreatedAt  time.Time       `json:"createdAt"`
	FinishedAt *time.Time      `json:"finishedAt"`
	ExpiresAt  time.Time       `json:"expiresAt"`
}

func exportDTO(r *http.Request, n *namer, e domain.RegisterExport) registerExportDTO {
	d := registerExportDTO{Token: e.Token, Scope: string(e.Scope), HouseID: e.HouseID, Date: e.Day, Status: string(e.Status), Size: e.Size,
		Error: e.Error, Counts: countsDTO(e.Counts), CreatedBy: n.ref(r.Context(), e.CreatedBy), CreatedAt: e.CreatedAt,
		FinishedAt: e.FinishedAt, ExpiresAt: e.ExpiresAt}
	if e.HouseID != nil {
		d.HouseName = n.houses[*e.HouseID].Name
	}
	return d
}

type startExportIn struct {
	House string `json:"house"`
	Date  string `json:"date"`
	Lang  string `json:"lang"`
}

func (h handlerCtx) startExport(w http.ResponseWriter, r *http.Request) {
	var in startExportIn
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	house, err := exportHouse(in.House)
	if err != nil {
		h.fail(w, err)
		return
	}
	e, err := h.api.Property.StartExport(r.Context(), domain.ExportRequest{HouseID: house, Day: in.Date, Lang: in.Lang}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, exportDTO(r, n, e))
}

func (h handlerCtx) listExports(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Property.ListExports(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]registerExportDTO, 0, len(list))
	for _, e := range list {
		out = append(out, exportDTO(r, n, e))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "keep": domain.ExportKeep.Hours(), "max": domain.MaxKeptExports})
}

// exportFile serves a prepared export to an admin while it has not expired; it can be resumed (Range). A download
// is audited once: a request for a later part (a resumed download) is not.
func (h handlerCtx) exportFile(w http.ResponseWriter, r *http.Request) {
	var a *domain.Actor
	if rg := r.Header.Get("Range"); rg == "" || strings.HasPrefix(strings.ReplaceAll(rg, " ", ""), "bytes=0-") {
		actor := h.actor(r)
		a = &actor
	}
	e, f, err := h.api.Property.OpenExport(r.Context(), r.PathValue("token"), a)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer func() { _ = f.Close() }()
	name := h.api.Property.ExportFileName(r.Context(), e)
	zipHeaders(w, name)
	http.ServeContent(w, r, name, f.ModTime(), f)
}

func (h handlerCtx) deleteExport(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Property.DeleteExport(r.Context(), r.PathValue("token")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
