package domain

import (
	"context"
	"slices"
	"strconv"
	"time"
)

// Roles until a time (temporary access, #412): any role but Administrator may be given until a time, for someone who
// helps for a while. The rules:
//   - the end is exact: nobody holds an ended role (the store leaves it out of User.Roles and of every list of
//     holders), whether or not EndDue has cleaned it up yet;
//   - EndDue takes the ended roles out as Unassign does (audit, menus, labels, sessions) and tells the person;
//   - whoever is left with no role and no premise is marked (User.AccessEndedAt): they may apply as a resident, and
//     their data is erased AccessEndedKeep later (UserService.EraseAccessEnded).

// AccessEndedKeep is how long the data of someone whose temporary access ended is kept.
const AccessEndedKeep = 30 * 24 * time.Hour

// StripRoleEnded is the reason of the role.unassigned entry of a role whose time ended.
const StripRoleEnded = "ended"

// role returns the role the person holds under key.
func (u User) role(key string) (RoleRef, bool) {
	i := slices.IndexFunc(u.Roles, func(r RoleRef) bool { return r.Key == key })
	if i < 0 {
		return RoleRef{}, false
	}
	return u.Roles[i], true
}

// untilDetail is an end as audit entries hold it; nil for none.
func untilDetail(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func sameUntil(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

// laterUntil returns the later of two ends; no end is the latest.
func laterUntil(a, b *time.Time) *time.Time {
	if a == nil || b == nil {
		return nil
	}
	if a.Before(*b) {
		return b
	}
	return a
}

// checkUntil refuses an end that is not ahead, and any end of Administrator: a community must not lose its
// administrators by a date.
func (s *RoleService) checkUntil(role Role, until *time.Time) error {
	v := validation{}
	switch {
	case until == nil:
	case role.Key == RoleKeyAdmin:
		v.add("until", "admin")
	case !until.After(s.Now()):
		v.add("until", "past")
	}
	return v.err()
}

// setUntil changes when the role u holds ends (checked by the caller).
func (s *RoleService) setUntil(ctx context.Context, u User, held RoleRef, until *time.Time, a Actor) error {
	if sameUntil(held.Until, until) {
		return nil
	}
	if err := s.R.Roles.SetUntil(ctx, u.ID, held.ID, until); err != nil {
		return err
	}
	return s.audit(ctx, a, ActRoleUntilChanged, u.ID, map[string]any{"role": held.Key, "until": untilDetail(until),
		"was": untilDetail(held.Until)})
}

// markAccessEnded marks a person left with no role, no premise and no guest pass once their temporary access is gone;
// it reports whether they were.
func (s *RoleService) markAccessEnded(ctx context.Context, userID int64) (bool, error) {
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return false, err
	}
	if u.HasRole() || u.HasResidency || (u.Status != StatusActive && u.Status != StatusAwaitingActivation) {
		return false, nil
	}
	if s.R.GuestPasses != nil {
		if passes, err := s.R.GuestPasses.AcceptedBy(ctx, userID); err != nil || len(passes) > 0 {
			return false, err
		}
	}
	now := s.Now()
	u.AccessEndedAt = &now
	return true, s.R.Users.Update(ctx, &u)
}

// EndDue takes out the roles whose time is over, each with an audit entry by the system, and tells the people. It
// returns how many roles ended.
func (s *RoleService) EndDue(ctx context.Context) (int, error) {
	n := 0
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		n = 0
		if err := s.R.Users.ClearAccessEnded(ctx); err != nil {
			return err
		}
		due, err := s.R.Roles.Ended(ctx, s.Now())
		if err != nil || len(due) == 0 {
			return err
		}
		for _, g := range due {
			u, role, err := s.load(ctx, g.UserID, g.RoleID)
			if err != nil {
				return err
			}
			if err := s.unassign(ctx, u, role, Actor{}, map[string]any{"reason": StripRoleEnded}, false); err != nil {
				return err
			}
			if err := s.R.Sessions.DeleteByUser(ctx, u.ID); err != nil {
				return err
			}
			nothingLeft, err := s.markAccessEnded(ctx, u.ID)
			if err != nil {
				return err
			}
			if err := s.tellEnded(ctx, u, role, nothingLeft); err != nil {
				return err
			}
			n++
		}
		return SyncRoleLabels(ctx, s.R, s.Now, s.locale(ctx), Actor{})
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// tellEnded tells the person in the bot that their role ended and, when it was all they had, when their data goes.
func (s *RoleService) tellEnded(ctx context.Context, u User, role Role, nothingLeft bool) error {
	if s.Notifier == nil || s.I18n == nil || u.Status != StatusActive {
		return nil
	}
	loc := s.I18n.Pick(u.Locale, s.locale(ctx))
	text := s.I18n.T(loc, "notify.access.ended", map[string]any{"Role": role.Name}, nil)
	if nothingLeft {
		text += "\n" + s.I18n.T(loc, "notify.access.nothingLeft",
			map[string]any{"Days": int(AccessEndedKeep / (24 * time.Hour))}, nil)
	}
	_, err := s.Notifier.SendToUser(ctx, u.ID, OutMessage{Text: text}, "access:"+strconv.FormatInt(u.ID, 10))
	return err
}

// EraseAccessEnded erases the data of the people whose temporary access ended AccessEndedKeep ago and who have had
// neither a role nor a premise since. An owner in the ownership register stays: the community knows them as one. It
// returns how many it erased.
func (s *UserService) EraseAccessEnded(ctx context.Context) (int, error) {
	before := s.Now().Add(-AccessEndedKeep)
	us, _, err := s.R.Users.List(ctx, UserFilter{AccessEndedBefore: &before})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, u := range us {
		if u.Source == SourceBootstrap {
			continue
		}
		if s.R.Property != nil {
			owners, err := s.R.Property.OwnersByUser(ctx, u.ID)
			if err != nil {
				return n, err
			}
			if len(owners) > 0 {
				continue
			}
		}
		if err := s.Erase(ctx, u.ID, Actor{}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
