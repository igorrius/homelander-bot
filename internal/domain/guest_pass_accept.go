package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// Accepting a guest pass. The guest opens t.me/<bot>?start=pass_<code>. An account the bot knows as an active person
// accepts at once; anyone else is asked for their phone, as on /start, and the pass is claimed for them meanwhile
// (AuthService asks AcceptClaim when they share it). Every refusal gives the same neutral answer: whose link it is and
// why it does not work is nobody's business but the issuer's.

func (s *GuestPassService) logWarn(msg string, args ...any) {
	if s.Log != nil {
		s.Log.Warn(msg, args...)
	}
}

// send sends m to the person's chat at once: they wait for the answer to their /start.
func (s *GuestPassService) send(ctx context.Context, messenger, chatID string, m OutMessage) error {
	ms, err := s.Messengers.Get(messenger)
	if err == nil {
		_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
	}
	return err
}

func (s *GuestPassService) say(ctx context.Context, messenger, chatID, loc, key string) {
	if err := s.send(ctx, messenger, chatID, OutMessage{Text: s.I18n.T(loc, key, nil, nil)}); err != nil {
		s.logWarn("guest pass answer not sent", "err", err)
	}
}

// linkedUser is the active person the messenger account belongs to; nil for anyone else.
func (s *GuestPassService) linkedUser(ctx context.Context, messenger, externalID string) (*User, error) {
	ch, err := knownAccount(ctx, s.R, messenger, externalID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	u, err := s.R.Users.Get(ctx, ch.UserID)
	if err != nil || u.Status != StatusActive {
		return nil, err
	}
	return &u, nil
}

// OnStart takes the deep link "pass_<code>": true when it was answered here, false when the bot must ask for the phone.
func (s *GuestPassService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	code, ok := strings.CutPrefix(payload, GuestPassStartPrefix)
	if !ok {
		return false, nil
	}
	loc := s.I18n.Pick(s.locale(ctx))
	if s.Limits != nil && !s.Limits.Allow("passstart:"+messenger+":"+fromExternalID, guestPassStartLimit, guestPassStartWindow) {
		s.say(ctx, messenger, chatID, loc, "bot.guest.invalid")
		return true, nil
	}
	var (
		answer OutMessage
		done   bool
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		answer, done = OutMessage{}, true
		// The link opened last is the one meant: earlier claims of the account are dropped.
		if _, err := s.R.GuestPasses.TakeClaim(ctx, messenger, fromExternalID, time.Time{}); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := s.R.Invitations.TakeClaim(ctx, messenger, fromExternalID, time.Time{}); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		u, err := s.linkedUser(ctx, messenger, fromExternalID)
		if err != nil {
			return err
		}
		if u != nil {
			loc = s.I18n.Pick(u.Locale, s.locale(ctx))
		}
		answer.Text = s.I18n.T(loc, "bot.guest.invalid", nil, nil)
		if on, err := guestPassesOn(ctx, s.R); err != nil || !on {
			return err
		}
		g, err := s.R.GuestPasses.GetByCodeHash(ctx, HashSecret(s.Secret, code))
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if !g.LiveAt(s.Now()) {
			return nil
		}
		if g.Status == GuestPassAccepted { // the guest opened their own link again
			if u != nil && *g.GuestID == u.ID {
				answer = s.guestMessage(loc, g)
			}
			return nil
		}
		if u == nil {
			done = false
			return s.R.GuestPasses.SetClaim(ctx, messenger, fromExternalID, g.ID, s.Now())
		}
		if ok, err := s.acceptable(ctx, g, u.Phone); err != nil || !ok {
			return err
		}
		if g, err = s.accept(ctx, g, *u); err != nil {
			return err
		}
		answer = s.guestMessage(loc, g)
		return nil
	})
	if err != nil {
		s.logWarn("guest pass not opened", "err", err)
		s.say(ctx, messenger, chatID, loc, "common.error.internal")
		return true, nil
	}
	if !done {
		return false, nil
	}
	return true, s.send(ctx, messenger, chatID, answer)
}

// acceptable reports whether the person with the phone may accept the open pass: the module is on, the issuer may
// still issue it, the phone is the one they typed, if any, and is not their own.
func (s *GuestPassService) acceptable(ctx context.Context, g GuestPass, phone string) (bool, error) {
	if g.Status != GuestPassOpen || !g.LiveAt(s.Now()) || (g.Phone != "" && g.Phone != phone) {
		return false, nil
	}
	if on, err := guestPassesOn(ctx, s.R); err != nil || !on {
		return false, err
	}
	_, issuer, ok, err := passSource(ctx, s.R, g)
	return ok && issuer.Phone != phone, err
}

// AcceptClaim accepts the pass the account claimed within guestPassClaimTTL, for the phone the messenger proved
// (normalized); name is the account's own, for a new guest. ok false: there is no such claim, or the phone belongs to
// someone here whose account is not connected yet, and the ordinary activation goes on (they open the link again
// after it). A claim is used once. Call it in the activation's transaction.
func (s *GuestPassService) AcceptClaim(ctx context.Context, acct account, name, phone string) (Activation, bool, error) {
	id, err := s.R.GuestPasses.TakeClaim(ctx, acct.typ, acct.externalID, s.Now().Add(-guestPassClaimTTL))
	if errors.Is(err, ErrNotFound) {
		return Activation{}, false, nil
	} else if err != nil {
		return Activation{}, false, err
	}
	refused := Activation{Result: GuestPassRefused}
	g, err := s.R.GuestPasses.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return refused, true, nil
	} else if err != nil {
		return Activation{}, false, err
	}
	u, g, how, err := s.admit(ctx, acct, name, phone, g)
	switch {
	case err != nil:
		return Activation{}, false, err
	case how == admitOrdinary:
		return Activation{}, false, nil
	case how == admitRefused:
		return refused, true, nil
	}
	m := s.guestMessage(s.I18n.Pick(u.Locale, s.locale(ctx)), g)
	return Activation{Result: GuestPassGranted, User: u, Then: &m}, true, nil
}

// admission is how a pass's acceptance by a proved phone went.
type admission int

const (
	admitDone     admission = iota
	admitRefused            // the pass is not for them
	admitOrdinary           // someone here whose account is not connected yet: the ordinary activation goes on
)

// admit accepts a pass for an account that proved its phone and belongs to no active person.
func (s *GuestPassService) admit(ctx context.Context, acct account, name, phone string, g GuestPass) (User, GuestPass, admission, error) {
	refuse := func(err error) (User, GuestPass, admission, error) { return User{}, g, admitRefused, err }
	u, err := s.R.Users.GetByPhone(ctx, phone)
	known := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return refuse(err)
	}
	if known && (u.Status == StatusActive || u.Status == StatusAwaitingActivation) {
		return User{}, g, admitOrdinary, nil
	}
	if known && u.Status != StatusRejected {
		return refuse(nil) // blocked, or with an open application
	}
	if ok, err := s.acceptable(ctx, g, phone); err != nil || !ok {
		return refuse(err)
	}
	// The messenger account may be held only by someone whose account is free to take.
	held, err := s.R.Channels.GetByExternal(ctx, acct.typ, acct.externalID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return refuse(err)
	}
	linkedHere := err == nil && known && held.UserID == u.ID
	if err == nil && !linkedHere {
		owner, err := s.R.Users.Get(ctx, held.UserID)
		if err != nil || !owner.FreesAccount() {
			return refuse(err)
		}
	}
	if known && !linkedHere {
		if other, err := hasChannel(ctx, s.R, u.ID, acct.typ); err != nil || other {
			return refuse(err)
		}
	}
	if u, err = s.openGuest(ctx, u, g, name, phone); err != nil {
		return refuse(err)
	}
	if !linkedHere {
		if err := linkAccount(ctx, s.R, s.Now, u, acct); err != nil {
			return refuse(err)
		}
	}
	g, err = s.accept(ctx, g, u)
	return u, g, admitDone, err
}

// AcceptExpected accepts the waiting passes made for exactly this phone, without their links, and returns the guest and
// the passes; nil when there are none. fits says whether a pass matters here, by its issuer and what it gives. The
// phone is the one the messenger proved for the account. Call it in a transaction.
func (s *GuestPassService) AcceptExpected(ctx context.Context, acct account, name, phone string, fits func(issuer User, gives []Permission) (bool, error)) (*User, []GuestPass, error) {
	live, err := s.R.GuestPasses.Live(ctx)
	if err != nil {
		return nil, nil, err
	}
	live = slices.DeleteFunc(live, func(g GuestPass) bool { return g.Phone == "" || g.Phone != phone })
	if len(live) == 0 {
		return nil, nil, nil
	}
	catalog, err := ModulePermissionCatalog(ctx, s.R)
	if err != nil {
		return nil, nil, err
	}
	modules, risk := modulePermSet(catalog), riskOf(catalog)
	u, err := s.linkedUser(ctx, acct.typ, acct.externalID)
	if err != nil || u != nil && u.Phone != phone {
		return nil, nil, err
	}
	var out []GuestPass
	for _, g := range live {
		if ok, err := s.acceptable(ctx, g, phone); err != nil {
			return nil, nil, err
		} else if !ok {
			continue
		}
		t, issuer, _, err := passSource(ctx, s.R, g)
		if err != nil {
			return nil, nil, err
		}
		gives := slices.DeleteFunc(passable(t, modules, risk), func(p Permission) bool { return !issuer.Can(p) })
		if ok, err := fits(issuer, gives); err != nil {
			return nil, nil, err
		} else if !ok {
			continue
		}
		if u == nil {
			x, taken, how, err := s.admit(ctx, acct, name, phone, g)
			if err != nil || how != admitDone {
				return nil, nil, err
			}
			u, out = &x, append(out, taken)
			continue
		}
		if g, err = s.accept(ctx, g, *u); err != nil {
			return nil, nil, err
		}
		out = append(out, g)
	}
	if len(out) == 0 {
		return nil, nil, nil
	}
	return u, out, nil
}

// openGuest makes the guest's account: a new one, or a rejected applicant's reused (its premises were turned down).
func (s *GuestPassService) openGuest(ctx context.Context, u User, g GuestPass, name, phone string) (User, error) {
	now, action := s.Now(), ActUserActivated
	first, last, _ := strings.Cut(strings.Join(strings.Fields(name), " "), " ")
	if first == "" {
		first = g.Note
	}
	first, last = truncateRunes(first, maxGuestNote), truncateRunes(last, maxGuestNote)
	if u.ID == 0 {
		action = ActUserCreated
		u = User{Phone: phone, FirstName: first, LastName: last, Status: StatusActive, Source: SourceAdmin,
			ApprovedBy: &g.IssuedBy, ApprovedAt: &now, ActivatedAt: &now}
		if err := s.R.Users.Create(ctx, &u); err != nil {
			return User{}, err
		}
	} else {
		old, err := s.R.Residencies.ListByUser(ctx, u.ID)
		if err != nil {
			return User{}, err
		}
		for _, r := range old {
			if err := s.R.Residencies.Delete(ctx, r.ID); err != nil {
				return User{}, err
			}
		}
		u.Status, u.ActivatedAt, u.RejectedAt, u.ApplicationNote = StatusActive, &now, nil, ""
		u.ApprovedBy, u.ApprovedAt = &g.IssuedBy, &now
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return User{}, err
		}
	}
	if err := s.audit(ctx, Actor{UserID: &u.ID}, action, UserTarget(u.ID), map[string]any{"guestPass": g.ID}); err != nil {
		return User{}, err
	}
	return s.R.Users.Get(ctx, u.ID)
}

// accept gives the open pass to u and tells its issuer, once.
func (s *GuestPassService) accept(ctx context.Context, g GuestPass, u User) (GuestPass, error) {
	now := s.Now()
	g.Status, g.GuestID, g.AcceptedAt = GuestPassAccepted, &u.ID, &now
	g.Begun = g.ActiveAt(now)
	if err := s.R.GuestPasses.Update(ctx, g); err != nil {
		return g, err
	}
	if u.AccessEndedAt != nil {
		u.AccessEndedAt = nil
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return g, err
		}
	}
	if err := queueMenus(ctx, s.R, u.ID); err != nil {
		return g, err
	}
	if err := s.audit(ctx, Actor{UserID: &u.ID}, ActGuestPassAccepted, GuestPassTarget(g.ID), map[string]any{"type": g.TypeName}); err != nil {
		return g, err
	}
	issuer, err := s.R.Users.Get(ctx, g.IssuedBy)
	if err != nil || s.Notifier == nil {
		return g, err
	}
	loc := s.I18n.Pick(issuer.Locale, s.locale(ctx))
	_, err = s.Notifier.SendToUserID(ctx, issuer.ID, OutMessage{Text: s.I18n.T(loc, "bot.guest.acceptedNotice", map[string]any{
		"Name": DisplayName(issuer, u), "Type": g.TypeName, "Note": g.Note, "Until": localTime(g.EndsAt)}, nil)}, GuestPassTarget(g.ID))
	return g, err
}

// guestMessage tells the guest what they got: the type, when it works, what is kept about them, and the button that
// lists what they may do once it works.
func (s *GuestPassService) guestMessage(loc string, g GuestPass) OutMessage {
	data := map[string]any{"Type": g.TypeName, "From": localTime(g.StartsAt), "Until": localTime(g.EndsAt),
		"Days": int(GuestDataKeep / (24 * time.Hour))}
	if g.ActiveAt(s.Now()) {
		return OutMessage{Text: s.I18n.T(loc, "bot.guest.active", data, nil), Keyboard: s.servicesKeyboard(loc)}
	}
	return OutMessage{Text: s.I18n.T(loc, "bot.guest.later", data, nil)}
}

func (s *GuestPassService) servicesKeyboard(loc string) [][]LinkButton {
	return [][]LinkButton{{{Text: s.I18n.T(loc, "bot.guest.open", nil, nil), Data: ActionButtonPrefix}}}
}
