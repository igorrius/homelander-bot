package httpapi

import (
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The reports about the whole community (reports design §5.3, §5.4): the register (ownership) report while the
// Property module is on, and the coverage report. Admins get both levels in every format; residents get the counts
// (for My home) and the open-level PDF. Nothing on the public site.

// The routes are spelled out by kind, since each kind of report needs its own permission (roles and access, spec
// §5.3; domain.ReportPermission): the ownership register property.manage, the coverage report reports.view, a
// poll's card polls.results.view, a questionnaire's questionnaires.manage and a project's projects.manage.
func registerCommunityReports(h handlerCtx, routes map[string]adminRoute) {
	perm := func(kind domain.ReportKind) domain.Permission {
		p, ok := domain.ReportPermission(kind)
		if !ok {
			panic("no permission for reports of kind " + string(kind))
		}
		return p
	}
	for _, kind := range []domain.ReportKind{domain.ReportRegister, domain.ReportCoverage} {
		routes["GET /api/v1/admin/reports/"+string(kind)+"/{format}"] = adminRoute{perm(kind), withKind(kind, h.adminCommunityReport)}
	}
	for _, kind := range []domain.ReportKind{domain.ReportRegister, domain.ReportCoverage, domain.ReportPoll,
		domain.ReportQuestionnaire, domain.ReportProject} {
		p := perm(kind)
		routes["GET /api/v1/admin/reports/"+string(kind)+"/{id}/post"] = adminRoute{p, withKind(kind, h.reportCardPreview)}
		routes["POST /api/v1/admin/reports/"+string(kind)+"/{id}/post"] = adminRoute{p, withKind(kind, h.postReportCard)}
	}
}

// withKind serves a route of one report kind to a handler that reads the kind from the path.
func withKind(kind domain.ReportKind, fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.SetPathValue("kind", string(kind))
		fn(w, r)
	}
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
