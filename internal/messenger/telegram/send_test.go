package telegram

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestSendPlainAndThread(t *testing.T) {
	r := newRig(t)
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001", ThreadID: "7"}, domain.OutMessage{Text: "topic"}); err != nil {
		t.Fatal(err)
	}
	got := r.api.messages()
	if len(got) != 2 || got[0].chatID != -1001000000001 || got[0].text != "hello" {
		t.Fatalf("sent = %+v", got)
	}
	if got[0].opts != nil && got[0].opts.MessageThreadId != 0 {
		t.Errorf("plain send has thread %d", got[0].opts.MessageThreadId)
	}
	if got[1].opts == nil || got[1].opts.MessageThreadId != 7 {
		t.Errorf("thread send opts = %+v", got[1].opts)
	}
}

func TestSendButtonsAsInlineKeyboard(t *testing.T) {
	r := newRig(t)
	m := domain.OutMessage{Text: "x", Buttons: []domain.LinkButton{{Text: "A", URL: "https://example.com/a"}, {Text: "B", URL: "https://example.com/b"}}}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, m); err != nil {
		t.Fatal(err)
	}
	kb, ok := r.api.messages()[0].opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if !ok || len(kb.InlineKeyboard) != 2 || kb.InlineKeyboard[0][0].Url != "https://example.com/a" || kb.InlineKeyboard[1][0].Text != "B" {
		t.Fatalf("markup = %#v", r.api.messages()[0].opts.ReplyMarkup)
	}
}

func TestSendCallbackButton(t *testing.T) {
	r := newRig(t)
	m := domain.OutMessage{Text: "x", Buttons: []domain.LinkButton{{Text: "Lift", Data: "pen:lift:5"}}}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, m); err != nil {
		t.Fatal(err)
	}
	kb := r.api.messages()[0].opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if b := kb.InlineKeyboard[0][0]; b.CallbackData != "pen:lift:5" || b.Url != "" {
		t.Fatalf("button = %+v", b)
	}
}

func TestSendBadChatID(t *testing.T) {
	r := newRig(t)
	_, err := r.bot.Send(ctx, domain.Destination{ChatID: "abc"}, domain.OutMessage{Text: "x"})
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Fatalf("err = %v", err)
	}
}

func tgErr(code int, desc string, params *gotgbot.ResponseParameters) error {
	return &gotgbot.TelegramError{Method: "sendMessage", Code: code, Description: desc, ResponseParams: params}
}

func TestClassifyTelegramErrors(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		kind  domain.SendErrorKind
		after time.Duration
		newID string
	}{
		{"flood", tgErr(429, "Too Many Requests: retry after 5", &gotgbot.ResponseParameters{RetryAfter: 5}), domain.SendRetry, 5 * time.Second, ""},
		{"server", tgErr(500, "Internal Server Error", nil), domain.SendRetry, 0, ""},
		{"network", errors.New("dial tcp: connection refused"), domain.SendRetry, 0, ""},
		{"kicked", tgErr(403, "Forbidden: bot was kicked from the supergroup chat", nil), domain.SendChatGone, 0, ""},
		{"migrated", tgErr(400, "Bad Request: group chat was upgraded to a supergroup chat", &gotgbot.ResponseParameters{MigrateToChatId: -100123}), domain.SendChatMoved, 0, "-100123"},
		{"thread", tgErr(400, "Bad Request: message thread not found", nil), domain.SendThreadGone, 0, ""},
		{"no chat", tgErr(400, "Bad Request: chat not found", nil), domain.SendChatGone, 0, ""},
		{"other", tgErr(400, "Bad Request: not enough rights to send text messages to the chat", nil), domain.SendPermanent, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			r.api.sendErr = c.err
			_, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1"}, domain.OutMessage{Text: "x"})
			var se *domain.SendError
			if !errors.As(err, &se) {
				t.Fatalf("err = %v, want *domain.SendError", err)
			}
			if se.Kind != c.kind || se.RetryAfter != c.after || se.NewChatID != c.newID {
				t.Fatalf("got %+v; want kind %s after %v new %q", se, c.kind, c.after, c.newID)
			}
			if !errors.Is(err, c.err) {
				t.Error("SendError must wrap the original error")
			}
		})
	}
}

func TestLeaveChat(t *testing.T) {
	r := newRig(t)
	if err := r.bot.LeaveChat(ctx, "-1001000000001"); err != nil {
		t.Fatal(err)
	}
	if len(r.api.left) != 1 || r.api.left[0] != -1001000000001 {
		t.Fatalf("left = %v", r.api.left)
	}
}

func TestLeaveChatAlreadyGoneIsNil(t *testing.T) {
	for _, e := range []error{tgErr(403, "Forbidden: bot is not a member of the supergroup chat", nil), tgErr(400, "Bad Request: chat not found", nil)} {
		r := newRig(t)
		r.api.leaveErr = e
		if err := r.bot.LeaveChat(ctx, "-1"); err != nil {
			t.Errorf("LeaveChat with %v = %v, want nil", e, err)
		}
	}
	r := newRig(t)
	r.api.leaveErr = tgErr(500, "Internal Server Error", nil)
	if err := r.bot.LeaveChat(ctx, "-1"); err == nil {
		t.Error("LeaveChat must report a server error")
	}
}

func TestSendPhotoWithCaptionAndButton(t *testing.T) {
	r := newRig(t)
	m := domain.OutMessage{Text: "caption <b>plain</b>", Buttons: []domain.LinkButton{{Text: "Open", URL: "https://example.com/my/feed/1"}},
		ImageAssetID: 3, Image: &domain.OutImage{Data: []byte{1, 2}, ContentType: "image/png"}}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001", ThreadID: "7"}, m); err != nil {
		t.Fatal(err)
	}
	if len(r.api.messages()) != 0 {
		t.Fatalf("sendMessage used: %+v", r.api.messages())
	}
	r.api.mu.Lock()
	defer r.api.mu.Unlock()
	if len(r.api.photos) != 1 {
		t.Fatalf("photos = %+v", r.api.photos)
	}
	p := r.api.photos[0]
	if p.opts.RequestOpts == nil || p.opts.RequestOpts.Timeout != PhotoTimeout {
		t.Errorf("photo request opts = %+v", p.opts.RequestOpts)
	}
	if p.chatID != -1001000000001 || p.name != "photo.png" || string(p.data) != "\x01\x02" || p.opts.Caption != m.Text ||
		p.opts.ParseMode != "" || p.opts.MessageThreadId != 7 {
		t.Errorf("photo = %+v", p)
	}
	kb, ok := p.opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if !ok || kb.InlineKeyboard[0][0].Url != "https://example.com/my/feed/1" {
		t.Errorf("markup = %#v", p.opts.ReplyMarkup)
	}
}

func TestSendTextHasTimeout(t *testing.T) {
	r := newRig(t)
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, domain.OutMessage{Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if o := r.api.messages()[0].opts; o.RequestOpts == nil || o.RequestOpts.Timeout != SendTimeout {
		t.Errorf("request opts = %+v", o.RequestOpts)
	}
}

// TestSlowPhotoUploadIsNotResentSoon sends a photo through the real Bot API
// client to a Telegram stand-in that answers after the timeout, as a slow
// uplink would: the outbox must wait long before trying again, because
// Telegram may have posted the photo already.
func TestSlowPhotoUploadIsNotResentSoon(t *testing.T) {
	var photos atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			_, _ = io.WriteString(w, `{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"Bot","username":"test_bot"}}`)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		photos.Add(1)
		select { // posted, but the answer comes too late
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1,"date":0,"chat":{"id":-1,"type":"group"}}}`)
	}))
	defer srv.Close()
	api, err := gotgbot.NewBot("1:test", &gotgbot.BotOpts{BotClient: &gotgbot.BaseBotClient{Client: http.Client{},
		DefaultRequestOpts: &gotgbot.RequestOpts{APIURL: srv.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t)
	bot, err := New(api, r.act, r.chats, r.sink, r.tr, "https://example.com", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	bot.photoTimeout = 100 * time.Millisecond
	_, err = bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "caption",
		Image: &domain.OutImage{Data: bytes.Repeat([]byte{1}, 64<<10), ContentType: "image/jpeg"}})
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendRetry || se.RetryAfter != AmbiguousRetry || !strings.Contains(err.Error(), "may have posted") {
		t.Fatalf("err = %v", err)
	}
	if photos.Load() != 1 {
		t.Errorf("uploads = %d", photos.Load())
	}
}

func TestSendFile(t *testing.T) {
	r := newRig(t)
	f := domain.OutFile{Name: "homelander-20261128T030000Z.db.age", Caption: "backup", Data: strings.NewReader("ciphertext")}
	if err := r.bot.SendFile(ctx, domain.Destination{ChatID: "-1001000000001", ThreadID: "7"}, f); err != nil {
		t.Fatal(err)
	}
	r.api.mu.Lock()
	docs := r.api.documents
	r.api.mu.Unlock()
	if len(docs) != 1 {
		t.Fatalf("documents = %+v", docs)
	}
	d := docs[0]
	if d.chatID != -1001000000001 || d.name != f.Name || string(d.data) != "ciphertext" || d.opts.Caption != "backup" ||
		d.opts.MessageThreadId != 7 || d.opts.RequestOpts.Timeout != FileTimeout {
		t.Errorf("document = %+v", d)
	}
	var se *domain.SendError
	if err := r.bot.SendFile(ctx, domain.Destination{ChatID: "x"}, f); !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Errorf("bad chat id: %v", err)
	}
}

func TestSendPins(t *testing.T) {
	r := newRig(t)
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001", ThreadID: "7"}, domain.OutMessage{Text: "rules", Pin: true}); err != nil {
		t.Fatal(err)
	}
	pins := r.api.pinned()
	if len(pins) != 1 || pins[0].chatID != -1001000000001 || pins[0].messageID != 1 || pins[0].opts == nil || !pins[0].opts.DisableNotification {
		t.Fatalf("pins = %+v", pins)
	}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "no pin"}); err != nil {
		t.Fatal(err)
	}
	if len(r.api.pinned()) != 1 {
		t.Fatal("pinned without Pin")
	}
}

func TestSendPinFailsIsWarning(t *testing.T) {
	r := newRig(t)
	r.api.pinErr = errors.New("Bad Request: not enough rights to manage pinned messages in the chat")
	_, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "rules", Pin: true})
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendSentWarning || !strings.Contains(err.Error(), "pin:") {
		t.Fatalf("err = %v", err)
	}
	if len(r.api.messages()) != 1 {
		t.Fatal("message not sent")
	}
}

func TestSendReturnsMessageID(t *testing.T) {
	r := newRig(t)
	got, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "a"})
	if err != nil || got.ID != "1" {
		t.Fatalf("text: %+v, %v; want id 1", got, err)
	}
	m := domain.OutMessage{Text: "cap", Image: &domain.OutImage{Data: []byte("png"), ContentType: "image/png"}}
	got, err = r.bot.Send(ctx, domain.Destination{ChatID: "1000001"}, m)
	if err != nil || got.ID == "" {
		t.Fatalf("photo: %+v, %v; want an id", got, err)
	}
}

func TestPinRefusedIsWarningNotMaybePinned(t *testing.T) {
	r := newRig(t)
	r.api.pinErr = tgErr(400, "Bad Request: not enough rights to manage pinned messages in the chat", nil)
	got, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "x", Pin: true})
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendSentWarning || se.MaybePinned || got.ID != "1" {
		t.Fatalf("got %+v, err = %#v", got, err)
	}
}

func TestPinTimeoutIsMaybePinned(t *testing.T) {
	r := newRig(t)
	r.api.pinErr = context.DeadlineExceeded
	got, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "x", Pin: true})
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendSentWarning || !se.MaybePinned || got.ID != "1" {
		t.Fatalf("got %+v, err = %#v", got, err)
	}
}

func TestUnpinCallsTelegram(t *testing.T) {
	r := newRig(t)
	if err := r.bot.Unpin(ctx, domain.Destination{ChatID: "-100", ThreadID: "7"}, "77"); err != nil {
		t.Fatal(err)
	}
	u := r.api.unpinned()
	if len(u) != 1 || u[0].chatID != -100 || u[0].messageID != 77 {
		t.Fatalf("unpins = %+v", u)
	}
}

func TestUnpinAlreadyGoneIsNil(t *testing.T) {
	for _, desc := range []string{"Bad Request: message to unpin not found", "Bad Request: message not found",
		"Bad Request: MESSAGE_ID_INVALID", "Bad Request: message is not modified"} {
		r := newRig(t)
		r.api.unpinErr = tgErr(400, desc, nil)
		if err := r.bot.Unpin(ctx, domain.Destination{ChatID: "-100"}, "77"); err != nil {
			t.Fatalf("%s: %v", desc, err)
		}
	}
}

func TestUnpinNoRightsIsPermanent(t *testing.T) {
	r := newRig(t)
	r.api.unpinErr = tgErr(400, "Bad Request: not enough rights to manage pinned messages in the chat", nil)
	err := r.bot.Unpin(ctx, domain.Destination{ChatID: "-100"}, "77")
	var se *domain.SendError
	if !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Fatalf("err = %v", err)
	}
	r.api.unpinErr = tgErr(403, "Forbidden: bot was kicked from the supergroup chat", nil)
	if err := r.bot.Unpin(ctx, domain.Destination{ChatID: "-100"}, "77"); !errors.As(err, &se) || se.Kind != domain.SendChatGone {
		t.Fatalf("kicked: %v", err)
	}
}

func TestDeleteSentCallsTelegram(t *testing.T) {
	r := newRig(t)
	if err := r.bot.DeleteSent(ctx, domain.Destination{ChatID: "-100"}, "77"); err != nil {
		t.Fatal(err)
	}
	if d := r.api.mod.deletes; len(d) != 1 || len(d[0]) != 1 || d[0][0] != 77 {
		t.Fatalf("deletes = %v", d)
	}
	r.api.mod.modErr = tgErr(400, "Bad Request: message can't be deleted for everyone", nil)
	var se *domain.SendError
	if err := r.bot.DeleteSent(ctx, domain.Destination{ChatID: "-100"}, "78"); !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Fatalf("err = %v", err)
	}
	if err := r.bot.DeleteSent(ctx, domain.Destination{ChatID: "-100"}, "x"); !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Fatalf("bad id: %v", err)
	}
}

func TestSendSilent(t *testing.T) {
	r := newRig(t)
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "night", Silent: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.bot.Send(ctx, domain.Destination{ChatID: "-1001000000001"}, domain.OutMessage{Text: "day"}); err != nil {
		t.Fatal(err)
	}
	got := r.api.messages()
	if len(got) != 2 || got[0].opts == nil || !got[0].opts.DisableNotification {
		t.Fatalf("silent send = %+v", got)
	}
	if got[1].opts != nil && got[1].opts.DisableNotification {
		t.Errorf("a plain send is silent")
	}
}
