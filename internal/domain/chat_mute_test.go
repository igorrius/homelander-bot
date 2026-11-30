package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestNewChatsStartMuted(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	if _, err := c.chats.ChatSeen(ctx, group(oldGroup)); err != nil {
		t.Fatal(err)
	}
	if !c.chat(oldGroup).Muted {
		t.Fatal("chat first seen from a message is not muted")
	}
	c.must(c.chats.BotAdded(ctx, forum(superGroup), adminTG, member))
	if ch := c.chat(superGroup); !ch.Muted || ch.State != domain.ChatAccepted {
		t.Fatalf("chat added by an admin = %+v", ch)
	}
}

func TestSetMutedTogglesAndAudits(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
	id := c.chat(oldGroup).ID
	c.must(c.chats.SetMuted(ctx, id, true, actor(c.admin))) // already muted: nothing
	if n := c.auditCount(domain.ActChatMuted); n != 0 {
		t.Fatalf("chat.muted audited %d times for a no-op", n)
	}
	c.must(c.chats.SetMuted(ctx, id, false, actor(c.admin)))
	if c.chat(oldGroup).Muted || c.auditCount(domain.ActChatUnmuted) != 1 {
		t.Fatalf("unmute: chat = %+v, audits = %d", c.chat(oldGroup), c.auditCount(domain.ActChatUnmuted))
	}
	c.must(c.chats.SetMuted(ctx, id, true, actor(c.admin)))
	if !c.chat(oldGroup).Muted || c.auditCount(domain.ActChatMuted) != 1 {
		t.Fatal("mute not stored or not audited")
	}
}

func TestSetMutedRefusedForLeftChat(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
	c.must(c.chats.BotRemoved(ctx, group(oldGroup)))
	if err := c.chats.SetMuted(ctx, c.chat(oldGroup).ID, false, actor(c.admin)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if err := c.chats.SetMuted(ctx, 999, false, actor(c.admin)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown chat err = %v", err)
	}
}

func TestMaySend(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	may := func() bool {
		t.Helper()
		ok, err := c.chats.MaySend(ctx, "telegram", oldGroup)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if may() {
		t.Fatal("unknown chat may send")
	}
	if _, err := c.chats.ChatSeen(ctx, group(oldGroup)); err != nil {
		t.Fatal(err)
	}
	id := c.chat(oldGroup).ID
	c.must(c.chats.SetMuted(ctx, id, false, actor(c.admin)))
	if may() {
		t.Fatal("new (not accepted) chat may send")
	}
	c.must(c.chats.Accept(ctx, id, actor(c.admin)))
	if !may() {
		t.Fatal("accepted active chat may not send")
	}
	c.must(c.chats.SetMuted(ctx, id, true, actor(c.admin)))
	if may() {
		t.Fatal("muted chat may send")
	}
	if ok, _ := c.chats.IsAccepted(ctx, "telegram", oldGroup); !ok {
		t.Fatal("muting changed IsAccepted")
	}
}

func TestChatMovedKeepsTheOldSwitch(t *testing.T) {
	t.Parallel()
	for _, muted := range []bool{false, true} {
		c := newChatEnv(t)
		c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
		c.must(c.chats.SetMuted(ctx, c.chat(oldGroup).ID, muted, actor(c.admin)))
		// The supergroup's first message came first, so it exists already (muted, as every new chat).
		if _, err := c.chats.ChatSeen(ctx, forum(superGroup)); err != nil {
			t.Fatal(err)
		}
		c.must(c.chats.ChatMoved(ctx, "telegram", oldGroup, superGroup))
		if got := c.chat(superGroup).Muted; got != muted {
			t.Fatalf("old muted=%v: merged chat muted=%v", muted, got)
		}
	}
}

func TestNotifierSkipsMutedChat(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	n := c.notifier()
	ch, tp := c.acceptedForum(superGroup, "9")
	l := c.mkLabel("news")
	c.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, domain.LabelTarget{Type: domain.TargetTopic, ID: tp.ID})
	c.must(c.chats.SetMuted(ctx, ch.ID, true, actor(c.admin)))
	if q, err := n.SendToLabel(ctx, l.ID, domain.OutMessage{Text: "x"}, "t"); err != nil || q != 0 {
		t.Fatalf("SendToLabel to a muted chat queued %d, %v", q, err)
	}
	if _, err := n.TestChat(ctx, ch.ID); !errors.Is(err, domain.ErrChatNotAccepted) {
		t.Fatalf("TestChat on a muted chat: %v", err)
	}
	if _, err := n.TestTopic(ctx, tp.ID); !errors.Is(err, domain.ErrChatNotAccepted) {
		t.Fatalf("TestTopic in a muted chat: %v", err)
	}
	c.must(c.chats.SetMuted(ctx, ch.ID, false, actor(c.admin)))
	if q, _ := n.SendToLabel(ctx, l.ID, domain.OutMessage{Text: "x"}, "t"); q != 2 {
		t.Fatalf("after unmute queued %d, want 2", q)
	}
}

func TestWorkerDropsRowsForMutedChat(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	n := c.notifier()
	ch, _ := c.acceptedForum(superGroup, "9")
	queued := c.enqueue(superGroup, "9")
	private, err := n.SendPrivate(ctx, "telegram", adminTG, domain.OutMessage{Text: "notice"}, "penalty:1")
	c.must(err)
	c.must(c.chats.SetMuted(ctx, ch.ID, true, actor(c.admin)))
	w := c.worker()
	c.runOnce(w)
	got := c.row(queued.ID)
	if got.State != domain.OutboxFailed || got.LastError != "chat muted" {
		t.Fatalf("row for a muted chat = %+v", got)
	}
	if p := c.row(private); p.State != domain.OutboxSent {
		t.Fatalf("private row = %+v", p)
	}
	for _, d := range c.msgr.delivered() {
		if d.To.ChatID == superGroup {
			t.Fatalf("sent to the muted chat: %+v", d)
		}
	}
}

func TestReAddedAfterLeavingStartsMuted(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
	c.must(c.chats.SetMuted(ctx, c.chat(oldGroup).ID, false, actor(c.admin)))
	c.must(c.chats.BotRemoved(ctx, group(oldGroup)))
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
	if ch := c.chat(oldGroup); !ch.Muted || ch.State != domain.ChatAccepted {
		t.Fatalf("re-added chat = %+v, want accepted and muted", ch)
	}
}

func TestBotAddedAgainKeepsSwitchOfPresentChat(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member))
	c.must(c.chats.SetMuted(ctx, c.chat(oldGroup).ID, false, actor(c.admin)))
	c.must(c.chats.BotAdded(ctx, group(oldGroup), adminTG, member)) // e.g. promoted to admin
	if c.chat(oldGroup).Muted {
		t.Fatal("an active chat the bot never left got muted")
	}
}
