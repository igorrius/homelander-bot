package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Guest passes (#412). A person who may issue some type does it in their cabinet (/me/guest-passes); holders of
// people.manage see everyone's passes and revoke any; holders of roles.manage make the types. The one-time link is in
// the answer to the issue only.

func registerGuestPassesCabinet(h handlerCtx) {
	if h.api.Guests == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/guest-passes", RequireUser(http.HandlerFunc(h.myGuestPasses)))
	m.Handle("POST /api/v1/me/guest-passes", RequireUser(http.HandlerFunc(h.issueGuestPass)))
	m.Handle("PATCH /api/v1/me/guest-passes/{id}", RequireUser(http.HandlerFunc(h.patchGuestPass)))
	m.Handle("DELETE /api/v1/me/guest-passes/{id}", RequireUser(http.HandlerFunc(h.revokeGuestPass)))
}

func registerGuestPassesAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Guests == nil {
		return
	}
	routes["GET /api/v1/admin/guest-passes"] = adminRoute{domain.PermPeopleManage, h.listGuestPasses}
	routes["DELETE /api/v1/admin/guest-passes/{id}"] = adminRoute{domain.PermPeopleManage, h.revokeGuestPass}
	routes["GET /api/v1/admin/guest-pass-types"] = adminRoute{domain.PermStaff, h.listGuestPassTypes}
	routes["POST /api/v1/admin/guest-pass-types"] = adminRoute{domain.PermRolesManage, h.createGuestPassType}
	routes["PUT /api/v1/admin/guest-pass-types/{id}"] = adminRoute{domain.PermRolesManage, h.updateGuestPassType}
	routes["DELETE /api/v1/admin/guest-pass-types/{id}"] = adminRoute{domain.PermRolesManage, h.deleteGuestPassType}
}

// guestPassDTO is a pass without its link. The phone is the one the issuer typed ("" when none): the issuer sees it,
// others masked without people.contacts.
type guestPassDTO struct {
	ID        int64         `json:"id"`
	Type      string        `json:"type"`
	Note      string        `json:"note"`
	Phone     string        `json:"phone"`
	Issuer    personRefDTO  `json:"issuer"`
	Guest     *personRefDTO `json:"guest"`
	Status    string        `json:"status"`
	EndReason string        `json:"endReason,omitempty"`
	CreatedAt time.Time     `json:"createdAt"`
	StartsAt  time.Time     `json:"startsAt"`
	EndsAt    time.Time     `json:"endsAt"`
	// LongestEnd is how late the end may be moved.
	LongestEnd time.Time  `json:"longestEnd"`
	EndedAt    *time.Time `json:"endedAt,omitempty"`
}

func (h handlerCtx) guestPass(r *http.Request, n *namer, g domain.GuestPass) (guestPassDTO, error) {
	longest, err := h.api.Guests.LongestEnd(r.Context(), g)
	if err != nil {
		return guestPassDTO{}, err
	}
	d := guestPassDTO{ID: g.ID, Type: g.TypeName, Note: g.Note, Phone: g.Phone,
		Issuer: personRefDTO{g.IssuedBy, n.userName(r.Context(), g.IssuedBy)}, Status: string(g.Status), EndReason: string(g.EndReason),
		CreatedAt: g.CreatedAt, StartsAt: g.StartsAt, EndsAt: g.EndsAt, LongestEnd: longest, EndedAt: g.EndedAt}
	if u, _ := CurrentUser(r); u.ID != g.IssuedBy {
		d.Phone, _ = n.contacts(g.Phone, "")
	}
	if g.GuestID != nil {
		d.Guest = &personRefDTO{*g.GuestID, n.userName(r.Context(), *g.GuestID)}
	}
	// A pass whose time is over shows ended before the sweep closes it: it works no more.
	if g.Status != domain.GuestPassEnded && !g.LiveAt(h.api.Guests.Now()) {
		d.Status, d.EndReason, d.EndedAt = string(domain.GuestPassEnded), string(domain.GuestPassTimeOver), &g.EndsAt
	}
	return d, nil
}

func (h handlerCtx) guestPassList(r *http.Request, list []domain.GuestPass) ([]guestPassDTO, error) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		return nil, err
	}
	out := make([]guestPassDTO, 0, len(list))
	for _, g := range list {
		d, err := h.guestPass(r, n, g)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

type issuableTypeDTO struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MaxHours    int    `json:"maxHours"`
	MaxActive   int    `json:"maxActive"`
	// Left is how many more live passes of the type the person may have; null: no limit.
	Left *int `json:"left"`
	// Places are where a guest whose phone was typed may just scan the QR code.
	Places []string `json:"places"`
}

// myGuestPasses lists the types the person may issue now and the passes they issued.
func (h handlerCtx) myGuestPasses(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	types, err := h.api.Guests.Issuable(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	mine, err := h.api.Guests.Mine(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	passes, err := h.guestPassList(r, mine)
	if err != nil {
		h.fail(w, err)
		return
	}
	places := map[int64][]string{}
	if h.api.Doors != nil {
		if places, err = h.api.Doors.GuestPlaces(r.Context(), u.ID, types); err != nil {
			h.fail(w, err)
			return
		}
	}
	out := make([]issuableTypeDTO, 0, len(types))
	for _, t := range types {
		out = append(out, issuableTypeDTO{t.ID, t.Name, t.Description, t.MaxHours, t.MaxActive, t.Left, append([]string{}, places[t.ID]...)})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"types": out, "passes": passes})
}

func (h handlerCtx) issueGuestPass(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TypeID   int64      `json:"typeId"`
		Note     string     `json:"note"`
		Phone    string     `json:"phone"`
		StartsAt *time.Time `json:"startsAt"`
		Hours    int        `json:"hours"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	g, link, err := h.api.Guests.Issue(r.Context(), domain.NewGuestPass{TypeID: in.TypeID, Note: in.Note, Phone: in.Phone,
		StartsAt: in.StartsAt, Hours: in.Hours}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.guestPassList(r, []domain.GuestPass{g})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"pass": d[0], "link": link})
}

func (h handlerCtx) patchGuestPass(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		EndsAt time.Time `json:"endsAt"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	g, err := h.api.Guests.SetEnd(r.Context(), id, in.EndsAt, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.guestPassList(r, []domain.GuestPass{g})
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, d[0])
}

func (h handlerCtx) revokeGuestPass(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Guests.Revoke(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listGuestPasses lists everyone's passes, newest first: the live ones, or with ended=true the ended ones.
func (h handlerCtx) listGuestPasses(w http.ResponseWriter, r *http.Request) {
	limit, offset := page(r)
	list, total, err := h.api.Guests.List(r.Context(), r.URL.Query().Get("ended") != "true", limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	out, err := h.guestPassList(r, list)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

// guestPassTypeDTO is a type with how many of its passes live.
type guestPassTypeDTO struct {
	domain.GuestPassType
	Active int `json:"active"`
}

func (h handlerCtx) listGuestPassTypes(w http.ResponseWriter, r *http.Request) {
	views, err := h.api.Guests.TypeViews(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]guestPassTypeDTO, 0, len(views))
	for _, v := range views {
		out = append(out, guestPassTypeDTO(v))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) saveGuestPassType(w http.ResponseWriter, r *http.Request, id int64, status int) {
	var in domain.GuestPassType
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	in.ID = id
	t, err := h.api.Guests.SaveType(r.Context(), in, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, status, t)
}

func (h handlerCtx) createGuestPassType(w http.ResponseWriter, r *http.Request) {
	h.saveGuestPassType(w, r, 0, http.StatusCreated)
}

func (h handlerCtx) updateGuestPassType(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.saveGuestPassType(w, r, id, http.StatusOK)
}

func (h handlerCtx) deleteGuestPassType(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = h.api.Guests.DeleteType(r.Context(), id, h.actor(r))
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
