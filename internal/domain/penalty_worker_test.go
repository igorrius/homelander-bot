package domain_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// fakeModerator records moderation calls; errs maps "op chat" (e.g.
// "restrict -1001…") to the error to return, once.
type fakeModerator struct {
	mu    sync.Mutex
	calls []string
	perms []domain.Permissions
	until []*time.Time
	errs  map[string][]error
	// admins are the user ids IsChatAdmin reports as chat admins.
	admins map[string]bool
	// adminErr makes IsChatAdmin fail for a chat; onAdmin runs on every IsChatAdmin.
	adminErr map[string]error
	onAdmin  func()
}

var _ domain.Moderator = (*fakeModerator)(nil)

func (f *fakeModerator) do(op, chat string) error {
	f.calls = append(f.calls, op+" "+chat)
	if q := f.errs[op+" "+chat]; len(q) > 0 {
		f.errs[op+" "+chat] = q[1:]
		return q[0]
	}
	return nil
}

func (f *fakeModerator) Restrict(_ context.Context, chat, _ string, p domain.Permissions, until *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.perms, f.until = append(f.perms, p), append(f.until, until)
	return f.do("restrict", chat)
}

func (f *fakeModerator) Ban(_ context.Context, chat, _ string, until *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.until = append(f.until, until)
	return f.do("ban", chat)
}

func (f *fakeModerator) Unban(_ context.Context, chat, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.do("unban", chat)
}

func (f *fakeModerator) Kick(_ context.Context, chat, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.do("kick", chat)
}

func (f *fakeModerator) Delete(_ context.Context, chat string, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.do(fmt.Sprintf("delete%v", ids), chat)
}

func (f *fakeModerator) IsChatAdmin(_ context.Context, chat, user string) (bool, error) {
	if f.onAdmin != nil {
		f.onAdmin()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.adminErr[chat]; err != nil {
		return false, err
	}
	return f.admins[user], nil
}

type workerEnv struct {
	*penaltyEnv
	mod *fakeModerator
	w   *domain.PenaltyWorker
}

func newWorkerEnv(t *testing.T) *workerEnv {
	p := newPenaltyEnv(t)
	m := &fakeModerator{errs: map[string][]error{}}
	w := domain.NewPenaltyWorker(p.r, p.clock.Now, map[string]domain.Moderator{"telegram": m}, p.notifier(),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	return &workerEnv{penaltyEnv: p, mod: m, w: w}
}

func (w *workerEnv) run() {
	w.t.Helper()
	if _, err := w.w.RunOnce(ctx); err != nil {
		w.t.Fatal(err)
	}
}

func (w *workerEnv) calls() []string {
	w.mod.mu.Lock()
	defer w.mod.mu.Unlock()
	return append([]string(nil), w.mod.calls...)
}

func TestWorkerAppliesMute(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	if got := w.calls(); len(got) != 1 || got[0] != "restrict "+yardTG {
		t.Fatalf("calls = %v", got)
	}
	if w.mod.perms[0] != (domain.Permissions{}) || w.mod.until[0] == nil || !w.mod.until[0].Equal(*pen.EndsAt) {
		t.Errorf("perms %+v until %v", w.mod.perms[0], w.mod.until[0])
	}
	w.run()
	if len(w.calls()) != 1 {
		t.Error("a done action ran again")
	}
}

func TestWorkerDeletesBeforeApplying(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	r := w.req(domain.PenaltyMute, time.Hour, w.yard)
	r.DeleteMessageIDs = []string{"77"}
	w.issue(r)
	w.run()
	if got := w.calls(); len(got) != 2 || got[0] != "delete[77] "+yardTG || got[1] != "restrict "+yardTG {
		t.Errorf("calls = %v", got)
	}
}

func TestWorkerExpiryKeepsOtherRestriction(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	media := w.issue(w.req(domain.PenaltyNoMedia, 24*time.Hour, w.yard))
	mute := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	w.clock.Advance(time.Hour + time.Minute)
	w.run()
	if r := w.rows(mute.ID)[0]; r.State != domain.PenaltyExpired || r.LiftReason != "expired" {
		t.Errorf("mute row = %+v", r)
	}
	if r := w.rows(media.ID)[0]; r.State != domain.PenaltyActive {
		t.Errorf("no_media row = %+v", r)
	}
	last := w.mod.perms[len(w.mod.perms)-1]
	if !last.Messages || last.Media || last.Other || last.Previews {
		t.Errorf("after the mute ended: %+v (media must stay forbidden)", last)
	}
}

func TestWorkerExpiryFreesWhenNothingLeft(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	w.clock.Advance(2 * time.Hour)
	w.run()
	if last := w.mod.perms[len(w.mod.perms)-1]; last != domain.AllPermissions || w.mod.until[len(w.mod.until)-1] != nil {
		t.Errorf("after expiry: %+v", last)
	}
}

func TestWorkerRefusedMarksOnlyThatChat(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.mod.errs["restrict "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModRefused, Err: errors.New("user is an administrator")}}
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard, w.yard2))
	w.run()
	rows := w.rows(pen.ID)
	if rows[0].State != domain.PenaltyFailed || rows[0].LiftReason != "refused:refused" || rows[1].State != domain.PenaltyActive {
		t.Errorf("rows = %+v", rows)
	}
	es, _, _ := w.r.Audit.List(ctx, domain.AuditFilter{Limit: 1})
	if es[0].Action != domain.ActPenaltyFailed || es[0].ActorService != domain.PenaltiesCode {
		t.Errorf("audit = %+v", es[0])
	}
}

func TestWorkerRetryBacksOff(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.mod.errs["restrict "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModRetry, RetryAfter: time.Minute, Err: errors.New("429")}}
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	w.run()
	if len(w.calls()) != 1 {
		t.Fatalf("retried too soon: %v", w.calls())
	}
	w.clock.Advance(time.Minute)
	w.run()
	if len(w.calls()) != 2 || w.rows(pen.ID)[0].State != domain.PenaltyActive {
		t.Errorf("calls %v rows %+v", w.calls(), w.rows(pen.ID))
	}
}

func TestWorkerLiftsBanWithUnban(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	r := w.req(domain.PenaltyBan, time.Hour, w.yard)
	r.Via = domain.ViaPanel
	pen := w.issue(r)
	w.run()
	w.must(w.pen.Lift(ctx, pen.ID, nil, domain.ViaPanel, w.a))
	w.run()
	if got := w.calls(); len(got) != 2 || got[0] != "ban "+yardTG || got[1] != "unban "+yardTG {
		t.Errorf("calls = %v", got)
	}
}

func TestWorkerKickTwoSteps(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyKick, 0, w.yard))
	w.run()
	row := w.rows(pen.ID)[0]
	if got := w.calls(); len(got) != 1 || got[0] != "ban "+yardTG || w.mod.until[0] != nil || row.State != domain.PenaltyDone {
		t.Fatalf("calls = %v until %v row %+v", got, w.mod.until, row)
	}
	if ops := w.ops(row); ops[len(ops)-1] != domain.OpLift {
		t.Fatalf("ops = %v (the unban step must be queued)", ops)
	}
	w.run()
	if got := w.calls(); len(got) != 2 || got[1] != "unban "+yardTG {
		t.Errorf("calls = %v", got)
	}
}

func TestWorkerKickUnbanRetriesPastMaxAge(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyKick, 0, w.yard))
	w.run()
	retry := func() error { return &domain.ModerationError{Kind: domain.ModRetry, Err: errors.New("timeout")} }
	w.mod.errs["unban "+yardTG] = []error{retry(), retry(), retry()}
	for range 3 {
		w.clock.Advance(w.w.MaxAge)
		w.run()
	}
	row := w.rows(pen.ID)[0]
	as, err := w.r.Penalties.Actions(ctx, row.ID)
	w.must(err)
	last := as[len(as)-1]
	if row.State != domain.PenaltyDone || last.Op != domain.OpLift || last.State != domain.OutboxPending {
		t.Fatalf("row %+v last action %+v (a kick must never end as a forever ban)", row, last)
	}
	w.clock.Advance(w.w.MaxAge)
	w.run()
	if as, _ := w.r.Penalties.Actions(ctx, row.ID); as[len(as)-1].State != domain.OutboxSent {
		t.Errorf("unban not done after the errors stopped: %+v", as[len(as)-1])
	}
}

func TestWorkerKickUnbanRefused(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyKick, 0, w.yard))
	w.run()
	w.mod.errs["unban "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModNoRights, Err: errors.New("not enough rights")}}
	w.run()
	row := w.rows(pen.ID)[0]
	if row.State != domain.PenaltyFailed || row.LiftReason != "refused:unban" {
		t.Fatalf("row = %+v", row)
	}
	es, _, _ := w.r.Audit.List(ctx, domain.AuditFilter{Limit: 1})
	if es[0].Action != domain.ActPenaltyFailed || es[0].ActorService != domain.PenaltiesCode {
		t.Errorf("audit = %+v", es[0])
	}
}

func TestWorkerTooOldDeleteIsDone(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.mod.errs["delete[77] "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModTooOld, Err: errors.New("message can't be deleted")}}
	r := w.req(domain.PenaltyDelete, 0, w.yard)
	r.DeleteMessageIDs = []string{"77"}
	pen := w.issue(r)
	w.run()
	w.run()
	if len(w.calls()) != 1 || w.rows(pen.ID)[0].State != domain.PenaltyDone {
		t.Errorf("calls %v rows %+v", w.calls(), w.rows(pen.ID))
	}
}

func TestWorkerCancelsUnansweredBan(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyBan, time.Hour, w.yard))
	w.clock.Advance(11 * time.Minute)
	w.run()
	if r := w.rows(pen.ID)[0]; r.State != domain.PenaltyCancelled || len(w.calls()) != 0 {
		t.Errorf("row %+v calls %v", r, w.calls())
	}
	if _, err := w.pen.ConfirmBan(ctx, pen.ID, false, w.a); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("late answer = %v", err)
	}
}

func TestWorkerRunsWhileModuleOff(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	_, err := w.modules.SetEnabled(ctx, domain.PenaltiesCode, false, w.a)
	w.must(err)
	w.clock.Advance(2 * time.Hour)
	w.run()
	if r := w.rows(pen.ID)[0]; r.State != domain.PenaltyExpired || len(w.calls()) != 2 {
		t.Errorf("row %+v calls %v", r, w.calls())
	}
}

func TestWorkerPrunesMessageLog(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.must(w.r.Penalties.LogMessage(ctx, w.yard.ID, "1", "", targetTG, w.clock.t.Add(-49*time.Hour)))
	w.must(w.r.Penalties.LogMessage(ctx, w.yard.ID, "2", "", targetTG, w.clock.t))
	w.run()
	got, err := w.r.Penalties.RecentMessages(ctx, w.yard.ID, targetTG, w.clock.t.Add(-100*time.Hour))
	if err != nil || len(got) != 1 || got[0] != "2" {
		t.Errorf("left = %v, %v", got, err)
	}
}

func TestWorkerAuditsAsModule(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	w.clock.Advance(2 * time.Hour)
	w.run()
	es, _, _ := w.r.Audit.List(ctx, domain.AuditFilter{Limit: 5})
	for _, e := range es {
		if e.Action == domain.ActPenaltyExpired && e.Target == domain.PenaltyTarget(pen.ID) {
			if e.ActorService != domain.PenaltiesCode || e.ActorUserID != nil {
				t.Errorf("expired by %+v", e)
			}
			return
		}
	}
	t.Errorf("no penalty.expired in %+v", es)
}

func (w *workerEnv) panelBan(d time.Duration) domain.Penalty {
	w.t.Helper()
	r := w.req(domain.PenaltyBan, d, w.yard)
	r.Via = domain.ViaPanel
	return w.issue(r)
}

func TestWorkerMuteExpiryUnderBanKeepsBan(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	w.panelBan(7 * 24 * time.Hour)
	w.run()
	w.clock.Advance(2 * time.Hour)
	w.run()
	if got := w.calls(); len(got) != 2 || got[0] != "restrict "+yardTG || got[1] != "ban "+yardTG {
		t.Errorf("calls = %v (no restrict may overwrite an active ban)", got)
	}
}

func TestWorkerBanEndRestoresRestriction(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.issue(w.req(domain.PenaltyNoMedia, 30*24*time.Hour, w.yard))
	w.run()
	w.panelBan(24 * time.Hour)
	w.run()
	w.clock.Advance(25 * time.Hour)
	w.run()
	got := w.calls()
	if len(got) != 4 || got[2] != "unban "+yardTG || got[3] != "restrict "+yardTG {
		t.Fatalf("calls = %v", got)
	}
	if last := w.mod.perms[len(w.mod.perms)-1]; !last.Messages || last.Media {
		t.Errorf("after the ban: %+v (no_media must come back)", last)
	}
}

func TestWorkerKickReappliesMute(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.issue(w.req(domain.PenaltyKick, 0, w.yard))
	w.run()
	w.run()
	if got := w.calls(); len(got) != 4 || got[1] != "ban "+yardTG || got[2] != "unban "+yardTG || got[3] != "restrict "+yardTG {
		t.Errorf("calls = %v", got)
	}
}

func TestWorkerKickSkippedWhileBanned(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.panelBan(0)
	w.issue(w.req(domain.PenaltyKick, 0, w.yard))
	w.run()
	if got := w.calls(); len(got) != 1 || got[0] != "ban "+yardTG {
		t.Errorf("calls = %v (a kick would unban)", got)
	}
}

func TestWorkerLateBanApplyAfterLiftIsSkipped(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.mod.errs["ban "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModRetry, RetryAfter: time.Minute, Err: errors.New("429")}}
	pen := w.panelBan(time.Hour)
	w.run()
	w.must(w.pen.Lift(ctx, pen.ID, nil, domain.ViaPanel, w.a))
	w.run()
	w.clock.Advance(2 * time.Minute)
	w.run()
	if got := w.calls(); len(got) != 2 || got[1] != "unban "+yardTG {
		t.Errorf("calls = %v (the retried ban must not run after the lift)", got)
	}
}

func TestWorkerNoNoticeWhenApplyFailed(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.mod.errs["restrict "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModNoRights, Err: errors.New("not enough rights")}}
	pen := w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	if items, _ := w.r.Outbox.ListByOrigin(ctx, domain.PenaltyNoticeOrigin(pen.ID)); len(items) != 0 {
		t.Errorf("told the person about a penalty that failed: %+v", items)
	}
}

func TestWorkerCancelDoesNotUndoMuteInstead(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	pen := w.issue(w.req(domain.PenaltyBan, time.Hour, w.yard))
	w.clock.Advance(10 * time.Minute) // due for cancelling exactly now
	_, err := w.pen.ConfirmBan(ctx, pen.ID, true, w.a)
	w.must(err)
	w.run()
	if got, _ := w.r.Penalties.Get(ctx, pen.ID); got.Kind != domain.PenaltyMute || w.rows(pen.ID)[0].State != domain.PenaltyActive {
		t.Errorf("penalty = %+v rows %+v", got, w.rows(pen.ID))
	}
}

// Telegram leaves a banned member's messages in a supergroup, so the ban
// deletes them itself: the replied one and those of the last 48 hours.
func TestWorkerBanDeletesRecentMessages(t *testing.T) {
	t.Parallel()
	log := func(w *workerEnv) {
		w.must(w.r.Penalties.LogMessage(ctx, w.yard.ID, "1", "", targetTG, w.clock.t.Add(-49*time.Hour)))
		w.must(w.r.Penalties.LogMessage(ctx, w.yard.ID, "2", "", targetTG, w.clock.t.Add(-47*time.Hour)))
		w.must(w.r.Penalties.LogMessage(ctx, w.yard.ID, "3", "", "someone-else", w.clock.t))
		w.must(w.r.Penalties.LogMessage(ctx, w.yard.ID, "4", "", targetTG, w.clock.t))
	}
	t.Run("command", func(t *testing.T) {
		t.Parallel()
		w := newWorkerEnv(t)
		log(w)
		r := w.req(domain.PenaltyBan, 7*24*time.Hour, w.yard)
		r.SourceMessageID, r.DeleteMessageIDs = "4", []string{"4"}
		pen := w.issue(r)
		w.run()
		if got := w.calls(); len(got) != 0 {
			t.Fatalf("before the answer: %v", got)
		}
		_, err := w.pen.ConfirmBan(ctx, pen.ID, false, w.a)
		w.must(err)
		w.run()
		if got := w.calls(); len(got) != 2 || got[0] != "delete[4 2] "+yardTG || got[1] != "ban "+yardTG {
			t.Errorf("calls = %v", got)
		}
	})
	t.Run("panel", func(t *testing.T) {
		t.Parallel()
		w := newWorkerEnv(t)
		log(w)
		w.panelBan(7 * 24 * time.Hour)
		w.run()
		if got := w.calls(); len(got) != 2 || got[0] != "delete[2 4] "+yardTG || got[1] != "ban "+yardTG {
			t.Errorf("calls = %v", got)
		}
	})
}
