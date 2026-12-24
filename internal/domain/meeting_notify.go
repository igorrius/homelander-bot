package domain

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The bot's messages about a voting: an invitation to those who may vote in the cabinet when the survey begins, a
// reminder before it ends, and what came of a signed sheet.

const (
	// meetingRemindDays: the reminder goes this many days before the last one of a survey at least meetingRemindMin long.
	meetingRemindDays = 2
	meetingRemindMin  = 7
	// meetingRemindGap is how often the board may remind by hand.
	meetingRemindGap = 24 * time.Hour
	// The bot writes on its own only between these hours.
	meetingTellFrom = 9
	meetingTellTo   = 20
)

func meetingPath(id int64) string { return "/my/meetings/" + strconv.FormatInt(id, 10) }

func (s *MeetingService) tell(ctx context.Context, userID int64, m Meeting, key string, reason string) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	u, err := s.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) || (err == nil && u.Status != StatusActive) {
		return nil
	}
	if err != nil {
		return err
	}
	loc := s.lang(ctx, u.Locale)
	data := map[string]any{"Title": html.EscapeString(s.shownTitle(m, loc)), "Until": localDay(m.SurveyTo, loc)}
	if reason != "" {
		data["Reason"] = s.I18n.T(loc, "notify.meetings.reason."+reason, nil, nil)
	}
	text := s.I18n.T(loc, "notify.meetings."+key, data, nil)
	if s.PublicURL != "" {
		text += "\n\n<a href=\"" + html.EscapeString(strings.TrimRight(s.PublicURL, "/")+meetingPath(m.ID)) + "\">" +
			s.I18n.T(loc, "notify.meetings.open", nil, nil) + "</a>"
	}
	_, err = s.Notifier.SendToUser(ctx, u.ID, OutMessage{Text: text, HTML: true}, MeetingTarget(m.ID))
	return err
}

// shownTitle is the meeting's title with a trial's mark.
func (s *MeetingService) shownTitle(m Meeting, loc string) string {
	if !m.Settings.Trial || s.I18n == nil {
		return m.Title
	}
	return s.I18n.T(loc, "meeting.trialTitle", map[string]any{"Title": m.Title}, nil)
}

// localDay writes "YYYY-MM-DD" as people of the language do.
func localDay(day, loc string) string {
	t, err := ParseDay(day)
	switch {
	case err != nil:
		return day
	case loc == "en":
		return t.Format("2 January 2006")
	}
	return t.Format("02.01.2006")
}

// Tell tells a person whether their signed sheet counts.
func (x meetingSigning) Tell(ctx context.Context, docID int64) {
	e, err := x.s.R.Meetings.ESheet(ctx, docID)
	if err != nil || e.UserID == nil {
		return
	}
	m, err := x.s.R.Meetings.Get(ctx, e.MeetingID)
	if err != nil {
		return
	}
	switch e.State() {
	case ESheetCounted:
		_ = x.s.tell(ctx, *e.UserID, m, "counted", "")
	case ESheetRefused:
		reason := e.Refused
		if !slices.Contains([]string{VoteClosed, VoteCancelled, "already_voted"}, reason) {
			reason = "changed"
		}
		_ = x.s.tell(ctx, *e.UserID, m, "refused", reason)
	}
}

// waiting returns the people who may vote in the cabinet and have not: linked to an owner's card or representing one.
func (s *MeetingService) waiting(ctx context.Context, x voting) ([]int64, error) {
	people := map[int64]*rights{}
	order := []int64{}
	of := func(id int64) *rights {
		if people[id] == nil {
			people[id] = &rights{user: id, owners: map[int64]bool{}}
			order = append(order, id)
		}
		return people[id]
	}
	if x.m.Settings.Trial {
		for _, v := range x.voters {
			of(v.OwnerID).owners[v.OwnerID] = true
		}
	} else {
		on, err := propertyOn(ctx, s.R)
		if err != nil || !on {
			return nil, err
		}
		ids := []int64{}
		for _, v := range x.voters {
			ids = append(ids, v.OwnerID)
		}
		cards, err := s.R.Property.OwnersByID(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if u := cards[id].UserID; u != nil {
				of(*u).owners[id] = true
			}
		}
		poas, err := s.R.Property.ExportPOAs(ctx, nil)
		if err != nil {
			return nil, err
		}
		for _, p := range actingPOAs(poas, s.today()) {
			if p.RepUserID != nil {
				r := of(*p.RepUserID)
				r.poas = append(r.poas, p)
			}
		}
	}
	es, err := s.R.Meetings.ESheets(ctx, x.m.ID)
	if err != nil {
		return nil, err
	}
	out := []int64{}
	for _, id := range order {
		// Whether signing is on does not matter: the sheet can be printed too.
		if slices.ContainsFunc(x.votes(*people[id], es, s.today(), true), func(v MyVote) bool { return v.No == "" && v.Ballot == nil }) {
			out = append(out, id)
		}
	}
	return out, nil
}

// toTell returns the people the bot writes to about the voting: those of waiting its settings leave.
func (s *MeetingService) toTell(ctx context.Context, x voting) ([]int64, error) {
	ids, err := s.waiting(ctx, x)
	if err != nil {
		return nil, err
	}
	return s.told(ctx, x.m.Settings, ids)
}

// MeetingReminders says how many people the bot can remind now, and when it wrote to them.
type MeetingReminders struct {
	People     int
	InvitedAt  *time.Time
	RemindedAt *time.Time
}

// Reminders returns who still can be reminded of a voting.
func (s *MeetingService) Reminders(ctx context.Context, id int64) (MeetingReminders, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return MeetingReminders{}, err
	}
	ids, err := s.toTell(ctx, x)
	return MeetingReminders{People: len(ids), InvitedAt: x.m.InvitedAt, RemindedAt: x.m.RemindedAt}, err
}

// Remind has the bot write to those who may vote in the cabinet and have not, once a day at most. It returns to how many.
func (s *MeetingService) Remind(ctx context.Context, id int64, a Actor) (int, error) {
	n := 0
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		x, err := s.voting(ctx, id)
		if err != nil {
			return err
		}
		if x.m.State != MeetingOpen {
			return ErrConflict
		}
		now := s.Now()
		last := x.m.RemindedAt
		if last == nil {
			last = x.m.InvitedAt
		}
		if last != nil && !x.m.Settings.Trial && now.Sub(*last) < meetingRemindGap {
			return &ValidationError{Fields: map[string]string{"remind": "too_often"}}
		}
		if n, err = s.tellWaiting(ctx, x, "remind"); err != nil {
			return err
		}
		if n == 0 {
			return &ValidationError{Fields: map[string]string{"remind": "nobody"}}
		}
		if err := s.R.Meetings.SetTold(ctx, id, nil, &now); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingRemind, id, map[string]any{"title": x.m.Title, "people": n})
	})
	return n, err
}

func (s *MeetingService) tellWaiting(ctx context.Context, x voting, key string) (int, error) {
	ids, err := s.toTell(ctx, x)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.tell(ctx, id, x.m, key, ""); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// due says which message a voting waits for now: "invite", "remind" or "".
func (s *MeetingService) due(m Meeting) string {
	now := s.local(s.Now())
	today := Day(now)
	night := now.Hour() < meetingTellFrom || now.Hour() >= meetingTellTo
	// Those who try the voting out expect the message at once.
	if m.State != MeetingOpen || today < m.SurveyFrom || today > m.SurveyTo || (night && !m.Settings.Trial) ||
		(m.Settings.Tell == TellNobody && !m.Settings.Trial) {
		return ""
	}
	if m.InvitedAt == nil {
		return "invite"
	}
	last, err := ParseDay(m.SurveyTo)
	if err != nil || surveyDays(m) < meetingRemindMin {
		return ""
	}
	from := Day(last.AddDate(0, 0, -meetingRemindDays))
	if today < from || Day(s.local(*m.InvitedAt)) >= from || (m.RemindedAt != nil && Day(s.local(*m.RemindedAt)) >= from) {
		return ""
	}
	return "remind"
}

// TellDue sends the invitations and reminders whose time came.
func (s *MeetingService) TellDue(ctx context.Context) error {
	if on, err := s.Modules.Enabled(ctx, MeetingsCode); err != nil || !on {
		return err
	}
	ms, err := s.R.Meetings.List(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		if s.due(m) == "" {
			continue
		}
		if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			x, err := s.loadVoting(ctx, m.ID) // fresh, inside the transaction
			if err != nil {
				return err
			}
			key, now := s.due(x.m), s.Now()
			if key == "" {
				return nil
			}
			if _, err := s.tellWaiting(ctx, x, key); err != nil {
				return err
			}
			if key == "invite" {
				return s.R.Meetings.SetTold(ctx, m.ID, &now, nil)
			}
			return s.R.Meetings.SetTold(ctx, m.ID, nil, &now)
		}); err != nil {
			errs = append(errs, fmt.Errorf("meeting %d: %w", m.ID, err))
		}
	}
	return errors.Join(errs...)
}

// RunTimer sends what is due every few minutes until ctx is done.
func (s *MeetingService) RunTimer(ctx context.Context, log *slog.Logger) {
	tk := time.NewTicker(5 * time.Minute)
	defer tk.Stop()
	for {
		if err := errors.Join(s.TellDue(ctx), s.SendDue(ctx)); err != nil && ctx.Err() == nil {
			log.Warn("meetings round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
