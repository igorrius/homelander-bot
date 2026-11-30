package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestAppealableWhileInForceHasNoDeadline(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	forever := e.issue(e.req(domain.PenaltyMute, 0, e.yard))
	if ok, until := e.appealable(forever.ID, e.clock.Now()); !ok || until != nil {
		t.Fatalf("forever mute on day 0: %v %v", ok, until)
	}
	timed := e.issue(e.req(domain.PenaltyMute, 30*24*time.Hour, e.yard2))
	if ok, until := e.appealable(timed.ID, e.clock.Now()); !ok || until != nil {
		t.Fatalf("30-day mute on day 0: %v %v", ok, until)
	}
}

func TestBotAppealSubmittedWhenTheTextCame(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(pen.ID)
	e.clock.Advance(20 * time.Minute)
	if handled, err := e.pen.OnPrivateText(ctx, "telegram", targetTG, "unfair"); err != nil || !handled {
		t.Fatalf("text: %v %v", handled, err)
	}
	ap, err := e.r.PenaltyAppeals.Of(ctx, pen.ID)
	e.must(err)
	if !ap.CreatedAt.Equal(e.clock.Now()) {
		t.Fatalf("submitted %v, text came %v", ap.CreatedAt, e.clock.Now())
	}
}

func TestStatsListsOnlyTheWindow(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	p.clock.t = time.Date(2024, 1, 10, 12, 0, 0, 0, time.UTC)
	p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	p.clock.t = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	recent := p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	ps, total, err := p.r.Penalties.List(ctx, domain.PenaltyFilter{CreatedFrom: time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC)})
	p.must(err)
	if total != 1 || len(ps) != 1 || ps[0].ID != recent.ID {
		t.Fatalf("window = %d of %d", len(ps), total)
	}
}

func TestWorkerApplyRetriedAfterAppealDoesNotMute(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	mod := e.mod
	mod.errs["restrict "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModRetry, Err: errors.New("429")}}
	w := e.worker()
	pen := e.issue(e.req(domain.PenaltyMute, time.Hour, e.yard))
	_, err := w.RunOnce(ctx)
	e.must(err)
	_, err = e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	_, err = e.pen.DecideAppeal(ctx, pen.ID, true, "", e.a)
	e.must(err)
	e.clock.Advance(time.Hour / 2)
	_, err = w.RunOnce(ctx)
	e.must(err)
	mod.mu.Lock()
	defer mod.mu.Unlock()
	if len(mod.perms) < 2 || mod.perms[len(mod.perms)-1] != domain.AllPermissions {
		t.Fatalf("restricts after the appeal: %+v", mod.perms)
	}
}
