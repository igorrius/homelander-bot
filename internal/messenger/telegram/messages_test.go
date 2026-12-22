package telegram

import (
	"context"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fakeMessageHandler struct {
	got   []domain.IncomingMessage
	taken bool
}

func (f *fakeMessageHandler) OnMessage(_ context.Context, _, _, _ string, m domain.IncomingMessage) (bool, error) {
	f.got = append(f.got, m)
	return f.taken, nil
}

// Forwarded messages, and photos and documents nothing waits for, go to the message handler; a plain text does not.
func TestPrivateMessagesToHandOver(t *testing.T) {
	r := newRig(t)
	h := &fakeMessageHandler{taken: true}
	r.bot.HandleMessages(h)
	from := func(o gotgbot.MessageOrigin, m gotgbot.Message) gotgbot.Update {
		m.ForwardOrigin = o
		return fileUpdate(m)
	}
	ann := gotgbot.MessageOriginUser{Date: 1764000000, SenderUser: gotgbot.User{Id: 77}}
	r.bot.HandleUpdate(ctx, from(ann, gotgbot.Message{Text: "Pay for the roof?"}))
	r.bot.HandleUpdate(ctx, from(gotgbot.MessageOriginHiddenUser{Date: 1764000000, SenderUserName: "Ann"},
		gotgbot.Message{Caption: "The invoice", Document: &gotgbot.Document{FileId: "doc", FileName: "a.pdf", MimeType: "application/pdf"}}))
	r.bot.HandleUpdate(ctx, fileUpdate(gotgbot.Message{Photo: []gotgbot.PhotoSize{{FileId: "p"}}}))
	r.bot.HandleUpdate(ctx, from(ann, gotgbot.Message{Video: &gotgbot.Video{FileId: "v"}}))
	if len(h.got) != 4 || len(r.api.messages()) != 0 {
		t.Fatalf("got %+v, answers %+v", h.got, r.api.messages())
	}
	if m := h.got[0]; m.Text != "Pay for the roof?" || m.FromExternalID != "77" || m.At.Unix() != 1764000000 {
		t.Errorf("forwarded = %+v", m)
	}
	if m := h.got[1]; m.Text != "The invoice" || m.FromExternalID != "" || len(m.Files) != 1 || m.Files[0].ID != "doc" {
		t.Errorf("a hidden author's = %+v", m)
	}
	if m := h.got[2]; m.FromExternalID != "42" || len(m.Files) != 1 || !m.Files[0].Photo {
		t.Errorf("the person's own photo = %+v", m)
	}
	if m := h.got[3]; m.Text != "" || len(m.Files) != 0 {
		t.Errorf("a video = %+v", m)
	}

	// A plain text, and a file a dialog waits for, never get there.
	r.bot.HandleUpdate(ctx, fileUpdate(gotgbot.Message{Text: "hello"}))
	r.bot.HandleFile(&fakeFileHandler{taken: true})
	r.bot.HandleUpdate(ctx, from(ann, gotgbot.Message{Photo: []gotgbot.PhotoSize{{FileId: "p"}}}))
	if len(h.got) != 4 {
		t.Errorf("also got %+v", h.got[4:])
	}
	// Not taken: the usual help.
	h.taken = false
	n := len(r.api.messages())
	r.bot.HandleUpdate(ctx, from(ann, gotgbot.Message{Text: "x"}))
	if got := len(r.api.messages()); got != n+1 {
		t.Errorf("%d answers", got-n)
	}
}

// A group message carries its file and the replied one's.
func TestGroupMessageFiles(t *testing.T) {
	doc := &gotgbot.Document{FileId: "doc", FileName: "a.pdf"}
	e := groupMessage(&gotgbot.Message{Text: "/vote", ReplyToMessage: &gotgbot.Message{Document: doc, Caption: "Invoice"}}).Event()
	if len(e.Files) != 0 || e.Reply == nil || len(e.Reply.Files) != 1 || e.Reply.Files[0].ID != "doc" || e.Reply.Text != "Invoice" {
		t.Errorf("event = %+v", e)
	}
}

// A message that answers another one is still sent when that one is gone.
func TestSendReply(t *testing.T) {
	r := newRig(t)
	for _, to := range []string{"40", ""} {
		if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-100"}, domain.OutMessage{Text: "Vote", ReplyTo: to}); err != nil {
			t.Fatal(err)
		}
	}
	msgs := r.api.messages()
	if p := msgs[0].opts.ReplyParameters; p == nil || p.MessageId != 40 || !p.AllowSendingWithoutReply {
		t.Errorf("reply = %+v", p)
	}
	if p := msgs[1].opts.ReplyParameters; p != nil {
		t.Errorf("a plain message answers %+v", p)
	}
}
