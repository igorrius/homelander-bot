package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestOutboxEditRow(t *testing.T) {
	c := newChatEnv(t)
	m := domain.OutMessage{Text: "<b>Voted: 3</b>", HTML: true, Edit: "77",
		Keyboard: [][]domain.LinkButton{{{Text: "Vote", URL: "https://t.me/x?start=poll_1"}}}}
	c.enqueueMsg(superGroup, "9", "poll:1", m)
	c.runOnce(c.worker())
	ed := c.msgr.editsMade()
	if len(ed) != 1 || ed[0].MessageID != "77" || ed[0].To != (domain.Destination{ChatID: superGroup, ThreadID: "9"}) ||
		ed[0].Msg.Text != m.Text || !ed[0].Msg.HTML || len(ed[0].Msg.Keyboard) != 1 {
		t.Fatalf("edits = %+v", ed)
	}
	if n := len(c.msgr.sends); n != 0 {
		t.Fatalf("an edit row sent %d messages", n)
	}
	if p := c.pending(); len(p) != 0 {
		t.Fatalf("pending after edit = %+v", p)
	}
}

func TestOutboxEditInMutedChat(t *testing.T) {
	c := newChatEnv(t)
	c.acceptedForum(superGroup, "9")
	c.must(c.chats.SetMuted(ctx, c.chat(superGroup).ID, true, actor(c.admin)))
	c.enqueueMsg(superGroup, "", "poll:1", domain.OutMessage{Text: "ended", Edit: "5"})
	c.runOnce(c.worker())
	if len(c.msgr.editsMade()) != 1 {
		t.Fatal("an edit in a muted chat was skipped")
	}
}

func TestOutboxEditGone(t *testing.T) {
	c := newChatEnv(t)
	c.msgr.editErrs = []error{&domain.SendError{Kind: domain.SendPermanent, Err: errors.New("message to edit not found")}}
	it := c.enqueueMsg(superGroup, "", "poll:1", domain.OutMessage{Text: "x", Edit: "5"})
	c.runOnce(c.worker())
	got, err := c.r.Outbox.Get(ctx, it.ID)
	if err != nil || got.State != domain.OutboxFailed || got.Attempts != 1 {
		t.Fatalf("row = %+v, %v", got, err)
	}
}

func TestOutboxOnSent(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	type call struct {
		origin, id string
	}
	var calls []call
	w.OnSent("poll:", func(_ context.Context, it domain.OutboxItem, sent domain.SentMessage) error {
		calls = append(calls, call{it.Origin, sent.ID})
		return nil
	})
	c.enqueueMsg(superGroup, "", "feed:1", domain.OutMessage{Text: "a"})
	c.enqueueMsg(superGroup, "1", "poll:3", domain.OutMessage{Text: "b"})
	c.msgr.sentWarnings = []error{nil, &domain.SendError{Kind: domain.SendSentWarning, Err: errors.New("no pin right")}}
	c.drain(w)
	if len(calls) != 1 || calls[0] != (call{"poll:3", "2"}) {
		t.Fatalf("OnSent calls = %+v", calls)
	}
}

func TestNotifierEdit(t *testing.T) {
	c := newChatEnv(t)
	n := c.notifier()
	to := domain.Destination{ChatID: superGroup, ThreadID: "2"}
	if err := n.Edit(ctx, "telegram", to, "41", domain.OutMessage{Text: "t"}, "poll:9"); err != nil {
		t.Fatal(err)
	}
	p := c.pending()
	if len(p) != 1 || p[0].Msg.Edit != "41" || p[0].Origin != "poll:9" || p[0].To != to {
		t.Fatalf("queued = %+v", p)
	}
}
