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

func TestOutboxDeleteRow(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	sent := c.enqueueMsg(superGroup, "9", "module:power", domain.OutMessage{Text: "today"})
	c.drain(w)
	got, err := c.r.Outbox.Get(ctx, sent.ID)
	if err != nil || got.State != domain.OutboxSent || got.MessageID != "1" {
		t.Fatalf("sent row = %+v, %v", got, err)
	}
	c.enqueueMsg(superGroup, "9", "module:power", domain.OutMessage{DeleteOf: sent.ID})
	// A row that sent nothing leaves nothing to delete.
	failed := c.enqueueMsg(superGroup, "9", "module:power", domain.OutMessage{Text: "x"})
	failed.State = domain.OutboxFailed
	c.must(c.r.Outbox.Update(ctx, &failed))
	c.enqueueMsg(superGroup, "9", "module:power", domain.OutMessage{DeleteOf: failed.ID})
	c.drain(w)
	d := c.msgr.deletes
	if len(d) != 1 || d[0].MessageID != "1" || d[0].To != (domain.Destination{ChatID: superGroup, ThreadID: "9"}) {
		t.Fatalf("deletes = %+v", d)
	}
	if len(c.msgr.sends) != 1 || len(c.pending()) != 0 {
		t.Fatalf("sends = %+v, pending = %+v", c.msgr.sends, c.pending())
	}
	// Too old to delete: the row fails, nothing is retried.
	c.msgr.deleteErrs = []error{&domain.SendError{Kind: domain.SendPermanent, Err: errors.New("message can't be deleted")}}
	row := c.enqueueMsg(superGroup, "9", "module:power", domain.OutMessage{DeleteOf: sent.ID})
	c.drain(w)
	if got, err := c.r.Outbox.Get(ctx, row.ID); err != nil || got.State != domain.OutboxFailed {
		t.Fatalf("refused delete = %+v, %v", got, err)
	}
}

func TestOutboxDeleteGroupMessage(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	// A message the bot did not send, such as a join notice a module cleans up.
	row := c.enqueueMsg(superGroup, "", "module:clean", domain.OutMessage{DeleteMessage: "77"})
	c.drain(w)
	d := c.msgr.deletes
	if len(d) != 1 || d[0].MessageID != "77" || d[0].To != (domain.Destination{ChatID: superGroup}) {
		t.Fatalf("deletes = %+v", d)
	}
	if got, err := c.r.Outbox.Get(ctx, row.ID); err != nil || got.State != domain.OutboxSent || got.Msg.DeleteMessage != "77" {
		t.Fatalf("row = %+v, %v", got, err)
	}
	if len(c.msgr.sends) != 0 {
		t.Fatalf("sends = %+v", c.msgr.sends)
	}
}

func TestOutboxTagMember(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	row := c.enqueueMsg(superGroup, "", "module:tags", domain.OutMessage{TagMember: "601", Tag: "S3 12a", TagReplace: "S3 11"})
	c.drain(w)
	if got := c.msgr.tags; len(got) != 1 || got[0].Member != "601" || got[0].Tag != "S3 12a" || got[0].Replace != "S3 11" || got[0].To != (domain.Destination{ChatID: superGroup}) {
		t.Fatalf("tags = %+v", got)
	}
	if got, err := c.r.Outbox.Get(ctx, row.ID); err != nil || got.State != domain.OutboxSent || got.Msg.TagMember != "601" || got.Msg.Tag != "S3 12a" || got.Msg.TagReplace != "S3 11" {
		t.Fatalf("row = %+v, %v", got, err)
	}
	if len(c.msgr.sends) != 0 {
		t.Fatalf("sends = %+v", c.msgr.sends)
	}
}

func TestOutboxPinOnlyRow(t *testing.T) {
	c := newChatEnv(t)
	c.enqueueMsg(superGroup, "", "module:power", domain.OutMessage{Edit: "77", Pin: true})
	c.runOnce(c.worker())
	if ed := c.msgr.editsMade(); len(ed) != 0 {
		t.Fatalf("a pin-only row edited: %+v", ed)
	}
	if len(c.msgr.pinned) != 1 || c.msgr.pinned[0].MessageID != "77" {
		t.Fatalf("pinned = %+v", c.msgr.pinned)
	}
	// Pinned already by this origin: not pinned again.
	c.enqueueMsg(superGroup, "", "module:power", domain.OutMessage{Edit: "77", Pin: true})
	c.runOnce(c.worker())
	if len(c.msgr.pinned) != 1 {
		t.Fatalf("pinned twice: %+v", c.msgr.pinned)
	}
	if p := c.pending(); len(p) != 0 {
		t.Fatalf("pending = %+v", p)
	}
}
