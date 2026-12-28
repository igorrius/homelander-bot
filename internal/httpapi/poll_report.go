package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

// ReportRenderer draws reports (internal/report.Renderer); one per server.
type ReportRenderer interface {
	PDF(ctx context.Context, w io.Writer, rep domain.Report) error
	PNG(ctx context.Context, w io.Writer, rep domain.Report) error
	SVG(ctx context.Context, w io.Writer, rep domain.Report) error
	// CarQR draws a car's QR code as an A4 page to print.
	CarQR(ctx context.Context, w io.Writer, p domain.CarQRPrint) error
}

// reportFormats are the files a report downloads as, with their content types.
var reportFormats = map[string]string{
	"pdf": "application/pdf",
	"png": "image/png",
	"svg": "image/svg+xml",
	"csv": "text/csv; charset=utf-8",
}

// reportLocale is the language a person downloads a report in: the one the
// page is shown in (?lang=), else their own, else the community's.
func (h handlerCtx) reportLocale(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); slices.Contains(config.SupportedLocales, l) {
		return l
	}
	if u, ok := CurrentUser(r); ok && u.Locale != "" {
		return u.Locale
	}
	return h.api.Polls.Locale(r.Context())
}

// writeReport draws rep in a format into a buffer, so a busy renderer or a
// timeout answers with a JSON error, then sends it; done runs between the
// drawing and the sending (the audit), and its error is the answer.
func (h handlerCtx) writeReport(w http.ResponseWriter, r *http.Request, rep domain.Report, format, name string, done func() error) {
	var buf bytes.Buffer
	var err error
	switch format {
	case "pdf":
		err = h.api.Reports.PDF(r.Context(), &buf, rep)
	case "png":
		err = h.api.Reports.PNG(r.Context(), &buf, rep)
	case "svg":
		err = h.api.Reports.SVG(r.Context(), &buf, rep)
	case "csv":
		// A level without the per-flat table has no CSV: say so rather than send an empty file.
		if rep.Table == nil {
			WriteError(w, http.StatusConflict, "report_no_table")
			return
		}
		err = domain.WriteReportCSV(&buf, rep)
	default:
		err = domain.ErrNotFound
	}
	switch {
	case errors.Is(err, report.ErrBusy):
		WriteError(w, http.StatusServiceUnavailable, "report_busy")
		return
	case errors.Is(err, report.ErrTimeout):
		WriteError(w, http.StatusServiceUnavailable, "report_timeout")
		return
	case err != nil:
		h.fail(w, err)
		return
	}
	if done != nil {
		if err := done(); err != nil {
			h.fail(w, err)
			return
		}
	}
	w.Header().Set("Content-Type", reportFormats[format])
	if format == "svg" {
		w.Header().Set("Content-Disposition", `inline; filename="`+name+`.svg"`)
	} else {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.`+format+`"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

func reportLevel(r *http.Request) (domain.ReportLevel, error) {
	switch l := domain.ReportLevel(r.URL.Query().Get("level")); l {
	case "", domain.ReportOpen:
		return domain.ReportOpen, nil
	case domain.ReportClosed:
		return l, nil
	}
	return "", &domain.ValidationError{Fields: map[string]string{"level": "invalid"}}
}

// adminPollReport draws a poll's report at either level for an admin; the
// closed level's downloads (not the preview) go to the audit log.
func (h handlerCtx) adminPollReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	format := r.PathValue("format")
	if _, ok := reportFormats[format]; !ok {
		h.fail(w, domain.ErrNotFound)
		return
	}
	level, err := reportLevel(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Polls.Get(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	rep, err := h.api.Polls.Report(r.Context(), p, level, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	var audit func() error
	if format != "svg" {
		audit = func() error { return h.api.Polls.ReportExported(r.Context(), h.actor(r), id, level, format) }
	}
	h.writeReport(w, r, rep, format, pollReportName(id, level), audit)
}

// cabinetPollReport is a poll's open-level PDF for a resident in its scope.
func (h handlerCtx) cabinetPollReport(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.cabinetPublished(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	ok, err := h.api.Polls.InReportScope(r.Context(), p, u)
	if err == nil && !ok {
		err = domain.ErrForbidden
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	rep, err := h.api.Polls.Report(r.Context(), p, domain.ReportOpen, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeReport(w, r, rep, "pdf", pollReportName(p.ID, domain.ReportOpen), nil)
}

func pollReportName(id int64, level domain.ReportLevel) string {
	return "poll-" + strconv.FormatInt(id, 10) + "-report-" + string(level)
}
