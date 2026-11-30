package domain_test

import (
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (s *sinkEnv) adminItems() []domain.OutboxItem {
	s.t.Helper()
	items, err := s.r.Outbox.ListByOrigin(ctx, domain.PenaltyAdminOrigin(s.admin.ID))
	s.must(err)
	return items
}

func TestConfirmationToAdmin(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/mute 24h"))
	items := s.adminItems()
	p := s.penalties()[0]
	if len(items) != 1 || len(items[0].Msg.Buttons) != 1 || items[0].Msg.Buttons[0].Data != "pen:lift:"+strconv.FormatInt(p.ID, 10) {
		t.Fatalf("confirmation = %+v", items)
	}
	if !strings.Contains(items[0].Msg.Text, "Person "+targetTG) {
		t.Errorf("text = %q", items[0].Msg.Text)
	}
}

func TestBanQuestionButtons(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/ban 1d"))
	p := s.penalties()[0]
	items := s.adminItems()
	id := strconv.FormatInt(p.ID, 10)
	if len(items) != 1 || len(items[0].Msg.Buttons) != 2 || items[0].Msg.Buttons[0].Data != "pen:ban:"+id || items[0].Msg.Buttons[1].Data != "pen:mute:"+id {
		t.Fatalf("question = %+v", items)
	}
	if items[0].Msg.Text != s.tr("bot.penalty.banQuestion") {
		t.Errorf("text = %q", items[0].Msg.Text)
	}
}

func TestCallbackConfirmBan(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/ban 1d"))
	p := s.penalties()[0]
	answer, err := s.pen.OnCallback(ctx, "telegram", adminTG, "pen:ban:"+strconv.FormatInt(p.ID, 10))
	if err != nil || answer != s.tr("bot.penalty.answer.banned") {
		t.Fatalf("answer = %q, %v", answer, err)
	}
	if r := s.rows(p.ID)[0]; r.State != domain.PenaltyActive {
		t.Errorf("row = %+v", r)
	}
	again, err := s.pen.OnCallback(ctx, "telegram", adminTG, "pen:ban:"+strconv.FormatInt(p.ID, 10))
	if err != nil || again != s.tr("bot.penalty.answer.stale") {
		t.Errorf("second answer = %q, %v", again, err)
	}
}

func TestCallbackMuteInstead(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/ban 1d"))
	p := s.penalties()[0]
	answer, err := s.pen.OnCallback(ctx, "telegram", adminTG, "pen:mute:"+strconv.FormatInt(p.ID, 10))
	if err != nil || answer != s.tr("bot.penalty.answer.muted") {
		t.Fatalf("answer = %q, %v", answer, err)
	}
	if got, _ := s.r.Penalties.Get(ctx, p.ID); got.Kind != domain.PenaltyMute {
		t.Errorf("kind = %s", got.Kind)
	}
}

func TestCallbackLift(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/mute 1h"))
	p := s.penalties()[0]
	if answer, err := s.pen.OnCallback(ctx, "telegram", adminTG, "pen:lift:"+strconv.FormatInt(p.ID, 10)); err != nil || answer != s.tr("bot.penalty.answer.lifted") {
		t.Fatalf("answer = %q, %v", answer, err)
	}
	if r := s.rows(p.ID)[0]; r.State != domain.PenaltyLifted {
		t.Errorf("row = %+v", r)
	}
	if es, _, _ := s.r.Audit.List(ctx, domain.AuditFilter{Limit: 1}); es[0].Action != domain.ActPenaltyLifted || es[0].Details["via"] != domain.ViaTelegram {
		t.Errorf("lift audit = %+v", es[0])
	}
}

func TestCallbackFromNonAdminRefused(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/ban 1d"))
	p := s.penalties()[0]
	if _, err := s.pen.OnCallback(ctx, "telegram", "3000003", "pen:ban:"+strconv.FormatInt(p.ID, 10)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("non-admin = %v", err)
	}
	if _, err := s.pen.OnCallback(ctx, "telegram", adminTG, "other:thing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign data = %v", err)
	}
}

func noticeItems(s *sinkEnv, p domain.Penalty) []domain.OutboxItem {
	s.t.Helper()
	items, err := s.r.Outbox.ListByOrigin(ctx, domain.PenaltyNoticeOrigin(p.ID))
	s.must(err)
	return items
}

func TestNoticeToPerson(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/mute 24h rude"))
	p := s.penalties()[0]
	s.run()
	items := noticeItems(s, p)
	if len(items) != 1 || items[0].To.ChatID != targetTG {
		t.Fatalf("notice = %+v", items)
	}
	text := items[0].Msg.Text
	if !strings.Contains(text, "rude") || strings.Contains(text, s.admin.FirstName+" "+s.admin.LastName) {
		t.Errorf("notice text = %q (note in, no admin name)", text)
	}
	s.run()
	if len(noticeItems(s, p)) != 1 {
		t.Error("notice queued twice")
	}
}

func TestNoticeUndeliverable(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/warn"))
	p := s.penalties()[0]
	s.run()
	// The admin's confirmation goes first and arrives; the notice is refused.
	s.msgr.sendErrs = []error{nil, &domain.SendError{Kind: domain.SendChatGone, Err: errors.New("Forbidden: bot can't initiate conversation with a user")}}
	ow := domain.NewOutboxWorker(s.r, s.clock.Now, domain.Messengers{"telegram": s.msgr}, s.chats, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ow.Spacing = 0
	for range 3 {
		if _, err := ow.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		s.clock.Advance(time.Hour)
	}
	items := noticeItems(s, p)
	if len(items) != 1 || items[0].State != domain.OutboxFailed || items[0].Attempts != 1 {
		t.Errorf("notice = %+v", items)
	}
	if ch := s.chat(yardTG); ch.State != domain.ChatAccepted {
		t.Errorf("the group was marked gone: %+v", ch)
	}
}
