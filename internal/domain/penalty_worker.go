package domain

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	penaltyBatch       = 50
	messageLogKeep     = 48 * time.Hour
	messageLogPruneGap = time.Minute
)

// PenaltyWorker carries out queued penalty actions, ends penalties on time,
// drops unanswered /ban questions and prunes the 48-hour message log. It
// runs whether or not the module is on, so nothing stays applied forever.
type PenaltyWorker struct {
	R          Repos
	Now        Clock
	Moderators map[string]Moderator
	Notifier   *Notifier
	Log        *slog.Logger
	Pages      *SimplePageService // cited rules in notices; may be nil
	// OnFailed is called after a row was marked failed (the stats move); may be nil.
	OnFailed func(ctx context.Context) error

	Tick       time.Duration
	MaxAge     time.Duration // give up retrying this long after an action was queued
	BackoffMin time.Duration
	BackoffMax time.Duration

	wake      chan struct{}
	lastPrune time.Time
}

// NewPenaltyWorker returns a worker with the default timings.
func NewPenaltyWorker(r Repos, now Clock, m map[string]Moderator, n *Notifier, log *slog.Logger) *PenaltyWorker {
	return &PenaltyWorker{R: r, Now: now, Moderators: m, Notifier: n, Log: log,
		Tick: 5 * time.Second, MaxAge: 24 * time.Hour, BackoffMin: 10 * time.Second, BackoffMax: 30 * time.Minute,
		wake: make(chan struct{}, 1)}
}

// Wake asks the worker to look for work now; it never blocks.
func (w *PenaltyWorker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run works until ctx is done.
func (w *PenaltyWorker) Run(ctx context.Context) {
	t := time.NewTicker(w.Tick)
	defer t.Stop()
	for {
		if _, err := w.RunOnce(ctx); err != nil && ctx.Err() == nil {
			w.Log.Warn("penalty round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-w.wake:
		}
	}
}

var penaltiesActor = ModuleActor(PenaltiesCode)

// RunOnce does everything that is due and returns how many actions it attempted.
func (w *PenaltyWorker) RunOnce(ctx context.Context) (int, error) {
	now := w.Now()
	if err := w.cancelUnanswered(ctx, now); err != nil {
		return 0, err
	}
	if err := w.expire(ctx, now); err != nil {
		return 0, err
	}
	if _, err := w.R.PenaltyAppeals.ExpireWaiting(ctx, now); err != nil {
		return 0, err
	}
	due, err := w.R.Penalties.DueActions(ctx, now, penaltyBatch)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range due {
		if ctx.Err() != nil {
			return n, nil
		}
		n++
		if err := w.carryOut(ctx, a, now); err != nil {
			return n, err
		}
	}
	if now.Sub(w.lastPrune) >= messageLogPruneGap {
		if _, err := w.R.Penalties.PruneMessages(ctx, now.Add(-messageLogKeep)); err != nil {
			return n, err
		}
		w.lastPrune = now
	}
	return n, nil
}

func (w *PenaltyWorker) cancelUnanswered(ctx context.Context, now time.Time) error {
	ps, err := w.R.Penalties.DueConfirmations(ctx, now)
	if err != nil {
		return err
	}
	for _, p := range ps {
		err := w.R.Tx.InTx(ctx, func(ctx context.Context) error {
			p, err := w.R.Penalties.Get(ctx, p.ID) // the admin may have answered meanwhile
			if err != nil {
				return err
			}
			if p.ConfirmBy == nil || p.ConfirmBy.After(now) {
				return nil
			}
			rows, err := w.R.Penalties.Chats(ctx, p.ID)
			if err != nil {
				return err
			}
			for _, r := range rows {
				if r.State != PenaltyPending {
					continue
				}
				r.State, r.LiftedAt, r.LiftReason = PenaltyCancelled, &now, "unconfirmed"
				if err := w.R.Penalties.UpdateChat(ctx, &r); err != nil {
					return err
				}
			}
			p.ConfirmBy = nil
			if err := w.R.Penalties.Update(ctx, &p); err != nil {
				return err
			}
			return penaltyAudit(ctx, w.R, now, penaltiesActor, ActPenaltyCancelled, p, nil)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *PenaltyWorker) expire(ctx context.Context, now time.Time) error {
	rows, err := w.R.Penalties.DueExpiries(ctx, now)
	if err != nil {
		return err
	}
	for _, r := range rows {
		err := w.R.Tx.InTx(ctx, func(ctx context.Context) error {
			r, err := w.R.Penalties.GetChat(ctx, r.ID) // it may have been lifted or replaced meanwhile
			if err != nil {
				return err
			}
			if r.State != PenaltyActive || r.EndsAt == nil || r.EndsAt.After(now) {
				return nil
			}
			p, err := w.R.Penalties.Get(ctx, r.PenaltyID)
			if err != nil {
				return err
			}
			r.State, r.LiftedAt, r.LiftReason = PenaltyExpired, &now, "expired"
			if err := w.R.Penalties.UpdateChat(ctx, &r); err != nil {
				return err
			}
			if err := w.R.Penalties.AddAction(ctx, &PenaltyAction{PenaltyChatID: r.ID, Op: OpLift, State: OutboxPending,
				NextAttemptAt: now, CreatedAt: now}); err != nil {
				return err
			}
			return penaltyAudit(ctx, w.R, now, penaltiesActor, ActPenaltyExpired, p, map[string]any{"chat": r.ChatID})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *PenaltyWorker) carryOut(ctx context.Context, a PenaltyAction, now time.Time) error {
	row, err := w.R.Penalties.GetChat(ctx, a.PenaltyChatID)
	if err != nil {
		return err
	}
	p, err := w.R.Penalties.Get(ctx, row.PenaltyID)
	if err != nil {
		return err
	}
	chat, err := w.R.Chats.Get(ctx, row.ChatID)
	if err != nil {
		return err
	}
	callErr := w.call(ctx, a, p, chat)
	a.Attempts++
	if callErr == nil {
		a.State, a.LastError = OutboxSent, ""
		if p.Kind == PenaltyKick && a.Op == OpApply {
			return w.R.Tx.InTx(ctx, func(ctx context.Context) error {
				if err := w.R.Penalties.UpdateAction(ctx, &a); err != nil {
					return err
				}
				defer w.Wake()
				// The second half of a kick: let the person come back.
				return w.R.Penalties.AddAction(ctx, &PenaltyAction{PenaltyChatID: row.ID, Op: OpLift, State: OutboxPending,
					NextAttemptAt: now, CreatedAt: now})
			})
		}
		if a.Op == OpDelete {
			if err := penaltyAudit(ctx, w.R, now, penaltiesActor, ActPenaltyMessagesDeleted, p,
				map[string]any{"chat": chat.ID, "count": len(a.MessageIDs)}); err != nil {
				return err
			}
		}
		return w.R.Penalties.UpdateAction(ctx, &a)
	}
	a.LastError = truncateRunes(callErr.Error(), maxErrorRunes)
	// A kick's unban is retried for as long as it takes: giving up would
	// leave the person banned forever.
	unbanAfterKick := p.Kind == PenaltyKick && a.Op == OpLift
	var me *ModerationError
	if !errors.As(callErr, &me) {
		me = &ModerationError{Kind: ModRetry, Err: callErr}
	}
	switch {
	case me.Kind == ModTooOld:
		a.State = OutboxSent // nothing is left to delete
		return w.R.Penalties.UpdateAction(ctx, &a)
	case me.Kind == ModRetry && (now.Sub(a.CreatedAt) < w.MaxAge || unbanAfterKick):
		a.NextAttemptAt = now.Add(max(me.RetryAfter, w.backoff(a.Attempts)))
		return w.R.Penalties.UpdateAction(ctx, &a)
	}
	a.State = OutboxFailed
	w.Log.Warn("penalty action failed", "penalty", p.ID, "chat", chat.ID, "op", a.Op, "err", callErr)
	rowFailed := unbanAfterKick || a.Op == OpApply
	err = w.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := w.R.Penalties.UpdateAction(ctx, &a); err != nil {
			return err
		}
		switch {
		case unbanAfterKick:
			row.State, row.LiftedAt, row.LiftReason = PenaltyFailed, &now, "refused:unban"
			if err := w.R.Penalties.UpdateChat(ctx, &row); err != nil {
				return err
			}
		case a.Op == OpApply:
			row.State, row.LiftedAt, row.LiftReason = PenaltyFailed, &now, "refused:"+string(me.Kind)
			if err := w.R.Penalties.UpdateChat(ctx, &row); err != nil {
				return err
			}
		}
		return penaltyAudit(ctx, w.R, now, penaltiesActor, ActPenaltyFailed, p,
			map[string]any{"chat": chat.ID, "op": a.Op, "reason": string(me.Kind)})
	})
	if err == nil && rowFailed && w.OnFailed != nil {
		if err := w.OnFailed(ctx); err != nil {
			w.Log.Warn("penalty stats not refreshed", "err", err)
		}
	}
	return err
}

// call makes the messenger call one action stands for.
func (w *PenaltyWorker) call(ctx context.Context, a PenaltyAction, p Penalty, chat Chat) error {
	row, err := w.R.Penalties.GetChat(ctx, a.PenaltyChatID)
	if err != nil {
		return err
	}
	if a.Op == OpNotify {
		if row.State == PenaltyFailed || row.State == PenaltyCancelled {
			return nil // nothing happened to tell the person about
		}
		return w.notify(ctx, p, chat)
	}
	m, ok := w.Moderators[chat.Messenger]
	if !ok {
		return &ModerationError{Kind: ModPermanent, Err: errors.New("no moderator for " + chat.Messenger)}
	}
	// Telegram keeps one status per member: a ban, a kick and a restriction
	// each replace the others. While a ban holds nothing else is sent; when a
	// ban or kick is over, the restrictions still active are put back.
	banned, err := w.banned(ctx, chat.ID, p)
	if err != nil {
		return err
	}
	switch {
	case a.Op == OpDelete:
		return m.Delete(ctx, chat.ExternalID, a.MessageIDs)
	case p.Kind.restricts():
		if banned {
			return nil
		}
		return w.restrict(ctx, m, chat, p)
	case p.Kind == PenaltyKick && a.Op == OpApply:
		if banned {
			return nil // a kick would lift the ban; the unban step skips too
		}
		// A kick is a ban, then an unban as its own retried step (below).
		return m.Ban(ctx, chat.ExternalID, p.ExternalUserID, nil)
	case p.Kind == PenaltyKick && a.Op == OpLift:
		if banned {
			return nil // a ban came meanwhile; it decides
		}
		if err := m.Unban(ctx, chat.ExternalID, p.ExternalUserID); err != nil {
			return err
		}
		return w.restrict(ctx, m, chat, p)
	case p.Kind == PenaltyBan && a.Op == OpApply:
		if row.State != PenaltyActive {
			return nil // lifted or ended while this waited: banning now would ban forever
		}
		return m.Ban(ctx, chat.ExternalID, p.ExternalUserID, row.EndsAt)
	case p.Kind == PenaltyBan && a.Op == OpLift:
		if banned {
			return nil // another ban still holds
		}
		if err := m.Unban(ctx, chat.ExternalID, p.ExternalUserID); err != nil {
			return err
		}
		return w.restrict(ctx, m, chat, p)
	}
	return nil
}

// banned reports whether a ban of the person is active in the chat.
func (w *PenaltyWorker) banned(ctx context.Context, chatID int64, p Penalty) (bool, error) {
	_, active, err := w.R.Penalties.ActiveIn(ctx, chatID, p.Messenger, p.ExternalUserID)
	if err != nil {
		return false, err
	}
	for _, x := range active {
		if x.Kind == PenaltyBan {
			return true, nil
		}
	}
	return false, nil
}

// restrict sends what the person may do now given the active restrictions.
// After a ban or kick it is sent only when a restriction is left.
func (w *PenaltyWorker) restrict(ctx context.Context, m Moderator, chat Chat, p Penalty) error {
	perms, until, err := w.effective(ctx, chat.ID, p)
	if err != nil {
		return err
	}
	if !p.Kind.restricts() && perms == AllPermissions {
		return nil
	}
	return m.Restrict(ctx, chat.ExternalID, p.ExternalUserID, perms, until)
}

// notify queues the private notice to the punished person. Who gave the
// penalty is never said. A person who never started the bot cannot be
// reached; the outbox row then fails and the penalty page shows it.
func (w *PenaltyWorker) notify(ctx context.Context, p Penalty, chat Chat) error {
	n := w.Notifier
	text, err := noticeText(ctx, w.Pages, n, p, chat.Title)
	if err != nil {
		return err
	}
	loc := "uk"
	if n.DefaultLocale != nil {
		loc = n.DefaultLocale(ctx)
	}
	// The person decides later whether to appeal; the press is checked then.
	m := OutMessage{Text: text, Buttons: []LinkButton{{Text: n.I18n.T(loc, "bot.penalty.button.appeal", nil, nil),
		Data: penaltyButton("appeal", p.ID)}}}
	_, err = n.SendPrivate(ctx, p.Messenger, p.ExternalUserID, m, PenaltyNoticeOrigin(p.ID))
	return err
}

// noticeText is the private notice to a punished person, in the community
// default language.
func noticeText(ctx context.Context, pages *SimplePageService, n *Notifier, p Penalty, chatTitle string) (string, error) {
	loc := "uk"
	if n.DefaultLocale != nil {
		loc = n.DefaultLocale(ctx)
	}
	rule, err := ruleLine(ctx, pages, n.I18n, loc, p, true)
	if err != nil {
		return "", err
	}
	data := map[string]any{"Chat": chatTitle, "Until": untilText(n.I18n, loc, p), "Note": p.Note, "Rule": rule}
	return n.I18n.T(loc, "bot.penalty.notice."+string(p.Kind), data, nil), nil
}

// effective is what the person may send in a chat now, and when Telegram
// should lift it by itself: the earliest end of the active restrictions, so a
// stopped worker frees people early rather than late.
func (w *PenaltyWorker) effective(ctx context.Context, chatID int64, p Penalty) (Permissions, *time.Time, error) {
	rows, active, err := w.R.Penalties.ActiveIn(ctx, chatID, p.Messenger, p.ExternalUserID)
	if err != nil {
		return Permissions{}, nil, err
	}
	perms := Effective(active)
	if perms == AllPermissions {
		return perms, nil, nil
	}
	var until *time.Time
	for i, r := range rows {
		if !active[i].Kind.restricts() || r.EndsAt == nil {
			continue
		}
		if until == nil || r.EndsAt.Before(*until) {
			until = r.EndsAt
		}
	}
	return perms, until, nil
}

// backoff is BackoffMin doubled per earlier attempt, capped at BackoffMax.
func (w *PenaltyWorker) backoff(attempts int) time.Duration {
	d := w.BackoffMin
	for i := 1; i < attempts && d < w.BackoffMax; i++ {
		d *= 2
	}
	return min(d, w.BackoffMax)
}

// penaltyAudit writes an audit entry about a penalty; details carry the
// person's user id when their account is linked.
func penaltyAudit(ctx context.Context, r Repos, at time.Time, a Actor, action string, p Penalty, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	details["kind"] = string(p.Kind)
	if ch, err := r.Channels.GetByExternal(ctx, p.Messenger, p.ExternalUserID); err == nil {
		details["user_id"] = ch.UserID
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	return r.Audit.Add(ctx, AuditEntry{At: at, ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: PenaltyTarget(p.ID), Details: a.AuditDetails(details), IP: a.IP})
}
