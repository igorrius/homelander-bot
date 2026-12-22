package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerCommunityLife adds the Overview's "Community life" cards and the list behind one of its numbers.
func registerCommunityLife(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Life == nil {
		return
	}
	routes["GET /api/v1/admin/community/life"] = adminRoute{domain.PermStaff, h.communityLife}
	routes["GET /api/v1/admin/community/unregistered"] = adminRoute{domain.PermPeopleView, h.unregisteredWriters}
}

// communityLife serves the cards the person may see: each needs the permission of the page it links to.
func (h handlerCtx) communityLife(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	out, err := h.api.Life.Get(r.Context(), h.reportLocale(r), domain.LifeParts{Registration: u.Can(domain.PermReportsView),
		Chats: true, Vehicles: u.Can(domain.PermVehiclesManage), Requests: u.Can(domain.PermRequestsWork)})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

type unregisteredDTO struct {
	Name string `json:"name"`
	// Username is a contact: null without people.contacts.
	Username   *string   `json:"username"`
	ChatIDs    []int64   `json:"chatIds"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}

// unregisteredWriters lists who writes in the chats without being registered.
func (h handlerCtx) unregisteredWriters(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Life.UnregisteredWriters(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	out := make([]unregisteredDTO, 0, len(list))
	for _, p := range list {
		d := unregisteredDTO{Name: p.Name, ChatIDs: p.ChatIDs, LastSeenAt: p.LastSeenAt}
		if u.Can(domain.PermPeopleContacts) {
			d.Username = &p.Username
		}
		out = append(out, d)
	}
	WriteJSON(w, http.StatusOK, out)
}
