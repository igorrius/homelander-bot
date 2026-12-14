package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// maxQuestionnaireBody fits the largest form (200 questions with options and texts).
const maxQuestionnaireBody = 1 << 20

func registerQuestionnairesAdmin(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/questionnaires"] = adminRoute{domain.PermQuestionnairesManage, h.listQuestionnaires}
	routes["POST /api/v1/admin/questionnaires"] = adminRoute{domain.PermQuestionnairesManage, h.createQuestionnaire}
	routes["GET /api/v1/admin/questionnaires/{id}"] = adminRoute{domain.PermQuestionnairesManage, h.getQuestionnaire}
	routes["PATCH /api/v1/admin/questionnaires/{id}"] = adminRoute{domain.PermQuestionnairesManage, h.patchQuestionnaire}
	routes["DELETE /api/v1/admin/questionnaires/{id}"] = adminRoute{domain.PermQuestionnairesManage, h.deleteQuestionnaire}
	routes["POST /api/v1/admin/questionnaires/{id}/validate"] = adminRoute{domain.PermQuestionnairesManage, h.questionnaireAction("validate")}
	routes["POST /api/v1/admin/questionnaires/{id}/publish"] = adminRoute{domain.PermQuestionnairesManage, h.questionnaireAction("publish")}
	routes["POST /api/v1/admin/questionnaires/{id}/close"] = adminRoute{domain.PermQuestionnairesManage, h.questionnaireAction("close")}
	routes["POST /api/v1/admin/questionnaires/{id}/cancel"] = adminRoute{domain.PermQuestionnairesManage, h.questionnaireAction("cancel")}
	routes["POST /api/v1/admin/questionnaires/{id}/duplicate"] = adminRoute{domain.PermQuestionnairesManage, h.duplicateQuestionnaire}
	registerQuestionnaireResults(routes, h)
	routes["POST /api/v1/admin/questionnaires/{id}/remind"] = adminRoute{domain.PermQuestionnairesManage, h.remindQuestionnaire}
	routes["GET /api/v1/admin/questionnaires/{id}/remind"] = adminRoute{domain.PermQuestionnairesManage, h.remindQuestionnaireCount}
}

type questionnaireStatsDTO struct {
	Audience  int `json:"audience"`
	Submitted int `json:"submitted"`
	Drafts    int `json:"drafts"`
}

type adminQuestionnaireDTO struct {
	ID             int64                 `json:"id"`
	Title          string                `json:"title"`
	Description    string                `json:"description"`
	Schema         domain.QSchema        `json:"schema"`
	Audience       domain.QAudience      `json:"audience"`
	HouseIDs       []int64               `json:"houseIds"`
	EntranceIDs    []int64               `json:"entranceIds"`
	StatusIDs      []int64               `json:"statusIds"`
	PremiseTypes   []domain.PremiseType  `json:"premiseTypes"`
	TargetLabelIDs []int64               `json:"targetLabelIds"`
	LabelIDs       []int64               `json:"labelIds"`
	AllowEdit      bool                  `json:"allowEdit"`
	ResultsVisible bool                  `json:"resultsVisible"`
	AnnounceOnly   bool                  `json:"announceOnly"`
	EndsAt         *time.Time            `json:"endsAt"`
	State          domain.QState         `json:"state"`
	PublishedAt    *time.Time            `json:"publishedAt"`
	ClosedAt       *time.Time            `json:"closedAt"`
	CancelReason   string                `json:"cancelReason"`
	RemindedAt     *time.Time            `json:"remindedAt"`
	Stats          questionnaireStatsDTO `json:"stats"`
	CreatedAt      time.Time             `json:"createdAt"`
	UpdatedAt      time.Time             `json:"updatedAt"`
	CreatedBy      *userRef              `json:"createdBy"`
	UpdatedBy      *userRef              `json:"updatedBy"`
}

func (h handlerCtx) toAdminQuestionnaire(r *http.Request, n *namer, q domain.Questionnaire) (adminQuestionnaireDTO, error) {
	ctx := r.Context()
	d := adminQuestionnaireDTO{ID: q.ID, Title: q.Title, Description: q.Description, Schema: q.Schema, Audience: q.Audience,
		HouseIDs: ids(q.HouseIDs), EntranceIDs: ids(q.EntranceIDs), StatusIDs: ids(q.StatusIDs), PremiseTypes: premiseTypes(q.PremiseTypes),
		TargetLabelIDs: ids(q.TargetLabelIDs), LabelIDs: ids(q.LabelIDs), AllowEdit: q.AllowEdit, ResultsVisible: q.ResultsVisible, AnnounceOnly: q.AnnounceOnly,
		EndsAt: q.EndsAt, State: q.State, PublishedAt: q.PublishedAt, ClosedAt: q.ClosedAt, CancelReason: q.CancelReason, RemindedAt: q.RemindedAt,
		CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt}
	if d.Schema.Pages == nil {
		d.Schema.Pages = []domain.QPage{}
	}
	ref := func(id *int64) *userRef {
		if id == nil {
			return nil
		}
		return &userRef{ID: *id, Name: n.userName(ctx, *id)}
	}
	d.CreatedBy, d.UpdatedBy = ref(q.CreatedBy), ref(q.UpdatedBy)
	st, err := h.api.Questionnaires.Stats(ctx, q)
	if err != nil {
		return d, err
	}
	d.Stats = questionnaireStatsDTO{st.Audience, st.Submitted, st.Drafts}
	return d, nil
}

func (h handlerCtx) writeQuestionnaire(w http.ResponseWriter, r *http.Request, status int, q domain.Questionnaire) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.toAdminQuestionnaire(r, n, q)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, d)
}

func (h handlerCtx) listQuestionnaires(w http.ResponseWriter, r *http.Request) {
	limit, offset := page(r)
	list, total, err := h.api.Questionnaires.List(r.Context(), r.URL.Query().Get("tab"), limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]adminQuestionnaireDTO, 0, len(list))
	for _, q := range list {
		d, err := h.toAdminQuestionnaire(r, n, q)
		if err != nil {
			h.fail(w, err)
			return
		}
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

// questionnaireIn is a questionnaire's settings in a request; absent fields stay as they are.
type questionnaireIn struct {
	Title          *string               `json:"title"`
	Description    *string               `json:"description"`
	Schema         *domain.QSchema       `json:"schema"`
	Audience       *domain.QAudience     `json:"audience"`
	HouseIDs       *[]int64              `json:"houseIds"`
	EntranceIDs    *[]int64              `json:"entranceIds"`
	StatusIDs      *[]int64              `json:"statusIds"`
	PremiseTypes   *[]domain.PremiseType `json:"premiseTypes"`
	TargetLabelIDs *[]int64              `json:"targetLabelIds"`
	LabelIDs       *[]int64              `json:"labelIds"`
	AllowEdit      *bool                 `json:"allowEdit"`
	ResultsVisible *bool                 `json:"resultsVisible"`
	AnnounceOnly   *bool                 `json:"announceOnly"`
	// EndsAt: null keeps it, a zero time ("0001-01-01T00:00:00Z") or clearEnd removes it.
	EndsAt   *time.Time `json:"endsAt"`
	ClearEnd bool       `json:"clearEnd"`
}

func (in questionnaireIn) input() domain.QuestionnaireInput {
	out := domain.QuestionnaireInput{Title: in.Title, Description: in.Description, Schema: in.Schema, Audience: in.Audience,
		HouseIDs: in.HouseIDs, EntranceIDs: in.EntranceIDs, StatusIDs: in.StatusIDs, PremiseTypes: in.PremiseTypes,
		TargetLabelIDs: in.TargetLabelIDs, LabelIDs: in.LabelIDs, AllowEdit: in.AllowEdit, ResultsVisible: in.ResultsVisible, AnnounceOnly: in.AnnounceOnly, EndsAt: in.EndsAt}
	if in.ClearEnd {
		out.EndsAt = &time.Time{}
	}
	return out
}

func (h handlerCtx) createQuestionnaire(w http.ResponseWriter, r *http.Request) {
	var in questionnaireIn
	if err := decodeLimit(r, &in, maxQuestionnaireBody); err != nil {
		h.fail(w, err)
		return
	}
	q, err := h.api.Questionnaires.Create(r.Context(), in.input(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeQuestionnaire(w, r, http.StatusCreated, q)
}

func (h handlerCtx) getQuestionnaire(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	q, err := h.api.Questionnaires.Get(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeQuestionnaire(w, r, http.StatusOK, q)
}

func (h handlerCtx) patchQuestionnaire(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in questionnaireIn
	if err := decodeLimit(r, &in, maxQuestionnaireBody); err != nil {
		h.fail(w, err)
		return
	}
	q, err := h.api.Questionnaires.Update(r.Context(), id, in.input(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeQuestionnaire(w, r, http.StatusOK, q)
}

func (h handlerCtx) deleteQuestionnaire(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Questionnaires.Delete(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) duplicateQuestionnaire(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	q, err := h.api.Questionnaires.Duplicate(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeQuestionnaire(w, r, http.StatusCreated, q)
}

// questionnaireAction validates, publishes, closes or cancels a questionnaire and answers with it.
func (h handlerCtx) questionnaireAction(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			h.fail(w, err)
			return
		}
		s, a := h.api.Questionnaires, h.actor(r)
		switch op {
		case "validate":
			err = s.Validate(r.Context(), id)
		case "publish":
			err = s.Publish(r.Context(), id, a)
		case "close":
			err = s.Close(r.Context(), id, a)
		case "cancel":
			var in struct {
				Reason string `json:"reason"`
			}
			if err = decode(r, &in); err == nil {
				err = s.Cancel(r.Context(), id, in.Reason, a)
			}
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		q, err := s.Get(r.Context(), id)
		if err != nil {
			h.fail(w, err)
			return
		}
		h.writeQuestionnaire(w, r, http.StatusOK, q)
	}
}

// remindQuestionnaireCount says how many people a reminder would go to now, for the admin to confirm it.
func (h handlerCtx) remindQuestionnaireCount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := h.api.Questionnaires.RemindCount(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"people": n})
}

// remindQuestionnaire reminds everyone whose unit hasn't answered; it answers with how many people it went to.
func (h handlerCtx) remindQuestionnaire(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := h.api.Questionnaires.Remind(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"people": n})
}
