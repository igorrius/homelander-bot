package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/storage"
)

// Accepting an invitation (roles and access, spec §6). The person opens t.me/<bot>?start=inv_<code>: OnStart
// records a claim of their messenger account on an open invitation and the bot asks for the phone as on /start.
// When the account shares its own phone, AuthService asks AcceptClaim first. The invitation is re-checked against
// the state now, as the inviter would be checked if they gave the access themselves today:
//   - the inviter is active and holds people.manage; each role still exists, every effective permission of it is
//     the inviter's (roles.assign, Administrator only by an Administrator), the inviter may change the person's
//     roles (never their own) and covers the person's rights; a role that needs a phone now has one on the
//     invitation; at least one role or premise is left and each premise still takes a residency.
//
// Any failure refuses the whole invitation, with no writes: the invitation stays open, the person hears the one
// neutral answer (never the registration form) and the inviter is told why where it helps them. Otherwise the
// spec §6 table applies to the person with the verified phone.

// Limits of the invitation links.
const (
	invitationStartLimit  = 10
	invitationStartWindow = time.Hour
	// invitationNoticeWindow: the inviter hears of each kind of refusal once in it, per invitation.
	invitationNoticeWindow = time.Hour
)

// invRefusal says why an invitation was not accepted. The person always hears the same neutral answer.
type invRefusal int

const (
	notRefused        invRefusal = iota
	refusedClosed                // unknown, used, revoked or expired
	refusedWrongPhone            // the invitation names another phone
	refusedAccount               // the messenger account is someone else's, or the person uses another one
	refusedOwn                   // the inviter's own account (or, activated by hand, the admin's own)
	refusedRights                // the re-check as the inviter failed
	refusedDisabled              // the person's account is blocked
	refusedPending               // the person has an open application
)

// acceptance is what accept did: the person and the result when accepted, else why not.
type acceptance struct {
	refusal invRefusal
	inviter User
	user    User
	result  ActivationResult // Activated or InvitationAccepted
}

// byHand is the admin who activates an invitation without a messenger (#242), loaded, and how they act.
type byHand struct {
	a  Actor
	by User
}

func (s *InvitationService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return ""
}

func (s *InvitationService) roleService() *RoleService {
	return &RoleService{R: s.R, Now: s.Now, Alerts: s.Alerts, DefaultLocale: s.DefaultLocale}
}

func (s *InvitationService) logWarn(msg string, args ...any) {
	if s.Log != nil {
		s.Log.Warn(msg, args...)
	}
}

// say sends a text to the person's chat at once (they wait for the answer to their /start); a failure is logged.
func (s *InvitationService) say(ctx context.Context, messenger, chatID, key string) {
	if s.Messengers == nil || s.I18n == nil {
		return
	}
	m, err := s.Messengers.Get(messenger)
	if err == nil {
		_, err = m.Send(ctx, Destination{ChatID: chatID}, OutMessage{Text: s.I18n.T(s.I18n.Pick(s.locale(ctx)), key, nil, nil)})
	}
	if err != nil {
		s.logWarn("invitation answer not sent", "err", err)
	}
}

// OnStart takes the deep link "inv_<code>". An open, unexpired invitation is claimed for the account and false is
// returned: the bot then asks for the phone as on /start. Anything else (unknown, used, revoked, expired, too many
// tries) gets the neutral answer at once (true), and the account's earlier claim is dropped.
func (s *InvitationService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	code, ok := strings.CutPrefix(payload, InvitationStartPrefix)
	if !ok {
		return false, nil
	}
	if s.Limits != nil && !s.Limits.Allow("invstart:"+messenger+":"+fromExternalID, invitationStartLimit, invitationStartWindow) {
		s.say(ctx, messenger, chatID, "bot.invitation.invalid")
		return true, nil
	}
	// The link the account opened last is the one it means: a guest pass it opened before is not accepted instead.
	if s.R.GuestPasses != nil {
		if _, err := s.R.GuestPasses.TakeClaim(ctx, messenger, fromExternalID, time.Time{}); err != nil && !errors.Is(err, ErrNotFound) {
			s.logWarn("guest pass claim not dropped", "err", err)
		}
	}
	now := s.Now()
	inv, err := s.R.Invitations.GetByCodeHash(ctx, HashSecret(s.Secret, code))
	switch {
	case err == nil && inv.Status == InvitationOpen && now.Before(inv.ExpiresAt):
		if err := s.R.Invitations.SetClaim(ctx, messenger, fromExternalID, inv.ID, now); err != nil {
			s.logWarn("invitation claim not stored", "err", err)
			s.say(ctx, messenger, chatID, "common.error.internal")
			return true, nil
		}
		return false, nil
	case err != nil && !errors.Is(err, ErrNotFound):
		s.logWarn("invitation lookup failed", "err", err)
		s.say(ctx, messenger, chatID, "common.error.internal")
		return true, nil
	}
	// The link the account opened last is the one it means: an older claim must not be accepted instead.
	if _, err := s.R.Invitations.TakeClaim(ctx, messenger, fromExternalID, time.Time{}); err != nil && !errors.Is(err, ErrNotFound) {
		s.logWarn("invitation claim not dropped", "err", err)
	}
	s.say(ctx, messenger, chatID, "bot.invitation.invalid")
	return true, nil
}

// AcceptClaim accepts the invitation the account claimed within InvitationClaimTTL, for the phone the messenger
// verified as the account's own (normalized). ok is false when there is no such claim: the ordinary activation
// goes on. A claim is used once, whatever the outcome.
func (s *InvitationService) AcceptClaim(ctx context.Context, typ, externalID, chatID, username, phone string) (Activation, bool, error) {
	var (
		out Activation
		ok  bool
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		id, err := s.R.Invitations.TakeClaim(ctx, typ, externalID, s.Now().Add(-InvitationClaimTTL))
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		ok, out = true, Activation{Result: InvitationRefused}
		inv, err := s.R.Invitations.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		acct := account{typ: typ, externalID: externalID, chatID: chatID, username: username}
		res, err := s.accept(ctx, inv, phone, &acct, nil)
		if err != nil {
			return err
		}
		if res.refusal != notRefused {
			return s.tellRefused(ctx, inv, res)
		}
		out = Activation{Result: res.result, User: res.user}
		return s.tellAccepted(ctx, inv, res, username)
	})
	if err != nil {
		return Activation{}, false, err
	}
	return out, ok, nil
}

// ActivateWithoutMessenger accepts an invitation for a person who can't use the bot (#242): it needs the phone and
// a premise and gives no role (someone with a role who can't log in must not count as staff). The account is
// active without a messenger; sharing the phone in the bot later links it. a must hold people.manage; the
// invitation is re-checked as its inviter, as in the bot.
func (s *InvitationService) ActivateWithoutMessenger(ctx context.Context, id int64, a Actor) (User, error) {
	var out User
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.inviter(ctx, a)
		if err != nil {
			return err
		}
		inv, err := s.R.Invitations.Get(ctx, id)
		if err != nil {
			return err
		}
		if inv.Status != InvitationOpen || !s.Now().Before(inv.ExpiresAt) {
			return ErrConflict
		}
		v := validation{}
		if len(inv.RoleIDs) > 0 {
			v.add("roles", "needs_messenger")
		}
		if inv.Phone == "" {
			v.add("phone", "required")
		}
		if len(inv.Premises) == 0 {
			v.add("premises", "required")
		}
		if err := v.err(); err != nil {
			return err
		}
		res, err := s.accept(ctx, inv, inv.Phone, nil, &byHand{a: a, by: by})
		if err != nil {
			return err
		}
		switch res.refusal {
		case notRefused:
			out = res.user
			return nil
		case refusedClosed, refusedAccount, refusedDisabled, refusedPending:
			return ErrConflict
		default:
			return ErrForbidden
		}
	})
	return out, err
}

// accept re-checks the invitation and, when it holds, applies the spec §6 table to the person with phone. acct is
// the messenger account that proved the phone, nil when an admin activates by hand (hand). Every refusal comes
// before the first write.
func (s *InvitationService) accept(ctx context.Context, inv Invitation, phone string, acct *account, hand *byHand) (acceptance, error) {
	refuse := func(r invRefusal, inviter User) (acceptance, error) {
		return acceptance{refusal: r, inviter: inviter}, nil
	}
	now := s.Now()
	if inv.Status != InvitationOpen || !now.Before(inv.ExpiresAt) {
		return refuse(refusedClosed, User{})
	}
	inviter, err := s.R.Users.Get(ctx, inv.CreatedBy)
	if errors.Is(err, ErrNotFound) {
		return refuse(refusedRights, User{})
	} else if err != nil {
		return acceptance{}, err
	}
	if inv.Phone != "" && inv.Phone != phone {
		return refuse(refusedWrongPhone, inviter)
	}

	// The person: the account with the phone, if any (an erased one holds "#<id>" and is never found).
	var target *User
	if t, err := s.R.Users.GetByPhone(ctx, phone); err == nil {
		target = &t
	} else if !errors.Is(err, ErrNotFound) {
		return acceptance{}, err
	}
	if acct != nil {
		held, err := s.R.Channels.GetByExternal(ctx, acct.typ, acct.externalID)
		switch {
		case err == nil && (target == nil || held.UserID != target.ID):
			// Held by someone else: only a rejected or erased person's account is free to take.
			owner, err := s.R.Users.Get(ctx, held.UserID)
			if err != nil {
				return acceptance{}, err
			}
			if !owner.FreesAccount() {
				return refuse(refusedAccount, inviter)
			}
		case err != nil && !errors.Is(err, ErrNotFound):
			return acceptance{}, err
		}
	}
	if target != nil && (target.ID == inviter.ID || (hand != nil && target.ID == hand.by.ID)) {
		return refuse(refusedOwn, inviter)
	}

	roles, ok, err := s.recheck(ctx, inv, inviter, target)
	if err != nil {
		return acceptance{}, err
	}
	if !ok || (hand != nil && target != nil && coversTarget(hand.by, *target) != nil) {
		return refuse(refusedRights, inviter)
	}

	linkedHere := false
	if target != nil {
		switch {
		case target.ErasedAt != nil:
			return refuse(refusedAccount, inviter)
		case target.Status == StatusDisabled:
			return refuse(refusedDisabled, inviter)
		case target.Status == StatusPendingApproval:
			return refuse(refusedPending, inviter)
		case target.Status != StatusActive && target.Status != StatusAwaitingActivation && target.Status != StatusRejected:
			return refuse(refusedAccount, inviter)
		}
		if acct != nil {
			chans, err := s.R.Channels.ListByUser(ctx, target.ID)
			if err != nil {
				return acceptance{}, err
			}
			for _, c := range chans {
				if c.Type != acct.typ {
					continue
				}
				if c.ExternalID != acct.externalID {
					return refuse(refusedAccount, inviter) // the person uses another account: it isn't replaced here
				}
				linkedHere = true
			}
		}
		if hand != nil && target.Status != StatusActive && len(target.Roles) > 0 {
			// Someone with a role who can't log in must not count as staff.
			return acceptance{}, &ValidationError{Fields: map[string]string{"roles": "needs_messenger"}}
		}
	}

	// Every check passed: the writes.
	byInviter := Actor{UserID: &inviter.ID}
	// The account and residency entries name whoever acted: the admin who pressed, when activated by hand.
	byActor := byInviter
	if hand != nil {
		byActor = hand.a
	}
	u, becameActive, err := s.openAccount(ctx, inv, phone, target, inviter, byActor, now)
	if err != nil {
		return acceptance{}, err
	}
	rs := s.roleService()
	rolesAdded := false
	for _, r := range roles {
		if held, ok := u.role(r.Key); ok {
			// A role they hold already lasts until the later of the two ends: an invitation never takes anything.
			if err := rs.setUntil(ctx, u, held, laterUntil(held.Until, inv.AccessUntil), byInviter); err != nil {
				return acceptance{}, err
			}
			continue
		}
		if err := rs.assign(ctx, u, r, inv.AccessUntil, byInviter); err != nil {
			return acceptance{}, err
		}
		rolesAdded = true
	}
	premisesAdded, err := s.addPremises(ctx, u.ID, inv.Premises, byActor, now)
	if err != nil {
		return acceptance{}, err
	}
	if acct != nil && !linkedHere {
		if err := linkAccount(ctx, s.R, s.Now, u, *acct); err != nil {
			return acceptance{}, err
		}
	}
	if u, err = s.R.Users.Get(ctx, u.ID); err != nil {
		return acceptance{}, err
	}
	if premisesAdded || becameActive {
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.locale(ctx), byInviter); err != nil {
			return acceptance{}, err
		}
	}
	if rolesAdded || (becameActive && len(u.Roles) > 0) {
		if err := SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), byInviter); err != nil {
			return acceptance{}, err
		}
	}
	if err := s.R.Invitations.Close(ctx, inv.ID, InvitationUsed, now, &u.ID); err != nil {
		return acceptance{}, err
	}
	if err := queueMenus(ctx, s.R, u.ID); err != nil { // new rights, premises or a new account: a new menu
		return acceptance{}, err
	}
	audit, details := Actor{UserID: &u.ID}, map[string]any(nil)
	if hand != nil {
		audit, details = hand.a, map[string]any{"manual": true}
	}
	if err := s.audit(ctx, audit, ActInvitationAccepted, inv.ID, details); err != nil {
		return acceptance{}, err
	}

	// An account the bot reaches for the first time is Activated: the consent step and user.activated follow
	// (AuthService). An active account that only got more is InvitationAccepted; the modules hear of new premises.
	result := InvitationAccepted
	if acct != nil && (becameActive || !linkedHere) {
		result = Activated
	} else if premisesAdded && !becameActive && s.Events != nil {
		payload, err := userActivatedPayload(ctx, s.R.Users, u.ID)
		if err != nil {
			return acceptance{}, err
		}
		events := s.Events
		storage.AfterCommitCtx(ctx, func(ctx context.Context) {
			events(context.WithoutCancel(ctx), UserPremisesChangedTopic, payload)
		})
	}
	return acceptance{inviter: inviter, user: u, result: result}, nil
}

// recheck checks the invitation against the state now, as its inviter: false refuses it (spec §6, §8.1).
func (s *InvitationService) recheck(ctx context.Context, inv Invitation, inviter User, target *User) ([]Role, bool, error) {
	if !inviter.Can(PermPeopleManage) {
		return nil, false, nil
	}
	roles := make([]Role, 0, len(inv.RoleIDs))
	for _, id := range inv.RoleIDs {
		r, err := s.R.Roles.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return nil, false, nil
		} else if err != nil {
			return nil, false, err
		}
		roles = append(roles, r)
	}
	// Premises go with their house or status by cascade: an invitation that gives nothing is no invitation.
	if len(roles) == 0 && len(inv.Premises) == 0 {
		return nil, false, nil
	}
	if mayInvite(inviter, roles) != nil {
		return nil, false, nil
	}
	who := User{} // a new account
	if target != nil {
		who = *target
		if coversTarget(inviter, who) != nil {
			return nil, false, nil
		}
	}
	risk, err := RiskPermissions(ctx, s.R)
	if err != nil {
		return nil, false, err
	}
	rs, a := s.roleService(), Actor{UserID: &inviter.ID}
	for _, r := range roles {
		if RoleNeedsPhone(r, risk) && inv.Phone == "" {
			return nil, false, nil
		}
		if err := rs.mayChange(ctx, a, who, r, true); errors.Is(err, ErrForbidden) {
			return nil, false, nil
		} else if err != nil {
			return nil, false, err
		}
	}
	v := validation{}
	for _, p := range inv.Premises {
		if err := checkResidencyRules(ctx, s.R, v, "premiseId", "statusId", p.PremiseID, p.StatusID); err != nil {
			return nil, false, err
		}
	}
	return roles, v.err() == nil, nil
}

// openAccount makes the account the invitation is accepted on active: a new one with the invitation's name, an
// awaiting one activated, a rejected one reused (spec §6). An active one stays as it is. becameActive tells
// whether it was not active before.
func (s *InvitationService) openAccount(ctx context.Context, inv Invitation, phone string, target *User, inviter User, by Actor, now time.Time) (User, bool, error) {
	if target == nil {
		u := User{Phone: phone, FirstName: inv.FirstName, LastName: inv.LastName, Status: StatusActive, Source: SourceAdmin,
			ApprovedBy: &inviter.ID, ApprovedAt: &now, ActivatedAt: &now}
		if err := s.R.Users.Create(ctx, &u); err != nil {
			return User{}, false, err
		}
		return u, true, s.R.Audit.Add(ctx, AuditEntry{At: now, ActorUserID: by.UserID, Action: ActUserCreated,
			Target: UserTarget(u.ID), Details: map[string]any{"invitation": inv.ID}})
	}
	u := *target
	if u.Status == StatusActive {
		return u, false, nil
	}
	if u.Status == StatusRejected {
		// The rejected application's premises were turned down: only the invitation's come with the account. The
		// inviter's names replace the ones the person gave; the history stays in the audit log.
		old, err := s.R.Residencies.ListByUser(ctx, u.ID)
		if err != nil {
			return User{}, false, err
		}
		for _, r := range old {
			if err := s.R.Residencies.Delete(ctx, r.ID); err != nil {
				return User{}, false, err
			}
		}
		u.FirstName, u.LastName = inv.FirstName, inv.LastName
		u.RejectedAt, u.ApplicationNote = nil, ""
		u.ApprovedBy, u.ApprovedAt = &inviter.ID, &now
	}
	u.Status, u.ActivatedAt, u.MovedOutAt = StatusActive, &now, nil
	if err := s.R.Users.Update(ctx, &u); err != nil {
		return User{}, false, err
	}
	return u, true, s.R.Audit.Add(ctx, AuditEntry{At: now, ActorUserID: by.UserID, Action: ActUserActivated,
		Target: UserTarget(u.ID), Details: map[string]any{"invitation": inv.ID}})
}

// addPremises gives the person the invitation's premises they don't have yet, each audited as an admin's residency
// change; true when any was added.
func (s *InvitationService) addPremises(ctx context.Context, userID int64, list []InvitationPremise, by Actor, now time.Time) (bool, error) {
	have, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	held := make(map[int64]bool, len(have))
	for _, r := range have {
		held[r.PremiseID] = true
	}
	added := false
	for _, p := range list {
		if held[p.PremiseID] {
			continue
		}
		r := Residency{UserID: userID, PremiseID: p.PremiseID, StatusID: p.StatusID, CreatedAt: now}
		if err := s.R.Residencies.Create(ctx, &r); err != nil {
			return false, err
		}
		if err := s.R.Audit.Add(ctx, AuditEntry{At: now, ActorUserID: by.UserID, Action: ActUserUpdated,
			Target: UserTarget(userID), Details: map[string]any{"residencyAdded": r.ID}}); err != nil {
			return false, err
		}
		held[p.PremiseID], added = true, true
	}
	return added, nil
}

// tell queues a notice about the invitation for its inviter, in their language; an inviter who is no longer active
// hears nothing.
func (s *InvitationService) tell(ctx context.Context, inviter User, invID int64, key string, data map[string]any) error {
	if s.Notifier == nil || s.I18n == nil || inviter.ID == 0 || inviter.Status != StatusActive {
		return nil
	}
	loc := s.I18n.Pick(inviter.Locale, s.locale(ctx))
	_, err := s.Notifier.SendToUserID(ctx, inviter.ID, OutMessage{Text: s.I18n.T(loc, key, data, nil)}, InvitationTarget(invID))
	return err
}

// tellRefused tells the inviter why their invitation was not accepted, where they can do something about it. Each
// kind is told once an hour per invitation, so nobody can flood the inviter through a forwarded link.
func (s *InvitationService) tellRefused(ctx context.Context, inv Invitation, res acceptance) error {
	var key, limit string
	id := strconv.FormatInt(inv.ID, 10)
	switch res.refusal {
	case refusedWrongPhone:
		key, limit = "bot.invitation.wrongPhone", "invwrong:"+id
	case refusedDisabled:
		key, limit = "bot.invitation.disabled", "invdisabled:"+id
	case refusedPending:
		key, limit = "bot.invitation.pending", "invpending:"+id
	case refusedRights:
		key, limit = "bot.invitation.rightsChanged", "invrights:"+id
	default:
		return nil
	}
	if s.Limits != nil && !s.Limits.Allow(limit, 1, invitationNoticeWindow) {
		return nil
	}
	name := strings.TrimSpace(inv.FirstName + " " + inv.LastName)
	return s.tell(ctx, res.inviter, inv.ID, key, map[string]any{"Name": MaskIfPhone(res.inviter, name)})
}

// tellAccepted tells the inviter who accepted, with the phone and messenger username as they may see them and a
// link to the card where the access is taken back.
func (s *InvitationService) tellAccepted(ctx context.Context, inv Invitation, res acceptance, username string) error {
	phone, user := ContactsFor(res.inviter, res.user.Phone, username)
	return s.tell(ctx, res.inviter, inv.ID, "bot.invitation.acceptedNotice", map[string]any{
		"Name": DisplayName(res.inviter, res.user), "Phone": phone, "Username": user,
		"URL": strings.TrimRight(s.PublicURL, "/") + "/admin/users/" + strconv.FormatInt(res.user.ID, 10)})
}
