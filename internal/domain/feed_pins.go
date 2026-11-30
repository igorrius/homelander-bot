package domain

import (
	"context"
	"log/slog"
	"strconv"
	"time"
)

// feedOrigin is the outbox origin of a post's Telegram copies and pins.
func feedOrigin(id int64) string { return "feed:" + strconv.FormatInt(id, 10) }

// Unpin unpins an important post in every place it was pinned (the admin's
// button). A post that is not pinned comes back unchanged.
func (s *FeedService) Unpin(ctx context.Context, id int64, a Actor) (FeedPost, error) {
	if err := s.Modules.Require(ctx, FeedCode); err != nil {
		return FeedPost{}, err
	}
	var p FeedPost
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.R.Feed.Get(ctx, id); err != nil {
			return err
		}
		if !p.Pinned() {
			return nil
		}
		return s.unpin(ctx, &p, "admin", a)
	})
	return p, err
}

// unpin marks a pinned post unpinned, queues the unpinning of its copies,
// writes the audit and refreshes feed.posts; by is "admin", "date" or
// "delete". Call it inside a transaction.
func (s *FeedService) unpin(ctx context.Context, p *FeedPost, by string, a Actor) error {
	now := s.Now()
	p.UnpinnedAt = &now
	if err := s.R.Feed.Update(ctx, p); err != nil {
		return err
	}
	places, err := s.Notifier.Unpin(ctx, feedOrigin(p.ID))
	if err != nil {
		return err
	}
	if err := s.audit(ctx, a, ActFeedPostUnpinned, p.ID, map[string]any{"by": by, "places": places}); err != nil {
		return err
	}
	return s.refresh(ctx)
}

// UnpinDue unpins, as the module itself, every pinned post whose "relevant
// until" has come, and returns how many. While the module is off it does
// nothing; the posts are unpinned once it is on again.
func (s *FeedService) UnpinDue(ctx context.Context) (int, error) {
	on, err := s.Modules.Enabled(ctx, FeedCode)
	if err != nil || !on {
		return 0, err
	}
	due, err := s.R.Feed.DueUnpins(ctx, s.Now())
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range due {
		err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			p, err := s.R.Feed.Get(ctx, d.ID)
			if err != nil || !p.Pinned() || p.RelevantUntil == nil || p.RelevantUntil.After(s.Now()) {
				return err // changed meanwhile
			}
			n++
			return s.unpin(ctx, &p, "date", ModuleActor(FeedCode))
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// Pins returns the messages a post's copies were pinned as, by id.
func (s *FeedService) Pins(ctx context.Context, id int64) ([]PinnedMessage, error) {
	if err := s.Modules.Require(ctx, FeedCode); err != nil {
		return nil, err
	}
	return s.R.Pins.ByOrigin(ctx, feedOrigin(id))
}

// FeedPinTimer unpins important posts when their "relevant until" comes.
type FeedPinTimer struct {
	Feed *FeedService
	Log  *slog.Logger
	Tick time.Duration
}

// NewFeedPinTimer returns a timer that looks once a minute.
func NewFeedPinTimer(f *FeedService, log *slog.Logger) *FeedPinTimer {
	return &FeedPinTimer{Feed: f, Log: log, Tick: time.Minute}
}

// Run unpins due posts until ctx is done.
func (t *FeedPinTimer) Run(ctx context.Context) {
	tk := time.NewTicker(t.Tick)
	defer tk.Stop()
	for {
		if _, err := t.RunOnce(ctx); err != nil && ctx.Err() == nil {
			t.Log.Warn("feed unpin round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}

// RunOnce unpins the posts that are due and returns how many.
func (t *FeedPinTimer) RunOnce(ctx context.Context) (int, error) { return t.Feed.UnpinDue(ctx) }

// PinnedPosts returns the pinned posts for the cabinet, newest first.
func (s *FeedService) PinnedPosts(ctx context.Context) ([]FeedPost, error) {
	if err := s.Modules.Require(ctx, FeedCode); err != nil {
		return nil, err
	}
	return s.R.Feed.PinnedPosts(ctx)
}
