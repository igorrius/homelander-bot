package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Pending requests to join the community's groups (#391): who asked, how far they got with the registration form,
// and letting them in or declining from the panel. Operators too: the routes are in the /chats area.

func registerJoinRequests(h handlerCtx, routes map[string]http.HandlerFunc) {
	routes["GET /api/v1/admin/chats/join-requests"] = h.listJoinRequests
	routes["POST /api/v1/admin/chats/join-requests/{id}/approve"] = h.chatAction(func(ctx context.Context, id int64, a domain.Actor) error {
		return h.api.Chats.DecideJoinRequest(ctx, id, true, a)
	})
	routes["POST /api/v1/admin/chats/join-requests/{id}/decline"] = h.chatAction(func(ctx context.Context, id int64, a domain.Actor) error {
		return h.api.Chats.DecideJoinRequest(ctx, id, false, a)
	})
}

type joinRequestDTO struct {
	ID          int64        `json:"id"`
	ChatID      int64        `json:"chatId"`
	ChatTitle   string       `json:"chatTitle"`
	Name        string       `json:"name"`
	Username    string       `json:"username"`
	RequestedAt time.Time    `json:"requestedAt"`
	FormShownAt *time.Time   `json:"formShownAt"`
	OpenedAt    *time.Time   `json:"formOpenedAt"`
	Stage       string       `json:"stage"`
	User        *listUserDTO `json:"user"`
}

func (h handlerCtx) listJoinRequests(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Chats.JoinRequests(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]joinRequestDTO, 0, len(list))
	for _, v := range list {
		d := joinRequestDTO{ID: v.ID, ChatID: v.ChatID, ChatTitle: v.ChatTitle, Name: v.Name, Username: v.Username,
			RequestedAt: v.At, FormShownAt: v.FormShownAt, OpenedAt: v.FormOpenedAt, Stage: string(v.Stage)}
		if v.User != nil {
			d.User = &listUserDTO{ID: v.User.ID, FirstName: v.User.FirstName, LastName: v.User.LastName, Status: string(v.User.Status)}
		}
		items = append(items, d)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
