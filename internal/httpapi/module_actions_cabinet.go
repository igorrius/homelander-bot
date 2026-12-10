package httpapi

import (
	"errors"
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerActionsCabinet adds the module actions a resident may use (#238): the cabinet draws a widget per module
// from them, and calls go through the same core checks as the bot's /services.
func registerActionsCabinet(h handlerCtx) {
	if h.api.Runtime == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/actions", RequireUser(http.HandlerFunc(h.myActions)))
	m.Handle("POST /api/v1/me/actions/{module}/{action}", RequireUser(http.HandlerFunc(h.runMyAction)))
}

// myActions lists the actions the signed-in person may use now, in module order.
func (h handlerCtx) myActions(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	views, err := h.api.Runtime.ActionsFor(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, views)
}

// runMyAction runs an action for the signed-in person: 403 action_forbidden without access (checked here, whatever
// the page showed), 404 action_unavailable for a module or action that is not there or switched off; otherwise the
// result, whose error says cooldown, limited, failed or timeout.
func (h handlerCtx) runMyAction(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	res, err := h.api.Runtime.RunAction(r.Context(), r.PathValue("module"), r.PathValue("action"), u.ID, domain.ActionSurfaceCabinet)
	switch {
	case errors.Is(err, domain.ErrActionForbidden):
		WriteError(w, http.StatusForbidden, "action_forbidden")
	case errors.Is(err, domain.ErrActionUnavailable):
		WriteError(w, http.StatusNotFound, "action_unavailable")
	case err != nil:
		h.fail(w, err)
	default:
		WriteJSON(w, http.StatusOK, res)
	}
}
