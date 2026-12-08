package domain

import (
	"context"
	"errors"
	"sort"
	"time"
)

// Consent renewal (#321): when a consent text changes so that people who agreed before must agree again, the
// bot tells them, with the new text and an "I agree" button, and the admin Overview shows how many still have to.

// ActPrivacyRenewalReminded is the audit action of a renewal reminder sent in the bot.
const ActPrivacyRenewalReminded = "privacy.renewal.reminded"

// RenewalRemindGap is the shortest time between two reminders an admin sends by hand.
const RenewalRemindGap = 12 * time.Hour

// RenewalStatus is the admin's view of renewals: people who agreed to a text that is no longer the one in force
// (or whose consent expired), how many of them the bot can reach, and when they were last reminded.
type RenewalStatus struct {
	People       int
	Reachable    int
	LastReminded *time.Time
	// NextReminder is when an admin may remind again; nil when they may now.
	NextReminder *time.Time
}

// renewals returns the active users who agreed to a purpose's consent before but whose consent no longer holds,
// each with those purposes in the order of Purposes.
func (s *PrivacyService) renewals(ctx context.Context) (map[int64][]string, error) {
	out := map[int64][]string{}
	users := map[int64]bool{} // active?
	for _, p := range s.Purposes() {
		rule, _, err := s.Rule(ctx, p.Code)
		if err != nil {
			return nil, err
		}
		if !rule.NeedsConsent() {
			continue
		}
		events, err := s.R.Privacy.LastEvents(ctx, p.Code)
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			if e.UserID == nil || e.Action != ConsentGiven {
				continue
			}
			ok, err := s.valid(ctx, e, rule)
			if err != nil {
				return nil, err
			}
			if ok {
				continue
			}
			id := *e.UserID
			active, seen := users[id]
			if !seen {
				u, err := s.R.Users.Get(ctx, id)
				if err != nil && !errors.Is(err, ErrNotFound) {
					return nil, err
				}
				active = err == nil && u.Status == StatusActive
				users[id] = active
			}
			if active {
				out[id] = append(out[id], p.Code)
			}
		}
	}
	return out, nil
}

// lastReminded is when renewal reminders last went out (by hand or on publishing); nil when never.
func (s *PrivacyService) lastReminded(ctx context.Context) (*time.Time, error) {
	es, _, err := s.R.Audit.List(ctx, AuditFilter{Actions: []string{ActPrivacyRenewalReminded}, Target: PrivacyTarget, Limit: 1})
	if err != nil || len(es) == 0 {
		return nil, err
	}
	at := es[0].At
	return &at, nil
}

// lastRemindedByHand is when an admin last pressed "Remind again"; reminders sent on publishing don't count, so
// the button works right after a new edition.
func (s *PrivacyService) lastRemindedByHand(ctx context.Context) (*time.Time, error) {
	es, _, err := s.R.Audit.List(ctx, AuditFilter{Actions: []string{ActPrivacyRenewalReminded}, Target: PrivacyTarget, Limit: 20})
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		if auto, _ := e.Details["auto"].(bool); !auto {
			at := e.At
			return &at, nil
		}
	}
	return nil, nil
}

// Renewals returns how many people must agree again.
func (s *PrivacyService) Renewals(ctx context.Context) (RenewalStatus, error) {
	var st RenewalStatus
	people, err := s.renewals(ctx)
	if err != nil {
		return st, err
	}
	st.People = len(people)
	for id := range people {
		chans, err := s.R.Channels.ListByUser(ctx, id)
		if err != nil {
			return st, err
		}
		if len(chans) > 0 {
			st.Reachable++
		}
	}
	if st.LastReminded, err = s.lastReminded(ctx); err != nil {
		return st, err
	}
	byHand, err := s.lastRemindedByHand(ctx)
	if err != nil {
		return st, err
	}
	if byHand != nil {
		if next := byHand.Add(RenewalRemindGap); s.Now().Before(next) {
			st.NextReminder = &next
		}
	}
	return st, nil
}

// RemindRenewals sends everyone who must agree again the new texts in the bot, one message per purpose with an
// "I agree" button; an admin may do it at most once in RenewalRemindGap. It returns how many people it reached.
func (s *PrivacyService) RemindRenewals(ctx context.Context, a Actor) (int, error) {
	last, err := s.lastRemindedByHand(ctx)
	if err != nil {
		return 0, err
	}
	if last != nil && s.Now().Sub(*last) < RenewalRemindGap {
		return 0, &ValidationError{Fields: map[string]string{"remind": "too_soon"}}
	}
	return s.remindRenewals(ctx, a, false)
}

// remindRenewals sends the renewal messages and audits how many people they reached.
func (s *PrivacyService) remindRenewals(ctx context.Context, a Actor, auto bool) (int, error) {
	if s.Notifier == nil {
		return 0, nil
	}
	people, err := s.renewals(ctx)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	n := 0
	for _, id := range ids {
		reached := false
		for _, purpose := range people[id] {
			ok, err := s.AskInBot(ctx, id, purpose)
			if err != nil {
				return n, err
			}
			reached = reached || ok
		}
		if reached {
			n++
		}
	}
	return n, s.auditPrivacy(ctx, a, ActPrivacyRenewalReminded, map[string]any{"people": n, "auto": auto})
}
