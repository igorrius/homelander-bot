package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// People who leave the community (#394): someone sold their flat and moved out, or asks to have their data erased.
// "Moved out" closes the account and keeps the history; "erase" also takes the person's data out and leaves an
// empty account (#<id>) so votes, contributions and the audit keep adding up. Whether a person also leaves the
// house's groups is a module's decision: the core tells the modules (bus:user.deactivated) and lets them remove the
// person (chat.remove).

// UserDeactivatedTopic is the core event (bus:user.deactivated) of a person whose account was closed: an admin
// disabled it, marked the person as moved out or erased their data. Its payload is {user, resident, reason}:
// resident as it was before, reason one of the Deactivated* codes.
const UserDeactivatedTopic = "user.deactivated"

// Why an account was closed.
const (
	DeactivatedDisabled = "disabled"
	DeactivatedMovedOut = "moved_out"
	DeactivatedErased   = "erased"
)

// ErasedAccountGrace is how long an erased person's messenger account is kept, so the modules still find them in
// the groups and can take them out; the privacy sweep deletes it then.
const ErasedAccountGrace = 24 * time.Hour

// NoticeErasure is the notice that someone asked to have their data erased (#394).
const NoticeErasure = "erasure"

// Audit actions of leaving.
const (
	ActUserMovedOut       = "user.moved_out"
	ActUserEraseRequested = "user.erase_requested"
	ActUserEraseCancelled = "user.erase_cancelled"
	ActUserEraseDeclined  = "user.erase_declined"
	ActUserErased         = "user.erased"
)

// ErasedPhone is what an erased account keeps in place of the phone number: unique, and never a number anyone
// can sign in with.
func ErasedPhone(id int64) string { return "#" + strconv.FormatInt(id, 10) }

// deactivated tells the modules, once the transaction is done, that u's account was closed. u is the person as they
// were just before (loaded before the status and residencies changed), so "resident" says whether they were a
// resident (Resident) when it happened.
func (s *UserService) deactivated(ctx context.Context, u User, reason string) {
	if s.Events == nil {
		return
	}
	events := s.Events
	payload := map[string]any{"user": u.ID, "resident": u.Resident(), "reason": reason}
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(context.WithoutCancel(ctx), UserDeactivatedTopic, payload) })
}

// closeAccount blocks u (who is loaded and checked): status disabled, sessions ended, agents disconnected. The
// caller saves u.
func (s *UserService) closeAccount(ctx context.Context, u *User, actor Actor, reason string) error {
	if u.Source == SourceBootstrap {
		return ErrFirstAdmin
	}
	if u.Status != StatusDisabled {
		if last, err := s.isLastActiveAdmin(ctx, *u); err != nil {
			return err
		} else if last {
			return ErrLastAdmin
		}
	}
	u.Status = StatusDisabled
	if err := s.R.Sessions.DeleteByUser(ctx, u.ID); err != nil {
		return err
	}
	return revokeUserGrants(ctx, s.R, s.Now(), u.ID, actor, reason)
}

// dropResidencies takes the person out of every premise and returns how many there were.
func (s *UserService) dropResidencies(ctx context.Context, userID int64, actor Actor) (int, error) {
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return 0, err
	}
	for _, r := range rs {
		if err := s.R.Residencies.Delete(ctx, r.ID); err != nil {
			return 0, err
		}
	}
	if len(rs) > 0 {
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return 0, err
		}
	}
	return len(rs), nil
}

// MoveOutInput is what an admin says when a person moved out.
type MoveOutInput struct {
	// OwnershipEnd ("YYYY-MM-DD"), when set, ends the person's current ownership records on that day (the next
	// owner's first day). Empty leaves the records as they are.
	OwnershipEnd string
}

// MoveOut marks a person as moved out: the account is closed (as Disable does) and loses every role, they no longer
// live anywhere or count as a resident, and, if asked, their ownership records end. Their history stays. The modules hear
// bus:user.deactivated with reason moved_out. As with Disable, a person with a role is moved out only by a holder of
// roles.assign.
func (s *UserService) MoveOut(ctx context.Context, id int64, in MoveOutInput, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		if u.ErasedAt != nil || u.MergedInto != nil {
			return ErrConflict
		}
		if err := s.mayStripRoles(ctx, actor, u); err != nil {
			return err
		}
		was := u
		if err := s.closeAccount(ctx, &u, actor, ActUserMovedOut); err != nil {
			return err
		}
		if err := s.roleService().StripAll(ctx, was, actor, DeactivatedMovedOut); err != nil {
			return err
		}
		n, err := s.dropResidencies(ctx, id, actor)
		if err != nil {
			return err
		}
		closed := 0
		if in.OwnershipEnd != "" {
			v := validation{}
			checkDay(v, "ownershipEnd", in.OwnershipEnd)
			if err := v.err(); err != nil {
				return err
			}
			if s.CloseOwnerships == nil {
				return &ValidationError{Fields: map[string]string{"ownershipEnd": "unavailable"}}
			}
			if closed, err = s.CloseOwnerships(ctx, id, in.OwnershipEnd, actor); err != nil {
				return err
			}
		}
		now := s.Now()
		u.HasResidency, u.MovedOutAt = false, &now
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		d := map[string]any{"residencies": n, "ownershipsClosed": closed}
		if in.OwnershipEnd != "" {
			d["ownershipEnd"] = in.OwnershipEnd
		}
		if err := s.audit(ctx, actor, ActUserMovedOut, UserTarget(id), d); err != nil {
			return err
		}
		if err := queueMenus(ctx, s.R, id); err != nil { // the menu goes with the account
			return err
		}
		s.deactivated(ctx, was, DeactivatedMovedOut)
		return nil
	})
}

// RequestErase records that a person asks to have their data erased and tells the people the notification
// settings choose. Asking again changes nothing.
func (s *UserService) RequestErase(ctx context.Context, userID int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, userID)
		if err != nil {
			return err
		}
		if u.ErasedAt != nil || u.EraseRequestedAt != nil {
			return nil
		}
		now := s.Now()
		u.EraseRequestedAt = &now
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, ActUserEraseRequested, UserTarget(userID), nil); err != nil {
			return err
		}
		return s.noticeEraseRequested(ctx, u)
	})
}

// CancelEraseRequest takes back the person's own request to erase their data.
func (s *UserService) CancelEraseRequest(ctx context.Context, userID int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, userID)
		if err != nil {
			return err
		}
		if u.EraseRequestedAt == nil || u.ErasedAt != nil {
			return nil
		}
		u.EraseRequestedAt = nil
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActUserEraseCancelled, UserTarget(userID), nil)
	})
}

// DeclineErase turns a person's request down (the community must keep their data, say, while they still live
// there) and tells them in the bot to talk to the admins.
func (s *UserService) DeclineErase(ctx context.Context, id int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		if u.EraseRequestedAt == nil || u.ErasedAt != nil {
			return ErrConflict
		}
		u.EraseRequestedAt = nil
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, ActUserEraseDeclined, UserTarget(id), nil); err != nil {
			return err
		}
		if s.Notifier == nil || s.I18n == nil {
			return nil
		}
		loc := u.Locale
		if loc == "" {
			loc = s.defaultLocale(ctx)
		}
		_, err = s.Notifier.SendToUser(ctx, u.ID, OutMessage{Text: s.I18n.T(loc, "notify.erase.declined", nil, nil)},
			"erase:"+strconv.FormatInt(u.ID, 10))
		return err
	})
}

// Erase takes a person's data out of the system: name and phone, premises, labels, sessions, connected agents and
// personal tokens, the values of fields about them, and what each purpose keeps (in the anonymize mode: their
// contributions stay without them, their scans and cars go). The account stays, empty (#<id>, disabled), so the
// history keeps adding up; their ownership records stay in the register, no longer linked to the account. The
// messenger account is kept for ErasedAccountGrace so the modules can still take them out of groups. A person who
// holds a role must lose it first: erasing stays a deliberate two-step.
func (s *UserService) Erase(ctx context.Context, id int64, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return err
		}
		if u.ErasedAt != nil {
			return ErrConflict
		}
		if u.Source == SourceBootstrap {
			return ErrFirstAdmin
		}
		if len(u.Roles) > 0 {
			return &ValidationError{Fields: map[string]string{"role": "staff"}}
		}
		was, requested := u, u.EraseRequestedAt != nil
		if err := s.closeAccount(ctx, &u, actor, ActUserErased); err != nil {
			return err
		}
		if _, err := s.dropResidencies(ctx, id, actor); err != nil {
			return err
		}
		if err := s.R.Labels.DeleteTarget(ctx, LabelTarget{Type: TargetUser, ID: id}); err != nil {
			return err
		}
		if err := s.erasePersonal(ctx, id, actor); err != nil {
			return err
		}
		if err := s.eraseNote(ctx, id); err != nil {
			return err
		}
		now := s.Now()
		u.FirstName, u.LastName, u.Phone, u.Locale, u.ApplicationNote = "", "", ErasedPhone(id), "", ""
		u.HasResidency, u.IsMCP = false, false
		u.EraseRequestedAt, u.AccessEndedAt, u.ErasedAt = nil, nil, &now
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, ActUserErased, UserTarget(id), map[string]any{"requested": requested}); err != nil {
			return err
		}
		// Queued while the messenger account is still kept (ErasedAccountGrace): the queue keeps the chat.
		if err := queueMenus(ctx, s.R, id); err != nil {
			return err
		}
		// Also when the account was closed before (moved out, disabled): a module that acts only on erased people
		// hears it. A rejected applicant's account was never opened (#407): nothing to tell, and a module must not
		// take them out of a group they were in before they applied.
		if was.Status != StatusRejected {
			s.deactivated(ctx, was, DeactivatedErased)
		}
		return nil
	})
}

// erasePersonal deletes what the purposes, the fields, the tokens and the join requests keep about a person.
func (s *UserService) erasePersonal(ctx context.Context, id int64, actor Actor) error {
	for _, h := range s.EraseHooks {
		if err := h(ctx, id); err != nil {
			return err
		}
	}
	if s.Privacy != nil {
		// Before the owners are unlinked: the property's step finds the person's records through them.
		for _, p := range s.Privacy.Purposes() {
			if p.OnWithdraw == nil {
				continue
			}
			if err := p.OnWithdraw(ctx, id, privacy.WithdrawAnonymize); err != nil {
				return err
			}
		}
	}
	if s.R.Property != nil {
		owners, err := s.R.Property.OwnersByUser(ctx, id)
		if err != nil {
			return err
		}
		for _, o := range owners {
			o.UserID = nil
			if err := s.R.Property.UpdateOwner(ctx, &o); err != nil {
				return err
			}
		}
	}
	if s.R.Fields != nil {
		defs, err := s.R.Fields.Defs(ctx, FieldOnPerson, true)
		if err != nil {
			return err
		}
		for _, d := range defs {
			if err := s.R.Fields.DeleteValue(ctx, d.ID, id); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
	}
	if s.R.ServiceAccounts != nil {
		all, err := s.R.ServiceAccounts.List(ctx)
		if err != nil {
			return err
		}
		for _, a := range all {
			if a.UserID != nil && *a.UserID == id && a.RevokedAt == nil {
				if err := s.R.ServiceAccounts.Revoke(ctx, a.ID, s.Now()); err != nil {
					return err
				}
			}
		}
	}
	if s.R.JoinRequests != nil {
		chans, err := s.R.Channels.ListByUser(ctx, id)
		if err != nil {
			return err
		}
		for _, c := range chans {
			reqs, err := s.R.JoinRequests.ListByUser(ctx, c.Type, c.ExternalID, time.Time{})
			if err != nil {
				return err
			}
			for _, jr := range reqs {
				if err := s.R.JoinRequests.Delete(ctx, jr.ChatID, c.ExternalID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// EraseRequests returns the people who asked to have their data erased and wait for the admins, oldest first.
func (s *UserService) EraseRequests(ctx context.Context) ([]User, error) {
	us, _, err := s.R.Users.List(ctx, UserFilter{EraseRequested: true})
	if err != nil {
		return nil, err
	}
	sortByEraseRequest(us)
	return us, nil
}

func sortByEraseRequest(us []User) {
	for i := 1; i < len(us); i++ {
		for j := i; j > 0 && us[j].EraseRequestedAt.Before(*us[j-1].EraseRequestedAt); j-- {
			us[j], us[j-1] = us[j-1], us[j]
		}
	}
}

// noticeEraseRequested tells the people the notification settings choose that u asks to have their data erased.
func (s *UserService) noticeEraseRequested(ctx context.Context, u User) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	// No phone number: the notice may go to a group.
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		name = "#" + strconv.FormatInt(u.ID, 10)
	}
	url := s.url("/admin/users/" + strconv.FormatInt(u.ID, 10))
	return s.Notifier.Notice(ctx, NoticeErasure, func(loc string) (OutMessage, error) {
		text := s.I18n.T(loc, "notify.erase.requested", map[string]any{"Name": name}, nil)
		return linkMessage(text, s.I18n.T(loc, "notify.erase.button", nil, nil), url), nil
	}, func(to int64) string { return "erase:" + strconv.FormatInt(u.ID, 10) + ":" + strconv.FormatInt(to, 10) })
}

// EraseRejected erases the data of the applicants still rejected after the time the application settings keep it
// (#407): their name, phone, premises, consents and note go; an empty account (#<id>) stays for the audit. Someone who
// applied again in the meantime is pending, not rejected, and stays. It returns how many it erased.
func (s *UserService) EraseRejected(ctx context.Context) (int, error) {
	st, err := s.ApplicationSettings(ctx)
	if err != nil {
		return 0, err
	}
	keep := st.RejectedKeep()
	if keep <= 0 {
		return 0, nil
	}
	rejected := StatusRejected
	us, _, err := s.R.Users.List(ctx, UserFilter{Status: &rejected})
	if err != nil {
		return 0, err
	}
	before, n := s.Now().Add(-keep), 0
	for _, u := range us {
		if u.ErasedAt != nil || len(u.Roles) > 0 || u.Source == SourceBootstrap || u.RejectedAt == nil || u.RejectedAt.After(before) {
			continue
		}
		if err := s.Erase(ctx, u.ID, Actor{}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
