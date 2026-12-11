package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// Consent notices (#161): when someone withdraws a consent the community can't do without (membership above all),
// or lets it expire, the people the notification settings choose hear about it at once. The system deactivates
// nobody: they decide what to do with the account, and the retention sweep still runs as the rules say.

// ConsentNoticeOrigin is the outbox origin of a consent notice about a person; to is the admin it goes to
// privately (0 for labels).
func ConsentNoticeOrigin(userID, to int64) string {
	o := "consent:" + strconv.FormatInt(userID, 10)
	if to != 0 {
		o += ":" + strconv.FormatInt(to, 10)
	}
	return o
}

// ConsentCardPath is the admin panel page of a person's consents.
func ConsentCardPath(userID int64) string {
	return "/admin/users/" + strconv.FormatInt(userID, 10) + "?tab=consents"
}

// dataDue is when the sweep handles the data of an event (its time plus the rule's retention).
func dataDue(e ConsentEvent) (time.Time, error) {
	if e.Rule.Retention == "" {
		return e.At, nil
	}
	p, err := privacy.ParsePeriod(e.Rule.Retention)
	if err != nil {
		return time.Time{}, err
	}
	return p.AddTo(e.At), nil
}

// noticeConsentEnded tells the chosen people that a person withdrew (or let expire) the consent of e. Optional
// purposes tell nobody: saying no to them costs the person nothing else and asks nothing of the admins.
func (s *PrivacyService) noticeConsentEnded(ctx context.Context, e ConsentEvent) error {
	if s.Notifier == nil || s.I18n == nil || e.UserID == nil {
		return nil
	}
	p, ok := s.Purpose(e.Purpose)
	if !ok || p.Optional {
		return nil
	}
	u, err := s.R.Users.Get(ctx, *e.UserID)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	// A rejected or disabled account is already decided on.
	if u.Status == StatusRejected || u.Status == StatusDisabled {
		return nil
	}
	due, err := dataDue(e)
	if err != nil {
		return err
	}
	mode := e.Rule.OnWithdraw
	if mode == "" {
		mode = privacy.WithdrawDelete
	}
	// No phone number: the notice may go to a group.
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		name = "#" + strconv.FormatInt(u.ID, 10)
	}
	url := strings.TrimRight(s.PublicURL, "/") + ConsentCardPath(u.ID)
	return s.Notifier.Notice(ctx, NoticeConsent, func(loc string) (OutMessage, error) {
		// What happens to the data: kept, handled by the system, or the admins' to handle.
		data := "keep"
		switch {
		case mode == privacy.WithdrawKeep:
		case p.OnWithdraw != nil && !due.After(e.At):
			data = "now"
		case p.OnWithdraw != nil:
			data = "on"
		case !due.After(e.At):
			data = "manualNow"
		default:
			data = "manualOn"
		}
		vars := map[string]any{"Name": name, "Purpose": s.t(loc, p.TitleKey),
			"Mode": s.t(loc, "notify.consent.mode."+mode), "Date": due.Format("2006-01-02")}
		text := s.I18n.T(loc, "notify.consent."+e.Action, vars, nil) + "\n" +
			s.I18n.T(loc, "notify.consent.data."+data, vars, nil) + "\n" +
			s.I18n.T(loc, "notify.consent.decide", nil, nil)
		return linkMessage(text, s.I18n.T(loc, "notify.consent.button", nil, nil), url), nil
	}, func(to int64) string { return ConsentNoticeOrigin(u.ID, to) })
}

// ConsentEnded is a person who withdrew (or let expire) a consent the community can't do without and whose
// account is still open: the admins have yet to decide what to do with it.
type ConsentEnded struct {
	UserID   int64
	Name     string
	Purposes []string  // purpose codes, in Purposes order
	At       time.Time // the latest withdrawal or expiry
}

// ConsentsEnded returns the people with an open account (active or awaiting a decision) whose consent to a
// purpose that isn't optional was withdrawn or expired and not given again, latest first. Disabling the account
// or a new consent takes them off.
func (s *PrivacyService) ConsentsEnded(ctx context.Context) ([]ConsentEnded, error) {
	byUser := map[int64]*ConsentEnded{}
	var order []int64
	for _, p := range s.Purposes() {
		if p.Optional {
			continue
		}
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
			if e.UserID == nil || (e.Action != ConsentWithdrawn && e.Action != ConsentExpired) {
				continue
			}
			c, ok := byUser[*e.UserID]
			if !ok {
				u, err := s.R.Users.Get(ctx, *e.UserID)
				if errors.Is(err, ErrNotFound) {
					continue
				} else if err != nil {
					return nil, err
				}
				if u.Status == StatusRejected || u.Status == StatusDisabled {
					continue
				}
				c = &ConsentEnded{UserID: u.ID, Name: personName(u)}
				byUser[u.ID] = c
				order = append(order, u.ID)
			}
			c.Purposes = append(c.Purposes, p.Code)
			if e.At.After(c.At) {
				c.At = e.At
			}
		}
	}
	out := make([]ConsentEnded, 0, len(order))
	for _, id := range order {
		out = append(out, *byUser[id])
	}
	slices.SortStableFunc(out, func(a, b ConsentEnded) int { return b.At.Compare(a.At) })
	return out, nil
}
