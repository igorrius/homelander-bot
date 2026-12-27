package domain

import (
	"context"
	"strings"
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
	// Perms is the effective set of the person's roles (granted plus implied), loaded with the user. It is what the
	// no-escalation rules compare, so it never holds the Residents role's permissions.
	Perms PermSet
	// ResidentPerms are the Residents role's permissions, loaded with a user who has a residency (nil otherwise).
	// Can honours them, module permissions only, while the person is a resident.
	ResidentPerms PermSet
	// HasResidency: the person has at least one residency, loaded with the user. Never stored.
	HasResidency bool
	// GuestPerms are the modules' permissions the person's guest passes give now (#412). Only the module runtime sets
	// them, for the bot's actions: a user loaded from the store has none, so no other check ever sees a guest's rights.
	GuestPerms  PermSet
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
	// MergedInto is the account this one was merged into (#497), and MergedAt when: a duplicate is closed for good and
	// keeps only its history; everything else moved to MergedInto.
	MergedInto *int64
	MergedAt   *time.Time
	// AccessEndedAt is when the person's last temporary role ended (#412) and left them with no role and no premise.
	// Their data is erased AccessEndedKeep later; until then they may apply as a resident. The sweep clears it once
	// they have a role or a premise again (RoleService.EndDue).
	AccessEndedAt *time.Time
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
	Query string
	// NoContacts: the query matches no personal contact (the phone, a custom phone field), for a viewer without
	// people.contacts (spec §5.4); names, premise numbers and other searchable fields still match.
	NoContacts bool
	// Notes: the query also matches the staff note about a person, for a viewer with people.notes.
	Notes   bool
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
	// EraseRequested keeps the people who asked to have their data erased and are not erased yet.
	EraseRequested bool
	// AccessEndedBefore keeps the people whose temporary access ended at or before it and who still have neither a
	// role nor a premise (open accounts only).
	AccessEndedBefore *time.Time
	// Erased: nil keeps everyone, false the accounts kept only for the history left out (data erased, #394, or merged
	// into another, #497), true only those: the admin list and its search hide them unless asked.
	Erased *bool
	// Guests: nil keeps everyone, false leaves out the people who are only guests (they came with a guest pass and have
	// neither a role nor a premise), true keeps only those.
	Guests *bool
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
	// ClearAccessEnded takes AccessEndedAt off everyone who has a role or a premise again.
	ClearAccessEnded(ctx context.Context) error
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

// Can reports whether the user may do what p names: active, and p is in the effective set of their roles, or p is a
// module permission of the Residents role and they are a resident, or a guest pass gives it (GuestPerms). An Administrator can do everything; PermStaff is
// HasRole.
func (u User) Can(p Permission) bool {
	if p == PermStaff {
		return u.HasRole()
	}
	return u.Status == StatusActive && (u.Perms.Has(p) || u.residentCan(p) || u.GuestPerms[p])
}

// residentCan reports whether the Residents role gives a resident p. Only a module permission counts, whatever the
// store holds: residency never opens the core's rights.
func (u User) residentCan(p Permission) bool {
	return u.Resident() && u.ResidentPerms[p] && strings.HasPrefix(string(p), ModulePermPrefix)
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
// someone who moved out (not blocked, not erased), or someone whose temporary access ended and who has nothing here
// now: they may turn out to live here.
func (u User) MayReapply() bool {
	return u.Status == StatusRejected || (u.Status == StatusActive && u.AccessEndedAt != nil && !u.HasRole() && !u.HasResidency) || (u.Status == StatusDisabled && u.MovedOutAt != nil && u.ErasedAt == nil)
}
