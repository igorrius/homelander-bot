package domain

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Module permissions (roles and access, spec §9): a module declares its own permissions in its manifest
// ("open the barrier", "see the cameras"); a role holds them as module:<code>.<key> next to the core's keys, and a
// module action may be guarded by one instead of an access setting. A permission exists only while an installed
// manifest declares it.

// ModulePermPrefix starts the full key of a module permission: module:<code>.<key>.
const ModulePermPrefix = "module:"

// Guards of module permissions.
const (
	moduleMaxPermissions = 20
	modulePermKeyMax     = 32
)

var modulePermKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$`)

// ModuleRolePermission is a permission a module declares; Key is short ("cameras.view"), ModulePermission makes the
// full key a role holds.
type ModuleRolePermission struct {
	Key         string            `json:"key"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	// Risk marks a permission as risky as the core's risky ones (builder decision D6).
	Risk bool `json:"risk,omitempty"`
}

// ModulePermission is the full key of a module's permission: module:<code>.<key>.
func ModulePermission(code, key string) Permission {
	return Permission(ModulePermPrefix + code + "." + key)
}

// ParseModulePermission splits a module permission into the module's code and the short key; ok is false for a core
// key or a malformed one. A module code has no dot, so the code ends at the first dot.
func ParseModulePermission(p Permission) (code, key string, ok bool) {
	rest, found := strings.CutPrefix(string(p), ModulePermPrefix)
	if !found {
		return "", "", false
	}
	code, key, found = strings.Cut(rest, ".")
	if !found || code == "" || key == "" {
		return "", "", false
	}
	return code, key, true
}

// RolePermission returns the permission the manifest declares under key (short form).
func (m *ModuleManifest) RolePermission(key string) (ModuleRolePermission, bool) {
	i := slices.IndexFunc(m.Permissions, func(p ModuleRolePermission) bool { return p.Key == key })
	if i < 0 {
		return ModuleRolePermission{}, false
	}
	return m.Permissions[i], true
}

func checkRolePermissions(v validation, m *ModuleManifest) {
	if len(m.Permissions) > moduleMaxPermissions {
		v.add("permissions", "too_many")
	}
	seen := map[string]bool{}
	for i, p := range m.Permissions {
		f := "permissions." + strconv.Itoa(i)
		if !modulePermKeyRe.MatchString(p.Key) || len(p.Key) > modulePermKeyMax {
			v.add(f+".key", "invalid")
		} else if seen[p.Key] {
			v.add(f+".key", "duplicate")
		}
		seen[p.Key] = true
		checkLocalized(v, f+".name", p.Name, 60, true)
		checkLocalized(v, f+".description", p.Description, 300, false)
	}
}

// ModulePermissionInfo is a module permission as the role editor offers it: Key is the full key a role holds.
type ModulePermissionInfo struct {
	Key         Permission        `json:"key"`
	Module      string            `json:"module"`
	ModuleName  map[string]string `json:"moduleName"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	Risk        bool              `json:"risk"`
}

// ModulePermissionCatalog lists the permissions every installed module declares, whether it is on, off or paused:
// by module code, then in manifest order. A removed module's permissions are not in it (D1 keeps them in roles).
func ModulePermissionCatalog(ctx context.Context, r Repos) ([]ModulePermissionInfo, error) {
	mods, err := r.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(mods, func(a, b InstalledModule) int { return cmp.Compare(a.Code, b.Code) })
	out := []ModulePermissionInfo{}
	for _, m := range mods {
		for _, p := range m.Manifest.Permissions {
			out = append(out, ModulePermissionInfo{Key: ModulePermission(m.Code, p.Key), Module: m.Code,
				ModuleName: m.Manifest.Name, Name: p.Name, Description: p.Description, Risk: p.Risk})
		}
	}
	return out, nil
}

// modulePermSet is the set of the catalog's full keys.
func modulePermSet(catalog []ModulePermissionInfo) PermSet {
	set := make(PermSet, len(catalog))
	for _, p := range catalog {
		set[p.Key] = true
	}
	return set
}

// RiskPermissions returns the risky keys: the core catalog's and those of installed modules' permissions flagged
// "risk" (D6).
func RiskPermissions(ctx context.Context, r Repos) (PermSet, error) {
	catalog, err := ModulePermissionCatalog(ctx, r)
	if err != nil {
		return nil, err
	}
	return riskOf(catalog), nil
}

// riskOf is RiskPermissions with the module catalog loaded.
func riskOf(catalog []ModulePermissionInfo) PermSet {
	set := PermSet{}
	for _, d := range PermissionCatalog {
		if d.Risk {
			set[d.Key] = true
		}
	}
	for _, p := range catalog {
		if p.Risk {
			set[p.Key] = true
		}
	}
	return set
}

// Reasons of the role.updated entries written when a module's permissions leave the roles.
const (
	// StripModuleUpgrade: the installed manifest (an upgrade, a rollback or an install again) no longer declares them.
	StripModuleUpgrade = "module_upgrade"
	// StripModuleRemoved: the module was removed and nothing of it waits (no data, or its data was kept or deleted).
	StripModuleRemoved = "module_removed"
)

// pruneModulePerms takes from every role the module:<code>.* keys whose short key is not in keep (nil: all of
// them). Each role it changes gets one role.updated entry {"role", "name", "removed": [full keys], "reason"} and its
// holders' menus are queued. Call it inside the lifecycle step's transaction.
func pruneModulePerms(ctx context.Context, r Repos, now Clock, code string, keep []string, a Actor, reason string) error {
	roles, err := r.Roles.List(ctx)
	if err != nil {
		return err
	}
	for _, role := range roles {
		var kept, removed []Permission
		for _, p := range role.Permissions {
			if c, key, ok := ParseModulePermission(p); ok && c == code && !slices.Contains(keep, key) {
				removed = append(removed, p)
			} else {
				kept = append(kept, p)
			}
		}
		if len(removed) == 0 {
			continue
		}
		role.Permissions = kept
		if err := r.Roles.Update(ctx, &role); err != nil {
			return err
		}
		if err := r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: a.UserID, ActorService: a.Service, Action: ActRoleUpdated,
			Target: RoleTarget(role.ID), IP: a.IP, Details: a.AuditDetails(map[string]any{"role": role.Key, "name": role.Name,
				"removed": removed, "reason": reason})}); err != nil {
			return err
		}
		holders, _, err := r.Users.List(ctx, UserFilter{RoleKey: role.Key})
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(holders))
		for _, u := range holders {
			ids = append(ids, u.ID)
		}
		if err := queueMenus(ctx, r, ids...); err != nil {
			return err
		}
	}
	return nil
}

// permissionKeys are the short keys a manifest declares.
func permissionKeys(m ModuleManifest) []string {
	keys := make([]string, 0, len(m.Permissions))
	for _, p := range m.Permissions {
		keys = append(keys, p.Key)
	}
	return keys
}

// modulePermissionPreview lists the permissions m declares with how many roles hold each now.
func modulePermissionPreview(ctx context.Context, r Repos, m ModuleManifest) ([]ModulePermissionPreview, error) {
	out := make([]ModulePermissionPreview, 0, len(m.Permissions))
	if len(m.Permissions) == 0 {
		return out, nil
	}
	roles, err := r.Roles.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range m.Permissions {
		full := ModulePermission(m.Code, p.Key)
		n := 0
		for _, role := range roles {
			if slices.Contains(role.Permissions, full) {
				n++
			}
		}
		out = append(out, ModulePermissionPreview{Key: p.Key, Name: p.Name, Description: p.Description, Risk: p.Risk, Roles: n})
	}
	return out, nil
}
