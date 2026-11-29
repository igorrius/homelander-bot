package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestNewChatsStartMuted(t *testing.T) {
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
