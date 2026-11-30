package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (e *appealEnv) worker() *domain.PenaltyWorker {
	return domain.NewPenaltyWorker(e.r, e.clock.Now, e.pen.Moderators, e.notifier(), discardLog())
}

func (e *appealEnv) press(id int64) string {
	e.t.Helper()
	ans, err := e.pen.OnCallback(ctx, "telegram", targetTG, "pen:appeal:"+strconv.FormatInt(id, 10))
	e.must(err)
	return ans
}

func (e *appealEnv) tr(key string) string { return e.pen.I18n.T("en", key, nil, nil) }

func (e *appealEnv) texts(id int64) []string {
	var out []string
	for _, it := range e.outbox(domain.PenaltyAppealOrigin(id)) {
		out = append(out, it.Msg.Text)
	}
	return out
}

func TestNoticeHasAppealButton(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.worker().RunOnce(ctx)
	e.must(err)
	items := e.outbox(domain.PenaltyNoticeOrigin(pen.ID))
	if len(items) != 1 || len(items[0].Msg.Buttons) != 1 ||
		items[0].Msg.Buttons[0].Data != "pen:appeal:"+strconv.FormatInt(pen.ID, 10) ||
		items[0].Msg.Buttons[0].Text != e.tr("bot.penalty.button.appeal") {
		t.Fatalf("notice = %+v", items)
	}
}

func TestStartAppeal(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	if ans := e.press(pen.ID); ans != "" {
		t.Fatalf("answer = %q", ans)
	}
	ap, err := e.r.PenaltyAppeals.Of(ctx, pen.ID)
	e.must(err)
	if ap.State != domain.AppealWaiting || ap.Via != domain.ViaTelegram || ap.WaitingUntil == nil ||
		!ap.WaitingUntil.Equal(e.clock.Now().Add(30*time.Minute)) {
		t.Fatalf("appeal = %+v", ap)
	}
	if got := e.texts(pen.ID); len(got) != 1 || got[0] != e.tr("bot.penalty.appeal.prompt") {
		t.Fatalf("texts = %q", got)
	}
}

func TestStartAppealOtherAccount(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.StartAppeal(ctx, "telegram", "2000099", pen.ID)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other account: %v", err)
	}
	if _, err := e.r.PenaltyAppeals.Of(ctx, pen.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("appeal created: %v", err)
	}
}

func TestStartAppealTwice(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(pen.ID)
	if ans := e.press(pen.ID); ans != "" {
		t.Fatalf("second press = %q", ans)
	}
	if got := e.texts(pen.ID); len(got) != 2 {
		t.Fatalf("prompts = %d", len(got))
	}
	handled, err := e.pen.OnPrivateText(ctx, "telegram", targetTG, "unfair")
	e.must(err)
	if !handled {
		t.Fatal("text not taken")
	}
	if ans := e.press(pen.ID); ans != e.tr("bot.penalty.appeal.already") {
		t.Fatalf("press when open = %q", ans)
	}
}

func TestStartAppealWindow(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	warn := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	forever := e.issue(e.req(domain.PenaltyMute, 0, e.yard))
	e.clock.Advance(15 * 24 * time.Hour)
	if ans := e.press(warn.ID); ans != e.tr("bot.penalty.appeal.notAppealable") {
		t.Fatalf("old warning = %q", ans)
	}
	if _, err := e.r.PenaltyAppeals.Of(ctx, warn.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("created: %v", err)
	}
	e.clock.Advance(45 * 24 * time.Hour)
	if ans := e.press(forever.ID); ans != "" {
		t.Fatalf("forever mute = %q", ans)
	}
}

func TestAppealTextFromBot(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(pen.ID)
	handled, err := e.pen.OnPrivateText(ctx, "telegram", targetTG, strings.Repeat("я", 1001))
	e.must(err)
	ap, _ := e.r.PenaltyAppeals.Of(ctx, pen.ID)
	if !handled || ap.State != domain.AppealWaiting {
		t.Fatalf("too long: %v %+v", handled, ap)
	}
	handled, err = e.pen.OnPrivateText(ctx, "telegram", targetTG, "  please  ")
	e.must(err)
	ap, _ = e.r.PenaltyAppeals.Of(ctx, pen.ID)
	if !handled || ap.State != domain.AppealOpen || ap.Via != domain.ViaTelegram || ap.Text != "please" {
		t.Fatalf("appeal = %v %+v", handled, ap)
	}
	got := e.texts(pen.ID)
	want := []string{e.tr("bot.penalty.appeal.prompt"), e.tr("bot.penalty.appeal.tooLong"), e.tr("bot.penalty.appeal.received")}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("texts = %q", got)
	}
	if len(e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID))) != 1 {
		t.Fatal("admins not told")
	}
	if handled, _ := e.pen.OnPrivateText(ctx, "telegram", targetTG, "more"); handled {
		t.Fatal("text after the appeal taken")
	}
}

func TestAppealTextIgnoresCommands(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(pen.ID)
	handled, err := e.pen.OnPrivateText(ctx, "telegram", targetTG, "/rules")
	e.must(err)
	if ap, _ := e.r.PenaltyAppeals.Of(ctx, pen.ID); handled || ap.State != domain.AppealWaiting {
		t.Fatalf("command: %v %+v", handled, ap)
	}
}

func TestAppealWaitExpires(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(pen.ID)
	first, _ := e.r.PenaltyAppeals.Of(ctx, pen.ID)
	e.clock.Advance(31 * time.Minute)
	_, err := e.worker().RunOnce(ctx)
	e.must(err)
	if got, _ := e.r.PenaltyAppeals.Get(ctx, first.ID); got.State != domain.AppealExpired {
		t.Fatalf("state = %s", got.State)
	}
	if handled, _ := e.pen.OnPrivateText(ctx, "telegram", targetTG, "hi"); handled {
		t.Fatal("late text taken")
	}
	if ans := e.press(pen.ID); ans != "" {
		t.Fatalf("press again = %q", ans)
	}
	if ap, _ := e.r.PenaltyAppeals.Of(ctx, pen.ID); ap.ID == first.ID || ap.State != domain.AppealWaiting {
		t.Fatalf("new appeal = %+v", ap)
	}
}

func TestPressAgainRestartsTheWait(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(pen.ID)
	e.clock.Advance(29 * time.Minute)
	e.press(pen.ID)
	e.clock.Advance(2 * time.Minute)
	if handled, _ := e.pen.OnPrivateText(ctx, "telegram", targetTG, "unfair"); !handled {
		t.Fatal("text after the second prompt not taken")
	}
}

func TestOnlyTheLastPressWaits(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	a := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	b := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.press(a.ID)
	e.press(b.ID)
	handled, err := e.pen.OnPrivateText(ctx, "telegram", targetTG, "unfair")
	e.must(err)
	if ap, _ := e.r.PenaltyAppeals.Of(ctx, b.ID); !handled || ap.State != domain.AppealOpen {
		t.Fatalf("b = %+v", ap)
	}
	if handled, _ := e.pen.OnPrivateText(ctx, "telegram", targetTG, "дякую"); handled {
		t.Fatal("a thank-you became an appeal")
	}
	if _, err := e.r.PenaltyAppeals.Of(ctx, a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a still has an appeal: %v", err)
	}
}
