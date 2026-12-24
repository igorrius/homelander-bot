package httpapi

import (
	"bytes"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The estimate of a project (#460). The routes are in expenseRoutes: the team's, the admins' and the cabinet's; the
// domain decides who sees and changes what.

const maxEstimateBody = 10*domain.MaxDocumentSize + 256<<10

// estimateLineDTO is a line; Qty is in thousandths of the unit, Price and Sum in minor units. Spent is there only
// while the project keeps expenses.
type estimateLineDTO struct {
	ID      int64  `json:"id"`
	StageID int64  `json:"stageId"`
	What    string `json:"what"`
	Qty     int64  `json:"qty"`
	Unit    string `json:"unit"`
	Price   int64  `json:"price"`
	Sum     int64  `json:"sum"`
	Spent   int64  `json:"spent"`
}

func (h handlerCtx) writeEstimate(w http.ResponseWriter, r *http.Request, id int64, status int) {
	u, _ := CurrentUser(r)
	est, err := h.api.Projects.Estimate(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	lines := make([]estimateLineDTO, 0, len(est.Lines))
	for _, l := range est.Lines {
		lines = append(lines, estimateLineDTO{ID: l.ID, StageID: l.StageID, What: l.What, Qty: l.Qty, Unit: l.Unit, Price: l.Price,
			Sum: l.Sum(), Spent: l.Spent})
	}
	WriteJSON(w, status, map[string]any{"lines": lines, "files": fileDTOs(r, est.Files), "full": est.Full})
}

func (h handlerCtx) projectEstimate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeEstimate(w, r, id, http.StatusOK)
}

func (h handlerCtx) addEstimateLine(w http.ResponseWriter, r *http.Request) {
	h.saveEstimateLine(w, r, 0, http.StatusCreated)
}

func (h handlerCtx) editEstimateLine(w http.ResponseWriter, r *http.Request) {
	lid, err := pathID(r, "lid")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.saveEstimateLine(w, r, lid, http.StatusOK)
}

// saveEstimateLine adds (lid 0) or replaces a line and answers with the whole estimate.
func (h handlerCtx) saveEstimateLine(w http.ResponseWriter, r *http.Request, lid int64, status int) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		StageID int64  `json:"stageId"`
		What    string `json:"what"`
		Qty     int64  `json:"qty"`
		Unit    string `json:"unit"`
		Price   int64  `json:"price"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	line := domain.EstimateLineInput{ID: lid, StageID: in.StageID, What: in.What, Qty: in.Qty, Unit: in.Unit, Price: in.Price}
	if _, err := h.api.Projects.SaveEstimate(r.Context(), id, []domain.EstimateLineInput{line}, nil, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeEstimate(w, r, id, status)
}

func (h handlerCtx) deleteEstimateLine(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	lid, err := pathID(r, "lid")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	if _, err := h.api.Projects.SaveEstimate(r.Context(), id, nil, []int64{lid}, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeEstimate(w, r, id, http.StatusOK)
}

func (h handlerCtx) addEstimateFiles(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	files, ok := h.readProjectForm(w, r, maxEstimateBody)
	if !ok {
		return
	}
	u, _ := CurrentUser(r)
	if err := h.api.Projects.AddEstimateFiles(r.Context(), id, files, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeEstimate(w, r, id, http.StatusCreated)
}

type estimateEventDTO struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Action string    `json:"action"`
	LineID int64     `json:"lineId"`
	domain.EstimateSnapshot
}

func (h handlerCtx) estimateHistory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	evs, err := h.api.Projects.EstimateHistory(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]estimateEventDTO, 0, len(evs))
	for _, e := range evs {
		items = append(items, estimateEventDTO{At: e.At, By: n.name(r, e.By), Action: e.Action, LineID: e.LineID, EstimateSnapshot: e.Snapshot})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// exportProjectEstimate downloads the estimate with plan and fact as Excel in ?lang.
func (h handlerCtx) exportProjectEstimate(w http.ResponseWriter, r *http.Request) {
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
	if err := h.api.Projects.ExportEstimateXLSX(r.Context(), id, lang, &buf, u, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "project-" + strconv.FormatInt(id, 10) + "-estimate.xlsx"}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
