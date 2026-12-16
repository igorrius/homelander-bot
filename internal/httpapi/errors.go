package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const maxJSONBody = 64 << 10

// errBadRequest marks a body that is not the expected JSON.
var errBadRequest = errors.New("bad_request")

// decode reads a JSON body of at most 64 KiB, refusing unknown fields.
func decode(r *http.Request, v any) error { return decodeLimit(r, v, maxJSONBody) }

// decodeLimit is decode with a body cap of n bytes.
func decodeLimit(r *http.Request, v any, n int64) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, n))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errBadRequest
	}
	return nil
}

// writeDomainError maps service errors to API error responses.
func writeDomainError(w http.ResponseWriter, log *slog.Logger, err error) {
	var ve *domain.ValidationError
	var cr *domain.ConsentRequiredError
	var pe *domain.ProcessError
	switch {
	case errors.As(err, &pe):
		// A request process that can't be published: every problem, each naming its node or edge for the canvas.
		WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{"code": "invalid_process",
			"problems": pe.Problems}})
	case errors.As(err, &cr):
		// The client shows the text (GET /api/v1/me/consents/{purpose}), records consent and tries again.
		WriteJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "consent_required",
			"details": map[string]string{"purpose": cr.Purpose, "documentId": strconv.FormatInt(cr.Document.ID, 10),
				"renewal": strconv.FormatBool(cr.Renewal)}}})
	case errors.As(err, &ve):
		body := map[string]any{"code": "validation", "fields": ve.Fields}
		if len(ve.Details) > 0 {
			body["details"] = ve.Details
		}
		WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": body})
	case errors.Is(err, errBadRequest):
		WriteError(w, http.StatusBadRequest, "bad_request")
	case errors.Is(err, domain.ErrNeedsLogin):
		WriteError(w, http.StatusUnauthorized, "needs_login")
	case errors.Is(err, domain.ErrResidentsOnly):
		WriteError(w, http.StatusForbidden, "residents_only")
	case errors.Is(err, domain.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, domain.ErrLastAdmin):
		WriteError(w, http.StatusConflict, "last_admin")
	case errors.Is(err, domain.ErrFirstAdmin):
		WriteError(w, http.StatusConflict, "first_admin")
	case errors.Is(err, domain.ErrPollClosed):
		WriteError(w, http.StatusConflict, "poll_closed")
	case errors.Is(err, domain.ErrProjectFinished):
		WriteError(w, http.StatusConflict, "project_finished")
	case errors.Is(err, domain.ErrProjectDraft):
		WriteError(w, http.StatusConflict, "project_draft")
	case errors.Is(err, domain.ErrNotPending):
		WriteError(w, http.StatusConflict, "contribution_not_pending")
	case errors.Is(err, domain.ErrNotConfirmed):
		WriteError(w, http.StatusConflict, "contribution_not_confirmed")
	case errors.Is(err, domain.ErrCollectionOff):
		WriteError(w, http.StatusConflict, "collection_off")
	case errors.Is(err, domain.ErrProjectHasMoney):
		WriteError(w, http.StatusConflict, "project_has_contributions")
	case errors.Is(err, domain.ErrExpensesOff):
		WriteError(w, http.StatusConflict, "expenses_off")
	case errors.Is(err, domain.ErrExpenseDeleted):
		WriteError(w, http.StatusConflict, "expense_deleted")
	case errors.Is(err, domain.ErrProjectHasExpenses):
		WriteError(w, http.StatusConflict, "project_has_expenses")
	case errors.Is(err, domain.ErrJoinRequestGone):
		WriteError(w, http.StatusConflict, "join_request_gone")
	case errors.Is(err, domain.ErrNoInviteRights):
		WriteError(w, http.StatusConflict, "bot_no_invite_rights")
	case errors.Is(err, domain.ErrCallClosed):
		WriteError(w, http.StatusConflict, "call_closed")
	case errors.Is(err, domain.ErrConflict):
		WriteError(w, http.StatusConflict, "conflict")
	case errors.Is(err, domain.ErrForbidden):
		WriteError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, domain.ErrRateLimited):
		WriteError(w, http.StatusTooManyRequests, "rate_limited")
	case errors.Is(err, domain.ErrTryLater):
		WriteError(w, http.StatusServiceUnavailable, "try_later")
	case errors.Is(err, domain.ErrReportBusy):
		WriteError(w, http.StatusServiceUnavailable, "report_busy")
	case errors.Is(err, domain.ErrInvalidCode):
		WriteError(w, http.StatusUnauthorized, "invalid_code")
	case errors.Is(err, domain.ErrLinkOtherUser):
		WriteError(w, http.StatusConflict, "link_other_user")
	case errors.Is(err, domain.ErrTokenInvalid):
		WriteError(w, http.StatusUnprocessableEntity, "token_invalid")
	case errors.Is(err, domain.ErrChatNotAccepted):
		WriteError(w, http.StatusConflict, "chat_not_accepted")
	case errors.Is(err, domain.ErrModuleOff):
		WriteError(w, http.StatusNotFound, "module_disabled")
	case errors.Is(err, domain.ErrNotAppealable):
		WriteError(w, http.StatusConflict, "not_appealable")
	case errors.Is(err, domain.ErrOwned):
		WriteError(w, http.StatusConflict, "module_owned")
	case errors.Is(err, domain.ErrUnauthorized):
		WriteError(w, http.StatusUnauthorized, "unauthorized")
	default:
		log.Error("api error", "err", err)
		WriteError(w, http.StatusInternalServerError, "internal")
	}
}
