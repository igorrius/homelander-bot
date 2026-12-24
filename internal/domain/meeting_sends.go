package domain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Sending a meeting's reports to chats (#109): rules that say which report goes where and when. They don't touch the
// voting, so they can change while it runs.

// Limits of the rules.
const (
	MaxMeetingSends = 20
	// meetingSendLate is how long after its time a report still goes out, say after the server was down.
	meetingSendLate = 3 * time.Hour
	// meetingCloseLate is the same for the final report.
	meetingCloseLate = 48 * time.Hour
)

// Why a rule's last sending reached nobody.
const (
	SendNoChats    = "no_chats"
	SendNoSections = "no_sections"
	SendFailed     = "failed"
)

// MeetingSendTo is where one section's report goes.
type MeetingSendTo struct {
	Section  string  `json:"section"`
	LabelIDs []int64 `json:"labelIds"`
}

// MeetingSend is a rule: a report, where it goes and when.
type MeetingSend struct {
	ID        int64  `json:"id"`
	MeetingID int64  `json:"-"`
	Report    string `json:"report"` // a MeetingReport… value
	// At is "HH:MM", every day of the survey; "" for no daily report. OnClose sends the final one after the voting closes.
	At      string `json:"at"`
	OnClose bool   `json:"onClose"`
	Active  bool   `json:"active"`
	// LabelIDs are where the report goes; Sections instead for each section's own.
	LabelIDs []int64         `json:"labelIds"`
	Sections []MeetingSendTo `json:"sections"`
	// SentOn is the day the daily report was last handled, ClosedFor the closing the final one was.
	SentOn    string `json:"-"`
	ClosedFor string `json:"-"`
	// The last sending: when, how many chats and people, and what went wrong.
	LastAt     *time.Time `json:"lastAt"`
	LastPlaces int        `json:"lastPlaces"`
	LastError  string     `json:"lastError"`
}

func (m Meeting) closing() string {
	if m.State != MeetingClosed || m.ClosedAt == nil {
		return ""
	}
	return m.ClosedAt.UTC().Format(time.RFC3339)
}

// Sends returns a meeting's rules.
func (s *MeetingService) Sends(ctx context.Context, id int64) ([]MeetingSend, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return nil, err
	}
	if _, err := s.R.Meetings.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.R.Meetings.Sends(ctx, id)
}

// cleanSends checks the rules as a person wrote them.
func (s *MeetingService) cleanSends(ctx context.Context, m Meeting, in []MeetingSend) error {
	v := validation{}
	if len(in) > MaxMeetingSends {
		v.add("sends", "too_many")
		return v.err()
	}
	secs, err := s.Sections(ctx, m.ID)
	if err != nil {
		return err
	}
	labels := func(field string, ids []int64) ([]int64, error) {
		out := []int64{}
		for _, id := range ids {
			if slices.Contains(out, id) {
				continue
			}
			if _, err := s.R.Labels.Get(ctx, id); errors.Is(err, ErrNotFound) {
				v.add(field, "invalid")
			} else if err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		return out, nil
	}
	for i := range in {
		x, at := &in[i], "sends."+strconv.Itoa(i)+"."
		if x.At = strings.TrimSpace(x.At); x.At != "" {
			if _, err := time.Parse("15:04", x.At); err != nil || len(x.At) != 5 {
				v.add(at+"at", "invalid")
			}
		} else if !x.OnClose {
			v.add(at+"at", "required")
		}
		if x.LabelIDs, err = labels(at+"labelIds", x.LabelIDs); err != nil {
			return err
		}
		switch x.Report {
		case MeetingReportAll, MeetingReportPublic:
			x.Sections = []MeetingSendTo{}
			if len(x.LabelIDs) == 0 && !m.Settings.Trial {
				v.add(at+"labelIds", "required")
			}
		case MeetingReportSection:
			x.LabelIDs = []int64{}
			to := []MeetingSendTo{}
			for _, t := range x.Sections {
				if t.LabelIDs, err = labels(at+"sections", t.LabelIDs); err != nil {
					return err
				}
				if len(t.LabelIDs) == 0 {
					continue
				}
				if !slices.ContainsFunc(secs, func(g MeetingSection) bool { return g.Key == t.Section }) ||
					slices.ContainsFunc(to, func(o MeetingSendTo) bool { return o.Section == t.Section }) {
					v.add(at+"sections", "invalid")
				}
				to = append(to, t)
			}
			if x.Sections = to; len(to) == 0 {
				v.add(at+"sections", "required")
			}
		default:
			v.add(at+"report", "invalid")
		}
	}
	return v.err()
}

// SaveSends makes the rules exactly these: known ids are updated, others added, the missing ones deleted.
func (s *MeetingService) SaveSends(ctx context.Context, id int64, in []MeetingSend, a Actor) ([]MeetingSend, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return nil, err
	}
	var out []MeetingSend
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.R.Meetings.Get(ctx, id)
		if err != nil {
			return err
		}
		if m.State == MeetingCancelled {
			return ErrConflict
		}
		if err := s.cleanSends(ctx, m, in); err != nil {
			return err
		}
		old, err := s.R.Meetings.Sends(ctx, id)
		if err != nil {
			return err
		}
		now := s.local(s.Now())
		for i := range in {
			x := &in[i]
			x.MeetingID, x.SentOn, x.ClosedFor, x.LastAt, x.LastPlaces, x.LastError = id, "", "", nil, 0, ""
			j := slices.IndexFunc(old, func(o MeetingSend) bool { return o.ID == x.ID && x.ID != 0 })
			if j < 0 {
				x.ID = 0
			} else {
				o := old[j]
				x.LastAt, x.LastPlaces, x.LastError, x.ClosedFor = o.LastAt, o.LastPlaces, o.LastError, o.ClosedFor
				if o.At == x.At && o.Active {
					x.SentOn = o.SentOn
				}
			}
			// A new time that has passed today waits for tomorrow, and a rule made after the closing sends no final report.
			if x.SentOn == "" && x.At != "" && now.Format("15:04") >= x.At {
				x.SentOn = Day(now)
			}
			if c := m.closing(); c != "" && (j < 0 || !old[j].OnClose || !old[j].Active) {
				x.ClosedFor = c
			}
		}
		if err := s.R.Meetings.SaveSends(ctx, id, in); err != nil {
			return err
		}
		if out, err = s.R.Meetings.Sends(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingSends, id, map[string]any{"rules": len(out)})
	})
	return out, err
}

// MeetingMessage is one message of a rule: a report's picture with its text, and where it goes.
type MeetingMessage struct {
	Scope  MeetingReportScope
	Name   string // the section's name
	Text   string
	Report Report
	Places []ChatPlace
	// People are those a trial's reports go to instead of the chats.
	People []int64
}

// Reach is how many chats and people get the message.
func (m MeetingMessage) Reach() int { return len(m.Places) + len(m.People) }

// messages makes what a rule would send now.
func (s *MeetingService) messages(ctx context.Context, x MeetingSend) ([]MeetingMessage, error) {
	m, err := s.R.Meetings.Get(ctx, x.MeetingID)
	if err != nil {
		return nil, err
	}
	to := []MeetingSendTo{{LabelIDs: x.LabelIDs}}
	if x.Report == MeetingReportSection {
		to = x.Sections
		if m.Settings.Trial {
			return nil, nil
		}
	}
	out := []MeetingMessage{}
	for _, t := range to {
		scope := MeetingReportScope{Part: x.Report, Section: t.Section}
		b, err := s.reportOf(ctx, m.ID, scope, "")
		if errors.Is(err, ErrNotFound) && t.Section != "" {
			continue // the entrance is gone from the register
		}
		if err != nil {
			return nil, err
		}
		site, err := s.R.Site.Get(ctx)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		msg := MeetingMessage{Scope: scope, Report: b.build(scope, false, reportCommunity(site, b.lang)).ForChats()}
		msg.Text = b.caption(msg.Report)
		if b.sec != nil {
			msg.Name = b.sec.Name
		}
		if m.Settings.Trial {
			people, err := s.labelPeople(ctx, m.Settings.LabelIDs)
			if err != nil {
				return nil, err
			}
			for _, u := range people {
				msg.People = append(msg.People, u.ID)
			}
		} else if s.Notifier != nil {
			if msg.Places, err = s.Notifier.LabelPlaces(ctx, t.LabelIDs); err != nil {
				return nil, err
			}
		}
		out = append(out, msg)
	}
	return out, nil
}

func (s *MeetingService) send(ctx context.Context, meetingID, id int64) (MeetingSend, error) {
	xs, err := s.Sends(ctx, meetingID)
	if err != nil {
		return MeetingSend{}, err
	}
	i := slices.IndexFunc(xs, func(x MeetingSend) bool { return x.ID == id })
	if i < 0 {
		return MeetingSend{}, ErrNotFound
	}
	return xs[i], nil
}

// PreviewSend shows what a rule would send now, without sending.
func (s *MeetingService) PreviewSend(ctx context.Context, meetingID, id int64) ([]MeetingMessage, error) {
	x, err := s.send(ctx, meetingID, id)
	if err != nil {
		return nil, err
	}
	return s.messages(ctx, x)
}

// SendNow sends a rule's reports at once and returns how many chats and people get them.
func (s *MeetingService) SendNow(ctx context.Context, meetingID, id int64, a Actor) (int, error) {
	x, err := s.send(ctx, meetingID, id)
	if err != nil {
		return 0, err
	}
	n, reason, err := s.deliver(ctx, x, func(context.Context, *MeetingSend) (bool, error) { return true, nil }, &a)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, &ValidationError{Fields: map[string]string{"labelIds": reason}}
	}
	return n, nil
}

// deliver draws a rule's pictures and queues them. claim runs in the transaction that queues, on the rule as it is by
// then, and says whether to go on; a is who asked, nil for the timer.
func (s *MeetingService) deliver(ctx context.Context, x MeetingSend, claim func(context.Context, *MeetingSend) (bool, error), a *Actor) (int, string, error) {
	if s.Notifier == nil || s.Cards == nil {
		return 0, "", ErrTryLater
	}
	msgs, err := s.messages(ctx, x)
	if err != nil {
		return 0, "", err
	}
	reason := SendNoChats
	if len(msgs) == 0 {
		reason = SendNoSections
	}
	msgs = slices.DeleteFunc(msgs, func(m MeetingMessage) bool { return m.Reach() == 0 })
	pics := make([][]byte, len(msgs))
	for i, m := range msgs { // the slow part, outside the transaction
		var png bytes.Buffer
		if err := s.Cards.PNG(ctx, &png, m.Report); err != nil {
			return 0, "", err
		}
		pics[i] = png.Bytes()
	}
	n := 0
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		n = 0
		now := s.Now()
		cur, err := s.send(ctx, x.MeetingID, x.ID)
		if errors.Is(err, ErrNotFound) {
			return nil // deleted meanwhile
		}
		if err != nil {
			return err
		}
		if ok, err := claim(ctx, &cur); err != nil || !ok {
			return err
		}
		for i, m := range msgs {
			f := OutboxFile{Data: pics[i], ContentType: "image/png", CreatedAt: now}
			if err := s.R.Outbox.AddFile(ctx, &f); err != nil {
				return err
			}
			out := OutMessage{Text: m.Text, ImageFileID: f.ID, Keyboard: [][]LinkButton{}}
			if u := strings.TrimRight(s.PublicURL, "/"); strings.HasPrefix(u, "https://") && x.Report != MeetingReportPublic {
				out.Keyboard = [][]LinkButton{{{Text: s.I18n.T(s.lang(ctx, ""), "report.meeting.button", nil, nil), URL: u + meetingPath(x.MeetingID)}}}
			}
			sent := 0
			for _, p := range m.Places {
				if _, err := s.Notifier.QueueAt(ctx, p, out, MeetingTarget(x.MeetingID)); err != nil {
					return err
				}
				sent++
			}
			for _, u := range m.People {
				ok, err := s.Notifier.SendToUser(ctx, u, out, MeetingTarget(x.MeetingID))
				if err != nil {
					return err
				}
				if ok {
					sent++
				}
			}
			if sent == 0 {
				if _, err := s.R.Outbox.DropFileIfUnused(ctx, f.ID); err != nil {
					return err
				}
			}
			n += sent
		}
		cur.LastAt, cur.LastPlaces, cur.LastError = &now, n, ""
		if n == 0 {
			cur.LastError = reason
		}
		if err := s.R.Meetings.MarkSend(ctx, cur); err != nil || a == nil || n == 0 {
			return err
		}
		return s.audit(ctx, *a, ActReportPosted, x.MeetingID, map[string]any{"kind": string(ReportMeeting), "report": x.Report, "chats": n})
	})
	return n, reason, err
}

// sendDue says what a rule waits for now: "daily", "final" or "".
func (s *MeetingService) sendDue(m Meeting, x MeetingSend) string {
	if !x.Active {
		return ""
	}
	now := s.local(s.Now())
	today := Day(now)
	if m.State == MeetingOpen && x.At != "" && x.SentOn != today && today >= m.SurveyFrom && today <= m.SurveyTo {
		at, err := time.Parse("15:04", x.At)
		if err != nil {
			return ""
		}
		from := time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
		if !now.Before(from) && now.Sub(from) < meetingSendLate {
			return "daily"
		}
	}
	if c := m.closing(); c != "" && x.OnClose && x.ClosedFor != c && now.Sub(*m.ClosedAt) < meetingCloseLate &&
		(m.Settings.Trial || (now.Hour() >= meetingTellFrom && now.Hour() < meetingTellTo)) {
		return "final"
	}
	return ""
}

// SendDue sends the reports whose time came.
func (s *MeetingService) SendDue(ctx context.Context) error {
	if on, err := s.Modules.Enabled(ctx, MeetingsCode); err != nil || !on {
		return err
	}
	ms, err := s.R.Meetings.List(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range ms {
		if m.State != MeetingOpen && m.State != MeetingClosed {
			continue
		}
		xs, err := s.R.Meetings.Sends(ctx, m.ID)
		if err != nil {
			return err
		}
		for _, x := range xs {
			if s.sendDue(m, x) == "" {
				continue
			}
			_, _, err := s.deliver(ctx, x, func(ctx context.Context, cur *MeetingSend) (bool, error) {
				m, err := s.R.Meetings.Get(ctx, m.ID)
				if err != nil {
					return false, err
				}
				switch s.sendDue(m, *cur) {
				case "daily":
					cur.SentOn = Day(s.local(s.Now()))
				case "final":
					cur.ClosedFor = m.closing()
				default:
					return false, nil
				}
				return true, nil
			}, nil)
			if err == nil {
				continue
			}
			errs = append(errs, fmt.Errorf("meeting %d, report rule %d: %w", m.ID, x.ID, err))
			if errors.Is(err, ErrReportBusy) || ctx.Err() != nil {
				continue // the next round tries again
			}
			now := s.Now()
			x.LastAt, x.LastPlaces, x.LastError = &now, 0, SendFailed
			errs = append(errs, s.R.Meetings.MarkSend(ctx, x))
		}
	}
	return errors.Join(errs...)
}
