package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerPersonNotes adds the staff note on a person's card (people.notes).
func registerPersonNotes(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/users/{id}/note"] = adminRoute{domain.PermPeopleNotes, h.personNote}
	routes["PUT /api/v1/admin/users/{id}/note"] = adminRoute{domain.PermPeopleNotes, h.setPersonNote}
}

type personNoteDTO struct {
	Body      string     `json:"body"`
	UpdatedBy *userRef   `json:"updatedBy"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func (h handlerCtx) writeNote(w http.ResponseWriter, r *http.Request, note domain.PersonNote) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	d := personNoteDTO{Body: note.Body, UpdatedBy: n.ref(r.Context(), note.UpdatedBy)}
	if !note.UpdatedAt.IsZero() {
		d.UpdatedAt = &note.UpdatedAt
	}
	WriteJSON(w, http.StatusOK, d)
}

func (h handlerCtx) personNote(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	note, err := h.api.Users.Note(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeNote(w, r, note)
}

func (h handlerCtx) setPersonNote(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	note, err := h.api.Users.SetNote(r.Context(), id, in.Body, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeNote(w, r, note)
}
