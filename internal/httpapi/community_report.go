package httpapi

import (
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The reports about the whole community (reports design §5.3, §5.4): the register (ownership) report while the
// Property module is on, and the coverage report. Admins get both levels in every format; residents get the counts
// (for My home) and the open-level PDF. Nothing on the public site.

// The routes are spelled out by kind, since each kind of report needs its own permission (roles and access, spec
// §5.3): the ownership register property.manage, the coverage report reports.view, a poll's card
// polls.results.view, a questionnaire's questionnaires.manage and a project's projects.manage.
func registerCommunityReports(h handlerCtx, routes map[string]adminRoute) {
	for kind, perm := range map[domain.ReportKind]domain.Permission{
		domain.ReportRegister: domain.PermPropertyManage,
		domain.ReportCoverage: domain.PermReportsView,
	} {
		routes["GET /api/v1/admin/reports/"+string(kind)+"/{format}"] = adminRoute{perm, withKind(kind, h.adminCommunityReport)}
	}
	for kind, perm := range map[domain.ReportKind]domain.Permission{
		domain.ReportRegister:      domain.PermPropertyManage,
		domain.ReportCoverage:      domain.PermReportsView,
		domain.ReportPoll:          domain.PermPollsResultsView,
		domain.ReportQuestionnaire: domain.PermQuestionnairesManage,
		domain.ReportProject:       domain.PermProjectsManage,
	} {
		routes["GET /api/v1/admin/reports/"+string(kind)+"/{id}/post"] = adminRoute{perm, withKind(kind, h.reportCardPreview)}
		routes["POST /api/v1/admin/reports/"+string(kind)+"/{id}/post"] = adminRoute{perm, withKind(kind, h.postReportCard)}
	}
}

// withKind serves a route of one report kind to a handler that reads the kind from the path.
func withKind(kind domain.ReportKind, fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("kind", string(kind))
		fn(w, r)
	}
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

// cabinetCommunityReport is the coverage report's open-level PDF for a resident. The ownership register's report
// is for admins only, in the admin panel.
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
	if kind != domain.ReportCoverage {
		h.fail(w, domain.ErrNotFound)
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

// communitySummary is the coverage report's open-level counts, for the cabinet's My home. Ownership counts are
// not shown to residents: admins see them in the admin panel.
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
		Coverage coverageCountsDTO `json:"coverage"`
	}{Coverage: coverageCountsDTO{s.Coverage.Apartments, s.Coverage.Premises, s.Coverage.Covered}}
	WriteJSON(w, http.StatusOK, out)
}
