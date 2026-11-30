package domain_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (b *botPollEnv) timer() *domain.PollTimer {
	return domain.NewPollTimer(b.polls, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func (b *botPollEnv) tick(t *domain.PollTimer) {
	b.t.Helper()
	_, err := t.RunOnce(ctx)
	b.must(err)
	b.drain(b.w)
}

func (b *botPollEnv) announcementEdits() int {
	n := 0
	for _, e := range b.msgr.editsMade() {
		if e.To.ChatID == superGroup {
			n++
		}
	}
	return n
}

func TestPollTimerClosesDueOnce(t *testing.T) {
	b := newBotPollEnv(t)
	o := b.open(func(in *domain.PollInput) { in.LabelIDs = ptr([]int64{b.residents.ID}) })
	b.drain(b.w)
	tm := b.timer()
	b.clock.Advance(73 * time.Hour)
	b.tick(tm)
	b.tick(tm)
	got, _ := b.r.Polls.Get(ctx, o.ID)
	if got.State != domain.PollClosed || got.Result == nil || len(b.sendsTo(superGroup)) != 2 {
		t.Fatalf("closed = %+v, chat sends %d", got.State, len(b.sendsTo(superGroup)))
	}
	if n := b.auditOn(domain.ActPollClosed, domain.PollTarget(o.ID)); n != 1 {
		t.Fatalf("closed audits = %d", n)
	}
}

func TestPollTimerWaitsWhileModuleOff(t *testing.T) {
	b := newBotPollEnv(t)
	o := b.open()
	tm := b.timer()
	_, err := b.modules.SetEnabled(ctx, domain.PollsCode, false, b.a)
	b.must(err)
	b.clock.Advance(73 * time.Hour)
	b.tick(tm)
	if got, _ := b.r.Polls.Get(ctx, o.ID); got.State != domain.PollOpen {
		t.Fatal("closed while off")
	}
	_, err = b.modules.SetEnabled(ctx, domain.PollsCode, true, b.a)
	b.must(err)
	b.tick(tm)
	if got, _ := b.r.Polls.Get(ctx, o.ID); got.State != domain.PollClosed {
		t.Fatal("not closed after turning on")
	}
}

func TestPollTimerRemindsOnce(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.voter("+380501000002", "2002", 6, b.owner)
	b.voter("+380501000003", "2003", 7, b.owner)
	b.open()
	short := b.open(func(in *domain.PollInput) { in.EndsAt = ptr(b.clock.t.Add(47 * time.Hour)) })
	b.drain(b.w)
	_ = short
	// Flat 6 voted in the long poll.
	long, _ := b.r.Polls.Open(ctx)
	for _, p := range long {
		if p.ID != short.ID {
			_, err := b.polls.Cast(ctx, p.ID, b.sendsToUser("2002"), domain.PollUnit{HouseID: b.house.ID, Apartment: 6}, 1, 0, "telegram")
			b.must(err)
		}
	}
	tm := b.timer()
	before := map[string]int{"2001": len(b.sendsTo("2001")), "2002": len(b.sendsTo("2002"))}
	b.clock.Advance(47*time.Hour + 30*time.Minute) // the long poll ends in 24.5 h, the short one is past its end
	b.tick(tm)
	b.clock.Advance(time.Hour)
	b.tick(tm)
	b.clock.Advance(time.Hour)
	b.tick(tm)
	got1 := b.sendsTo("2001")[before["2001"]:]
	if len(got1) != 1 || !strings.Contains(got1[0].Text, "⏰") || len(got1[0].Keyboard) == 0 {
		t.Fatalf("reminders to 2001 = %+v", got1)
	}
	if got2 := b.sendsTo("2002")[before["2002"]:]; len(got2) != 0 {
		t.Fatalf("voted flat reminded: %+v", got2)
	}
}

// sendsToUser returns the user id linked to a Telegram id.
func (b *botPollEnv) sendsToUser(tg string) int64 {
	b.t.Helper()
	ch, err := b.r.Channels.GetByExternal(ctx, "telegram", tg)
	b.must(err)
	return ch.UserID
}

func TestPollTimerBatchesTurnoutEdits(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.voter("+380501000002", "2002", 6, b.owner)
	o := b.open(func(in *domain.PollInput) { in.LabelIDs = ptr([]int64{b.residents.ID}) })
	b.drain(b.w)
	tm := b.timer()
	unit5, unit6 := domain.PollUnit{HouseID: b.house.ID, Apartment: 5}, domain.PollUnit{HouseID: b.house.ID, Apartment: 6}
	_, err := b.polls.Cast(ctx, o.ID, b.sendsToUser("2001"), unit5, 1, 0, "telegram")
	b.must(err)
	b.tick(tm)
	if n := b.announcementEdits(); n != 1 {
		t.Fatalf("edits after first vote = %d", n)
	}
	b.clock.Advance(10 * time.Second)
	_, err = b.polls.Cast(ctx, o.ID, b.sendsToUser("2002"), unit6, 1, 0, "telegram")
	b.must(err)
	b.tick(tm)
	if n := b.announcementEdits(); n != 1 {
		t.Fatalf("edited again within 30 s: %d", n)
	}
	b.clock.Advance(25 * time.Second)
	b.tick(tm)
	last := b.msgr.editsMade()
	if n := b.announcementEdits(); n != 2 || !strings.Contains(last[len(last)-1].Msg.Text, "2 of 2") {
		t.Fatalf("edits = %d, last %+v", n, last[len(last)-1])
	}
	// Changing a vote does not change a turnout-only announcement: no edit.
	b.clock.Advance(time.Minute)
	_, err = b.polls.Cast(ctx, o.ID, b.sendsToUser("2001"), unit5, 2, 1, "telegram")
	b.must(err)
	b.tick(tm)
	if n := b.announcementEdits(); n != 2 {
		t.Fatalf("edited for a changed vote: %d", n)
	}
}

// brokenPolls fails reading the ballots of one poll.
type brokenPolls struct {
	domain.PollRepo
	id int64
}

func (b brokenPolls) Ballots(ctx context.Context, pollID int64) ([]domain.Ballot, error) {
	if pollID == b.id {
		return nil, errors.New("disk on fire")
	}
	return b.PollRepo.Ballots(ctx, pollID)
}

func TestPollTimerCarriesOnAfterAFailingPoll(t *testing.T) {
	b := newBotPollEnv(t)
	broken := b.open()
	good := b.open()
	b.polls.R.Polls = brokenPolls{PollRepo: b.r.Polls, id: broken.ID}
	b.clock.Advance(73 * time.Hour)
	if _, err := b.timer().RunOnce(ctx); err == nil {
		t.Fatal("the failing poll's error was lost")
	}
	if got, _ := b.r.Polls.Get(ctx, good.ID); got.State != domain.PollClosed {
		t.Fatalf("the good poll stayed %s", got.State)
	}
}
