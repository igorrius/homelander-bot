package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

type sent struct {
	chatID int64
	text   string
	opts   *gotgbot.SendMessageOpts
}

type photo struct {
	chatID int64
	name   string
	data   []byte
	opts   *gotgbot.SendPhotoOpts
}

type document struct {
	chatID int64
	name   string
	data   []byte
	opts   *gotgbot.SendDocumentOpts
}

type fakeAPI struct {
	mu             sync.Mutex
	sent           []sent
	photos         []photo
	documents      []document
	updates        [][]gotgbot.Update
	offsets        []int64
	webhook        string
	secret         string
	deleted        int
	getCalls       chan struct{}
	commands       map[string][]gotgbot.BotCommand // "scope/lang" → commands
	deleted2       []string                        // "scope/lang" of deleted command lists
	sendErr        error
	left           []int64
	leaveErr       error
	members        map[int64]gotgbot.ChatMember // bot's membership per chat for GetChatMember
	memberN        int
	allowed        []string // AllowedUpdates of the last GetUpdates
	webhookAllowed []string
	mod            modCalls
	admit          admitCalls
	pins           []pin
	pinErr         error
	unpins         []pin
	unpinErr       error
	mediaEdits     []mediaEdit
	tags           []tagCall
	tagErr         error
	menuErr        error // fails SetMyCommands and DeleteMyCommands
}

type tagCall struct {
	chatID, userID int64
	tag            string
}

func (f *fakeAPI) SetChatMemberTag(chatID, userID int64, opts *gotgbot.SetChatMemberTagOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tagErr != nil {
		return false, f.tagErr
	}
	f.tags = append(f.tags, tagCall{chatID, userID, opts.Tag})
	return true, nil
}

type pin struct {
	chatID, messageID int64
	opts              *gotgbot.PinChatMessageOpts
}

func (f *fakeAPI) PinChatMessage(chatID, messageID int64, o *gotgbot.PinChatMessageOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pinErr != nil {
		return false, f.pinErr
	}
	f.pins = append(f.pins, pin{chatID, messageID, o})
	return true, nil
}

func (f *fakeAPI) UnpinChatMessage(chatID int64, o *gotgbot.UnpinChatMessageOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unpinErr != nil {
		return false, f.unpinErr
	}
	var id int64
	if o != nil && o.MessageId != nil {
		id = *o.MessageId
	}
	f.unpins = append(f.unpins, pin{chatID: chatID, messageID: id})
	return true, nil
}

func (f *fakeAPI) unpinned() []pin {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pin(nil), f.unpins...)
}

func (f *fakeAPI) pinned() []pin {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pin(nil), f.pins...)
}

func (f *fakeAPI) LeaveChat(chatID int64, _ *gotgbot.LeaveChatOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.left = append(f.left, chatID)
	return f.leaveErr == nil, f.leaveErr
}

func (f *fakeAPI) GetChatMember(chatID, userID int64, _ *gotgbot.GetChatMemberOpts) (gotgbot.ChatMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.memberN++
	if m, ok := f.mod.userMembers[[2]int64{chatID, userID}]; ok {
		return m, nil
	}
	if m, ok := f.members[chatID]; ok {
		return m, nil
	}
	return nil, errors.New("no member")
}

func scopeName(s gotgbot.BotCommandScope) string {
	switch s := s.(type) {
	case gotgbot.BotCommandScopeAllPrivateChats:
		return "private"
	case gotgbot.BotCommandScopeAllGroupChats:
		return "groups"
	case nil, gotgbot.BotCommandScopeDefault:
		return "default"
	case gotgbot.BotCommandScopeChat:
		return "chat:" + strconv.FormatInt(s.ChatId, 10)
	}
	return "other"
}

func (f *fakeAPI) SetMyCommands(c []gotgbot.BotCommand, o *gotgbot.SetMyCommandsOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.commands == nil {
		f.commands = map[string][]gotgbot.BotCommand{}
	}
	if f.menuErr != nil {
		return false, f.menuErr
	}
	f.commands[scopeName(o.Scope)+"/"+o.LanguageCode] = c
	return true, nil
}

func (f *fakeAPI) DeleteMyCommands(o *gotgbot.DeleteMyCommandsOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.menuErr != nil {
		return false, f.menuErr
	}
	f.deleted2 = append(f.deleted2, scopeName(o.Scope)+"/"+o.LanguageCode)
	return true, nil
}

func (f *fakeAPI) GetMe(*gotgbot.GetMeOpts) (*gotgbot.User, error) {
	return &gotgbot.User{Id: 1, Username: "test_bot", IsBot: true}, nil
}

func (f *fakeAPI) GetUpdates(o *gotgbot.GetUpdatesOpts) ([]gotgbot.Update, error) {
	f.mu.Lock()
	f.offsets = append(f.offsets, o.Offset)
	f.allowed = o.AllowedUpdates
	var batch []gotgbot.Update
	if len(f.updates) > 0 {
		batch, f.updates = f.updates[0], f.updates[1:]
	}
	f.mu.Unlock()
	if f.getCalls != nil {
		f.getCalls <- struct{}{}
	}
	if batch == nil {
		time.Sleep(5 * time.Millisecond)
	}
	return batch, nil
}

func (f *fakeAPI) SendMessage(chatID int64, text string, o *gotgbot.SendMessageOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return nil, f.sendErr
	}
	f.sent = append(f.sent, sent{chatID, text, o})
	return &gotgbot.Message{MessageId: int64(len(f.sent))}, nil
}

func (f *fakeAPI) SendPhoto(chatID int64, p gotgbot.InputFileOrString, o *gotgbot.SendPhotoOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return nil, f.sendErr
	}
	ph := photo{chatID: chatID, opts: o}
	if nf, ok := p.(*gotgbot.FileReader); ok {
		ph.name = nf.Name
		ph.data, _ = io.ReadAll(nf.Data)
	}
	f.photos = append(f.photos, ph)
	return &gotgbot.Message{}, nil
}

func (f *fakeAPI) SendDocument(chatID int64, p gotgbot.InputFileOrString, o *gotgbot.SendDocumentOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return nil, f.sendErr
	}
	d := document{chatID: chatID, opts: o}
	if nf, ok := p.(*gotgbot.FileReader); ok {
		d.name = nf.Name
		d.data, _ = io.ReadAll(nf.Data)
	}
	f.documents = append(f.documents, d)
	return &gotgbot.Message{}, nil
}

func (f *fakeAPI) SetWebhook(url string, o *gotgbot.SetWebhookOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.webhook, f.secret, f.webhookAllowed = url, o.SecretToken, o.AllowedUpdates
	return true, nil
}

func (f *fakeAPI) DeleteWebhook(*gotgbot.DeleteWebhookOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted++
	return true, nil
}

func (f *fakeAPI) messages() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sent(nil), f.sent...)
}

type activation struct{ typ, external, chat, username, phone string }

type fakeActivator struct {
	mu     sync.Mutex
	calls  []activation
	result domain.ActivationResult
	user   domain.User
	url    string
	err    error

	cabinetCalls []string
	cabinetURL   string
	cabinetErr   error
}

func (f *fakeActivator) ActivateChannel(_ context.Context, typ, ext, chat, username, _, phone string) (domain.Activation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, activation{typ, ext, chat, username, phone})
	return domain.Activation{Result: f.result, User: f.user, RegistrationURL: f.url}, f.err
}

func (f *fakeActivator) CabinetLink(_ context.Context, typ, ext string) (domain.User, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cabinetCalls = append(f.cabinetCalls, typ+":"+ext)
	return f.user, f.cabinetURL, f.cabinetErr
}

type fakeSink struct {
	mu   sync.Mutex
	msgs []GroupMessage
}

func (f *fakeSink) OnGroupMessage(_ context.Context, m GroupMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
}

var ctx = context.Background()

type rig struct {
	api   *fakeAPI
	act   *fakeActivator
	chats *fakeChats
	sink  *fakeSink
	bot   *Bot
	tr    *i18n.Bundle
}

func newRig(t *testing.T) *rig {
	t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{api: &fakeAPI{}, act: &fakeActivator{}, chats: &fakeChats{}, sink: &fakeSink{}, tr: tr}
	r.bot, err = New(r.api, r.act, r.chats, r.sink, tr, "https://example.com", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func private(from int64, lang string) (gotgbot.Chat, *gotgbot.User) {
	return gotgbot.Chat{Id: from, Type: "private"}, &gotgbot.User{Id: from, FirstName: "Test", Username: "tester", LanguageCode: lang}
}

func textUpdate(id, from int64, lang, text string) gotgbot.Update {
	chat, user := private(from, lang)
	return gotgbot.Update{UpdateId: id, Message: &gotgbot.Message{MessageId: id, Chat: chat, From: user, Text: text, Date: 1764244800}}
}

func contactUpdate(from, contactUser int64, phone string) gotgbot.Update {
	chat, user := private(from, "uk")
	return gotgbot.Update{UpdateId: 2, Message: &gotgbot.Message{MessageId: 2, Chat: chat, From: user,
		Contact: &gotgbot.Contact{PhoneNumber: phone, UserId: contactUser, FirstName: "Test"}}}
}

func TestStartAsksForContact(t *testing.T) {
	r := newRig(t)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "/start"))
	msgs := r.api.messages()
	if len(msgs) != 1 || msgs[0].chatID != 42 || msgs[0].text != r.tr.T("uk", "bot.start.prompt", nil, nil) {
		t.Fatalf("messages = %+v", msgs)
	}
	kb, ok := msgs[0].opts.ReplyMarkup.(gotgbot.ReplyKeyboardMarkup)
	if !ok || len(kb.Keyboard) != 1 || !kb.Keyboard[0][0].RequestContact || kb.Keyboard[0][0].Text != r.tr.T("uk", "bot.start.button", nil, nil) || !kb.OneTimeKeyboard {
		t.Errorf("keyboard = %#v", msgs[0].opts.ReplyMarkup)
	}
	r.bot.HandleUpdate(ctx, textUpdate(2, 43, "en", "/start payload"))
	if got := r.api.messages()[1].text; got != r.tr.T("en", "bot.start.prompt", nil, nil) {
		t.Errorf("English prompt = %q", got)
	}
}

func TestContactFromSomeoneElseIsRefused(t *testing.T) {
	r := newRig(t)
	r.bot.HandleUpdate(ctx, contactUpdate(42, 99, "+380500000001"))
	r.bot.HandleUpdate(ctx, contactUpdate(42, 0, "+380500000001"))
	if len(r.act.calls) != 0 {
		t.Fatalf("activator called: %+v", r.act.calls)
	}
	for _, m := range r.api.messages() {
		if m.text != r.tr.T("uk", "bot.contact.notOwn", nil, nil) {
			t.Errorf("reply = %q", m.text)
		}
	}
}

// A just-activated person gets a one-time login link, so the first visit to
// the cabinet needs no code.
func TestOwnContactActivatesWithLoginLink(t *testing.T) {
	r := newRig(t)
	r.act.result = domain.Activated
	r.act.user = domain.User{FirstName: "Olena", Locale: "en"}
	r.act.cabinetURL = "https://example.com/login/link?t=abc"
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "380500000001"))
	if len(r.act.calls) != 1 || r.act.calls[0] != (activation{"telegram", "42", "42", "tester", "380500000001"}) {
		t.Fatalf("calls = %+v", r.act.calls)
	}
	if len(r.act.cabinetCalls) != 1 || r.act.cabinetCalls[0] != "telegram:42" {
		t.Errorf("cabinet calls = %+v", r.act.cabinetCalls)
	}
	msgs := r.api.messages()
	if len(msgs) != 1 {
		t.Fatalf("messages = %+v", msgs)
	}
	if want := r.tr.T("en", "bot.activatedLink", map[string]any{"Name": "Olena"}, nil); msgs[0].text != want {
		t.Errorf("reply = %q, want %q", msgs[0].text, want)
	}
	kb, ok := msgs[0].opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if !ok || kb.InlineKeyboard[0][0].Url != r.act.cabinetURL || kb.InlineKeyboard[0][0].Text != r.tr.T("en", "bot.cabinet.button", nil, nil) {
		t.Errorf("markup = %#v", msgs[0].opts.ReplyMarkup)
	}
}

// When no login link can be made, the greeting carries the house page.
func TestOwnContactActivates(t *testing.T) {
	r := newRig(t)
	r.act.result = domain.Activated
	r.act.user = domain.User{FirstName: "Олена", Locale: "uk"}
	r.act.cabinetErr = domain.ErrRateLimited
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "380500000001"))
	if len(r.act.calls) != 1 || r.act.calls[0] != (activation{"telegram", "42", "42", "tester", "380500000001"}) {
		t.Fatalf("calls = %+v", r.act.calls)
	}
	msg := r.api.messages()[0]
	want := r.tr.T("uk", "bot.activated", map[string]any{"Name": "Олена", "URL": "https://example.com"}, nil)
	if msg.text != want {
		t.Errorf("reply = %q, want %q", msg.text, want)
	}
	if _, ok := msg.opts.ReplyMarkup.(gotgbot.ReplyKeyboardRemove); !ok {
		t.Errorf("keyboard not removed: %#v", msg.opts.ReplyMarkup)
	}
}

func TestRepliesPerResult(t *testing.T) {
	cases := []struct {
		result domain.ActivationResult
		err    error
		key    string
		data   map[string]any
	}{
		{domain.BootstrapAdmin, nil, "bot.bootstrap", map[string]any{"URL": "https://example.com/admin"}},
		{domain.AlreadyConnected, nil, "bot.alreadyConnected", nil},
		{domain.PendingApproval, nil, "bot.pending", nil},
		{domain.PendingLinked, nil, "bot.pendingLinked", nil},
		{domain.NotRegistered, nil, "bot.notRegistered", nil},
		{"", domain.ErrRateLimited, "bot.rateLimited", nil},
		{"", errors.New("db down"), "common.error.internal", nil},
	}
	for _, c := range cases {
		r := newRig(t)
		r.act.result, r.act.err = c.result, c.err
		r.act.user = domain.User{Locale: "en"}
		r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "+380500000001"))
		lang := "uk"
		if c.err == nil && c.result != domain.NotRegistered {
			lang = "en" // the linked user's language
		}
		if got := r.api.messages()[0].text; got != r.tr.T(lang, c.key, c.data, nil) {
			t.Errorf("%s/%v: reply %q, want key %s in %s", c.result, c.err, got, c.key, lang)
		}
	}
}

func TestGroupMessageGoesToSinkWithoutReply(t *testing.T) {
	r := newRig(t)
	r.chats.accepted = map[string]bool{"-100123": true, "-5": true}
	u := gotgbot.Update{UpdateId: 5, Message: &gotgbot.Message{
		MessageId: 77, MessageThreadId: 12, IsTopicMessage: true, Date: 1764244800, Text: "Світла немає?",
		Chat: gotgbot.Chat{Id: -100123, Type: "supergroup", Title: "Будинок", IsForum: true},
		From: &gotgbot.User{Id: 42, FirstName: "Іван", LastName: "П", Username: "ivan", LanguageCode: "uk"},
	}}
	r.bot.HandleUpdate(ctx, u)
	r.bot.HandleUpdate(ctx, gotgbot.Update{UpdateId: 6, Message: &gotgbot.Message{Text: "/start", Chat: gotgbot.Chat{Id: -5, Type: "group"}, From: &gotgbot.User{Id: 1}}})
	if len(r.api.messages()) != 0 {
		t.Fatalf("bot replied in a group: %+v", r.api.messages())
	}
	if len(r.sink.msgs) != 2 {
		t.Fatalf("sink got %d messages", len(r.sink.msgs))
	}
	got := r.sink.msgs[0]
	want := GroupMessage{ChatID: "-100123", ChatTitle: "Будинок", MessageID: "77", ThreadID: "12", FromExternalID: "42",
		FromUsername: "ivan", FromName: "Іван П", LanguageCode: "uk", Text: "Світла немає?", Kind: "text", At: time.Unix(1764244800, 0).UTC()}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("group message = %+v\nwant %+v", got, want)
	}
}

func TestOtherTextGetsHelp(t *testing.T) {
	r := newRig(t)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "en", "hello"))
	if got := r.api.messages()[0].text; got != r.tr.T("en", "bot.help", nil, nil) {
		t.Errorf("reply = %q", got)
	}
	r.bot.HandleUpdate(ctx, gotgbot.Update{UpdateId: 9}) // not a message
	if len(r.api.messages()) != 1 {
		t.Error("replied to a non-message update")
	}
}

func TestWebhookRejectsWrongSecret(t *testing.T) {
	r := newRig(t)
	h := r.bot.WebhookHandler("s3cret")
	body := `{"update_id":1,"message":{"message_id":1,"date":1,"chat":{"id":42,"type":"private"},"from":{"id":42,"is_bot":false,"first_name":"T"},"contact":{"phone_number":"+380500000001","first_name":"T","user_id":42}}}`
	for _, secret := range []string{"", "wrong"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		if secret != "" {
			req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("secret %q: code %d", secret, rec.Code)
		}
	}
	if len(r.act.calls) != 0 {
		t.Error("update handled with a wrong secret")
	}
}

func TestWebhookHandlesUpdate(t *testing.T) {
	r := newRig(t)
	r.act.result = domain.NotRegistered
	body := `{"update_id":1,"message":{"message_id":1,"date":1,"chat":{"id":42,"type":"private"},"from":{"id":42,"is_bot":false,"first_name":"T"},"contact":{"phone_number":"+380500000001","first_name":"T","user_id":42}}}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "s3cret")
	r.bot.WebhookHandler("s3cret").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(r.act.calls) != 1 {
		t.Errorf("code %d, calls %d", rec.Code, len(r.act.calls))
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("{broken"))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "s3cret")
	r.bot.WebhookHandler("s3cret").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("broken body code %d, want 200 so Telegram does not retry it", rec.Code)
	}
}

func TestWebhookPathStable(t *testing.T) {
	a, b, c := WebhookPath([]byte("secret-one")), WebhookPath([]byte("secret-one")), WebhookPath([]byte("secret-two"))
	if a != b || a == c || !strings.HasPrefix(a, "/telegram/webhook/") || len(a) != len("/telegram/webhook/")+32 {
		t.Errorf("paths %q %q %q", a, b, c)
	}
}

func TestStartWebhook(t *testing.T) {
	r := newRig(t)
	if err := r.bot.StartWebhook(ctx, "https://example.com/telegram/webhook/x", "s3cret"); err != nil {
		t.Fatal(err)
	}
	if r.api.webhook != "https://example.com/telegram/webhook/x" || r.api.secret != "s3cret" {
		t.Errorf("webhook %q secret %q", r.api.webhook, r.api.secret)
	}
}

func TestPollingAdvancesOffset(t *testing.T) {
	r := newRig(t)
	r.act.result = domain.NotRegistered
	r.api.updates = [][]gotgbot.Update{{textUpdate(10, 42, "uk", "hi"), textUpdate(11, 42, "uk", "hi")}}
	r.api.getCalls = make(chan struct{}, 10)
	pctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- r.bot.RunPolling(pctx) }()
	<-r.api.getCalls
	<-r.api.getCalls
	cancel()
	go func() {
		for range r.api.getCalls {
		}
	}()
	if err := <-done; err != nil {
		t.Fatalf("RunPolling = %v", err)
	}
	r.api.mu.Lock()
	defer r.api.mu.Unlock()
	if r.api.deleted != 1 || len(r.api.offsets) < 2 || r.api.offsets[0] != 0 || r.api.offsets[1] != 12 {
		t.Errorf("deleted %d, offsets %v", r.api.deleted, r.api.offsets)
	}
	if len(r.api.sent) != 2 {
		t.Errorf("replies = %d", len(r.api.sent))
	}
}

func TestBotURL(t *testing.T) {
	r := newRig(t)
	if r.bot.BotURL() != "https://t.me/test_bot" || r.bot.Type() != "telegram" {
		t.Errorf("BotURL %q", r.bot.BotURL())
	}
}

func TestSetCommands(t *testing.T) {
	r := newRig(t)
	if err := r.bot.SetCommands(ctx); err != nil {
		t.Fatal(err)
	}
	for key, lang := range map[string]string{"private/": "uk", "private/uk": "uk", "private/en": "en"} {
		cmds := r.api.commands[key]
		if len(cmds) != 1 || cmds[0].Command != "start" || cmds[0].Description != r.tr.T(lang, "bot.commands.start", nil, nil) {
			t.Errorf("%s = %+v", key, cmds)
		}
	}
	// Menus left by earlier software in the default scope (used in groups) are removed.
	for _, want := range []string{"default/", "default/uk", "default/en", "default/ru"} {
		found := false
		for _, d := range r.api.deleted2 {
			found = found || d == want
		}
		if !found {
			t.Errorf("%s not deleted (deleted %v)", want, r.api.deleted2)
		}
	}
}

// TestDefaultMenuIsStartOnly (roles spec §7): a stranger's menu is /start, whatever the commands and the rules page;
// people get theirs per chat.
func TestDefaultMenuIsStartOnly(t *testing.T) {
	r, _, _ := rulesRig(t)
	r.bot.HandleCommand("polls", &fakeCommand{inMenu: func(domain.User) bool { return true }})
	if err := r.bot.SetCommands(ctx); err != nil {
		t.Fatal(err)
	}
	n := 0
	for key, cmds := range r.api.commands {
		if !strings.HasPrefix(key, "private/") {
			continue
		}
		n++
		if len(cmds) != 1 || cmds[0].Command != "start" {
			t.Errorf("%s = %+v", key, cmds)
		}
	}
	if n != 1+len(r.tr.Enabled()) {
		t.Errorf("%d private menus set: %v", n, r.api.commands)
	}
	if g := r.api.commands["groups/"]; len(g) != 1 || g[0].Command != "rules" {
		t.Errorf("group menu = %+v", g)
	}
}

// TestChatMenuForPerson: a person's own menu, in their language, from the same checks as the commands.
func TestChatMenuForPerson(t *testing.T) {
	r := newRig(t)
	r.bot.HandleCommand("polls", &fakeCommand{inMenu: domain.User.Resident})
	r.bot.HandleCommand("metrics", &fakeCommand{inMenu: func(u domain.User) bool { return u.Can(domain.PermAuditView) }})
	names := func(cmds []gotgbot.BotCommand) string {
		var out []string
		for _, c := range cmds {
			out = append(out, c.Command)
		}
		return strings.Join(out, ",")
	}
	resident := domain.User{ID: 7, Status: domain.StatusActive, HasResidency: true, Locale: "en"}
	if err := r.bot.SetChatMenu(ctx, "42", resident); err != nil {
		t.Fatal(err)
	}
	cmds := r.api.commands["chat:42/"]
	if names(cmds) != "start,cabinet,polls" || cmds[2].Description != r.tr.T("en", "bot.commands.polls", nil, nil) ||
		cmds[0].Description != r.tr.T("en", "bot.commands.start", nil, nil) {
		t.Fatalf("resident's menu = %+v (all %v)", cmds, r.api.commands)
	}
	auditor := resident
	auditor.Roles, auditor.Perms = []domain.RoleRef{{Key: "a"}}, domain.EffectivePerms([]domain.Permission{domain.PermAuditView})
	if err := r.bot.SetChatMenu(ctx, "43", auditor); err != nil {
		t.Fatal(err)
	}
	if got := names(r.api.commands["chat:43/"]); got != "start,cabinet,polls,metrics" {
		t.Errorf("auditor's menu = %s", got)
	}
	if err := r.bot.DeleteChatMenu(ctx, "42"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.api.deleted2, "chat:42/") {
		t.Errorf("deleted %v", r.api.deleted2)
	}
	if err := r.bot.SetChatMenu(ctx, "x", resident); err == nil {
		t.Error("a bad chat id taken")
	} else if se := (*domain.SendError)(nil); !errors.As(err, &se) || se.Kind != domain.SendPermanent {
		t.Errorf("bad chat id: %v", err)
	}
}

func TestSetCommandsOnlyEnabledLanguages(t *testing.T) {
	r := newRig(t)
	r.tr.SetEnabled([]string{"en"}, "en")
	if err := r.bot.SetCommands(ctx); err != nil {
		t.Fatal(err)
	}
	if cmds := r.api.commands["private/"]; len(cmds) == 0 || cmds[0].Description != r.tr.T("en", "bot.commands.start", nil, nil) {
		t.Errorf("default menu = %+v", cmds)
	}
	if _, ok := r.api.commands["private/uk"]; ok {
		t.Error("menu set for a language turned off")
	}
	if !slices.Contains(r.api.deleted2, "private/uk") {
		t.Errorf("menu of the language turned off not removed (deleted %v)", r.api.deleted2)
	}
}

func TestContactUnknownGetsApplyButton(t *testing.T) {
	r := newRig(t)
	r.act.result, r.act.url = domain.ApplyLink, "https://example.com/register#t=abc"
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "+380500000001"))
	msg := r.api.messages()[0]
	if msg.text != r.tr.T("uk", "bot.apply.offer", nil, nil) {
		t.Fatalf("reply = %q", msg.text)
	}
	kb, ok := msg.opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	// A Mini App: the form opens inside Telegram, without the token in its URL.
	if !ok || len(kb.InlineKeyboard) != 1 || kb.InlineKeyboard[0][0].WebApp == nil ||
		kb.InlineKeyboard[0][0].WebApp.Url != "https://example.com/register" || kb.InlineKeyboard[0][0].Url != "" ||
		kb.InlineKeyboard[0][0].Text != r.tr.T("uk", "bot.apply.button", nil, nil) {
		t.Fatalf("markup = %#v", msg.opts.ReplyMarkup)
	}
}

func TestApplyLinkAsTextForHTTP(t *testing.T) {
	r := newRig(t)
	r.act.result, r.act.url = domain.ApplyLink, "http://localhost:8080/register#t=abc"
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "+380500000001"))
	msg := r.api.messages()[0]
	if msg.text != r.tr.T("uk", "bot.apply.offer", nil, nil)+"\nhttp://localhost:8080/register#t=abc" {
		t.Fatalf("reply = %q", msg.text)
	}
	if _, ok := msg.opts.ReplyMarkup.(gotgbot.ReplyKeyboardRemove); !ok {
		t.Fatalf("markup = %#v", msg.opts.ReplyMarkup)
	}
}

func TestContactPendingLinkedReply(t *testing.T) {
	r := newRig(t)
	r.act.result, r.act.user = domain.PendingLinked, domain.User{Locale: "en"}
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "+380500000001"))
	if got := r.api.messages()[0].text; got != r.tr.T("en", "bot.pendingLinked", nil, nil) {
		t.Fatalf("reply = %q", got)
	}
}

func TestGroupMessageReplyAndAnonymous(t *testing.T) {
	chat := gotgbot.Chat{Id: -100123, Type: "supergroup", Title: "Будинок", IsForum: true}
	reply := &gotgbot.Message{MessageId: 70, Date: 1764244000, Chat: chat, Caption: "look", Photo: []gotgbot.PhotoSize{{FileId: "x"}},
		From: &gotgbot.User{Id: 43, FirstName: "Петро"}}
	g := groupMessage(&gotgbot.Message{MessageId: 77, Date: 1764244800, Chat: chat, Text: "/mute 1h", ReplyToMessage: reply,
		From: &gotgbot.User{Id: 42, FirstName: "Іван"}})
	if g.Reply == nil || g.Reply.MessageID != "70" || g.Reply.FromExternalID != "43" || g.Reply.Kind != "photo" || g.Reply.Text != "look" {
		t.Errorf("reply = %+v", g.Reply)
	}
	topic := &gotgbot.Message{MessageId: 40, Chat: chat, ForumTopicCreated: &gotgbot.ForumTopicCreated{Name: "Parking"},
		From: &gotgbot.User{Id: 1}}
	if g := groupMessage(&gotgbot.Message{MessageId: 78, Chat: chat, Text: "hi", ReplyToMessage: topic, From: &gotgbot.User{Id: 42}}); g.Reply != nil {
		t.Errorf("a topic's first message is not a reply: %+v", g.Reply)
	}
	anon := groupMessage(&gotgbot.Message{MessageId: 79, Chat: chat, Text: "/mute 1h", SenderChat: &chat,
		From: &gotgbot.User{Id: 1087968824, IsBot: true, FirstName: "Group", Username: "GroupAnonymousBot"}})
	if !anon.AnonymousAdmin {
		t.Errorf("anonymous admin not seen: %+v", anon)
	}
	e := g.Event()
	if e.Messenger != Type || e.Reply == nil || e.Reply.Kind != "photo" || e.ChatID != "-100123" {
		t.Errorf("event = %+v", e)
	}
}

func TestStartSaysTheNoticeUnderThePrompt(t *testing.T) {
	r := newRig(t)
	r.bot.SetStartNotice(func(_ context.Context, lang string) string { return "notice " + lang })
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "en", "/start"))
	want := r.tr.T("en", "bot.start.prompt", nil, nil) + "\n\nnotice en"
	if got := r.api.messages()[0].text; got != want {
		t.Fatalf("start = %q, want %q", got, want)
	}
}

// An open invitation link (the handler did not answer it) asks for the phone as /start does.
func TestStartInvitationAsksContact(t *testing.T) {
	r := newRig(t)
	s := &fakeStart{ok: false}
	r.bot.HandleStart(domain.InvitationStartPrefix, s)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "en", "/start inv_AAAAAAAAAAAAAAAAAAAAAA"))
	if len(s.got) != 1 || s.got[0] != "telegram 42 42 inv_AAAAAAAAAAAAAAAAAAAAAA" {
		t.Fatalf("start got %v", s.got)
	}
	msgs := r.api.messages()
	if len(msgs) != 1 || msgs[0].text != r.tr.T("en", "bot.start.prompt", nil, nil) {
		t.Fatalf("messages = %+v", msgs)
	}
	if kb, ok := msgs[0].opts.ReplyMarkup.(gotgbot.ReplyKeyboardMarkup); !ok || !kb.Keyboard[0][0].RequestContact {
		t.Errorf("keyboard = %#v", msgs[0].opts.ReplyMarkup)
	}
}

// A refused invitation gets the neutral answer, never the registration form.
func TestContactInvitationRefused(t *testing.T) {
	r := newRig(t)
	r.act.result = domain.InvitationRefused
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "+380500000001"))
	msgs := r.api.messages()
	if len(msgs) != 1 || msgs[0].text != r.tr.T("uk", "bot.invitation.invalid", nil, nil) {
		t.Fatalf("messages = %+v", msgs)
	}
	if _, ok := msgs[0].opts.ReplyMarkup.(gotgbot.ReplyKeyboardRemove); !ok {
		t.Errorf("keyboard not removed: %#v", msgs[0].opts.ReplyMarkup)
	}
	if len(r.act.cabinetCalls) != 0 {
		t.Errorf("a refused invitation got a cabinet link: %v", r.act.cabinetCalls)
	}
}

// An active account that accepted an invitation is told so, with a one-time link to the cabinet.
func TestContactInvitationAccepted(t *testing.T) {
	r := newRig(t)
	r.act.result = domain.InvitationAccepted
	r.act.user = domain.User{FirstName: "Olena", Locale: "en"}
	r.act.cabinetURL = "https://example.com/login/link?t=abc"
	r.bot.HandleUpdate(ctx, contactUpdate(42, 42, "+380500000001"))
	msgs := r.api.messages()
	if len(msgs) != 1 || msgs[0].text != r.tr.T("en", "bot.invitation.accepted", map[string]any{"Name": "Olena"}, nil) {
		t.Fatalf("messages = %+v", msgs)
	}
	kb, ok := msgs[0].opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if !ok || kb.InlineKeyboard[0][0].Url != r.act.cabinetURL || kb.InlineKeyboard[0][0].Text != r.tr.T("en", "bot.cabinet.button", nil, nil) {
		t.Errorf("markup = %#v", msgs[0].opts.ReplyMarkup)
	}
}

// TestChatMenuErrors: setting or deleting a menu is idempotent, so a timeout is retried at the worker's own pace
// (no RetryAfter, which would pause every menu); only a real 429 keeps its wait.
func TestChatMenuErrors(t *testing.T) {
	r := newRig(t)
	u := domain.User{ID: 7, Status: domain.StatusActive, HasResidency: true, Locale: "en"}
	calls := map[string]func() error{
		"set":    func() error { return r.bot.SetChatMenu(ctx, "42", u) },
		"delete": func() error { return r.bot.DeleteChatMenu(ctx, "42") },
	}
	for name, call := range calls {
		r.api.menuErr = fmt.Errorf("post: %w", context.DeadlineExceeded)
		var se *domain.SendError
		if err := call(); !errors.As(err, &se) || se.Kind != domain.SendRetry || se.RetryAfter != 0 {
			t.Errorf("%s, timeout: %v", name, err)
		}
		r.api.menuErr = &gotgbot.TelegramError{Method: "setMyCommands", Code: 429, Description: "Too Many Requests",
			ResponseParams: &gotgbot.ResponseParameters{RetryAfter: 7}}
		if err := call(); !errors.As(err, &se) || se.Kind != domain.SendRetry || se.RetryAfter != 7*time.Second {
			t.Errorf("%s, 429: %v", name, err)
		}
		r.api.menuErr = &gotgbot.TelegramError{Method: "setMyCommands", Code: 502, Description: "Bad Gateway"}
		if err := call(); !errors.As(err, &se) || se.Kind != domain.SendRetry || se.RetryAfter != 0 {
			t.Errorf("%s, 502: %v", name, err)
		}
	}
}
