package domain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

const (
	pollEditGap     = 30 * time.Second // at most one edit of a poll's chat messages this often
	pollRemindAhead = 24 * time.Hour   // the reminder goes this long before the end
	pollRemindMin   = 48 * time.Hour   // polls shorter than this get no reminder
)

// PollTimer closes polls whose end came, sends the reminder, and edits the
// chats' announcements with the turnout, batched.
type PollTimer struct {
	S    *PollService
	Log  *slog.Logger
	Tick time.Duration
}

// NewPollTimer returns a timer that looks once a minute.
func NewPollTimer(s *PollService, log *slog.Logger) *PollTimer {
	return &PollTimer{S: s, Log: log, Tick: time.Minute}
}

// Run works until ctx is done.
func (t *PollTimer) Run(ctx context.Context) {
	tk := time.NewTicker(t.Tick)
	defer tk.Stop()
	for {
		if _, err := t.RunOnce(ctx); err != nil && ctx.Err() == nil {
			t.Log.Warn("polls round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}

// RunOnce does what is due and returns how many polls it touched; nothing
// while the module is off.
func (t *PollTimer) RunOnce(ctx context.Context) (int, error) {
	s := t.S
	if on, err := s.Modules.Enabled(ctx, PollsCode); err != nil || !on {
		return 0, err
	}
	n := 0
	var errs []error
	due, err := s.R.Polls.Due(ctx, s.Now())
	if err != nil {
		return 0, err
	}
	for _, p := range due {
		if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			p, err := s.R.Polls.Get(ctx, p.ID) // fresh, inside the transaction
			if err != nil || p.State != PollOpen {
				return err
			}
			return s.close(ctx, p, ModuleActor(PollsCode))
		}); err != nil {
			// One poll that fails must not hold up the others.
			errs = append(errs, fmt.Errorf("close poll %d: %w", p.ID, err))
			continue
		}
		n++
	}
	open, err := s.R.Polls.Open(ctx)
	if err != nil {
		return n, errors.Join(append(errs, err)...)
	}
	for _, p := range open {
		touched := false
		if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			p, err := s.R.Polls.Get(ctx, p.ID)
			if err != nil || p.State != PollOpen {
				return err
			}
			changed := false
			if s.reminderDue(p) {
				if err := s.remind(ctx, p); err != nil {
					return err
				}
				now := s.Now()
				p.RemindedAt, changed = &now, true
			}
			if p.Dirty && (p.EditedAt == nil || s.Now().Sub(*p.EditedAt) >= pollEditGap) {
				if err := s.editAnnouncements(ctx, p); err != nil {
					return err
				}
				now := s.Now()
				p.Dirty, p.EditedAt, changed = false, &now, true
				if err := s.Refresh(ctx); err != nil {
					return err
				}
			}
			if changed {
				touched = true
				return s.R.Polls.Update(ctx, &p)
			}
			return nil
		}); err != nil {
			errs = append(errs, fmt.Errorf("poll %d: %w", p.ID, err))
			continue
		}
		if touched {
			n++
		}
	}
	return n, errors.Join(errs...)
}

func (s *PollService) reminderDue(p Poll) bool {
	return p.RemindedAt == nil && p.PublishedAt != nil && p.EndsAt.Sub(*p.PublishedAt) >= pollRemindMin &&
		!s.Now().Before(p.EndsAt.Add(-pollRemindAhead))
}

// remind sends a fresh ballot, with the reminder on top, to every voter who
// has a unit that has not voted.
func (s *PollService) remind(ctx context.Context, p Poll) error {
	voters, err := s.Voters(ctx, p)
	if err != nil {
		return err
	}
	for id, units := range voters {
		var open []PollUnit
		for _, u := range units {
			if _, err := s.R.Polls.Ballot(ctx, p.ID, u.Key()); err == nil {
				continue
			} else if !errors.Is(err, ErrNotFound) {
				return err
			}
			open = append(open, u)
		}
		if len(open) == 0 {
			continue
		}
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return err
		}
		key := "polls.reminder"
		if p.Count == CountPerson {
			key = "polls.reminderPerson"
		}
		header := tr(s.I18n, s.userLocale(ctx, u), key, map[string]any{"Until": pollTime(p.EndsAt, s.Location)})
		if err := s.sendBallot(ctx, u, p, open, header); err != nil {
			return err
		}
	}
	return nil
}

// editAnnouncements queues an edit of every chat announcement of p to its current text.
func (s *PollService) editAnnouncements(ctx context.Context, p Poll) error {
	msgs, err := s.R.Polls.Messages(ctx, p.ID, PollMsgAnnouncement)
	if err != nil || len(msgs) == 0 {
		return err
	}
	m, err := s.announcement(ctx, p)
	if err != nil {
		return err
	}
	for _, msg := range msgs {
		if err := s.Notifier.Edit(ctx, msg.Messenger, msg.To, msg.MessageID, m, PollOrigin(p.ID)); err != nil {
			return err
		}
	}
	return nil
}
