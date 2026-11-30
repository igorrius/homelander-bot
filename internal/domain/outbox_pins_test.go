package domain_test

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// enqueueMsg queues m for a place under origin.
func (c *chatEnv) enqueueMsg(chat, thread, origin string, m domain.OutMessage) domain.OutboxItem {
	c.t.Helper()
	it := domain.OutboxItem{Messenger: "telegram", To: domain.Destination{ChatID: chat, ThreadID: thread}, Msg: m,
		Origin: origin, State: domain.OutboxPending, NextAttemptAt: c.clock.t, CreatedAt: c.clock.t}
	c.must(c.r.Outbox.Add(ctx, &it))
	return it
}

// drain runs the worker until nothing is due, stepping past the per-chat spacing.
func (c *chatEnv) drain(w *domain.OutboxWorker) {
	c.t.Helper()
	for range 10 {
		if c.runOnce(w) == 0 && len(c.pending()) == 0 {
			return
		}
		c.clock.Advance(5 * time.Second)
	}
}

func (c *chatEnv) pins(origin string) []domain.PinnedMessage {
	c.t.Helper()
	p, err := c.r.Pins.ByOrigin(ctx, origin)
	c.must(err)
	return p
}

func (c *chatEnv) activePins(origin string) []domain.PinnedMessage {
	c.t.Helper()
	p, err := c.r.Pins.Active(ctx, origin)
	c.must(err)
	return p
}

var pinMsg = domain.OutMessage{Text: "⚠️ water", Pin: true}

func TestWorkerRecordsPinOfPinnedSend(t *testing.T) {
	c := newChatEnv(t)
	it := c.enqueueMsg(superGroup, "9", "feed:1", pinMsg)
	c.runOnce(c.worker())
	p := c.pins("feed:1")
	if len(p) != 1 || p[0].MessageID != "1" || p[0].To != (domain.Destination{ChatID: superGroup, ThreadID: "9"}) ||
		p[0].Messenger != "telegram" || p[0].OutboxID == nil || *p[0].OutboxID != it.ID || p[0].UnpinnedAt != nil {
		t.Fatalf("pins = %+v", p)
	}
}

func TestWorkerRecordsNothingWithoutPin(t *testing.T) {
	c := newChatEnv(t)
	c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Text: "plain"})
	c.runOnce(c.worker())
	if p := c.pins("feed:1"); len(p) != 0 {
		t.Fatalf("pins = %+v", p)
	}
}

func TestWorkerRefusedPinRecordsNothing(t *testing.T) {
	c := newChatEnv(t)
	it := c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.msgr.sentWarnings = []error{&domain.SendError{Kind: domain.SendSentWarning, Err: errors.New("pin: not enough rights")}}
	c.runOnce(c.worker())
	if p := c.pins("feed:1"); len(p) != 0 {
		t.Fatalf("pins = %+v", p)
	}
	if got := c.row(it.ID); got.State != domain.OutboxSent || got.LastError == "" {
		t.Fatalf("row = %+v", got)
	}
}

func TestWorkerMaybePinnedRecordsPin(t *testing.T) {
	c := newChatEnv(t)
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.msgr.sentWarnings = []error{&domain.SendError{Kind: domain.SendSentWarning, MaybePinned: true, Err: errors.New("pin: timeout")}}
	c.runOnce(c.worker())
	if p := c.pins("feed:1"); len(p) != 1 {
		t.Fatalf("pins = %+v", p)
	}
}

func TestWorkerUnpinRowUnpinsItsPlaceOnly(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.enqueueMsg(superGroup, "9", "feed:1", pinMsg)
	c.drain(w)
	if len(c.activePins("feed:1")) != 2 {
		t.Fatal("want two pins")
	}
	un := c.enqueueMsg(superGroup, "9", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.drain(w)
	u := c.msgr.unpinnedMsgs()
	if len(u) != 1 || u[0].To.ThreadID != "9" || u[0].MessageID != "2" {
		t.Fatalf("unpins = %+v", u)
	}
	act := c.activePins("feed:1")
	if len(act) != 1 || act[0].To.ThreadID != "" {
		t.Fatalf("active = %+v", act)
	}
	if got := c.row(un.ID); got.State != domain.OutboxSent {
		t.Fatalf("unpin row = %+v", got)
	}
	if len(c.msgr.delivered()) != 2 {
		t.Fatal("an unpin row must not send a message")
	}
}

func TestWorkerUnpinBehindPendingPin(t *testing.T) {
	c := newChatEnv(t)
	n := c.notifier()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	queued, err := n.Unpin(ctx, "feed:1")
	if err != nil || queued != 1 {
		t.Fatalf("Unpin = %d, %v", queued, err)
	}
	c.drain(c.worker())
	if u := c.msgr.unpinnedMsgs(); len(u) != 1 || u[0].MessageID != "1" {
		t.Fatalf("unpins = %+v", u)
	}
	if act := c.activePins("feed:1"); len(act) != 0 {
		t.Fatalf("active = %+v", act)
	}
}

func TestWorkerUnpinInMutedChat(t *testing.T) {
	c := newChatEnv(t)
	c.acceptedForum(superGroup, "9")
	w := c.worker()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.drain(w)
	c.must(c.chats.SetMuted(ctx, c.chat(superGroup).ID, true, actor(c.admin)))
	c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.drain(w)
	if u := c.msgr.unpinnedMsgs(); len(u) != 1 {
		t.Fatalf("unpins = %+v", u)
	}
}

func TestWorkerUnpinAlreadyGoneIsDone(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.drain(w)
	// The messenger reports a message that is already gone as unpinned (nil).
	c.msgr.unpinErrs = []error{nil}
	un := c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.drain(w)
	p := c.pins("feed:1")
	if len(p) != 1 || p[0].UnpinnedAt == nil || p[0].UnpinError != "" {
		t.Fatalf("pins = %+v", p)
	}
	if got := c.row(un.ID); got.State != domain.OutboxSent || got.LastError != "" {
		t.Fatalf("row = %+v", got)
	}
}

func TestWorkerUnpinChatGone(t *testing.T) {
	c := newChatEnv(t)
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
	c.must(c.chats.SetMuted(ctx, c.chat(oldGroup).ID, false, actor(c.admin)))
	w := c.worker()
	c.enqueueMsg(oldGroup, "", "feed:1", pinMsg)
	c.drain(w)
	c.msgr.unpinErrs = []error{sendErr(domain.SendChatGone)}
	un := c.enqueueMsg(oldGroup, "", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.drain(w)
	p := c.pins("feed:1")
	if len(p) != 1 || p[0].UnpinnedAt == nil || p[0].UnpinError == "" {
		t.Fatalf("pins = %+v", p)
	}
	if got := c.row(un.ID); got.State != domain.OutboxFailed {
		t.Fatalf("row = %+v", got)
	}
	if ch := c.chat(oldGroup); ch.State != domain.ChatLeft {
		t.Fatalf("chat = %+v", ch)
	}
}

func TestWorkerUnpinRetries(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.drain(w)
	c.msgr.unpinErrs = []error{sendErr(domain.SendRetry)}
	un := c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.clock.Advance(5 * time.Second)
	c.runOnce(w)
	got := c.row(un.ID)
	if got.State != domain.OutboxPending || !got.NextAttemptAt.After(c.clock.t) {
		t.Fatalf("row = %+v", got)
	}
	if len(c.activePins("feed:1")) != 1 {
		t.Fatal("pin should still be active")
	}
}

func TestNotifierUnpinQueuesOncePerPlace(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.drain(w)
	c.enqueueMsg(oldGroup, "", "feed:1", pinMsg)                        // still pending
	c.enqueueMsg(oldGroup, "7", "feed:1", domain.OutMessage{Text: "x"}) // pending, not a pin
	n, err := c.notifier().Unpin(ctx, "feed:1")
	if err != nil || n != 2 {
		t.Fatalf("Unpin = %d, %v; want 2", n, err)
	}
	var rows []domain.OutboxItem
	for _, it := range c.pending() {
		if it.Msg.Unpin != "" {
			rows = append(rows, it)
		}
	}
	if len(rows) != 2 || rows[0].Origin != "feed:1" || rows[0].Msg.Unpin != "feed:1" || rows[0].Msg.Text != "" {
		t.Fatalf("unpin rows = %+v", rows)
	}
}

func TestNotifierCleanRemovesOldUnpinnedPins(t *testing.T) {
	c := newChatEnv(t)
	p := domain.PinnedMessage{Origin: "feed:1", Messenger: "telegram", To: domain.Destination{ChatID: superGroup}, MessageID: "5",
		PinnedAt: c.clock.t}
	c.must(c.r.Pins.Add(ctx, &p))
	c.must(c.r.Pins.MarkUnpinned(ctx, p.ID, c.clock.t, ""))
	keep := domain.PinnedMessage{Origin: "feed:2", Messenger: "telegram", To: domain.Destination{ChatID: superGroup}, MessageID: "6",
		PinnedAt: c.clock.t}
	c.must(c.r.Pins.Add(ctx, &keep))
	c.clock.Advance(31 * 24 * time.Hour)
	n, err := c.notifier().Clean(ctx)
	if err != nil || n != 1 {
		t.Fatalf("Clean = %d, %v; want 1", n, err)
	}
	if len(c.pins("feed:1")) != 0 || len(c.pins("feed:2")) != 1 {
		t.Fatal("wrong pins removed")
	}
}

func TestWorkerUnpinGivingUpMarksPins(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.drain(w)
	un := c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.clock.Advance(25 * time.Hour)
	c.msgr.unpinErrs = []error{sendErr(domain.SendRetry)}
	c.runOnce(w)
	if got := c.row(un.ID); got.State != domain.OutboxFailed {
		t.Fatalf("row = %+v", got)
	}
	p := c.pins("feed:1")
	if len(p) != 1 || p[0].UnpinnedAt == nil || p[0].UnpinError == "" {
		t.Fatalf("pins = %+v", p)
	}
}

func TestWorkerUnpinWithoutMessengerRetriesAndKeepsPins(t *testing.T) {
	c := newChatEnv(t)
	c.enqueueMsg(superGroup, "", "feed:1", pinMsg)
	c.drain(c.worker())
	un := c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Unpin: "feed:1"})
	c.clock.Advance(5 * time.Second)
	none := domain.NewOutboxWorker(c.r, c.clock.Now, domain.Messengers{}, c.chats, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.runOnce(none)
	if got := c.row(un.ID); got.State != domain.OutboxPending {
		t.Fatalf("row = %+v", got)
	}
	if act := c.activePins("feed:1"); len(act) != 1 || act[0].UnpinError != "" {
		t.Fatalf("pins = %+v", act)
	}
}

func TestWorkerPinRemembersThePerson(t *testing.T) {
	c := newChatEnv(t)
	it := domain.OutboxItem{Messenger: "telegram", To: domain.Destination{ChatID: "333"}, Msg: pinMsg, Origin: "feed:1",
		UserID: &c.admin.ID, State: domain.OutboxPending, NextAttemptAt: c.clock.t, CreatedAt: c.clock.t}
	c.must(c.r.Outbox.Add(ctx, &it))
	c.runOnce(c.worker())
	p := c.pins("feed:1")
	if len(p) != 1 || p[0].UserID == nil || *p[0].UserID != c.admin.ID {
		t.Fatalf("pins = %+v", p)
	}
}
