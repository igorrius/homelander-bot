package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerQuestionnairesCabinet adds the cabinet's questionnaire routes: the forms a resident fills in, their
// answers, and the photos and PDFs they attach.
func registerQuestionnairesCabinet(h handlerCtx) {
	if h.api.Questionnaires == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/questionnaires", RequireUser(http.HandlerFunc(h.myQuestionnaires)))
	m.Handle("GET /api/v1/questionnaires/{id}", RequireUser(http.HandlerFunc(h.myQuestionnaire)))
	m.Handle("PUT /api/v1/questionnaires/{id}/units/{unit}", RequireUser(http.HandlerFunc(h.answerQuestionnaire)))
	m.Handle("POST /api/v1/questionnaires/{id}/units/{unit}/files", RequireUser(http.HandlerFunc(h.uploadQuestionnaireFile)))
	m.Handle("GET /api/v1/questionnaires/{id}/summary", RequireUser(http.HandlerFunc(h.questionnaireSummary)))
	m.Handle("GET /api/v1/questionnaires/{id}/files/{name}", RequireUser(http.HandlerFunc(h.questionnaireFile)))
}

type qFileDTO struct {
	Name        string `json:"name"` // the stored name answers refer to
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

type qResponseDTO struct {
	State       domain.QResponseState     `json:"state"`
	Answers     map[string]domain.QAnswer `json:"answers"`
	UpdatedAt   time.Time                 `json:"updatedAt"`
	SubmittedAt *time.Time                `json:"submittedAt"`
	ByName      string                    `json:"byName"`
	ByMe        bool                      `json:"byMe"`
}

type qUnitDTO struct {
	Unit           string             `json:"unit"`
	PremiseID      *int64             `json:"premiseId"`
	HouseName      string             `json:"houseName"`
	Number         string             `json:"number"`
	Type           domain.PremiseType `json:"type"`
	EntranceNumber int                `json:"entranceNumber"`
	EntranceName   string             `json:"entranceName"`
	Floor          *int               `json:"floor"`
	Response       *qResponseDTO      `json:"response"`
	Files          []qFileDTO         `json:"files"`
}

type cabinetQuestionnaireDTO struct {
	ID          int64            `json:"id"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Schema      *domain.QSchema  `json:"schema,omitempty"` // only in the detail view
	Audience    domain.QAudience `json:"audience"`
	AllowEdit   bool             `json:"allowEdit"`
	// ResultsVisible: the summary is shown once the questionnaire is closed.
	ResultsVisible bool          `json:"resultsVisible"`
	EndsAt         *time.Time    `json:"endsAt"`
	State          domain.QState `json:"state"`
	ClosedAt       *time.Time    `json:"closedAt"`
	Units          []qUnitDTO    `json:"units"`
}

func toQFile(f domain.QFile) qFileDTO {
	return qFileDTO{Name: f.StoredName, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size}
}

func toQUnit(v domain.QUnitView) qUnitDTO {
	d := qUnitDTO{Unit: v.Unit.Key(), HouseName: v.HouseName, Number: v.Number, Type: v.Type,
		EntranceNumber: v.EntranceNumber, EntranceName: v.EntranceName, Floor: v.Floor, Files: []qFileDTO{}}
	if v.PremiseID != 0 {
		id := v.PremiseID
		d.PremiseID = &id
	}
	if r := v.Response; r != nil {
		answers := r.Answers
		if answers == nil {
			answers = map[string]domain.QAnswer{}
		}
		d.Response = &qResponseDTO{State: r.State, Answers: answers, UpdatedAt: r.UpdatedAt, SubmittedAt: r.SubmittedAt,
			ByName: v.ByName, ByMe: v.ByMe}
	}
	for _, f := range v.Files {
		d.Files = append(d.Files, toQFile(f))
	}
	return d
}

func toCabinetQuestionnaire(m domain.MyQuestionnaire, detail bool) cabinetQuestionnaireDTO {
	q := m.Questionnaire
	d := cabinetQuestionnaireDTO{ID: q.ID, Title: q.Title, Description: q.Description, Audience: q.Audience,
		AllowEdit: q.AllowEdit, ResultsVisible: q.ResultsVisible, EndsAt: q.EndsAt, State: q.State, ClosedAt: q.ClosedAt, Units: []qUnitDTO{}}
	if detail {
		s := q.Schema
		if s.Pages == nil {
			s.Pages = []domain.QPage{}
		}
		d.Schema = &s
	}
	for _, u := range m.Units {
		d.Units = append(d.Units, toQUnit(u))
	}
	return d
}

func (h handlerCtx) myQuestionnaires(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "open"
	}
	list, err := h.api.Questionnaires.Mine(r.Context(), u.ID, tab)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]cabinetQuestionnaireDTO, 0, len(list))
	for _, m := range list {
		out = append(out, toCabinetQuestionnaire(m, false))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// cabinetQuestionnaire is a published questionnaire the user answers for at least one unit.
func (h handlerCtx) cabinetQuestionnaire(r *http.Request, u domain.User) (domain.MyQuestionnaire, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return domain.MyQuestionnaire{}, err
	}
	q, err := h.api.Questionnaires.Get(r.Context(), id)
	if err != nil {
		return domain.MyQuestionnaire{}, err
	}
	if q.State == domain.QDraft || q.State == domain.QCancelled {
		return domain.MyQuestionnaire{}, domain.ErrNotFound
	}
	units, err := h.api.Questionnaires.MyUnits(r.Context(), q, u.ID)
	if err != nil {
		return domain.MyQuestionnaire{}, err
	}
	if len(units) == 0 {
		return domain.MyQuestionnaire{}, domain.ErrNotFound
	}
	return domain.MyQuestionnaire{Questionnaire: q, Units: units}, nil
}

func (h handlerCtx) myQuestionnaire(w http.ResponseWriter, r *http.Request) {
	u, err := h.cabinetUser(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	m, err := h.cabinetQuestionnaire(r, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toCabinetQuestionnaire(m, true))
}

// answerQuestionnaire saves a unit's answers ({answers, submit}) and answers with the questionnaire again.
func (h handlerCtx) answerQuestionnaire(w http.ResponseWriter, r *http.Request) {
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
	unit, err := domain.ParsePollUnit(r.PathValue("unit"))
	if err != nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	var in struct {
		Answers map[string]domain.QAnswer `json:"answers"`
		Submit  bool                      `json:"submit"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxQuestionnaireBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		h.fail(w, errBadRequest)
		return
	}
	if _, err := h.api.Questionnaires.Respond(r.Context(), id, u.ID,
		domain.ResponseInput{Unit: unit, Answers: in.Answers, Submit: in.Submit, Via: "cabinet"}); err != nil {
		h.fail(w, err)
		return
	}
	m, err := h.cabinetQuestionnaire(r, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toCabinetQuestionnaire(m, true))
}

// uploadQuestionnaireFile stores one photo or PDF (multipart "file", with "question") for a unit's answer.
func (h handlerCtx) uploadQuestionnaireFile(w http.ResponseWriter, r *http.Request) {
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
	unit, err := domain.ParsePollUnit(r.PathValue("unit"))
	if err != nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	f, err := h.api.Questionnaires.Upload(r.Context(), id, u.ID, unit, r.FormValue("question"),
		domain.UploadFile{Name: name, Data: data})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toQFile(f))
}

// questionnaireFile serves a response's file to an admin or to someone who answers for its unit, never cached.
func (h handlerCtx) questionnaireFile(w http.ResponseWriter, r *http.Request) {
	u, ok := CurrentUser(r)
	if !ok {
		h.fail(w, domain.ErrNeedsLogin)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	f, body, err := h.api.Questionnaires.OpenFile(r.Context(), id, r.PathValue("name"), u, h.actor(r))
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
