package domain

import (
	"context"
	"errors"
	"time"
)

// Audit actions of roles given and taken (roles and access, spec §8.4). Details: {"role": key}, and "reason" when
// the roles went with the account (StripAll) or ended by themselves (EndDue). A role given until a time also has
// "until"; ActRoleUntilChanged has "until" and "was", null for no end.
const (
	ActRoleAssigned     = "role.assigned"
	ActRoleUnassigned   = "role.unassigned"
	ActRoleUntilChanged = "role.until_changed"
)

// RoleService gives roles to people and takes them away (roles and access, spec §8). The rules:
//   - no escalation: the actor holds roles.assign and every permission of the role, and every permission the
//     person they act on holds (coversTarget);
//   - Administrator is given and taken only by an Administrator;
//   - nobody changes their own roles, but an Administrator, who holds every permission already, so nothing escalates:
//     they give and take their own roles in the panel, all but Administrator itself (never through an agent);
//   - the last active Administrator keeps the role (ErrLastAdmin), and so does the first one (ErrFirstAdmin);
//   - a role may be given until a time (role_until.go), after which nobody holds it any more; Administrator never;
//   - Residents, the automatic role, is given and taken by nobody: every resident holds it (RoleKeyResident).
//
// The system itself (an actor without a user) may do anything but the last two; a module acting by itself never.
// The role editor (role_editor.go) makes, changes and deletes roles; Administrator, the system role, is never changed.
type RoleService struct {
	R      Repos
	Now    Clock
	Alerts *AccessAlerts
	// DefaultLocale names the role labels while the site has no default language saved; may be nil.
	DefaultLocale func(ctx context.Context) string
	// Region reads a phone written without its country code (UnassignByPhone).
	Region string
	// Secret is the app secret, for the HMAC of a phone in a role.assign proposal's target (D3).
	Secret []byte
	// Notifier and I18n tell a person in the bot that their temporary role ended (EndDue); without them nobody is told.
	Notifier *Notifier
	I18n     Translator
}

func (s *RoleService) locale(ctx context.Context) string {
	if s.DefaultLocale == nil {
		return ""
	}
	return s.DefaultLocale(ctx)
}

func (s *RoleService) audit(ctx context.Context, a Actor, action string, userID int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: UserTarget(userID), Details: a.AuditDetails(details), IP: a.IP})
}

// mayChange refuses an actor who may not give (widen) or take role from target. An agent never gives a role, nor
// gives or takes Administrator.
func (s *RoleService) mayChange(ctx context.Context, a Actor, target User, role Role, widen bool) error {
	by, err := s.mayHandle(ctx, a, role, widen)
	if err != nil || by == nil {
		return err
	}
	if by.ID == target.ID {
		return maySelfChange(*by, a, role)
	}
	return coversTarget(*by, target)
}

// maySelfChange refuses a person changing their own roles unless they are an Administrator in the panel: holding
// every permission, they gain nothing from a role (only its label), and taking one leaves their rights as they were.
// Administrator itself they never take from themselves (another Administrator does), and an agent changes no roles
// of the admin who connected it.
func maySelfChange(by User, a Actor, role Role) error {
	if !by.IsAdministrator() || role.Key == RoleKeyAdmin || a.Via == ViaMCP {
		return ErrForbidden
	}
	return nil
}

// mayHandle is mayChange's part that does not depend on the person: it refuses an actor who may give (widen) or take
// role from nobody, and returns the user behind the actor (nil for the system). Residents is given and taken by
// nobody, the system included: residency alone makes its holders.
func (s *RoleService) mayHandle(ctx context.Context, a Actor, role Role, widen bool) (*User, error) {
	if role.Automatic() {
		return nil, ErrForbidden
	}
	if a.Via == ViaMCP && (widen || role.Key == RoleKeyAdmin) {
		return nil, ErrForbidden
	}
	if a.Service != "" {
		return nil, ErrForbidden
	}
	if a.UserID == nil {
		return nil, nil
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return nil, err
	}
	if !by.Can(PermRolesAssign) || !by.Perms.Covers(EffectivePerms(role.Permissions)) {
		return nil, ErrForbidden
	}
	if role.Key == RoleKeyAdmin && !by.IsAdministrator() {
		return nil, ErrForbidden
	}
	return &by, nil
}

// List returns every role, Administrator first.
func (s *RoleService) List(ctx context.Context) ([]Role, error) { return s.R.Roles.List(ctx) }

// load returns the person and the role, both checked to exist.
func (s *RoleService) load(ctx context.Context, userID, roleID int64) (User, Role, error) {
	role, err := s.R.Roles.Get(ctx, roleID)
	if err != nil {
		return User{}, Role{}, err
	}
	u, err := s.R.Users.Get(ctx, userID)
	return u, role, err
}

// Assign gives the role to the person until `until` (nil: with no end). Giving a role they hold changes only when it
// ends. A disabled or erased person gets no role (ErrConflict); one whose application is pending or who has yet to
// activate may.
func (s *RoleService) Assign(ctx context.Context, userID, roleID int64, until *time.Time, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, role, err := s.load(ctx, userID, roleID)
		if err != nil {
			return err
		}
		if err := s.mayChange(ctx, a, u, role, true); err != nil {
			return err
		}
		if u.ErasedAt != nil || u.Status == StatusDisabled {
			return ErrConflict
		}
		if err := s.checkUntil(role, until); err != nil {
			return err
		}
		if held, ok := u.role(role.Key); ok {
			return s.setUntil(ctx, u, held, until, a)
		}
		if err := s.assign(ctx, u, role, until, a); err != nil {
			return err
		}
		return SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), a)
	})
}

// assign gives role to u (checked by the caller) with its audit entry and alert.
func (s *RoleService) assign(ctx context.Context, u User, role Role, until *time.Time, a Actor) error {
	if err := s.R.Roles.Assign(ctx, u.ID, role.ID, a.UserID, until); err != nil {
		return err
	}
	if err := queueMenus(ctx, s.R, u.ID); err != nil {
		return err
	}
	d := map[string]any{"role": role.Key}
	if until != nil {
		d["until"] = untilDetail(until)
	}
	if err := s.audit(ctx, a, ActRoleAssigned, u.ID, d); err != nil {
		return err
	}
	if role.Key == RoleKeyAdmin {
		return s.Alerts.Tell(ctx, AlertAdminGranted, personName(u), a)
	}
	return nil
}

// Unassign takes the role from the person. Taking a role they don't hold changes nothing. Their sessions end, so
// the narrower rights hold at once (not when an Administrator takes a role from themselves: their rights stay); an
// Administrator also loses their connected agents.
func (s *RoleService) Unassign(ctx context.Context, userID, roleID int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, role, err := s.load(ctx, userID, roleID)
		if err != nil {
			return err
		}
		if err := s.mayChange(ctx, a, u, role, false); err != nil {
			return err
		}
		held, ok := u.role(role.Key)
		if !ok {
			return nil
		}
		if err := s.keepsAdministrator(ctx, u, role); err != nil {
			return err
		}
		if err := s.unassign(ctx, u, role, a, nil, true); err != nil {
			return err
		}
		if held.Until != nil { // temporary access taken back early ends as it would have by itself
			if _, err := s.markAccessEnded(ctx, u.ID); err != nil {
				return err
			}
		}
		// An Administrator taking a role from themselves keeps every right, so their sessions stay.
		if a.UserID == nil || *a.UserID != u.ID {
			if err := s.R.Sessions.DeleteByUser(ctx, u.ID); err != nil {
				return err
			}
		}
		return SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), a)
	})
}

// keepsAdministrator refuses to take Administrator from the first administrator or the last active one.
func (s *RoleService) keepsAdministrator(ctx context.Context, u User, role Role) error {
	if role.Key != RoleKeyAdmin {
		return nil
	}
	if u.Source == SourceBootstrap {
		return ErrFirstAdmin
	}
	if !u.IsAdministrator() {
		return nil
	}
	n, err := s.R.Users.CountActiveAdmins(ctx)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// StripLegacyDisabled is StripAll's reason when Enable clears roles a disabled person still held from before roles
// existed: an audit entry only, no alert, since nobody lost an active role.
const StripLegacyDisabled = "legacy_disabled"

// unassign takes role from u (checked by the caller) with its audit entry; for Administrator it also disconnects
// u's agents and, when alert is set, alerts the administrators. details adds to the audit entry.
func (s *RoleService) unassign(ctx context.Context, u User, role Role, a Actor, details map[string]any, alert bool) error {
	if err := s.R.Roles.Unassign(ctx, u.ID, role.ID); err != nil {
		return err
	}
	if err := queueMenus(ctx, s.R, u.ID); err != nil {
		return err
	}
	d := map[string]any{"role": role.Key}
	for k, v := range details {
		d[k] = v
	}
	if err := s.audit(ctx, a, ActRoleUnassigned, u.ID, d); err != nil {
		return err
	}
	if role.Key != RoleKeyAdmin {
		return nil
	}
	if err := revokeUserGrants(ctx, s.R, s.Now(), u.ID, a, ActRoleUnassigned); err != nil {
		return err
	}
	if !alert {
		return nil
	}
	return s.Alerts.Tell(ctx, AlertAdminRemoved, personName(u), a)
}

// StripAll takes every role from u, whose account is being closed (disabled or moved out), each with an audit entry
// carrying reason; StripLegacyDisabled sends no adminRemoved alert. It runs inside the caller's transaction, after
// the caller's checks; it still refuses to take Administrator from the first administrator or the last active one.
// The caller ends the sessions.
func (s *RoleService) StripAll(ctx context.Context, u User, a Actor, reason string) error {
	if len(u.Roles) == 0 {
		return nil
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		for _, ref := range u.Roles {
			role, err := s.R.Roles.Get(ctx, ref.ID)
			if err != nil {
				return err
			}
			if err := s.keepsAdministrator(ctx, u, role); err != nil {
				return err
			}
			if err := s.unassign(ctx, u, role, a, map[string]any{"reason": reason}, reason != StripLegacyDisabled); err != nil {
				return err
			}
		}
		return SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), a)
	})
}

// actingUser loads the user behind the actor; a missing one is ErrForbidden.
func actingUser(ctx context.Context, r Repos, a Actor) (User, error) {
	u, err := r.Users.Get(ctx, *a.UserID)
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrForbidden
	}
	return u, err
}

// coversTarget refuses an actor (loaded, the user behind it) who would act on a person with rights the actor does
// not have: every permission in the target's effective set must be in the actor's (the no-escalation rule applied
// to acting on people). A target without permissions needs nothing; an actor who is not active has no rights.
func coversTarget(by, target User) error {
	if len(target.Perms) == 0 {
		return nil
	}
	if by.Status != StatusActive || !by.Perms.Covers(target.Perms) {
		return ErrForbidden
	}
	return nil
}
