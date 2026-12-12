package domain

import (
	"context"
	"log/slog"
	"time"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// privacySweepEvery is how often expired consents and due data are looked for.
const privacySweepEvery = time.Hour

// Sweep does what the rules say after consent ends: a consent past its rule's expiry gets an
// "expired" entry, and once a withdrawn or expired consent's retention passed, its purpose's module
// deletes or anonymizes the data (in the mode of the rule the consent ended under). It returns how
// many consents' data it handled. It also deletes the messenger accounts of people erased more than
// ErasedAccountGrace ago.
func (s *PrivacyService) Sweep(ctx context.Context) (int, error) {
	if err := s.expire(ctx); err != nil {
		return 0, err
	}
	// Erased people's messenger accounts, kept a while for the modules to take them out of groups (#394).
	if _, err := s.R.Channels.DeleteOfErasedBefore(ctx, s.Now().Add(-ErasedAccountGrace)); err != nil {
		return 0, err
	}
	events, err := s.R.Privacy.Unhandled(ctx)
	if err != nil {
		return 0, err
	}
	now, n := s.Now(), 0
	for _, e := range events {
		due := e.At
		if e.Rule.Retention != "" {
			p, err := privacy.ParsePeriod(e.Rule.Retention)
			if err != nil {
				return n, err
			}
			due = p.AddTo(e.At)
		}
		if now.Before(due) {
			continue
		}
		mode := e.Rule.OnWithdraw
		if mode == "" {
			mode = privacy.WithdrawDelete
		}
		purpose, _ := s.Purpose(e.Purpose)
		err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			if mode != privacy.WithdrawKeep && purpose.OnWithdraw != nil {
				if err := purpose.OnWithdraw(ctx, *e.UserID, mode); err != nil {
					return err
				}
			}
			if err := s.R.Privacy.MarkHandled(ctx, e.ID, mode, now); err != nil {
				return err
			}
			return s.R.Audit.Add(ctx, AuditEntry{At: now, Action: ActPrivacyDataHandled, Target: UserTarget(*e.UserID),
				Details: map[string]any{"purpose": e.Purpose, "mode": mode, "event": e.ID}})
		})
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// expire adds an "expired" entry for each consent past its rule's expiry (the rule in force now).
func (s *PrivacyService) expire(ctx context.Context) error {
	r, err := s.Ruleset(ctx)
	if err != nil {
		return err
	}
	now := s.Now()
	for _, p := range s.Purposes() {
		rule := r.Rules.For(p.Code, p.Category)
		if !rule.NeedsConsent() || rule.Expires == "" {
			continue
		}
		period, err := privacy.ParsePeriod(rule.Expires)
		if err != nil {
			return err
		}
		last, err := s.R.Privacy.LastEvents(ctx, p.Code)
		if err != nil {
			return err
		}
		for _, e := range last {
			if e.Action != ConsentGiven || now.Before(period.AddTo(e.At)) {
				continue
			}
			x := ConsentEvent{UserID: e.UserID, Purpose: p.Code, Action: ConsentExpired, DocumentID: e.DocumentID, Rule: rule,
				RulesetID: r.ID, Via: e.Via, At: now}
			err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
				if err := s.R.Privacy.AddEvent(ctx, &x); err != nil {
					return err
				}
				return s.noticeConsentEnded(ctx, x)
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// RunSweeper sweeps every hour until ctx ends.
func (s *PrivacyService) RunSweeper(ctx context.Context, log *slog.Logger) {
	t := time.NewTicker(privacySweepEvery)
	defer t.Stop()
	for {
		if n, err := s.Sweep(ctx); err != nil {
			log.Error("privacy sweep failed", "err", err)
		} else if n > 0 {
			log.Info("privacy: handled the data of ended consents", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
