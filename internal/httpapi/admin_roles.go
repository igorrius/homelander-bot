package httpapi

import (
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The role endpoints (roles and access, spec §8): the list of roles for every staff page, and roles given and taken
// on a person's card. The role service checks the rules (no escalation, nobody changes their own roles, the last
// Administrator stays). The role editor (stage 2) builds on these.
func registerRoles(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Roles == nil {
		return
	}
	routes["GET /api/v1/admin/roles"] = adminRoute{domain.PermStaff, h.listRoles}
	routes["POST /api/v1/admin/users/{id}/roles"] = adminRoute{domain.PermRolesAssign, h.assignRole}
	routes["DELETE /api/v1/admin/users/{id}/roles/{roleId}"] = adminRoute{domain.PermRolesAssign, h.unassignRole}
}

type roleDTO struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	System      bool     `json:"system"`
	Permissions []string `json:"permissions"`
}

// roleRefDTO is a role as a person's card and /me name it.
type roleRefDTO struct {
	ID   int64  `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

func toRoleRefs(rs []domain.RoleRef) []roleRefDTO {
	out := make([]roleRefDTO, 0, len(rs))
	for _, r := range rs {
		out = append(out, roleRefDTO{r.ID, r.Key, r.Name})
	}
	return out
}

func (h handlerCtx) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.api.Roles.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]roleDTO, 0, len(roles))
	for _, x := range roles {
		perms := make([]string, 0, len(x.Permissions))
		for _, p := range x.Permissions {
			perms = append(perms, string(p))
		}
		out = append(out, roleDTO{x.ID, x.Key, x.Name, x.Description, x.System, perms})
	}
	WriteJSON(w, http.StatusOK, out)
}

// assignRole gives the person the role of the body {"roleId": …} and answers with their card.
func (h handlerCtx) assignRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		RoleID int64 `json:"roleId"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if in.RoleID <= 0 {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"roleId": "required"}})
		return
	}
	if err := h.api.Roles.Assign(r.Context(), id, in.RoleID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}

// unassignRole takes the role from the person, which ends their sessions, and answers with their card.
func (h handlerCtx) unassignRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	roleID, err := pathID(r, "roleId")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Roles.Unassign(r.Context(), id, roleID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeCard(w, r, id, http.StatusOK)
}
