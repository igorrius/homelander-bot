package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Report cards in chats (reports design §8): the admin panel posts any report's card
// (/api/v1/admin/reports/{kind}/{id}/post; id 0 for the register and coverage, which take the labels picked), the
// cabinet a project's card for its Project tick (/api/v1/projects/{id}/report/post, as CabinetUser). GET is what the
// confirm dialog shows, POST posts. The domain decides who may (ReportCards.Post).

type cardPlaceDTO struct {
	Title string `json:"title"`
}

type cardPreviewDTO struct {
	LabelIDs []int64 `json:"labelIds"`
	// Places are the chats and topics; People counts the people who get the card privately, without their names.
	Places []cardPlaceDTO `json:"places"`
	People int            `json:"people"`
	// Cards is how many of the places have the report's card already: posting replaces it there.
	Cards int `json:"cards"`
}

// cardSubject reads the report a card route is about: {kind}/{id} in the admin panel, a project in the cabinet.
func cardSubject(r *http.Request) (domain.ReportKind, int64, error) {
	kind := domain.ReportProject
	if k := r.PathValue("kind"); k != "" {
		kind = domain.ReportKind(k)
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 0 {
		return kind, 0, domain.ErrNotFound
	}
	return kind, id, nil
}

// labelsParam reads ?labels=1,2.
func labelsParam(r *http.Request) ([]int64, error) {
	var out []int64
	for _, f := range strings.Split(r.URL.Query().Get("labels"), ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		id, err := strconv.ParseInt(f, 10, 64)
		if err != nil || id <= 0 {
			return nil, &domain.ValidationError{Fields: map[string]string{"labelIds": "invalid"}}
		}
		out = append(out, id)
	}
	return out, nil
}

func (h handlerCtx) reportCardPreview(w http.ResponseWriter, r *http.Request) {
	if h.api.ReportCards == nil {
		h.fail(w, domain.ErrTryLater)
		return
	}
	kind, id, err := cardSubject(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	labels, err := labelsParam(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	pv, err := h.api.ReportCards.Preview(r.Context(), kind, id, labels, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := cardPreviewDTO{LabelIDs: pv.Labels, Places: make([]cardPlaceDTO, 0, len(pv.Places)), Cards: pv.Cards}
	for _, p := range pv.Places {
		if p.User != 0 {
			out.People++
			continue
		}
		out.Places = append(out.Places, cardPlaceDTO{Title: p.Title})
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) postReportCard(w http.ResponseWriter, r *http.Request) {
	if h.api.ReportCards == nil {
		h.fail(w, domain.ErrTryLater)
		return
	}
	kind, id, err := cardSubject(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Pin      bool    `json:"pin"`
		LabelIDs []int64 `json:"labelIds"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	res, err := h.api.ReportCards.Post(r.Context(), kind, id, in.LabelIDs, in.Pin, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"chats": res.Chats, "replaced": res.Replaced})
}
