package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// appealDTO is an appeal as admins see it.
type appealDTO struct {
	ID        int64              `json:"id"`
	Via       string             `json:"via"`
	State     domain.AppealState `json:"state"`
	Text      string             `json:"text"`
	Answer    string             `json:"answer"`
	CreatedAt time.Time          `json:"createdAt"`
	DecidedAt *time.Time         `json:"decidedAt"`
	DecidedBy *userRef           `json:"decidedBy"`
	// Delivery is how the decision reached the person ('' before a decision).
	Delivery domain.OutboxState `json:"delivery"`
}

func toAppeal(r *http.Request, n *namer, a domain.PenaltyAppeal) appealDTO {
	d := appealDTO{ID: a.ID, Via: a.Via, State: a.State, Text: a.Text, Answer: a.Answer, CreatedAt: a.CreatedAt,
		DecidedAt: a.DecidedAt}
	if a.DecidedBy != nil {
		d.DecidedBy = &userRef{ID: *a.DecidedBy, Name: n.userName(r.Context(), *a.DecidedBy)}
	}
	return d
}

func (h handlerCtx) listAppeals(w http.ResponseWriter, r *http.Request) {
	limit, offset := pageOf(r)
	vs, total, open, err := h.api.Penalties.Appeals(r.Context(), limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	type rowDTO struct {
		Appeal  appealDTO  `json:"appeal"`
		Penalty penaltyDTO `json:"penalty"`
	}
	out := make([]rowDTO, 0, len(vs))
	for _, v := range vs {
		out = append(out, rowDTO{Appeal: toAppeal(r, n, v.PenaltyAppeal), Penalty: h.toPenalty(r, n, v.Penalty, nil)})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total, "open": open})
}

func (h handlerCtx) decideAppeal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Accept bool   `json:"accept"`
		Answer string `json:"answer"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	ap, err := h.api.Penalties.DecideAppeal(r.Context(), id, in.Accept, in.Answer, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toAppeal(r, n, ap))
}
