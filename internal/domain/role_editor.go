package domain

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The role editor (roles and access, spec §4, §8.1): administrators make, change and delete roles. The rules:
//   - the editor is a person holding roles.manage; a module or service acting by itself never edits roles;
//   - no escalation: the editor holds every permission the role has before and after the change;
//   - a role holds only catalog keys, core or of an installed module: never PermAll, PermStaff or an unknown key,
//     even when an Administrator asks; the keys of a module that is gone stay through an edit (D1);
//   - Administrator, the system role, is never edited or deleted, and nobody deletes a role they hold;
//   - Residents, the automatic system role, is never deleted and keeps its name and description; it holds only the
//     installed modules' ordinary permissions, never a core or a risky one (checkResidents), so a residency never
//     opens the panel;
//   - an agent widens no role in use and deletes no held role (role_agent.go);
//   - adding a risky permission, core or module (D6), alerts the administrators (riskPermissionAdded); every change
//     is audited.

// Audit actions of the role editor. Details: {"role": key, "name": name} and, on create and update, "permissions".
const (
	ActRoleCreated = "role.created"
	ActRoleUpdated = "role.updated"
	ActRoleDeleted = "role.deleted"
)

// StripRoleDeleted is the reason of each role.unassigned entry a role's deletion writes for its holders, and of each
// invitation.revoked entry for the open invitations that named the role.
const StripRoleDeleted = "role_deleted"

// Limits of a role's texts, in characters.
const (
	MaxRoleName        = 64
	MaxRoleDescription = 500
)

// RoleTarget is the audit target of a role.
func RoleTarget(id int64) string { return "role:" + strconv.FormatInt(id, 10) }

// RoleInput is what the editor sends for a role: its name, description and granted permissions.
type RoleInput struct {
	Name, Description string
	Permissions       []Permission
}

// RoleView is a role as the editor lists it: with how many active people hold it and the label the system keeps
// for it (nil until SyncRoleLabels made one).
type RoleView struct {
	Role
	Holders int
	LabelID *int64
}

// roleKeyEncoding spells a role's random key: lowercase base32 without padding.
var roleKeyEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// newRoleKey returns a key no role has: "r_" and 5 random bytes (8 characters).
func (s *RoleService) newRoleKey(ctx context.Context) (string, error) {
	for range 5 {
		b := make([]byte, 5)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		key := "r_" + roleKeyEncoding.EncodeToString(b)
		_, err := s.R.Roles.GetByKey(ctx, key)
		if errors.Is(err, ErrNotFound) {
			return key, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", ErrConflict
}

// editor loads the person behind a, who must hold roles.manage. The system and services edit no role.
func (s *RoleService) editor(ctx context.Context, a Actor) (User, error) {
	if a.Service != "" || a.UserID == nil {
		return User{}, ErrForbidden
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return User{}, err
	}
	if !by.Can(PermRolesManage) {
		return User{}, ErrForbidden
	}
	return by, nil
}

// checkRole cleans the input: names trimmed, permissions deduplicated, core keys in catalog order, then module keys
// (those in modules, the installed modules' catalog) sorted by full key, so by module. Every permission must be a
// core catalog key or in modules; the sentinels PermAll and PermStaff are refused like an unknown key.
func checkRole(in RoleInput, modules PermSet) (RoleInput, error) {
	out := RoleInput{Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description),
		Permissions: []Permission{}}
	v := validation{}
	switch {
	case out.Name == "":
		v.add("name", "required")
	case utf8.RuneCountInString(out.Name) > MaxRoleName:
		v.add("name", "too_long")
	}
	if utf8.RuneCountInString(out.Description) > MaxRoleDescription {
		v.add("description", "too_long")
	}
	want := PermSet{}
	for _, p := range in.Permissions {
		want[p] = true
	}
	for _, d := range PermissionCatalog {
		if want[d.Key] {
			out.Permissions = append(out.Permissions, d.Key)
			delete(want, d.Key)
		}
	}
	var mods []Permission
	for p := range want {
		if modules[p] {
			mods = append(mods, p)
			delete(want, p)
		}
	}
	slices.Sort(mods)
	out.Permissions = append(out.Permissions, mods...)
	if len(want) > 0 {
		v.add("permissions", "invalid")
	}
	return out, v.err()
}

// checkResidents refuses, for the Residents role, any permission that is not an installed module's ordinary one: a
// core key or a risky module key is "residents_role". The keys of a module that is gone (D1) are not sent; keepHidden
// adds them after.
func checkResidents(perms []Permission, modules, risk PermSet) error {
	for _, p := range perms {
		if !modules[p] || risk[p] {
			return &ValidationError{Fields: map[string]string{"permissions": "residents_role"}}
		}
	}
	return nil
}

// keepHidden returns in with the keys of stored that belong to a module no longer in modules (D1): nobody can send
// them, and the role keeps them through an edit.
func keepHidden(stored, in []Permission, modules PermSet) []Permission {
	for _, p := range stored {
		if strings.HasPrefix(string(p), ModulePermPrefix) && !modules[p] {
			in = append(in, p)
		}
	}
	return in
}

// moduleCatalog loads the installed modules' permissions as a set, for checkRole, and RiskPermissions, for alertRisk.
func (s *RoleService) moduleCatalog(ctx context.Context) (modules, risk PermSet, err error) {
	catalog, err := ModulePermissionCatalog(ctx, s.R)
	if err != nil {
		return nil, nil, err
	}
	return modulePermSet(catalog), riskOf(catalog), nil
}

// nameFree refuses a name another role has, in any case (self is the role being renamed, 0 for a new one). Residents'
// stored name is skipped: the panel names it in the viewer's language, and a community may have had its own role of
// that name before Residents came.
func (s *RoleService) nameFree(ctx context.Context, name string, self int64) error {
	roles, err := s.R.Roles.List(ctx)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r.ID != self && r.Key != RoleKeyResident && strings.EqualFold(strings.TrimSpace(r.Name), name) {
			return &ValidationError{Fields: map[string]string{"name": "taken"}}
		}
	}
	return nil
}

func (s *RoleService) auditRole(ctx context.Context, a Actor, action string, r Role, withPerms bool) error {
	d := map[string]any{"role": r.Key, "name": r.Name}
	if withPerms {
		d["permissions"] = r.Permissions
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: RoleTarget(r.ID), Details: a.AuditDetails(d), IP: a.IP})
}

// alertRisk alerts the administrators once when now grants a risky permission (risk: RiskPermissions, core or
// module, D6) that had does not.
func (s *RoleService) alertRisk(ctx context.Context, name string, had, now []Permission, risk PermSet, a Actor) error {
	for _, p := range now {
		if risk[p] && !slices.Contains(had, p) {
			return s.Alerts.Tell(ctx, AlertRiskPermission, name, a)
		}
	}
	return nil
}

// Views returns every role with its active holders and label, Administrator first, then by name.
func (s *RoleService) Views(ctx context.Context) ([]RoleView, error) {
	roles, err := s.R.Roles.List(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := s.R.Labels.List(ctx)
	if err != nil {
		return nil, err
	}
	byRole := map[int64]int64{}
	for _, l := range labels {
		if l.RoleID != nil {
			byRole[*l.RoleID] = l.ID
		}
	}
	out := make([]RoleView, 0, len(roles))
	for _, r := range roles {
		v := RoleView{Role: r}
		if v.Holders, err = s.R.Roles.CountHolders(ctx, r.ID, true); err != nil {
			return nil, err
		}
		if id, ok := byRole[r.ID]; ok {
			v.LabelID = &id
		}
		out = append(out, v)
	}
	return out, nil
}

// Holders returns everyone who holds the role, whatever their status, by name. Residents lists nobody: every
// resident holds it, and RoleView.Holders counts them.
func (s *RoleService) Holders(ctx context.Context, id int64) ([]User, error) {
	r, err := s.R.Roles.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Automatic() {
		return []User{}, nil
	}
	us, _, err := s.R.Users.List(ctx, UserFilter{RoleKey: r.Key})
	if err != nil {
		return nil, err
	}
	if us == nil {
		us = []User{}
	}
	return us, nil
}

// queueHolders queues the menus of everyone who holds r, whose permissions changed.
func (s *RoleService) queueHolders(ctx context.Context, r Role) error {
	return queueRoleHolders(ctx, s.R, r.Key)
}

// queueRoleHolders queues the menus of everyone who holds the role with key: for Residents, every resident.
func queueRoleHolders(ctx context.Context, r Repos, key string) error {
	holders, _, err := r.Users.List(ctx, UserFilter{RoleKey: key})
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(holders))
	for _, u := range holders {
		ids = append(ids, u.ID)
	}
	return queueMenus(ctx, r, ids...)
}

// cleanInput is checkRole for an update of r: Residents keeps its name and description and takes only modules'
// ordinary permissions (checkResidents).
func (s *RoleService) cleanInput(r Role, in RoleInput, modules, risk PermSet) (RoleInput, error) {
	if !r.Automatic() {
		return checkRole(in, modules)
	}
	in.Name, in.Description = r.Name, r.Description
	in, err := checkRole(in, modules)
	if err != nil {
		return in, err
	}
	return in, checkResidents(in.Permissions, modules, risk)
}

// Create makes a role. Its key is random and never changes.
func (s *RoleService) Create(ctx context.Context, in RoleInput, a Actor) (Role, error) {
	var r Role
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.editor(ctx, a)
		if err != nil {
			return err
		}
		modules, risk, err := s.moduleCatalog(ctx)
		if err != nil {
			return err
		}
		if in, err = checkRole(in, modules); err != nil {
			return err
		}
		if !by.Perms.Covers(EffectivePerms(in.Permissions)) {
			return ErrForbidden
		}
		if err := s.nameFree(ctx, in.Name, 0); err != nil {
			return err
		}
		key, err := s.newRoleKey(ctx)
		if err != nil {
			return err
		}
		r = Role{Key: key, Name: in.Name, Description: in.Description, Permissions: in.Permissions}
		if err := s.R.Roles.Create(ctx, &r); err != nil {
			return err
		}
		if err := s.auditRole(ctx, a, ActRoleCreated, r, true); err != nil {
			return err
		}
		if err := s.alertRisk(ctx, r.Name, nil, r.Permissions, risk, a); err != nil {
			return err
		}
		return SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), a)
	})
	return r, err
}

// Update changes a role's name, description and permissions. The editor must hold every permission the role has
// before and after. An agent may not widen a role in use (NeedsApproval); it proposes that instead. Of Residents only
// the permissions change: the name and description sent are ignored.
func (s *RoleService) Update(ctx context.Context, id int64, in RoleInput, a Actor) (Role, error) {
	var r Role
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.editor(ctx, a)
		if err != nil {
			return err
		}
		if r, err = s.R.Roles.Get(ctx, id); err != nil {
			return err
		}
		if r.System && !r.Automatic() {
			return ErrForbidden
		}
		modules, risk, err := s.moduleCatalog(ctx)
		if err != nil {
			return err
		}
		if in, err = s.cleanInput(r, in, modules, risk); err != nil {
			return err
		}
		// D1: the role keeps the keys of a module that is gone (nobody can send them); the editor still holds them.
		in.Permissions = keepHidden(r.Permissions, in.Permissions, modules)
		if !by.Perms.Covers(EffectivePerms(r.Permissions)) || !by.Perms.Covers(EffectivePerms(in.Permissions)) {
			return ErrForbidden
		}
		// An agent widens no role in use: it proposes that instead (spec §10).
		if a.Via == ViaMCP {
			widens, err := s.widensInUse(ctx, r, in.Permissions)
			if err != nil {
				return err
			}
			if widens {
				return ErrForbidden
			}
		}
		if !r.System {
			if err := s.nameFree(ctx, in.Name, r.ID); err != nil {
				return err
			}
		}
		had := r.Permissions
		r.Name, r.Description, r.Permissions = in.Name, in.Description, in.Permissions
		if err := s.R.Roles.Update(ctx, &r); err != nil {
			return err
		}
		if was, now := EffectivePerms(had), EffectivePerms(r.Permissions); !maps.Equal(was, now) {
			if err := s.queueHolders(ctx, r); err != nil {
				return err
			}
		}
		if err := s.auditRole(ctx, a, ActRoleUpdated, r, true); err != nil {
			return err
		}
		if err := s.alertRisk(ctx, r.Name, had, r.Permissions, risk, a); err != nil {
			return err
		}
		return SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), a)
	})
	return r, err
}

// Delete removes a role: it is taken from every holder (whatever their status, each audited with
// StripRoleDeleted, their sessions ended), the open invitations naming it are revoked, its label goes, then the
// role. Nobody deletes a role they hold; an agent deletes only a role nobody holds.
func (s *RoleService) Delete(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.editor(ctx, a)
		if err != nil {
			return err
		}
		r, err := s.R.Roles.Get(ctx, id)
		if err != nil {
			return err
		}
		if r.System || by.holds(r.Key) || !by.Perms.Covers(EffectivePerms(r.Permissions)) {
			return ErrForbidden
		}
		// An agent deletes only a role nobody holds, whatever their status.
		if a.Via == ViaMCP {
			n, err := s.R.Roles.CountHolders(ctx, r.ID, false)
			if err != nil {
				return err
			}
			if n > 0 {
				return ErrForbidden
			}
		}
		// A role that has just ended is still stored for a moment: it goes first, or it would hold the role back.
		if _, err := s.EndDue(ctx); err != nil {
			return err
		}
		holders, _, err := s.R.Users.List(ctx, UserFilter{RoleKey: r.Key})
		if err != nil {
			return err
		}
		for _, u := range holders {
			if err := s.unassign(ctx, u, r, a, map[string]any{"reason": StripRoleDeleted}, true); err != nil {
				return err
			}
			if err := s.R.Sessions.DeleteByUser(ctx, u.ID); err != nil {
				return err
			}
		}
		// An open invitation naming the role is revoked rather than left to give less than its inviter meant.
		if err := revokeNamingRole(ctx, s.R, s.Now, r.ID, a, StripRoleDeleted); err != nil {
			return err
		}
		labels, err := s.R.Labels.List(ctx)
		if err != nil {
			return err
		}
		for _, l := range labels {
			if l.RoleID != nil && *l.RoleID == r.ID {
				if err := removeLabel(ctx, s.R, s.Now, l, a); err != nil {
					return err
				}
			}
		}
		if err := s.R.Roles.Delete(ctx, r.ID); err != nil {
			return err
		}
		return s.auditRole(ctx, a, ActRoleDeleted, r, true)
	})
}
