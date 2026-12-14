package domain

import (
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
