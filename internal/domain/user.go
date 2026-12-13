package domain

import (
	"context"
	"time"
)

// UserStatus is where a user is on the way from application to active account.
type UserStatus string

// User statuses (spec 5.2).
const (
	StatusPendingApproval    UserStatus = "pending_approval"
	StatusAwaitingActivation UserStatus = "awaiting_activation"
	StatusActive             UserStatus = "active"
	StatusRejected           UserStatus = "rejected"
	StatusDisabled           UserStatus = "disabled"
)

// UserSource tells how a user came into the system.
type UserSource string

// User sources.
const (
	SourceApplication UserSource = "application"
	SourceAdmin       UserSource = "admin"
	SourceBootstrap   UserSource = "bootstrap"
)

// User is a person known to the system.
type User struct {
	ID        int64
	Phone     string // E.164
	FirstName string
	LastName  string
	Locale    string
	// Roles are the roles the person holds, loaded with the user. Create gives them; Update never changes them.
	Roles []RoleRef
	// Perms is the effective set of the person's roles (granted plus implied), loaded with the user.
	Perms PermSet
	// HasResidency: the person has at least one residency, loaded with the user. Never stored.
	HasResidency bool
	// IsResident is HasResidency.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	IsResident bool
	// IsAdmin: holds the Administrator role. On Create without Roles, true gives that role.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	IsAdmin bool
	// IsOperator is always false: the operator flag is gone.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	IsOperator  bool
	IsMCP       bool // effective only for an active Administrator, see MCPEnabled
	Status      UserStatus
	Source      UserSource
	ApprovedBy  *int64
	ApprovedAt  *time.Time
	ActivatedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// EraseRequestedAt is when the person asked to have their data erased and the admins have yet to decide (#394).
	EraseRequestedAt *time.Time
	// ErasedAt is when their data was erased: the account is an empty shell kept for the history.
	ErasedAt *time.Time
	// MovedOutAt is when an admin marked the person as moved out (#396). While the account stays closed they may
	// apply again on it, as a rejected applicant may; it is cleared when the account opens again.
	MovedOutAt *time.Time
	// RejectedAt is when the person's last application was rejected (#407). It stays while they apply again, so the
	// admins see they were turned down before, and is cleared when an application of theirs is approved.
	RejectedAt *time.Time
	// ApplicationNote is what the person wrote in the form's optional "additional information" field (#407).
	ApplicationNote string
}

// Channel is a linked messenger account of a user.
type Channel struct {
	ID         int64
	UserID     int64
	Type       string // "telegram"
	ExternalID string // the messenger's user id
	ChatID     string // where the bot writes to the user
	Username   string
	LinkedAt   time.Time
}

// UserFilter narrows a user listing.
type UserFilter struct {
	Query   string
	HouseID *int64
	Status  *UserStatus
	// RoleKey keeps the holders of the role with this key.
	RoleKey string
	// HasRole keeps the holders of any role.
	HasRole bool
	// Resident: true keeps the residents (active, with a residency), false everyone else.
	Resident *bool
	// Permission keeps the people whose effective permissions hold it (Administrators included).
	Permission Permission
	// IsAdmin: true keeps the holders of Administrator, false the others.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	IsAdmin *bool
	// IsOperator: true matches nobody, false everyone.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	IsOperator *bool
	// Staff is HasRole.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	Staff bool
	// IsResident: true keeps the people with a residency (any status), false those without.
	//
	// Deprecated: derived from roles/residencies; removed in roles Task 6.
	IsResident *bool
	// EraseRequested keeps the people who asked to have their data erased and are not erased yet.
	EraseRequested bool
	// NewestFirst orders by creation time, newest first, instead of by name.
	NewestFirst bool
	Limit       int
	Offset      int
}

// UserRepo stores users.
type UserRepo interface {
	Create(ctx context.Context, u *User) error
	Update(ctx context.Context, u *User) error
	Get(ctx context.Context, id int64) (User, error)
	GetByPhone(ctx context.Context, phone string) (User, error)
	List(ctx context.Context, f UserFilter) ([]User, int, error)
	CountActiveAdmins(ctx context.Context) (int, error)
	CountByStatus(ctx context.Context, s UserStatus) (int, error)
}

// ChannelRepo stores messenger channels.
type ChannelRepo interface {
	Create(ctx context.Context, c *Channel) error
	ListByUser(ctx context.Context, userID int64) ([]Channel, error)
	GetByExternal(ctx context.Context, typ, externalID string) (Channel, error)
	Delete(ctx context.Context, id int64) error
	// DeleteOfErasedBefore removes the accounts of the people erased before t.
	DeleteOfErasedBefore(ctx context.Context, t time.Time) (int, error)
}

// Can reports whether the user may do what p names: active, and p is in the effective set of their roles. An
// Administrator can do everything; PermStaff is HasRole.
func (u User) Can(p Permission) bool {
	if p == PermStaff {
		return u.HasRole()
	}
	return u.Status == StatusActive && u.Perms.Has(p)
}

// Resident reports whether the user is a resident: active, with at least one residency.
func (u User) Resident() bool { return u.Status == StatusActive && u.HasResidency }

// HasRole reports whether the user is active and holds at least one role (the PermStaff pseudo-permission).
func (u User) HasRole() bool { return u.Status == StatusActive && len(u.Roles) > 0 }

// IsAdministrator reports whether the user is active and holds Administrator.
func (u User) IsAdministrator() bool { return u.Status == StatusActive && u.holds(RoleKeyAdmin) }

// holds reports whether the user holds the role with key, whatever their status.
func (u User) holds(key string) bool {
	for _, r := range u.Roles {
		if r.Key == key {
			return true
		}
	}
	return false
}

// Staff reports whether the user holds any role, whatever their status.
//
// Deprecated: use HasRole or Can; removed in roles Task 6.
func (u User) Staff() bool { return len(u.Roles) > 0 }

// ActiveStaff is HasRole.
//
// Deprecated: use HasRole; removed in roles Task 6.
func (u User) ActiveStaff() bool { return u.HasRole() }

// Role is "admin" for a holder of Administrator, "operator" for a holder of any other role, "" for everyone else.
//
// Deprecated: read Roles; removed in roles Task 6.
func (u User) Role() string {
	switch {
	case u.holds(RoleKeyAdmin):
		return RoleAdmin
	case len(u.Roles) > 0:
		return RoleOperator
	}
	return ""
}

// Panel roles.
//
// Deprecated: roles are rows now (Role, RoleKeyAdmin); removed in roles Task 6.
const (
	RoleAdmin    = RoleKeyAdmin
	RoleOperator = "operator"
)

// MCPEnabled reports whether the user may act through an MCP agent: the MCP switch is on and they are an active
// Administrator (agents for other people come later).
func (u User) MCPEnabled() bool { return u.IsMCP && u.IsAdministrator() }

// FreesAccount tells whether the person's messenger account may be taken by someone who registers with it: a
// rejected applicant's, or an erased person's (#394: the account is kept a day only so that the modules can still
// find them in groups; the person behind it is a stranger again and registers as new).
func (u User) FreesAccount() bool {
	return u.Status == StatusRejected || u.ErasedAt != nil
}

// MayReapply tells whether the person behind a closed account may apply again themselves: a rejected applicant,
// or someone who moved out (not blocked, not erased).
func (u User) MayReapply() bool {
	return u.Status == StatusRejected || (u.Status == StatusDisabled && u.MovedOutAt != nil && u.ErasedAt == nil)
}
