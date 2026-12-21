package httpapi

import (
	"net/http"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// mergePreview says what merging the duplicate {id} into ?into= would do (#497), without doing it.
func (h handlerCtx) mergePreview(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	into, err := strconv.ParseInt(r.URL.Query().Get("into"), 10, 64)
	if err != nil || into <= 0 {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"into": "invalid"}})
		return
	}
	rep, err := h.api.Users.MergePreview(r.Context(), id, into, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, maskMerge(r, rep))
}

// mergeUser merges the duplicate {id} into {"into": id} and returns what it did.
func (h handlerCtx) mergeUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Into int64 `json:"into"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	rep, err := h.api.Users.Merge(r.Context(), id, in.Into, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, maskMerge(r, rep))
}

// maskMerge masks the phones of a merge report for a viewer without people.contacts.
func maskMerge(r *http.Request, rep domain.MergeReport) domain.MergeReport {
	viewer, _ := CurrentUser(r)
	rep.From.Phone = domain.MaskIfPhone(viewer, rep.From.Phone)
	rep.Into.Phone = domain.MaskIfPhone(viewer, rep.Into.Phone)
	return rep
}
