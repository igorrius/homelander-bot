package httpapi

import (
	"bytes"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func registerQuestionnaireResults(routes map[string]adminRoute, h handlerCtx) {
	routes["GET /api/v1/admin/questionnaires/{id}/results"] = adminRoute{domain.PermQuestionnairesManage, h.questionnaireResults}
	routes["GET /api/v1/admin/questionnaires/{id}/export/{format}"] = adminRoute{domain.PermQuestionnairesManage, h.exportQuestionnaire}
	routes["GET /api/v1/admin/questionnaires/{id}/report/{format}"] = adminRoute{domain.PermQuestionnairesManage, h.adminQuestionnaireReport}
}

// adminQuestionnaireReport draws a questionnaire's report at either level for an admin; the closed level's downloads
// (not the preview) go to the audit log.
func (h handlerCtx) adminQuestionnaireReport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	format := r.PathValue("format")
	if _, ok := reportFormats[format]; !ok || h.api.Reports == nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	level, err := reportLevel(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	q, err := h.api.Questionnaires.Get(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	rep, err := h.api.Questionnaires.Report(r.Context(), q, level, h.reportLocale(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	var audit func() error
	if format != "svg" {
		audit = func() error { return h.api.Questionnaires.ReportExported(r.Context(), h.actor(r), id, level, format) }
	}
	h.writeReport(w, r, rep, format, "questionnaire-"+strconv.FormatInt(id, 10)+"-report-"+string(level), audit)
}

type qOptionCountDTO struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Count int    `json:"count"`
}

type qSummaryDTO struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Type       domain.QType      `json:"type"`
	Shown      int               `json:"shown"`
	Answered   int               `json:"answered"`
	Options    []qOptionCountDTO `json:"options"`
	OtherTexts []string          `json:"otherTexts"`
	Avg        *float64          `json:"avg"`
	Min        *float64          `json:"min"`
	Max        *float64          `json:"max"`
	Texts      []string          `json:"texts"`
	Files      int               `json:"files"`
	Checked    int               `json:"checked"`
}

func toQSummary(in []domain.QQuestionSummary) []qSummaryDTO {
	out := make([]qSummaryDTO, 0, len(in))
	for _, s := range in {
		d := qSummaryDTO{ID: s.ID, Title: s.Title, Type: s.Type, Shown: s.Shown, Answered: s.Answered, Avg: s.Avg, Min: s.Min, Max: s.Max,
			Files: s.Files, Checked: s.Checked, Options: []qOptionCountDTO{}, OtherTexts: s.OtherTexts, Texts: s.Texts}
		if d.OtherTexts == nil {
			d.OtherTexts = []string{}
		}
		if d.Texts == nil {
			d.Texts = []string{}
		}
		for _, o := range s.Options {
			d.Options = append(d.Options, qOptionCountDTO(o))
		}
		out = append(out, d)
	}
	return out
}

type qResultRowDTO struct {
	Unit           string                    `json:"unit"`
	PremiseID      *int64                    `json:"premiseId"`
	HouseName      string                    `json:"houseName"`
	Number         string                    `json:"number"`
	Type           domain.PremiseType        `json:"type"`
	EntranceNumber int                       `json:"entranceNumber"`
	EntranceName   string                    `json:"entranceName"`
	Floor          *int                      `json:"floor"`
	PersonName     string                    `json:"personName"`
	State          domain.QResponseState     `json:"state"`
	Answers        map[string]domain.QAnswer `json:"answers"`
	ByName         string                    `json:"byName"`
	Via            string                    `json:"via"`
	UpdatedAt      *time.Time                `json:"updatedAt"`
	SubmittedAt    *time.Time                `json:"submittedAt"`
	Files          []qFileDTO                `json:"files"`
	InAudience     bool                      `json:"inAudience"`
}

func (h handlerCtx) questionnaireResults(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	res, err := h.api.Questionnaires.Results(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	viewer, _ := CurrentUser(r)
	res = res.ForViewer(viewer) // phone answers are the respondents' phones
	rows := make([]qResultRowDTO, 0, len(res.Rows))
	for _, x := range res.Rows {
		d := qResultRowDTO{Unit: x.Unit.Key(), HouseName: x.HouseName, Number: x.Number, Type: x.Type, EntranceNumber: x.EntranceNumber,
			EntranceName: x.EntranceName, Floor: x.Floor, PersonName: x.PersonName, State: x.State, ByName: x.ByName,
			Answers: map[string]domain.QAnswer{}, Files: []qFileDTO{}, InAudience: x.InAudience}
		if x.PremiseID != 0 {
			d.PremiseID = &x.PremiseID
		}
		if resp := x.Response; resp != nil {
			if resp.Answers != nil {
				d.Answers = resp.Answers
			}
			d.Via, d.UpdatedAt, d.SubmittedAt = resp.Via, &resp.UpdatedAt, resp.SubmittedAt
		}
		for _, f := range x.Files {
			d.Files = append(d.Files, toQFile(f))
		}
		rows = append(rows, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"audience": res.Audience, "submitted": res.Submitted, "drafts": res.Drafts,
		"rows": rows, "summary": toQSummary(res.Summary)})
}

var qExportTypes = map[string]struct{ ext, mime string }{
	domain.QExportCSV:   {"csv", "text/csv; charset=utf-8"},
	domain.QExportXLSX:  {"xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	domain.QExportFiles: {"zip", "application/zip"},
}

// exportQuestionnaire downloads the responses as CSV or XLSX in ?lang, or the attached files as a ZIP.
func (h handlerCtx) exportQuestionnaire(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	format := r.PathValue("format")
	t, ok := qExportTypes[format]
	if !ok {
		h.fail(w, domain.ErrNotFound)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = h.userLocale(r)
	}
	var buf bytes.Buffer
	viewer, _ := CurrentUser(r)
	if err := h.api.Questionnaires.Export(r.Context(), id, format, lang, time.Local, &buf, viewer, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	name := "questionnaire-" + strconv.FormatInt(id, 10)
	if format == domain.QExportFiles {
		name += "-files"
	}
	w.Header().Set("Content-Type", t.mime)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "." + t.ext}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

// questionnaireSummary is the summary residents see of a finished questionnaire that shows results.
func (h handlerCtx) questionnaireSummary(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	s, err := h.api.Questionnaires.Summary(r.Context(), id, u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"summary": toQSummary(s)})
}
