package domain

import (
	"context"
	"time"
)

// RoleKeyAdmin is the key of Administrator, the one system role: it holds PermAll, every permission now and later,
// and can't be edited or deleted.
const RoleKeyAdmin = "admin"

// RoleKeyResident is the key of Residents, the automatic system role: every resident (an active person with a
// residency) holds it, computed and never stored, so nobody gives or takes it, and it is never among User.Roles. It
// holds only modules' ordinary permissions (not risky ones), so living here opens a module's function, never the
// panel. Its name and description are fixed; only its permissions change, and it can't be deleted.
const RoleKeyResident = "resident"

// Role is a named set of permissions an administrator gives to people (roles and access, spec §3). A person may
// hold several roles; their rights are the union.
type Role struct {
	ID int64
	// Key identifies the role in code and audit entries; it never changes after creation.
	Key         string
	Name        string
	Description string
	// System marks the built-in roles: Administrator and Residents.
	System      bool
	Permissions []Permission
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Automatic reports whether the role is Residents, held by every resident by their residency and never by hand.
func (r Role) Automatic() bool { return r.Key == RoleKeyResident }

// RoleRef is a role as loaded with a user.
type RoleRef struct {
	ID     int64
	Key    string
	Name   string
	System bool
}

// RoleRepo stores roles, their permissions and who holds them.
type RoleRepo interface {
	Get(ctx context.Context, id int64) (Role, error)
	GetByKey(ctx context.Context, key string) (Role, error)
	List(ctx context.Context) ([]Role, error)
	// Create inserts the role with its permissions; a taken key is ErrConflict.
	Create(ctx context.Context, r *Role) error
	// Update writes the name, description and permissions (the key and System stay).
	Update(ctx context.Context, r *Role) error
	Delete(ctx context.Context, id int64) error
	// Assign gives the role to the user; giving it again changes nothing.
	Assign(ctx context.Context, userID, roleID int64, by *int64) error
	Unassign(ctx context.Context, userID, roleID int64) error
	// CountHolders counts the role's holders, only the active ones with activeOnly. The holders of Residents are the
	// residents.
	CountHolders(ctx context.Context, roleID int64, activeOnly bool) (int, error)
}
