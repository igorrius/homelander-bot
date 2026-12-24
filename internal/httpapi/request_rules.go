package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Rules that open requests from modules' events (spec 2026-12-15 §9.3), for people with requests.manage.

type requestRuleDTO struct {
	domain.RequestRule
	FiredAt   *time.Time `json:"firedAt"`
	LastError string     `json:"lastError"`
}

func toRequestRule(x domain.RequestRule) requestRuleDTO {
	if x.Until == nil {
		x.Until = []domain.RuleCondition{}
	}
	return requestRuleDTO{RequestRule: x, FiredAt: x.FiredAt, LastError: x.LastError}
}

func (h handlerCtx) saveRequestRule(w http.ResponseWriter, r *http.Request) {
	id, err := optionalPathID(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in domain.RequestRule
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	in.ID = id
	x, err := h.api.Requests.SaveRule(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestRule(x))
}

func (h handlerCtx) deleteRequestRule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Requests.DeleteRule(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) tryRequestRule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rule    domain.RequestRule `json:"rule"`
		Payload json.RawMessage    `json:"payload"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	out, err := h.api.Requests.TryRule(r.Context(), in.Rule, in.Payload)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
