package mcpserver

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The role tools (roles and access, spec §10), all under the roles scope. An agent reads roles and the permission
// catalog, makes and narrows roles at once and proposes the rest; it never gets people: a role says how many hold it,
// never who, and role_assign answers alike whether or not anyone has the phone. The Administrator role is never
// changed through an agent.

// errAdminRole is every role tool's answer about the Administrator role.
const errAdminRole = plainError("the Administrator role is never changed through an agent; an Administrator does it in the panel")

// errResidentsRole is the answer of role_delete, role_assign and role_unassign about the Residents role.
const errResidentsRole = plainError("the Residents role is held by every resident automatically: nobody gives, takes or deletes it; change only its permissions with role_save")

// unassignNote is role_unassign's answer, whoever has the phone.
const unassignNote = "If a person with this phone held the role, they no longer do."

type (
	roleOut struct {
		ID          int64    `json:"id"`
		Key         string   `json:"key" jsonschema:"never changes"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		System      bool     `json:"system" jsonschema:"true for the built-in roles: Administrator (key admin), which holds every permission and is never changed through you, and Residents (key resident), which every resident holds automatically and which takes only modules' ordinary (not risky) permissions"`
		Permissions []string `json:"permissions" jsonschema:"the keys the role grants (permission_catalog names them)"`
		Holders     int      `json:"holders" jsonschema:"how many active people hold it (for Residents: how many residents)"`
	}
	roleListOut struct {
		Roles []roleOut `json:"roles"`
	}
	roleGetIn struct {
		ID int64 `json:"id"`
	}
	roleGetOut struct {
		Role roleOut `json:"role"`
	}
	permissionOut struct {
		Key         string   `json:"key"`
		Group       string   `json:"group" jsonschema:"people, communication, work, system, or module for a module's own permission"`
		Risk        bool     `json:"risk" jsonschema:"a sensitive permission: adding it to a role alerts the administrators"`
		Implies     []string `json:"implies" jsonschema:"permissions it gives too"`
		Name        string   `json:"name"`
		Description string   `json:"description,omitempty"`
		Module      string   `json:"module,omitempty" jsonschema:"the module that declares it"`
	}
	permissionCatalogOut struct {
		Permissions []permissionOut `json:"permissions"`
	}
	roleSaveIn struct {
		ID          int64    `json:"id,omitempty" jsonschema:"the role to change; omit to create one"`
		Name        string   `json:"name"`
		Description string   `json:"description,omitempty"`
		Permissions []string `json:"permissions" jsonschema:"every permission key the role grants after the save (from permission_catalog)"`
		Note        string   `json:"note,omitempty" jsonschema:"why, for the admin, if it becomes a proposal"`
	}
	roleSaveOut struct {
		Role     *roleOut     `json:"role,omitempty" jsonschema:"the role as saved, when it changed at once"`
		Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when the change widens a role in use and waits for an admin"`
	}
	roleDeleteIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin, if it becomes a proposal"`
	}
	roleDeleteOut struct {
		Deleted  bool         `json:"deleted" jsonschema:"true when the role is gone"`
		Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when someone holds the role: deleting it waits for an admin"`
	}
	roleAssignIn struct {
		Phone  string `json:"phone" jsonschema:"the phone the admin gave you, in international form (+<country code> …)"`
		RoleID int64  `json:"role_id"`
		Until  string `json:"until,omitempty" jsonschema:"RFC 3339 time the role ends by itself, for temporary access; omit for a role with no end"`
		Note   string `json:"note,omitempty" jsonschema:"why, for the admin"`
	}
	roleAssignOut struct {
		Proposal proposalRef `json:"proposal"`
	}
	roleUnassignIn struct {
		Phone  string `json:"phone" jsonschema:"the phone the admin gave you, in international form (+<country code> …)"`
		RoleID int64  `json:"role_id"`
	}
	roleUnassignOut struct {
		Done bool   `json:"done"`
		Note string `json:"note"`
	}
)

func toRoleOut(v domain.RoleView) roleOut {
	perms := make([]string, 0, len(v.Permissions))
	for _, p := range v.Permissions {
		perms = append(perms, string(p))
	}
	return roleOut{ID: v.ID, Key: v.Key, Name: v.Name, Description: v.Description, System: v.System, Permissions: perms,
		Holders: v.Holders}
}

// roleView is the role with id as role_list shows it.
func (t tools) roleView(ctx context.Context, id int64) (roleOut, error) {
	views, err := t.d.Roles.Views(ctx)
	if err != nil {
		return roleOut{}, err
	}
	for _, v := range views {
		if v.ID == id {
			return toRoleOut(v), nil
		}
	}
	return roleOut{}, domain.ErrNotFound
}

// changeable loads the role a tool changes: Administrator is errAdminRole, and so is any other system role but
// Residents, whose permissions (only) change when save is set (errResidentsRole otherwise).
func (t tools) changeable(ctx context.Context, id int64, save bool) (domain.Role, error) {
	r, err := t.d.Roles.R.Roles.Get(ctx, id)
	if err != nil {
		return domain.Role{}, err
	}
	switch {
	case r.Automatic() && save:
	case r.Automatic():
		return domain.Role{}, errResidentsRole
	case r.System || r.Key == domain.RoleKeyAdmin:
		return domain.Role{}, errAdminRole
	}
	return r, nil
}

// roleError words what the role service refuses an Administrator's agent.
func roleError(err error) error {
	if errors.Is(err, domain.ErrForbidden) {
		return plainError("forbidden: an agent changes no roles of the admin who connected it, nobody deletes a role they hold, and an agent widens no role in use (propose it with role_save instead)")
	}
	return err
}

func perms(keys []string) []domain.Permission {
	out := make([]domain.Permission, 0, len(keys))
	for _, k := range keys {
		out = append(out, domain.Permission(k))
	}
	return out
}

// englishOrFirst picks a module's text: English, else the first language in sorted order.
func englishOrFirst(m map[string]string) string {
	if s, ok := m["en"]; ok {
		return s
	}
	if langs := slices.Sorted(maps.Keys(m)); len(langs) > 0 {
		return m[langs[0]]
	}
	return ""
}

func (t tools) addRoles(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "role_list", Description: "List the roles: named sets of permissions an admin gives to people. Each says how many active people hold it, never who. Administrator (system) holds every permission and is never changed through you. Residents (system, key resident) is held by every resident automatically: to let all residents use a module's function, add that module's ordinary permission to it with role_save."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (roleListOut, error) {
			views, err := d.Roles.Views(ctx)
			out := roleListOut{Roles: make([]roleOut, 0, len(views))}
			for _, v := range views {
				out.Roles = append(out.Roles, toRoleOut(v))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "role_get", Description: "Read one role: its permissions and how many active people hold it (never who)."},
		handler(t, func(ctx context.Context, _ domain.Actor, in roleGetIn) (roleGetOut, error) {
			r, err := t.roleView(ctx, in.ID)
			return roleGetOut{Role: r}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "permission_catalog", Description: "List every permission a role can grant: the core ones and those of installed modules (group module), with names, the permissions each implies, and risk (sensitive ones; adding one alerts the administrators)."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (permissionCatalogOut, error) {
			modules, err := domain.ModulePermissionCatalog(ctx, d.Roles.R)
			if err != nil {
				return permissionCatalogOut{}, err
			}
			out := permissionCatalogOut{Permissions: make([]permissionOut, 0, len(domain.PermissionCatalog)+len(modules))}
			for _, def := range domain.PermissionCatalog {
				implies := make([]string, 0, len(def.Implies))
				for _, p := range def.Implies {
					implies = append(implies, string(p))
				}
				tx := d.PermissionTexts[def.Key]
				name := tx.Name
				if name == "" {
					name = string(def.Key)
				}
				out.Permissions = append(out.Permissions, permissionOut{Key: string(def.Key), Group: def.Group, Risk: def.Risk,
					Implies: implies, Name: name, Description: tx.Description})
			}
			for _, p := range modules {
				out.Permissions = append(out.Permissions, permissionOut{Key: string(p.Key), Group: "module", Risk: p.Risk,
					Implies: []string{}, Name: englishOrFirst(p.Name), Description: englishOrFirst(p.Description), Module: p.Module})
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "role_save", Description: "Create a role (no id) or change one: its name, description and the full list of permissions it grants. Creating, renaming and narrowing happen at once; adding permissions to a role someone holds (or an open invitation or a pending role_assign names) is a proposal an admin applies in the panel: give them the admin_url. Residents keeps its name and description (what you send for them is ignored) and takes only modules' permissions that are not risky."},
		handler(t, func(ctx context.Context, a domain.Actor, in roleSaveIn) (roleSaveOut, error) {
			input := domain.RoleInput{Name: in.Name, Description: in.Description, Permissions: perms(in.Permissions)}
			if in.ID == 0 {
				r, err := d.Roles.Create(ctx, input, a)
				if err != nil {
					return roleSaveOut{}, roleError(err)
				}
				v, err := t.roleView(ctx, r.ID)
				return roleSaveOut{Role: &v}, err
			}
			if _, err := t.changeable(ctx, in.ID, true); err != nil {
				return roleSaveOut{}, err
			}
			widens, err := d.Roles.NeedsApproval(ctx, in.ID, input)
			if err != nil {
				return roleSaveOut{}, err
			}
			if widens {
				p, err := t.propose(ctx, domain.ProposalRoleSave, domain.RoleTarget(in.ID), domain.RoleSavePayload{RoleID: in.ID,
					Name: in.Name, Description: in.Description, Permissions: input.Permissions}, in.Note, a)
				if err != nil {
					return roleSaveOut{}, roleError(err)
				}
				return roleSaveOut{Proposal: &p}, nil
			}
			if _, err := d.Roles.Update(ctx, in.ID, input, a); err != nil {
				return roleSaveOut{}, roleError(err)
			}
			v, err := t.roleView(ctx, in.ID)
			return roleSaveOut{Role: &v}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "role_delete", Description: "Delete a role. A role nobody holds goes at once; deleting one someone holds (they would lose it) is a proposal an admin applies in the panel: give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in roleDeleteIn) (roleDeleteOut, error) {
			r, err := t.changeable(ctx, in.ID, false)
			if err != nil {
				return roleDeleteOut{}, err
			}
			holders, err := d.Roles.R.Roles.CountHolders(ctx, r.ID, false)
			if err != nil {
				return roleDeleteOut{}, err
			}
			if holders > 0 {
				p, err := t.propose(ctx, domain.ProposalRoleDelete, domain.RoleTarget(r.ID), domain.RoleDeletePayload{RoleID: r.ID}, in.Note, a)
				if err != nil {
					return roleDeleteOut{}, roleError(err)
				}
				return roleDeleteOut{Proposal: &p}, nil
			}
			if err := d.Roles.Delete(ctx, r.ID, a); err != nil {
				return roleDeleteOut{}, roleError(err)
			}
			return roleDeleteOut{Deleted: true}, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "role_assign", Description: "Ask to give a role to the person with a phone the admin gave you, for good or until a time (until), after which they stop holding it by themselves. For someone who holds the role already it changes when it ends: a new until, or no end without one. It is always a proposal: an admin sees who has the phone and applies or rejects it in the panel; give them the admin_url. The answer is the same whether or not anyone has the phone, and you never learn who it is."},
		handler(t, func(ctx context.Context, a domain.Actor, in roleAssignIn) (roleAssignOut, error) {
			// One reading of the phone for the payload and the target: every spelling of it is one proposal.
			phone, err := domain.NormalizePhone(in.Phone, d.Roles.Region)
			if err != nil {
				return roleAssignOut{}, inputError("phone must be a phone number, best in international form (+<country code> …)")
			}
			r, err := t.changeable(ctx, in.RoleID, false)
			if err != nil {
				return roleAssignOut{}, err
			}
			var until *time.Time
			if in.Until != "" {
				at, err := time.Parse(time.RFC3339, in.Until)
				if err != nil {
					return roleAssignOut{}, inputError("until must be an RFC 3339 time, such as 2026-12-31T18:00:00+02:00")
				}
				until = &at
			}
			target, err := d.Roles.AssignTarget(r.ID, phone)
			if err != nil {
				return roleAssignOut{}, err
			}
			p, err := t.propose(ctx, domain.ProposalRoleAssign, target, domain.RoleAssignPayload{RoleID: r.ID, Phone: phone, Until: until}, in.Note, a)
			if err != nil {
				return roleAssignOut{}, roleError(err)
			}
			// The answer is a proposalRef: no preview, no result; its summary has only the role and the masked phone.
			return roleAssignOut{Proposal: p}, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "role_unassign", Description: "Take a role from the person with a phone the admin gave you. It happens at once. The answer is the same whether or not anyone with the phone held the role."},
		handler(t, func(ctx context.Context, a domain.Actor, in roleUnassignIn) (roleUnassignOut, error) {
			phone, err := domain.NormalizePhone(in.Phone, d.Roles.Region)
			if err != nil {
				return roleUnassignOut{}, inputError("phone must be a phone number, best in international form (+<country code> …)")
			}
			if _, err := t.changeable(ctx, in.RoleID, false); err != nil {
				return roleUnassignOut{}, err
			}
			if err := d.Roles.UnassignByPhone(ctx, phone, in.RoleID, a); err != nil {
				return roleUnassignOut{}, roleError(err)
			}
			return roleUnassignOut{Done: true, Note: unassignNote}, nil
		}))
}
