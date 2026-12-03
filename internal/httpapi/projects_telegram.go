package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The status message in the chats and the project's updates (projects design §9). Every route is the team's and
// the admins' (projectManageRoutes) and the cabinet's (registerProjectsTelegram, through CabinetUser); the domain
// decides who may do what.

func (h handlerCtx) telegramRoutes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /{id}/status":   h.projectStatus,
		"POST /{id}/status":  h.postProjectStatus,
		"GET /{id}/updates":  h.projectUpdates,
		"POST /{id}/updates": h.postProjectUpdate,
	}
}

// registerProjectsTelegram adds the cabinet's routes of this file, each seeing the person as CabinetUser does.
func registerProjectsTelegram(h handlerCtx) {
	m := h.s.API()
	for route, fn := range h.telegramRoutes() {
		method, path, _ := strings.Cut(route, " ")
		m.Handle(method+" /api/v1/projects"+path, RequireUser(asCabinetUser(fn)))
	}
}

type statusButtonDTO struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

type statusPostDTO struct {
	At    time.Time `json:"at"`
	By    string    `json:"by"`
	Pin   bool      `json:"pin"`
	Chats int       `json:"chats"`
	Final bool      `json:"final"`
}

// projectStatus is the status message as it would be posted now (Telegram HTML) and the current posting.
func (h handlerCtx) projectStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	info, err := h.api.Projects.Status(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	buttons := []statusButtonDTO{}
	for _, row := range info.Message.Keyboard {
		for _, b := range row {
			buttons = append(buttons, statusButtonDTO{b.Text, b.URL})
		}
	}
	out := map[string]any{"text": info.Message.Text, "buttons": buttons, "posted": nil}
	if sp := info.Post; sp != nil {
		n, err := newNamer(r.Context(), h.api)
		if err != nil {
			h.fail(w, err)
			return
		}
		by := ""
		if sp.PostedBy != nil {
			by = n.userName(r.Context(), *sp.PostedBy)
		}
		out["posted"] = statusPostDTO{At: sp.PostedAt, By: by, Pin: sp.Pin, Chats: info.Chats, Final: sp.FinalAt != nil}
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) postProjectStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Pin bool `json:"pin"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	chats, err := h.api.Projects.PostStatus(r.Context(), id, in.Pin, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"chats": chats})
}

// projectUpdates lists a project's updates for anyone who sees it; none while the Feed is off.
func (h handlerCtx) projectUpdates(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	posts, err := h.api.Projects.Updates(r.Context(), id, u)
	if err != nil {
		h.fail(w, err)
		return
	}
	a := authors{h, map[int64]string{}}
	items := make([]cabinetPostDTO, 0, len(posts))
	for _, p := range posts {
		items = append(items, a.post(r.Context(), p))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h handlerCtx) postProjectUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Body      string  `json:"body"`
		LabelIDs  []int64 `json:"labelIds"`
		Important bool    `json:"important"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	p, err := h.api.Projects.PostUpdate(r.Context(), id, domain.UpdateInput{Body: in.Body, LabelIDs: in.LabelIDs, Important: in.Important}, u, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, authors{h, map[int64]string{}}.post(r.Context(), p))
}
