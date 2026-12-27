package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The invitations of people who aren't residents (roles and access, spec §6): an administrator invites a person
// with roles and premises and sends them the one-time link; the bot accepts it from the person's verified phone.
// The code is shown once, in the answer to the create; the list never carries it. A resident without Telegram is
// activated by hand from their invitation (#242). Every route is people.manage; the service checks roles.assign and
// the no-escalation rule for the roles an invitation names.
func registerInvitations(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Invitations == nil {
		return
	}
	manage := domain.PermPeopleManage
	routes["GET /api/v1/admin/invitations"] = adminRoute{manage, h.listInvitations}
	routes["POST /api/v1/admin/invitations"] = adminRoute{manage, h.createInvitation}
	routes["DELETE /api/v1/admin/invitations/{id}"] = adminRoute{manage, h.revokeInvitation}
	routes["POST /api/v1/admin/invitations/{id}/activate"] = adminRoute{manage, h.activateInvitation}
}

type invitationPremiseDTO struct {
	PremiseID int64 `json:"premiseId"`
	StatusID  int64 `json:"statusId"`
}

// personRefDTO names a person as the viewer may see them.
type personRefDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// invitationDTO is an invitation as the panel lists it: never its code nor its link. The phone is masked without
// people.contacts.
type invitationDTO struct {
	ID           int64                  `json:"id"`
	FirstName    string                 `json:"firstName"`
	LastName     string                 `json:"lastName"`
	Phone        string                 `json:"phone"`
	Roles        []roleRefDTO           `json:"roles"`
	Premises     []invitationPremiseDTO `json:"premises"`
	CreatedBy    personRefDTO           `json:"createdBy"`
	CreatedAt    time.Time              `json:"createdAt"`
	ExpiresAt    time.Time              `json:"expiresAt"`
	Status       string                 `json:"status"`
	AcceptedUser *personRefDTO          `json:"acceptedUser"`
	// AccessUntil is when the roles it gives end by themselves; absent: never.
	AccessUntil *time.Time `json:"accessUntil,omitempty"`
}

// invitationNames turns invitations into their DTOs, with role and people names read once per request.
type invitationNames struct {
	n     *namer
	roles map[int64]roleRefDTO
	now   time.Time
}

func (h handlerCtx) invitationNames(r *http.Request) (*invitationNames, error) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		return nil, err
	}
	out := &invitationNames{n: n, roles: map[int64]roleRefDTO{}, now: h.api.Invitations.Now()}
	if h.api.Roles != nil {
		views, err := h.api.Roles.Views(r.Context())
		if err != nil {
			return nil, err
		}
		for _, v := range views {
			out.roles[v.ID] = roleRefDTO{ID: v.ID, Key: v.Key, Name: v.Name}
		}
	}
	return out, nil
}

func (in *invitationNames) dto(r *http.Request, inv domain.Invitation) invitationDTO {
	phone, _ := in.n.contacts(inv.Phone, "")
	d := invitationDTO{ID: inv.ID, FirstName: inv.FirstName, LastName: inv.LastName, Phone: phone,
		Roles: make([]roleRefDTO, 0, len(inv.RoleIDs)), Premises: make([]invitationPremiseDTO, 0, len(inv.Premises)),
		CreatedBy: personRefDTO{inv.CreatedBy, in.n.userName(r.Context(), inv.CreatedBy)},
		CreatedAt: inv.CreatedAt, ExpiresAt: inv.ExpiresAt, Status: string(inv.Status), AccessUntil: inv.AccessUntil}
	for _, id := range inv.RoleIDs {
		if role, ok := in.roles[id]; ok {
			d.Roles = append(d.Roles, role)
		}
	}
	for _, p := range inv.Premises {
		d.Premises = append(d.Premises, invitationPremiseDTO{p.PremiseID, p.StatusID})
	}
	// An open invitation whose lifetime is over shows expired before the sweep closes it: nobody can accept it.
	if inv.Status == domain.InvitationOpen && !in.now.Before(inv.ExpiresAt) {
		d.Status = string(domain.InvitationExpired)
	}
	if inv.AcceptedUserID != nil {
		d.AcceptedUser = &personRefDTO{*inv.AcceptedUserID, in.n.userName(r.Context(), *inv.AcceptedUserID)}
	}
	return d
}

func (h handlerCtx) listInvitations(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Invitations.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	names, err := h.invitationNames(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]invitationDTO, 0, len(list))
	for _, inv := range list {
		out = append(out, names.dto(r, inv))
	}
	WriteJSON(w, http.StatusOK, out)
}

// createInvitation stores an invitation and answers with it and its one-time link, shown this once.
func (h handlerCtx) createInvitation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FirstName string                 `json:"firstName"`
		LastName  string                 `json:"lastName"`
		Phone     string                 `json:"phone"`
		RoleIDs   []int64                `json:"roleIds"`
		Premises  []invitationPremiseDTO `json:"premises"`
		Days      int                    `json:"days"`
		// AccessUntil ends the roles by itself; absent or null: never.
		AccessUntil *time.Time `json:"accessUntil"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	premises := make([]domain.InvitationPremise, 0, len(in.Premises))
	for _, p := range in.Premises {
		premises = append(premises, domain.InvitationPremise{PremiseID: p.PremiseID, StatusID: p.StatusID})
	}
	inv, code, err := h.api.Invitations.Create(r.Context(), domain.NewInvitation{FirstName: in.FirstName, LastName: in.LastName,
		Phone: in.Phone, RoleIDs: in.RoleIDs, Premises: premises, Days: in.Days, AccessUntil: in.AccessUntil}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	names, err := h.invitationNames(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"invitation": names.dto(r, inv),
		"link": h.api.Messenger.BotURL() + "?start=" + domain.InvitationStartPrefix + code})
}

func (h handlerCtx) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Invitations.Revoke(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// activateInvitation makes the account of a resident who can't use the bot (#242) and answers with their card.
func (h handlerCtx) activateInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, err := h.api.Invitations.ActivateWithoutMessenger(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, u.ID, http.StatusOK)
}
