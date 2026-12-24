package httpapi

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Expenses, stage closing, the module's files and the CSVs (projects design §7, §11). Every route is the team's
// and the admins' (projectManageRoutes) and the cabinet's (registerProjectsExpenses, through CabinetUser); the
// domain decides who sees and does what.

// The largest bodies: five receipts or ten closing photos of 10 MB each, and the form fields.
const (
	maxExpenseBody = 5*domain.MaxDocumentSize + 256<<10
	maxClosingBody = 10*domain.MaxDocumentSize + 256<<10
)

// expenseRoutes are the routes of this file, by method and the path after the place's base.
func (h handlerCtx) expenseRoutes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /{id}/expenses":                h.projectExpenses,
		"POST /{id}/expenses":               h.addExpense,
		"GET /{id}/expenses/{eid}":          h.projectExpense,
		"PATCH /{id}/expenses/{eid}":        h.editExpense,
		"POST /{id}/expenses/{eid}/delete":  h.deleteExpense,
		"POST /{id}/stages/{stageId}/close": h.closeStage,
		"POST /{id}/files/{fid}/delete":     h.deleteProjectFile,
		"GET /{id}/files/{fid}":             h.projectFile,
		"GET /{id}/contributions.csv":       h.exportContributions,
		"GET /{id}/expenses.csv":            h.exportExpenses,
		"GET /{id}/estimate":                h.projectEstimate,
		"POST /{id}/estimate/lines":         h.addEstimateLine,
		"PATCH /{id}/estimate/lines/{lid}":  h.editEstimateLine,
		"DELETE /{id}/estimate/lines/{lid}": h.deleteEstimateLine,
		"POST /{id}/estimate/files":         h.addEstimateFiles,
		"GET /{id}/estimate/history":        h.estimateHistory,
		"GET /{id}/estimate.xlsx":           h.exportProjectEstimate,
	}
}

// registerProjectsExpenses adds the cabinet's routes of this file, each seeing the person as CabinetUser does.
func registerProjectsExpenses(h handlerCtx) {
	m := h.s.API()
	for route, fn := range h.expenseRoutes() {
		method, path, _ := strings.Cut(route, " ")
		m.Handle(method+" /api/v1/projects"+path, RequireUser(asCabinetUser(fn)))
	}
}

// projectFileDTO is a receipt or a closing photo; URL is the place's own authorised address.
type projectFileDTO struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

// placeBase is the API base the request came through: the admin panel's or the cabinet's.
func placeBase(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") {
		return "/api/v1/admin/projects"
	}
	return "/api/v1/projects"
}

func fileDTOs(r *http.Request, files []domain.ProjectFile) []projectFileDTO {
	out := make([]projectFileDTO, 0, len(files))
	for _, f := range files {
		out = append(out, projectFileDTO{ID: f.ID, Name: f.FileName, ContentType: f.ContentType, Size: f.Size,
			URL: placeBase(r) + "/" + strconv.FormatInt(f.ProjectID, 10) + "/files/" + strconv.FormatInt(f.ID, 10)})
	}
	return out
}

// stageClosingDTO is a Done stage's closing record, for signed-in viewers (§6: never the site).
type stageClosingDTO struct {
	Note     string           `json:"note"`
	ClosedBy string           `json:"closedBy"`
	ClosedAt *time.Time       `json:"closedAt"`
	Files    []projectFileDTO `json:"files"`
}

// expenseDTO is an expense; who recorded and changed it only for the Money and Project team and admins.
type expenseDTO struct {
	ID        int64               `json:"id"`
	StageID   int64               `json:"stageId"`
	What      string              `json:"what"`
	Amount    int64               `json:"amount"`
	Day       string              `json:"day"`
	State     domain.ExpenseState `json:"state"`
	Reason    string              `json:"reason"`
	Files     []projectFileDTO    `json:"files"`
	CreatedBy string              `json:"createdBy,omitempty"`
	UpdatedBy string              `json:"updatedBy,omitempty"`
	DeletedBy string              `json:"deletedBy,omitempty"`
	CreatedAt *time.Time          `json:"createdAt,omitempty"`
	UpdatedAt *time.Time          `json:"updatedAt,omitempty"`
	DeletedAt *time.Time          `json:"deletedAt,omitempty"`
	// LineID is the estimate line it pays for, for the Money and Project team and admins; absent: outside the estimate.
	LineID *int64 `json:"estimateLineId,omitempty"`
}

func toExpense(r *http.Request, n *namer, e domain.Expense, full bool) expenseDTO {
	out := expenseDTO{ID: e.ID, StageID: e.StageID, What: e.What, Amount: e.Amount, Day: e.Day, State: e.State, Files: fileDTOs(r, e.Files)}
	if full {
		out.Reason, out.CreatedBy, out.UpdatedBy, out.DeletedBy = e.Reason, n.name(r, e.CreatedBy), n.name(r, e.UpdatedBy), n.name(r, e.DeletedBy)
		out.LineID = e.LineID
		out.CreatedAt, out.UpdatedAt, out.DeletedAt = &e.CreatedAt, &e.UpdatedAt, e.DeletedAt
	}
	return out
}

func (h handlerCtx) projectExpenses(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	list, err := h.api.Projects.Expenses(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]expenseDTO, 0, len(list.Items))
	for _, e := range list.Items {
		items = append(items, toExpense(r, n, e, list.Full))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "full": list.Full})
}

// readProjectForm parses a multipart form of at most limit bytes and returns its "files"; the module check comes
// first, so a turned-off module never reads the files.
func (h handlerCtx) readProjectForm(w http.ResponseWriter, r *http.Request, limit int64) ([]domain.UploadFile, bool) {
	if err := h.api.Modules.Require(r.Context(), domain.ProjectsCode); err != nil {
		h.fail(w, err)
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(maxUpload); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			h.fail(w, &domain.ValidationError{Fields: map[string]string{"files": "size"}})
			return nil, false
		}
		h.fail(w, errBadRequest)
		return nil, false
	}
	var files []domain.UploadFile
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			h.fail(w, errBadRequest)
			return nil, false
		}
		data, err := io.ReadAll(io.LimitReader(f, domain.MaxDocumentSize+1))
		_ = f.Close()
		if err != nil {
			h.fail(w, errBadRequest)
			return nil, false
		}
		files = append(files, domain.UploadFile{Name: fh.Filename, Data: data})
	}
	return files, true
}

// expenseInput reads an expense form: stageId, what, amount (minor units), day and, on an edit, removeFiles.
func expenseInput(r *http.Request, files []domain.UploadFile) (domain.ExpenseInput, error) {
	v := validationFields{}
	in := domain.ExpenseInput{What: r.FormValue("what"), Day: r.FormValue("day"), Files: files,
		RemoveFiles: idList(r.FormValue("removeFiles"), "removeFiles", v)}
	if raw := r.FormValue("stageId"); raw != "" && raw != "0" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			v["stageId"] = "invalid"
		}
		in.StageID = id
	}
	if raw := r.FormValue("estimateLineId"); raw != "" { // "0": outside the estimate; absent: as it is
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			v["estimateLineId"] = "invalid"
		}
		in.LineID = &id
	}
	if raw := strings.TrimSpace(r.FormValue("amount")); raw != "" {
		a, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			v["amount"] = "invalid"
		}
		in.Amount = a
	}
	return in, v.err()
}

func (h handlerCtx) writeExpense(w http.ResponseWriter, r *http.Request, status int, e domain.Expense) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, toExpense(r, n, e, true))
}

func (h handlerCtx) addExpense(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	files, ok := h.readProjectForm(w, r, maxExpenseBody)
	if !ok {
		return
	}
	in, err := expenseInput(r, files)
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	e, err := h.api.Projects.AddExpense(r.Context(), id, in, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeExpense(w, r, http.StatusCreated, e)
}

func expenseIDs(r *http.Request) (int64, int64, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, 0, err
	}
	eid, err := pathID(r, "eid")
	return id, eid, err
}

func (h handlerCtx) editExpense(w http.ResponseWriter, r *http.Request) {
	id, eid, err := expenseIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	files, ok := h.readProjectForm(w, r, maxExpenseBody)
	if !ok {
		return
	}
	in, err := expenseInput(r, files)
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	e, err := h.api.Projects.EditExpense(r.Context(), id, eid, in, r.FormValue("reason"), u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeExpense(w, r, http.StatusOK, e)
}

func (h handlerCtx) deleteExpense(w http.ResponseWriter, r *http.Request) {
	id, eid, err := expenseIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	e, err := h.api.Projects.DeleteExpense(r.Context(), id, eid, in.Reason, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeExpense(w, r, http.StatusOK, e)
}

type expenseEventDTO struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Action string    `json:"action"`
	Reason string    `json:"reason"`
	domain.ExpenseSnapshot
}

// projectExpense is one expense with its history, for the Money and Project team and admins.
func (h handlerCtx) projectExpense(w http.ResponseWriter, r *http.Request) {
	id, eid, err := expenseIDs(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	e, evs, err := h.api.Projects.ExpenseHistory(r.Context(), id, eid, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	history := make([]expenseEventDTO, 0, len(evs))
	for _, ev := range evs {
		history = append(history, expenseEventDTO{At: ev.At, By: n.name(r, ev.By), Action: ev.Action, Reason: ev.Reason, ExpenseSnapshot: ev.Snapshot})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"expense": toExpense(r, n, e, true), "history": history})
}

// closeStage takes a multipart form: an optional note and 0–10 "files"; it answers with the project.
func (h handlerCtx) closeStage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	sid, err := pathID(r, "stageId")
	if err != nil {
		h.fail(w, err)
		return
	}
	files, ok := h.readProjectForm(w, r, maxClosingBody)
	if !ok {
		return
	}
	in := domain.ClosingInput{Files: files}
	if _, ok := r.MultipartForm.Value["note"]; ok {
		note := r.FormValue("note")
		in.Note = &note
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.CloseStage(r.Context(), id, sid, in, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

// deleteProjectFile deletes a closing photo or act or a file of the estimate (receipts are removed by editing their expense).
func (h handlerCtx) deleteProjectFile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	fid, err := pathID(r, "fid")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.DeleteClosingFile(r.Context(), id, fid, in.Reason, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.reloadProject(w, r, id, http.StatusOK)
}

// projectFile serves a receipt or a closing photo to someone who may see it, never cached.
func (h handlerCtx) projectFile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	fid, err := pathID(r, "fid")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	f, body, err := h.api.Projects.OpenProjectFile(r.Context(), id, fid, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer func() { _ = body.Close() }()
	disposition := "inline"
	if r.URL.Query().Get("download") != "" {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", f.ContentType)
	hd.Set("Content-Length", strconv.FormatInt(f.Size, 10))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.FileName}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}

func (h handlerCtx) exportContributions(w http.ResponseWriter, r *http.Request) {
	h.exportProjectCSV(w, r, domain.ExportContributions)
}

func (h handlerCtx) exportExpenses(w http.ResponseWriter, r *http.Request) {
	h.exportProjectCSV(w, r, domain.ExportExpenses)
}

// exportProjectCSV downloads a project's contributions or expenses in ?lang (uk: semicolons and a decimal comma).
func (h handlerCtx) exportProjectCSV(w http.ResponseWriter, r *http.Request, kind string) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = h.userLocale(r)
	}
	u, _ := CurrentUser(r)
	var buf bytes.Buffer
	if err := h.api.Projects.ExportCSV(r.Context(), id, kind, lang, &buf, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	name := "project-" + strconv.FormatInt(id, 10) + "-" + kind + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
