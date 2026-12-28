package domain

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
)

// Per-person bot menus (roles and access, spec §7). The default private menu is /start only, what a stranger sees;
// each active, linked person gets their own menu in their chat, built from the same checks as the commands
// (CommandHandler.InMenuFor). A change of someone's rights queues their menu, inside the transaction of the change;
// MenuWorker trickles the queue out, a few calls a second. Menus are display only: every command is checked on use,
// so a stale menu only means a polite refusal.

// Menu worker limits.
const (
	// MenuPerSecond is how many menus the worker sets or deletes a second, well under Telegram's limits.
	MenuPerSecond = 4
	// MenuMaxAttempts is how many times a menu is tried before it is dropped. With the backoff below the waits are
	// 30s, 1m, 2m, 4m, 8m, 16m and 32m, so a menu is kept for about an hour.
	MenuMaxAttempts = 8
	// menuRetryMin is the wait after the first failure; it doubles with each further one.
	menuRetryMin = 30 * time.Second
	// menuRetryMax caps the wait.
	menuRetryMax = time.Hour
	// menuTick is how often the worker takes a batch.
	menuTick = time.Second
	// menuMessenger is the messenger whose chats have menus.
	menuMessenger = "telegram"
)

// ChatMenus sets and deletes a person's own command menu in their private chat (the Telegram bot). Errors are
// *SendError.
type ChatMenus interface {
	SetChatMenu(ctx context.Context, chatID string, u User) error
	DeleteChatMenu(ctx context.Context, chatID string) error
}

// MenuJob is a queued menu: whose, the chat it was queued with and how many times it failed.
type MenuJob struct {
	UserID   int64
	ChatID   string
	Attempts int
	// NotBefore is when the row became due, as Due read it: Done keeps a row queued again since.
	NotBefore time.Time
}

// MenuQueueRepo is the queue of menus to set or delete.
type MenuQueueRepo interface {
	// Enqueue queues the menus of the users with a Telegram chat (one without changes nothing). A queued user is
	// due again at once, with no failures counted.
	Enqueue(ctx context.Context, userIDs ...int64) error
	// EnqueueAll queues the menu of every Telegram chat and returns how many.
	EnqueueAll(ctx context.Context) (int, error)
	// Due returns at most limit menus due at now: never tried yet, or waiting until now. Oldest first.
	Due(ctx context.Context, now time.Time, limit int) ([]MenuJob, error)
	// Done takes a menu off the queue, unless it was queued again since Due returned it.
	Done(ctx context.Context, job MenuJob) error
	// Later puts a menu off until notBefore and counts a failure, unless it was queued again since Due returned it.
	Later(ctx context.Context, job MenuJob, notBefore time.Time) error
}

// queueMenus queues the menus of users whose rights may have changed. Call it inside the change's transaction, and
// before a channel is deleted: the queue keeps the chat the menu is deleted from.
func queueMenus(ctx context.Context, r Repos, userIDs ...int64) error {
	if r.Menus == nil || len(userIDs) == 0 {
		return nil
	}
	return r.Menus.Enqueue(ctx, userIDs...)
}

// menuModules are the built-in modules whose commands are in the menus (Pages: /rules).
var menuModules = []string{PollsCode, ProjectsCode, VehiclesCode, PagesCode, GuestPassesCode}

// queueAllMenus queues everyone's menu when a module with commands was turned on or off.
func queueAllMenus(ctx context.Context, r Repos, code string) error {
	if r.Menus == nil || !slices.Contains(menuModules, code) {
		return nil
	}
	_, err := r.Menus.EnqueueAll(ctx)
	return err
}

// MenuWorker sets and deletes the queued menus, MenuPerSecond a second.
type MenuWorker struct {
	R     Repos
	Now   Clock
	Menus ChatMenus
	Log   *slog.Logger
	// pausedUntil is when Telegram, which asked to wait, takes calls again.
	pausedUntil time.Time
}

// Run works the queue until ctx is done.
func (w *MenuWorker) Run(ctx context.Context) {
	t := time.NewTicker(menuTick)
	defer t.Stop()
	for {
		if _, err := w.RunOnce(ctx); err != nil && ctx.Err() == nil {
			w.log().Warn("bot menu round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (w *MenuWorker) log() *slog.Logger {
	if w.Log == nil {
		return slog.Default()
	}
	return w.Log
}

// RunOnce sets or deletes at most MenuPerSecond due menus and returns how many it tried.
func (w *MenuWorker) RunOnce(ctx context.Context) (int, error) {
	now := w.Now()
	if now.Before(w.pausedUntil) {
		return 0, nil
	}
	jobs, err := w.R.Menus.Due(ctx, now, MenuPerSecond)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, j := range jobs {
		if ctx.Err() != nil {
			return n, nil
		}
		n++
		stop, err := w.settle(ctx, j, w.apply(ctx, j), now)
		if err != nil {
			return n, err
		}
		if stop {
			break
		}
	}
	return n, nil
}

// apply sets the menu of an active person with a Telegram chat; anyone else's menu is deleted from the chat it was
// queued with (a closed account, an unlinked or erased one).
func (w *MenuWorker) apply(ctx context.Context, j MenuJob) error {
	u, err := w.R.Users.Get(ctx, j.UserID)
	if errors.Is(err, ErrNotFound) {
		return w.Menus.DeleteChatMenu(ctx, j.ChatID)
	} else if err != nil {
		return err
	}
	chans, err := w.R.Channels.ListByUser(ctx, u.ID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(chans, func(c Channel) bool { return c.Type == menuMessenger })
	if u.Status == StatusActive && i >= 0 {
		return w.Menus.SetChatMenu(ctx, chans[i].ChatID, u)
	}
	return w.Menus.DeleteChatMenu(ctx, j.ChatID)
}

// settle takes the job off the queue or puts it off after a failure (menuRetryMin doubling with each failure up to
// menuRetryMax, longer when Telegram asks), dropping it after MenuMaxAttempts. stop: Telegram asked to wait, the round ends.
func (w *MenuWorker) settle(ctx context.Context, j MenuJob, failed error, now time.Time) (stop bool, err error) {
	if failed == nil {
		return false, w.R.Menus.Done(ctx, j)
	}
	var se *SendError
	if !errors.As(failed, &se) {
		se = &SendError{Kind: SendRetry, Err: failed} // the store or the person's lookup: try again
	}
	switch se.Kind {
	case SendRetry:
	case SendChatGone:
		return false, w.R.Menus.Done(ctx, j)
	default:
		w.log().Warn("bot menu not set", "user", j.UserID, "err", failed)
		return false, w.R.Menus.Done(ctx, j)
	}
	if se.RetryAfter > 0 {
		w.pausedUntil, stop = now.Add(se.RetryAfter), true
	}
	if j.Attempts+1 >= MenuMaxAttempts {
		w.log().Warn("bot menu dropped", "user", j.UserID, "attempts", j.Attempts+1, "err", failed)
		return stop, w.R.Menus.Done(ctx, j)
	}
	return stop, w.R.Menus.Later(ctx, j, now.Add(max(se.RetryAfter, menuBackoff(j.Attempts))))
}

// menuBackoff is the wait after a menu failed attempts times before: menuRetryMin * 2^attempts, at most menuRetryMax.
func menuBackoff(attempts int) time.Duration {
	if attempts >= 7 {
		return menuRetryMax
	}
	return min(menuRetryMin<<attempts, menuRetryMax)
}
