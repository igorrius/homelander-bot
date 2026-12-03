package httpapi

import (
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The reports about the whole community (reports design §5.3, §5.4): the register (ownership) report while the
// Property module is on, and the coverage report. Admins get both levels in every format; residents get the counts
// (for My home) and the open-level PDF. Nothing on the public site.

func registerCommunityReports(h handlerCtx, routes map[string]http.HandlerFunc) {
	routes["GET /api/v1/admin/reports/{kind}/{format}"] = h.adminCommunityReport
	routes["GET /api/v1/admin/reports/{kind}/{id}/post"] = h.reportCardPreview
	routes["POST /api/v1/admin/reports/{kind}/{id}/post"] = h.postReportCard
}

func registerCommunityReportsCabinet(h handlerCtx) {
	m := h.s.API()
	m.Handle("GET /api/v1/reports", RequireUser(http.HandlerFunc(h.communitySummary)))
	m.Handle("GET /api/v1/reports/{kind}/pdf", RequireUser(http.HandlerFunc(h.cabinetCommunityReport)))
}

func communityReportName(kind domain.ReportKind, level domain.ReportLevel) string {
	return string(kind) + "-report-" + string(level)
}

// adminCommunityReport draws a community report at a level in a format; the closed level's downloads (not the
// preview) go to the audit log.
func (h handlerCtx) adminCommunityReport(w http.ResponseWriter, r *http.Request) {
	kind, err := domain.ParseCommunityKind(r.PathValue("kind"))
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
	rep, err := h.api.CommunityReports.Build(r.Context(), kind, level, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	var audit func() error
	if format != "svg" {
		audit = func() error { return h.api.CommunityReports.ReportExported(r.Context(), h.actor(r), kind, level, format) }
	}
	h.writeReport(w, r, rep, format, communityReportName(kind, level), audit)
}

// cabinetCommunityReport is a community report's open-level PDF for a resident.
func (h handlerCtx) cabinetCommunityReport(w http.ResponseWriter, r *http.Request) {
	if _, err := h.cabinetUser(r); err != nil {
		h.fail(w, err)
		return
	}
	kind, err := domain.ParseCommunityKind(r.PathValue("kind"))
	if err != nil {
		h.fail(w, err)
		return
	}
	rep, err := h.api.CommunityReports.Build(r.Context(), kind, domain.ReportOpen, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeReport(w, r, rep, "pdf", communityReportName(kind, domain.ReportOpen), nil)
}

type coverageCountsDTO struct {
	Apartments bool `json:"apartments"`
	Premises   int  `json:"premises"`
	Covered    int  `json:"covered"`
}

type registerCountsDTO struct {
	Premises int `json:"premises"`
	Verified int `json:"verified"`
	Pending  int `json:"pending"`
	None     int `json:"none"`
}

// communitySummary is the open level's counts of both reports, for the cabinet's My home; register is null while
// Property is off.
func (h handlerCtx) communitySummary(w http.ResponseWriter, r *http.Request) {
	if _, err := h.cabinetUser(r); err != nil {
		h.fail(w, err)
		return
	}
	s, err := h.api.CommunityReports.Summary(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := struct {
		Coverage coverageCountsDTO  `json:"coverage"`
		Register *registerCountsDTO `json:"register"`
	}{Coverage: coverageCountsDTO{s.Coverage.Apartments, s.Coverage.Premises, s.Coverage.Covered}}
	if g := s.Register; g != nil {
		out.Register = &registerCountsDTO{g.Premises, g.Verified, g.Pending, g.None}
	}
	WriteJSON(w, http.StatusOK, out)
}
