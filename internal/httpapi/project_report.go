package httpapi

import (
	"net/http"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The project report (reports design §5.2, §6): one handler for both places — the admin panel's
// /api/v1/admin/projects/{id}/report/{format} with the admin's rights, and the cabinet's
// /api/v1/projects/{id}/report/{format} as CabinetUser sees the person. The domain decides who gets which level and
// file (ProjectAccess.ReportLevels / ReportFormats).

// projectReportDTO says which levels and files of the project's report the viewer may get; nil: none.
type projectReportDTO struct {
	Levels  []domain.ReportLevel `json:"levels"`
	Formats []string             `json:"formats"`
	// Post says the viewer may post the report's card to the chats: admins, and the Project tick in the cabinet.
	Post bool `json:"post"`
}

func projectReport(acc domain.ProjectAccess, p domain.Project) *projectReportDTO {
	levels := acc.ReportLevels(p)
	if len(levels) == 0 {
		return nil
	}
	return &projectReportDTO{Levels: levels, Formats: acc.ReportFormats(p), Post: acc.CanPostReport(p) == nil}
}

// projectReport draws a project's report at a level in a format; the closed level's downloads (not the preview)
// go to the audit log.
func (h handlerCtx) projectReport(w http.ResponseWriter, r *http.Request) {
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
	u, _ := CurrentUser(r)
	rep, err := h.api.Projects.Report(r.Context(), id, level, format, h.reportLocale(r), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	var audit func() error
	if format != "svg" {
		audit = func() error { return h.api.Projects.ReportExported(r.Context(), h.actor(r), id, level, format) }
	}
	h.writeReport(w, r, rep, format, "project-"+strconv.FormatInt(id, 10)+"-report-"+string(level), audit)
}
