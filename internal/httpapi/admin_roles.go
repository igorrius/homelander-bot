package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The role endpoints (roles and access, spec §8): the list of roles for every staff page, and roles given and taken
// on a person's card. The role service checks the rules (no escalation, nobody but an Administrator changes their own
// roles, the last Administrator stays). The role editor (stage 2) creates, changes and deletes roles under the same service.
func registerRoles(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Roles == nil {
		return
	}
	routes["GET /api/v1/admin/roles"] = adminRoute{domain.PermStaff, h.listRoles}
	routes["GET /api/v1/admin/permissions"] = adminRoute{domain.PermStaff, h.listPermissions}
	routes["POST /api/v1/admin/roles"] = adminRoute{domain.PermRolesManage, h.createRole}
	routes["PATCH /api/v1/admin/roles/{id}"] = adminRoute{domain.PermRolesManage, h.updateRole}
	routes["DELETE /api/v1/admin/roles/{id}"] = adminRoute{domain.PermRolesManage, h.deleteRole}
	routes["GET /api/v1/admin/roles/{id}/holders"] = adminRoute{domain.PermPeopleView, h.roleHolders}
	routes["POST /api/v1/admin/users/{id}/roles"] = adminRoute{domain.PermRolesAssign, h.assignRole}
	routes["DELETE /api/v1/admin/users/{id}/roles/{roleId}"] = adminRoute{domain.PermRolesAssign, h.unassignRole}
}

// roleDTO is a role as the panel lists it. Automatic marks Residents: every resident holds it, so holders counts the
// residents and the holders list is empty; nobody gives or takes it.
type roleDTO struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	System      bool     `json:"system"`
	Automatic   bool     `json:"automatic"`
	Permissions []string `json:"permissions"`
	Holders     int      `json:"holders"`
	LabelID     *int64   `json:"labelId"`
}

func toRoleDTO(v domain.RoleView) roleDTO {
	perms := make([]string, 0, len(v.Permissions))
	for _, p := range v.Permissions {
		perms = append(perms, string(p))
	}
	return roleDTO{v.ID, v.Key, v.Name, v.Description, v.System, v.Automatic(), perms, v.Holders, v.LabelID}
}

// roleRefDTO is a role as a person's card and /me name it.
type roleRefDTO struct {
	ID   int64  `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	// Until is when the person stops holding the role by itself; absent: never.
	Until *time.Time `json:"until,omitempty"`
}

func toRoleRefs(rs []domain.RoleRef) []roleRefDTO {
	out := make([]roleRefDTO, 0, len(rs))
	for _, r := range rs {
		out = append(out, roleRefDTO{r.ID, r.Key, r.Name, r.Until})
	}
	return out
}

func (h handlerCtx) listRoles(w http.ResponseWriter, r *http.Request) {
	views, err := h.api.Roles.Views(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]roleDTO, 0, len(views))
	for _, v := range views {
		out = append(out, toRoleDTO(v))
	}
	WriteJSON(w, http.StatusOK, out)
}

// permissionDTO is one catalog key as the role editor shows it. A core key's name and description are panel texts;
// a module's permission (group "module") carries its module and its names from the module's manifest.
type permissionDTO struct {
	Key         string            `json:"key"`
	Group       string            `json:"group"`
	Risk        bool              `json:"risk"`
	Implies     []string          `json:"implies"`
	Module      string            `json:"module,omitempty"`
	ModuleName  map[string]string `json:"moduleName,omitempty"`
	Name        map[string]string `json:"name,omitempty"`
	Description map[string]string `json:"description,omitempty"`
}

func (h handlerCtx) listPermissions(w http.ResponseWriter, r *http.Request) {
	modules, err := domain.ModulePermissionCatalog(r.Context(), h.api.Roles.R)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]permissionDTO, 0, len(domain.PermissionCatalog)+len(modules))
	for _, d := range domain.PermissionCatalog {
		implies := make([]string, 0, len(d.Implies))
		for _, p := range d.Implies {
			implies = append(implies, string(p))
		}
		out = append(out, permissionDTO{Key: string(d.Key), Group: d.Group, Risk: d.Risk, Implies: implies})
	}
	for _, p := range modules {
		out = append(out, permissionDTO{Key: string(p.Key), Group: "module", Risk: p.Risk, Implies: []string{},
			Module: p.Module, ModuleName: p.ModuleName, Name: p.Name, Description: p.Description})
	}
	WriteJSON(w, http.StatusOK, out)
}

// roleBody is what the editor sends for a role.
type roleBody struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Permissions []domain.Permission `json:"permissions"`
}

// writeRole answers with the role as the list shows it.
func (h handlerCtx) writeRole(w http.ResponseWriter, r *http.Request, id int64, status int) {
	views, err := h.api.Roles.Views(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, v := range views {
		if v.ID == id {
			WriteJSON(w, status, toRoleDTO(v))
			return
		}
	}
	h.fail(w, domain.ErrNotFound)
}

func (h handlerCtx) createRole(w http.ResponseWriter, r *http.Request) {
	var in roleBody
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	role, err := h.api.Roles.Create(r.Context(), domain.RoleInput{Name: in.Name, Description: in.Description,
		Permissions: in.Permissions}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeRole(w, r, role.ID, http.StatusCreated)
}

func (h handlerCtx) updateRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in roleBody
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Roles.Update(r.Context(), id, domain.RoleInput{Name: in.Name, Description: in.Description,
		Permissions: in.Permissions}, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeRole(w, r, id, http.StatusOK)
}

func (h handlerCtx) deleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Roles.Delete(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// roleHolders lists everyone who holds the role, named as the viewer may see them. For Residents (automatic) the list
// is empty: every resident holds it, and GET /admin/roles counts them.
func (h handlerCtx) roleHolders(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	users, err := h.api.Roles.Holders(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	viewer, _ := CurrentUser(r)
	type holder struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	out := make([]holder, 0, len(users))
	for _, u := range users {
		out = append(out, holder{u.ID, domain.DisplayName(viewer, u), string(u.Status)})
	}
	WriteJSON(w, http.StatusOK, out)
}

// assignRole gives the person the role of the body {"roleId": …, "until": …} and answers with their card. Without
// until (or null) the role has no end; for a role the person holds, only its end changes.
func (h handlerCtx) assignRole(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		RoleID int64      `json:"roleId"`
		Until  *time.Time `json:"until"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if in.RoleID <= 0 {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"roleId": "required"}})
		return
	}
	if err := h.api.Roles.Assign(r.Context(), id, in.RoleID, in.Until, h.actor(r)); err != nil {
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
