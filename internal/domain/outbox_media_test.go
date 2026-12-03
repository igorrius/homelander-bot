package domain_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// addFile keeps a picture for the outbox.
func (c *chatEnv) addFile(data string) int64 {
	c.t.Helper()
	f := domain.OutboxFile{Data: []byte(data), ContentType: "image/png", CreatedAt: c.clock.t}
	c.must(c.r.Outbox.AddFile(ctx, &f))
	return f.ID
}

func (c *chatEnv) fileKept(id int64) bool {
	c.t.Helper()
	_, err := c.r.Outbox.File(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		c.t.Fatal(err)
	}
	return err == nil
}

var cardButton = [][]domain.LinkButton{{{Text: "Open the poll", URL: "https://t.me/test_bot?start=poll_1"}}}

func TestOutboxPhotoCaptionButton(t *testing.T) {
	c := newChatEnv(t)
	f := c.addFile("PNG-1")
	it := c.enqueueMsg(superGroup, "9", "report:poll:1", domain.OutMessage{Text: "📊 Cameras?\nTurnout 64%", Keyboard: cardButton,
		ImageFileID: f})
	c.drain(c.worker())
	s := c.msgr.delivered()
	if len(s) != 1 || s[0].Msg.Image == nil || !bytes.Equal(s[0].Msg.Image.Data, []byte("PNG-1")) || s[0].Msg.Image.ContentType != "image/png" ||
		s[0].Msg.Text != "📊 Cameras?\nTurnout 64%" || len(s[0].Msg.Keyboard) != 1 || s[0].Msg.Keyboard[0][0].URL != cardButton[0][0].URL {
		t.Fatalf("sent = %+v", s)
	}
	if got := c.row(it.ID); got.State != domain.OutboxSent || got.Msg.ImageFileID != f {
		t.Fatalf("row = %+v", got)
	}
	if c.fileKept(f) {
		t.Fatal("the picture outlived its only row")
	}
}

func TestOutboxFileCleanup(t *testing.T) {
	c := newChatEnv(t)
	f := c.addFile("PNG")
	m := domain.OutMessage{Text: "card", ImageFileID: f}
	c.enqueueMsg(superGroup, "", "report:poll:1", m)
	second := c.enqueueMsg(oldGroup, "", "report:poll:1", m)
	c.msgr.sendErrs = []error{nil, sendErr(domain.SendRetry)}
	w := c.worker()
	c.runOnce(w) // the first chat gets it, the second is retried later: still needed
	if r := c.row(second.ID); r.State != domain.OutboxPending || !c.fileKept(f) {
		t.Fatalf("after a retryable failure: row %+v, kept %v", r, c.fileKept(f))
	}
	c.clock.Advance(time.Minute)
	c.drain(w)
	if c.fileKept(f) {
		t.Fatal("the picture outlived its rows")
	}

	// A failed row lets its picture go too; a stray picture goes with Clean after a day.
	f2 := c.addFile("PNG2")
	c.enqueueMsg(superGroup, "", "report:poll:2", domain.OutMessage{Text: "x", ImageFileID: f2})
	c.msgr.sendErrs = []error{sendErr(domain.SendPermanent)}
	c.drain(w)
	if c.fileKept(f2) {
		t.Fatal("a failed row's picture was kept")
	}
	stray := c.addFile("stray")
	n := c.notifier()
	if _, err := n.Clean(ctx); err != nil || !c.fileKept(stray) {
		t.Fatalf("a fresh stray went: %v", err)
	}
	c.clock.Advance(25 * time.Hour)
	if _, err := n.Clean(ctx); err != nil || c.fileKept(stray) {
		t.Fatalf("a day-old stray stayed: %v", err)
	}
}

func TestOutboxEditMedia(t *testing.T) {
	c := newChatEnv(t)
	f := c.addFile("PNG-2")
	it := c.enqueueMsg(superGroup, "9", "report:poll:1", domain.OutMessage{Text: "new caption", Keyboard: cardButton, ImageFileID: f,
		Edit: "77", Resend: true, Pin: true})
	c.drain(c.worker())
	ed := c.msgr.mediaEditsMade()
	if len(ed) != 1 || ed[0].MessageID != "77" || ed[0].To != (domain.Destination{ChatID: superGroup, ThreadID: "9"}) ||
		ed[0].Msg.Text != "new caption" || ed[0].Msg.Image == nil || string(ed[0].Msg.Image.Data) != "PNG-2" || len(ed[0].Msg.Keyboard) != 1 {
		t.Fatalf("media edits = %+v", ed)
	}
	if len(c.msgr.delivered()) != 0 || len(c.msgr.editsMade()) != 0 {
		t.Fatal("a media edit sent or edited text")
	}
	if p := c.activePins("report:poll:1"); len(p) != 1 || p[0].MessageID != "77" || len(c.msgr.pinned) != 1 {
		t.Fatalf("pins = %+v, pinned %+v", p, c.msgr.pinned)
	}
	if r := c.row(it.ID); r.State != domain.OutboxSent || c.fileKept(f) {
		t.Fatalf("row = %+v, picture kept %v", r, c.fileKept(f))
	}
	// Pinned already: a second edit does not pin again.
	c.enqueueMsg(superGroup, "9", "report:poll:1", domain.OutMessage{Text: "again", ImageFileID: c.addFile("x"), Edit: "77", Pin: true})
	c.clock.Advance(5 * time.Second)
	c.drain(c.worker())
	if len(c.msgr.pinned) != 1 || len(c.activePins("report:poll:1")) != 1 {
		t.Fatalf("pinned twice: %+v", c.msgr.pinned)
	}
}

func TestOutboxEditMediaFallback(t *testing.T) {
	c := newChatEnv(t)
	w := c.worker()
	type call struct{ edit, id string }
	var calls []call
	w.OnSent("report:", func(_ ctxT, it domain.OutboxItem, sent domain.SentMessage) error {
		calls = append(calls, call{it.Msg.Edit, sent.ID})
		return nil
	})
	gone := &domain.SendError{Kind: domain.SendPermanent, Err: errors.New("message to edit not found")}
	c.msgr.mediaErrs = []error{gone, gone}
	f := c.addFile("PNG-3")
	it := c.enqueueMsg(superGroup, "", "report:poll:1", domain.OutMessage{Text: "card", Keyboard: cardButton, ImageFileID: f, Edit: "5",
		Resend: true, Pin: true})
	c.drain(w)
	s := c.msgr.delivered()
	if len(s) != 1 || s[0].Msg.Edit != "" || s[0].Msg.Image == nil || string(s[0].Msg.Image.Data) != "PNG-3" || !s[0].Msg.Pin ||
		s[0].Msg.Text != "card" {
		t.Fatalf("sent anew = %+v", s)
	}
	if len(calls) != 1 || calls[0] != (call{"", "1"}) {
		t.Fatalf("OnSent = %+v", calls)
	}
	if r := c.row(it.ID); r.State != domain.OutboxSent || c.fileKept(f) {
		t.Fatalf("row = %+v", r)
	}
	if p := c.activePins("report:poll:1"); len(p) != 1 || p[0].MessageID != "1" {
		t.Fatalf("pins = %+v", p)
	}
	// Without Resend a refused edit fails, as a text edit does.
	it = c.enqueueMsg(superGroup, "", "report:poll:1", domain.OutMessage{Text: "card", ImageFileID: c.addFile("y"), Edit: "6"})
	c.clock.Advance(5 * time.Second)
	c.drain(w)
	if r := c.row(it.ID); r.State != domain.OutboxFailed || len(c.msgr.delivered()) != 1 {
		t.Fatalf("row = %+v", r)
	}
	// A retryable failure retries the edit, it does not send anew.
	c.msgr.mediaErrs = []error{sendErr(domain.SendRetry)}
	it = c.enqueueMsg(superGroup, "", "report:poll:1", domain.OutMessage{Text: "card", ImageFileID: c.addFile("z"), Edit: "7", Resend: true})
	c.clock.Advance(5 * time.Second)
	c.runOnce(w)
	if r := c.row(it.ID); r.State != domain.OutboxPending || len(c.msgr.delivered()) != 1 {
		t.Fatalf("row = %+v", r)
	}
}
