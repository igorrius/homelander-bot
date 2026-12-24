package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report"
)

// Reports of a general meeting (#109) and the rules that send them to chats. Every route needs meetings.manage: a
// report never shows how anyone voted.

func registerMeetingReports(h handlerCtx, routes map[string]adminRoute) {
	p := domain.PermMeetingsManage
	routes["GET /api/v1/admin/meetings/{id}/report/{format}"] = adminRoute{p, h.meetingReport}
	routes["GET /api/v1/admin/meetings/{id}/sections"] = adminRoute{p, h.meetingSections}
	routes["GET /api/v1/admin/meetings/{id}/sends"] = adminRoute{p, h.meetingSends}
	routes["PUT /api/v1/admin/meetings/{id}/sends"] = adminRoute{p, h.saveMeetingSends}
	routes["GET /api/v1/admin/meetings/{id}/sends/{send}/preview"] = adminRoute{p, h.previewMeetingSend}
	routes["GET /api/v1/admin/meetings/{id}/sends/{send}/picture"] = adminRoute{p, h.meetingSendPicture}
	routes["POST /api/v1/admin/meetings/{id}/sends/{send}/send"] = adminRoute{p, h.sendMeetingNow}
}

func meetingReportName(id int64, scope domain.MeetingReportScope, level domain.ReportLevel) string {
	name := "meeting-" + strconv.FormatInt(id, 10) + "-report-"
	if scope.Part == domain.MeetingReportPublic {
		return name + "public"
	}
	if scope.Part == domain.MeetingReportSection {
		name += scope.Section + "-"
	}
	return name + string(level)
}

// meetingReport draws a voting's report: ?part=all|section|public, ?section its key, ?level. The closed level's
// downloads (not the preview) go to the audit log.
func (h handlerCtx) meetingReport(w http.ResponseWriter, r *http.Request) {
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
	scope := domain.MeetingReportScope{Part: r.URL.Query().Get("part"), Section: r.URL.Query().Get("section")}
	rep, err := h.api.Meetings.Report(r.Context(), id, scope, level, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	if level == domain.ReportOpen && (format == "png" || format == "svg") {
		rep = rep.ForChats()
	}
	var audit func() error
	if format != "svg" {
		audit = func() error { return h.api.Meetings.ReportExported(r.Context(), h.actor(r), id, level, format) }
	}
	h.writeReport(w, r, rep, format, meetingReportName(id, scope, level), audit)
}

// myMeetingReport is the open level's PDF for a resident.
func (h handlerCtx) myMeetingReport(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	rep, err := h.api.Meetings.ResidentReport(r.Context(), u, id, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeReport(w, r, rep, "pdf", meetingReportName(id, domain.MeetingReportScope{}, domain.ReportOpen), nil)
}

func (h handlerCtx) meetingSections(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	xs, err := h.api.Meetings.Sections(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": noNil(xs)})
}

func (h handlerCtx) meetingSends(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	xs, err := h.api.Meetings.Sends(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": noNil(xs)})
}

func (h handlerCtx) saveMeetingSends(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Items []domain.MeetingSend `json:"items"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	xs, err := h.api.Meetings.SaveSends(r.Context(), id, in.Items, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": noNil(xs)})
}

func (h handlerCtx) meetingMessages(r *http.Request) ([]domain.MeetingMessage, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	send, err := pathID(r, "send")
	if err != nil {
		return nil, err
	}
	return h.api.Meetings.PreviewSend(r.Context(), id, send)
}

// previewMeetingSend lists the messages a rule would send now; ?n of the picture is the place in the list.
func (h handlerCtx) previewMeetingSend(w http.ResponseWriter, r *http.Request) {
	ms, err := h.meetingMessages(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	type item struct {
		Section string   `json:"section"`
		Text    string   `json:"text"`
		Places  []string `json:"places"`
		People  int      `json:"people"`
	}
	items := make([]item, 0, len(ms))
	for _, m := range ms {
		x := item{Section: m.Name, Text: m.Text, Places: []string{}, People: len(m.People)}
		for _, p := range m.Places {
			if p.User != 0 {
				x.People++
			} else {
				x.Places = append(x.Places, p.Title)
			}
		}
		items = append(items, x)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h handlerCtx) meetingSendPicture(w http.ResponseWriter, r *http.Request) {
	ms, err := h.meetingMessages(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil || n < 0 || n >= len(ms) {
		h.fail(w, domain.ErrNotFound)
		return
	}
	h.writeReport(w, r, ms[n].Report, "svg", "meeting-message", nil)
}

func (h handlerCtx) sendMeetingNow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	send, err := pathID(r, "send")
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := h.api.Meetings.SendNow(r.Context(), id, send, h.actor(r))
	switch {
	case errors.Is(err, report.ErrBusy):
		WriteError(w, http.StatusServiceUnavailable, "report_busy")
	case errors.Is(err, report.ErrTimeout):
		WriteError(w, http.StatusServiceUnavailable, "report_timeout")
	case err != nil:
		h.fail(w, err)
	default:
		WriteJSON(w, http.StatusOK, map[string]any{"chats": n})
	}
}
