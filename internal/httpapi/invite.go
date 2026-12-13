package httpapi

import (
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The invitation to join posted to chats (admin panel, Invite residents): GET is what the send dialog shows (the
// default text and the chats the ?labels= reach), POST posts it.

func registerInvite(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/invite/post"] = adminRoute{domain.PermInviteSend, h.invitePreview}
	routes["POST /api/v1/admin/invite/post"] = adminRoute{domain.PermInviteSend, h.postInvite}
}

func (h handlerCtx) invitePreview(w http.ResponseWriter, r *http.Request) {
	if h.api.Invites == nil {
		h.fail(w, domain.ErrTryLater)
		return
	}
	labels, err := labelsParam(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	pv, err := h.api.Invites.Preview(r.Context(), labels)
	if err != nil {
		h.fail(w, err)
		return
	}
	places := make([]cardPlaceDTO, 0, len(pv.Places))
	for _, p := range pv.Places {
		places = append(places, cardPlaceDTO{Title: p.Title})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"text": pv.Text, "places": places})
}

func (h handlerCtx) postInvite(w http.ResponseWriter, r *http.Request) {
	if h.api.Invites == nil {
		h.fail(w, domain.ErrTryLater)
		return
	}
	var in struct {
		Text     string  `json:"text"`
		Pin      bool    `json:"pin"`
		LabelIDs []int64 `json:"labelIds"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	n, err := h.api.Invites.Post(r.Context(), in.LabelIDs, in.Text, in.Pin, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"chats": n})
}
