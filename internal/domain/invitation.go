package domain

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// Invitations (roles and access, spec §6): staff never apply, an administrator invites them. An invitation names
// the person, the roles and premises they get and, for Administrator or a risk-flagged permission, the phone that
// alone may accept it. The rules:
//   - the inviter is a person holding people.manage; roles also need roles.assign and the no-escalation rule of
//     §8.1 (every effective permission of each role is the inviter's; Administrator only by an Administrator);
//   - at least one role or one premise; the lifetime is InvitationDefaultDays unless given, at most
//     InvitationMaxDays;
//   - the roles may be given until a time (AccessUntil, role_until.go), never Administrator; the invitation itself
//     can't be accepted after it. Premises have no end;
//   - the code is InvitationCodeBytes random bytes, shown once and stored only as HashSecret(secret, code); it is
//     never audited.

// InvitationStatus is where an invitation is in its life: open until accepted, revoked or expired.
type InvitationStatus string

// Invitation statuses. InvitationUsed is stored and shown as "accepted" (the name InvitationAccepted is the bot's
// ActivationResult of an active account that accepted one).
const (
	InvitationOpen    InvitationStatus = "open"
	InvitationUsed    InvitationStatus = "accepted"
	InvitationRevoked InvitationStatus = "revoked"
	InvitationExpired InvitationStatus = "expired"
)

const (
	// InvitationStartPrefix starts the bot deep-link payload of an invitation: t.me/<bot>?start=inv_<code>.
	InvitationStartPrefix = "inv_"
	// InvitationCodeBytes is how many random bytes an invitation code holds (128 bits; 22 base64url characters).
	InvitationCodeBytes = 16
	// InvitationDefaultDays is an invitation's lifetime when none is given.
	InvitationDefaultDays = 7
	// InvitationMaxDays is the longest lifetime an invitation may have.
	InvitationMaxDays = 30
	// InvitationClaimTTL is how long a messenger account that opened an invitation link has to share its phone.
	InvitationClaimTTL = time.Hour
)

// InvitationPremise is a premise an invitation gives, with how the person is related to it.
type InvitationPremise struct{ PremiseID, StatusID int64 }

// Invitation is one invitation as stored. CodeHash is HashSecret(secret, code); the code itself is never kept.
type Invitation struct {
	ID                         int64
	CodeHash                   []byte
	FirstName, LastName, Phone string
	RoleIDs                    []int64
	Premises                   []InvitationPremise
	CreatedBy                  int64
	CreatedAt, ExpiresAt       time.Time
	Status                     InvitationStatus
	ClosedAt                   *time.Time
	AcceptedUserID             *int64
	// AccessUntil is when the roles it gives end by themselves; nil: never.
	AccessUntil *time.Time
}

// InvitationRepo stores invitations and the claims of the messenger accounts that opened one.
type InvitationRepo interface {
	// Create stores the invitation with its roles and premises and sets ID; a taken hash is ErrConflict.
	Create(ctx context.Context, inv *Invitation) error
	Get(ctx context.Context, id int64) (Invitation, error)
	GetByCodeHash(ctx context.Context, hash []byte) (Invitation, error)
	// List returns the invitations, newest first; status nil: any.
	List(ctx context.Context, status *InvitationStatus) ([]Invitation, error)
	// Close moves an open invitation to st at at; ErrConflict unless it is open, ErrNotFound when there is none.
	Close(ctx context.Context, id int64, st InvitationStatus, at time.Time, acceptedUserID *int64) error
	// OpenNamingRole returns the open invitations that give the role.
	OpenNamingRole(ctx context.Context, roleID int64) ([]Invitation, error)
	// OpenExpired returns the open invitations whose lifetime ended at or before now.
	OpenExpired(ctx context.Context, now time.Time) ([]Invitation, error)
	// SetClaim records that the account opened the invitation, replacing the account's earlier claim.
	SetClaim(ctx context.Context, typ, externalID string, invitationID int64, at time.Time) error
	// TakeClaim deletes the account's claim and returns its invitation; ErrNotFound when there is none or it was
	// made before since.
	TakeClaim(ctx context.Context, typ, externalID string, since time.Time) (int64, error)
	// CleanClaims deletes the claims made before before.
	CleanClaims(ctx context.Context, before time.Time) (int, error)
}

// NewInvitation is what the inviter enters. Days 0 is InvitationDefaultDays.
type NewInvitation struct {
	FirstName, LastName, Phone string
	RoleIDs                    []int64
	Premises                   []InvitationPremise
	Days                       int
	// AccessUntil ends the roles by itself; nil: never.
	AccessUntil *time.Time
}

// InvitationService creates, lists, revokes and expires invitations, and lets the bot accept them (invitation_accept.go).
type InvitationService struct {
	R      Repos
	Now    Clock
	Secret []byte
	// Region reads a phone given without a country code.
	Region string
	// Rand is the source of codes; nil is crypto/rand.
	Rand          io.Reader
	Limits        *ratelimit.Limiter
	Notifier      *Notifier
	Messengers    Messengers
	I18n          Translator
	PublicURL     string
	DefaultLocale func(ctx context.Context) string
	Alerts        *AccessAlerts
	// Events hands core events to the modules once the transaction is done; may be nil.
	Events func(ctx context.Context, topic string, payload map[string]any)
	Log    *slog.Logger
}

// RoleNeedsPhone reports whether an invitation giving r must name the phone that accepts it: r is Administrator,
// or holds (effectively) every permission or a risky one; risk is RiskPermissions, core and module keys alike (D6).
func RoleNeedsPhone(r Role, risk PermSet) bool {
	if r.Key == RoleKeyAdmin {
		return true
	}
	for p := range EffectivePerms(r.Permissions) {
		if p == PermAll || risk[p] {
			return true
		}
	}
	return false
}

// mayInvite refuses an inviter (loaded) who may not give every role: roles.assign, each role's effective
// permissions within the inviter's, Administrator only by an Administrator (spec §8.1). No roles needs nothing.
func mayInvite(by User, roles []Role) error {
	if len(roles) == 0 {
		return nil
	}
	if !by.Can(PermRolesAssign) {
		return ErrForbidden
	}
	for _, r := range roles {
		if r.Automatic() {
			return ErrForbidden
		}
		if !by.Perms.Covers(EffectivePerms(r.Permissions)) || (r.Key == RoleKeyAdmin && !by.IsAdministrator()) {
			return ErrForbidden
		}
	}
	return nil
}

// inviter loads the person behind a, who must hold people.manage. Modules and the system invite nobody.
func (s *InvitationService) inviter(ctx context.Context, a Actor) (User, error) {
	if a.Service != "" || a.UserID == nil {
		return User{}, ErrForbidden
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return User{}, err
	}
	if !by.Can(PermPeopleManage) {
		return User{}, ErrForbidden
	}
	return by, nil
}

func (s *InvitationService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: InvitationTarget(id), Details: a.AuditDetails(details), IP: a.IP})
}

// newCode returns a fresh code and its hash.
func (s *InvitationService) newCode() (string, []byte, error) {
	src := s.Rand
	if src == nil {
		src = rand.Reader
	}
	b := make([]byte, InvitationCodeBytes)
	if _, err := io.ReadFull(src, b); err != nil {
		return "", nil, err
	}
	code := base64.RawURLEncoding.EncodeToString(b)
	return code, HashSecret(s.Secret, code), nil
}

// loadRoles returns the roles of ids, each once, in id order; an unknown one is reported under roleIds.
func (s *InvitationService) loadRoles(ctx context.Context, v validation, ids []int64) ([]Role, error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	out := make([]Role, 0, len(ids))
	for _, id := range ids {
		r, err := s.R.Roles.Get(ctx, id)
		switch {
		case err == nil && r.Automatic(): // Residents comes with a premise, never with an invitation's roles
			v.add("roleIds", "invalid")
		case err == nil:
			out = append(out, r)
		case errors.Is(err, ErrNotFound):
			v.add("roleIds", "invalid")
		default:
			return nil, err
		}
	}
	return out, nil
}

// checkPremises checks each premise under the residency rules an admin's change follows.
func (s *InvitationService) checkPremises(ctx context.Context, v validation, list []InvitationPremise) error {
	if len(list) > MaxApplicationPremises {
		v.add("premises", "invalid")
		return nil
	}
	seen := make(map[int64]bool, len(list))
	for i, p := range list {
		pre := "premises." + strconv.Itoa(i) + "."
		if seen[p.PremiseID] {
			v.add(pre+"premiseId", "duplicate")
		}
		seen[p.PremiseID] = true
		if err := checkResidencyRules(ctx, s.R, v, pre+"premiseId", pre+"statusId", p.PremiseID, p.StatusID); err != nil {
			return err
		}
	}
	return nil
}

// Create stores an invitation and returns it with its code, which is shown this once and kept only hashed.
func (s *InvitationService) Create(ctx context.Context, in NewInvitation, a Actor) (Invitation, string, error) {
	var (
		inv  Invitation
		code string
	)
	// An agent invites nobody: an invitation is accepted as its inviter, without the agent's flag, so one an agent
	// made would give roles.
	if a.Via == ViaMCP {
		return Invitation{}, "", ErrForbidden
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.inviter(ctx, a)
		if err != nil {
			return err
		}
		// Roles named without roles.assign are refused before they are looked up, so an unknown id tells nothing.
		if len(in.RoleIDs) > 0 && !by.Can(PermRolesAssign) {
			return ErrForbidden
		}
		v := validation{}
		roles, err := s.loadRoles(ctx, v, in.RoleIDs)
		if err != nil {
			return err
		}
		if err := mayInvite(by, roles); err != nil {
			return err
		}
		first := checkName(v, "firstName", in.FirstName)
		last := strings.TrimSpace(in.LastName)
		if utf8.RuneCountInString(last) > maxNameLen {
			v.add("lastName", "too_long")
		}
		days := in.Days
		switch {
		case days == 0:
			days = InvitationDefaultDays
		case days < 0:
			v.add("days", "invalid")
		case days > InvitationMaxDays:
			v.add("days", "too_long")
		}
		if len(in.RoleIDs) == 0 && len(in.Premises) == 0 {
			v.add("access", "required")
		}
		switch {
		case in.AccessUntil == nil:
		case len(in.RoleIDs) == 0:
			v.add("accessUntil", "invalid")
		case slices.ContainsFunc(roles, func(r Role) bool { return r.Key == RoleKeyAdmin }):
			v.add("accessUntil", "admin")
		case !in.AccessUntil.After(s.Now()):
			v.add("accessUntil", "past")
		}
		if err := s.checkPremises(ctx, v, in.Premises); err != nil {
			return err
		}
		var phone string
		if strings.TrimSpace(in.Phone) != "" {
			if phone, err = NormalizePhone(in.Phone, s.Region); err != nil {
				v.add("phone", "invalid")
			}
		} else {
			risk, err := RiskPermissions(ctx, s.R)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(roles, func(r Role) bool { return RoleNeedsPhone(r, risk) }) {
				v.add("phone", "required")
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		var hash []byte
		if code, hash, err = s.newCode(); err != nil {
			return err
		}
		now := s.Now()
		inv = Invitation{CodeHash: hash, FirstName: first, LastName: last, Phone: phone,
			Premises: slices.Clone(in.Premises), CreatedBy: by.ID, CreatedAt: now,
			ExpiresAt: now.Add(time.Duration(days) * 24 * time.Hour), Status: InvitationOpen,
			AccessUntil: in.AccessUntil}
		if in.AccessUntil != nil && in.AccessUntil.Before(inv.ExpiresAt) {
			inv.ExpiresAt = *in.AccessUntil
		}
		keys := make([]string, 0, len(roles))
		for _, r := range roles {
			inv.RoleIDs = append(inv.RoleIDs, r.ID)
			keys = append(keys, r.Key)
		}
		if err := s.R.Invitations.Create(ctx, &inv); err != nil {
			return err
		}
		premises := make([]int64, 0, len(inv.Premises))
		for _, p := range inv.Premises {
			premises = append(premises, p.PremiseID)
		}
		d := map[string]any{"roles": keys, "premises": premises, "days": days, "phone": phone != ""}
		if inv.AccessUntil != nil {
			d["until"] = untilDetail(inv.AccessUntil)
		}
		return s.audit(ctx, a, ActInvitationCreated, inv.ID, d)
	})
	if err != nil {
		return Invitation{}, "", err
	}
	return inv, code, nil
}

// List returns every invitation, newest first.
func (s *InvitationService) List(ctx context.Context) ([]Invitation, error) {
	out, err := s.R.Invitations.List(ctx, nil)
	if out == nil {
		out = []Invitation{}
	}
	return out, err
}

// Revoke closes an open invitation. The revoker must be able to give every role it names.
func (s *InvitationService) Revoke(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.inviter(ctx, a)
		if err != nil {
			return err
		}
		inv, err := s.R.Invitations.Get(ctx, id)
		if err != nil {
			return err
		}
		roles := make([]Role, 0, len(inv.RoleIDs))
		for _, rid := range inv.RoleIDs {
			r, err := s.R.Roles.Get(ctx, rid)
			if err != nil {
				return err
			}
			roles = append(roles, r)
		}
		if err := mayInvite(by, roles); err != nil {
			return err
		}
		if err := s.R.Invitations.Close(ctx, id, InvitationRevoked, s.Now(), nil); err != nil {
			return err
		}
		return s.audit(ctx, a, ActInvitationRevoked, id, nil)
	})
}

// ExpireDue closes the open invitations whose lifetime is over (each audited, by the system) and deletes the
// claims older than InvitationClaimTTL. It returns how many invitations expired.
func (s *InvitationService) ExpireDue(ctx context.Context) (int, error) {
	n := 0
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		n = 0
		now := s.Now()
		due, err := s.R.Invitations.OpenExpired(ctx, now)
		if err != nil {
			return err
		}
		for _, inv := range due {
			if err := s.R.Invitations.Close(ctx, inv.ID, InvitationExpired, now, nil); err != nil {
				return err
			}
			if err := s.audit(ctx, Actor{}, ActInvitationExpired, inv.ID, nil); err != nil {
				return err
			}
			n++
		}
		_, err = s.R.Invitations.CleanClaims(ctx, now.Add(-InvitationClaimTTL))
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// revokeNamingRole revokes the open invitations that give the role, each audited with the reason (the role is
// being deleted: an invitation must not quietly give less than its inviter meant).
func revokeNamingRole(ctx context.Context, r Repos, now Clock, roleID int64, a Actor, reason string) error {
	open, err := r.Invitations.OpenNamingRole(ctx, roleID)
	if err != nil {
		return err
	}
	for _, inv := range open {
		if err := r.Invitations.Close(ctx, inv.ID, InvitationRevoked, now(), nil); err != nil {
			return err
		}
		if err := r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: a.UserID, ActorService: a.Service,
			Action: ActInvitationRevoked, Target: InvitationTarget(inv.ID),
			Details: a.AuditDetails(map[string]any{"reason": reason}), IP: a.IP}); err != nil {
			return err
		}
	}
	return nil
}
