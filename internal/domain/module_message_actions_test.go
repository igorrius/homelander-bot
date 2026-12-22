package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// messageSource opens the question form prefilled with the message, or for /vote posts to the chat it came from.
const messageSource = `
export function on_event(e) {
  if (e.type === "message:question") {
    homelander.kv.set("got", e.data);
    if (e.data.text === "refuse") return {ok: false, text: "Not a question"};
    if (e.data.text === "keep") { homelander.kv.set("kept", e.data.files); return "Kept"; }
    if (e.data.text === "break") throw new Error("broken");
    return {text: "Check it", buttons: [{label: "New question", form: "question",
      values: {title: e.data.text || "?", docs: e.data.files.map((f) => f.id)}}]};
  }
  if (e.type === "message:vote") {
    homelander.kv.set("vote", e.data);
    homelander.msg.send(e.data.place, "Vote: " + e.data.text, {reply_to: e.data.message, files: e.data.files.map((f) => f.id)});
    return "Started";
  }
  if (e.type === "form:question") return "Added";
}`

func messageManifest() domain.ModuleManifest {
	m := filesManifest()
	m.Events = nil
	m.Messages.Send = true
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "work_chats", Type: domain.SettingDestinations, Label: label("Work chats")}}
	m.MessageActions = []domain.ModuleMessageAction{
		{Name: "question", Title: label("Question to the board"), Permission: "vote"},
		{Name: "vote", Title: label("Vote"), Permission: "vote", Accept: []string{"text", "pdf"}, Command: "vote", Chats: "work_chats"},
	}
	return m
}

func TestMessageActionManifest(t *testing.T) {
	t.Parallel()
	m := messageManifest()
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	if !m.Listens("message:vote") || m.Listens("message:nope") {
		t.Error("a module gets the messages of the actions it declares, and only those")
	}
	for _, c := range []struct {
		field, want string
		change      func(a *domain.ModuleMessageAction)
	}{
		{"name", "invalid", func(a *domain.ModuleMessageAction) { a.Name = "Vote" }},
		{"name", "duplicate", func(a *domain.ModuleMessageAction) { a.Name = "question" }},
		{"title", "required", func(a *domain.ModuleMessageAction) { a.Title = nil }},
		{"permission", "required", func(a *domain.ModuleMessageAction) { a.Permission = "" }},
		{"permission", "unknown_permission", func(a *domain.ModuleMessageAction) { a.Permission = "nope" }},
		{"accept", "invalid", func(a *domain.ModuleMessageAction) { a.Accept = []string{"video"} }},
		{"command", "invalid", func(a *domain.ModuleMessageAction) { a.Command = "Vote!" }},
		{"command", "reserved", func(a *domain.ModuleMessageAction) { a.Command = "rules" }},
		{"command", "reserved", func(a *domain.ModuleMessageAction) { a.Command = "mute" }},
		{"chats", "required", func(a *domain.ModuleMessageAction) { a.Chats = "" }},
		{"chats", "unknown_setting", func(a *domain.ModuleMessageAction) { a.Chats = "other" }},
		{"chats", "needs_command", func(a *domain.ModuleMessageAction) { a.Command = "" }},
	} {
		bad := messageManifest()
		c.change(&bad.MessageActions[1])
		if f := validationFields(t, bad.Validate(nil)); f["message_actions.1."+c.field] != c.want {
			t.Errorf("%s = %v, want %s", c.field, f, c.want)
		}
	}
	dup := messageManifest()
	dup.MessageActions[0].Command, dup.MessageActions[0].Chats = "vote", "work_chats"
	if f := validationFields(t, dup.Validate(nil)); f["message_actions.1.command"] != "duplicate" {
		t.Errorf("two actions with one command: %v", f)
	}
}

func TestDestinationsSetting(t *testing.T) {
	t.Parallel()
	s := messageManifest().Settings
	got, err := s.Normalize(raw(`{"work_chats":["chat:2","chat:3:4","chat:2"]}`))
	if err != nil || string(got) != `{"work_chats":["chat:2","chat:3:4"]}` {
		t.Errorf("normalized = %s, %v", got, err)
	}
	for _, bad := range []string{`"chat:2"`, `["chat:x"]`, `[2]`} {
		if _, err := s.Normalize(raw(`{"work_chats":` + bad + `}`)); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

// fetchMessenger is a messenger that also reads the files people send.
type fetchMessenger struct {
	fakeMessenger
	data map[string][]byte
}

func (f *fetchMessenger) FetchFile(_ context.Context, id string, limit int64) ([]byte, error) {
	d, ok := f.data[id]
	if !ok {
		return nil, errors.New("no such file")
	}
	if int64(len(d)) > limit {
		return nil, domain.ErrFileTooBig
	}
	return d, nil
}

func (f *fetchMessenger) sent() []sentTo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentTo(nil), f.sends...)
}

type messageRig struct {
	*env
	t      *testing.T
	rt     *domain.ModuleRuntime
	ms     *fetchMessenger
	bot    *domain.ModuleMessagesBot
	chat   domain.Chat
	topic  domain.Topic
	member domain.User
	other  domain.User // holds the permission too
	res    domain.User // holds nothing
}

func newMessageRig(t *testing.T) *messageRig {
	t.Helper()
	e, rt, ch, tp := messagesEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	rt.I18n, rt.DefaultLocale = tr, func(_ ctxT) string { return "en" }
	rt.Files = &domain.FileService{R: e.r, Now: e.clock.Now, Store: docstore.New(t.TempDir()), Secret: []byte("test-secret")}
	ms := &fetchMessenger{data: map[string][]byte{"pdf": samplePDF, "png": samplePNG, "txt": []byte("plain")}}
	acts := &domain.ModuleActionsBot{RT: rt, Messengers: domain.Messengers{"telegram": ms}, PublicURL: "https://house.example"}
	g := &messageRig{env: e, t: t, rt: rt, ms: ms, chat: ch, topic: tp,
		bot: &domain.ModuleMessagesBot{ModuleActionsBot: acts, BotUsername: "test_bot", Quiet: 20 * time.Millisecond}}
	install(t, rt, messageManifest(), messageSource)
	if _, err := rt.SetShadow(ctx, "board", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.mkRole("members", domain.ModulePermission("board", "vote"))
	person := func(phone, ext string, opts ...func(*domain.User)) domain.User {
		u := e.get(e.mkUser(phone, append(opts, func(u *domain.User) { u.Locale = "en" })...).ID)
		e.link(u, ext)
		return u
	}
	g.member = person("+380500000951", "951", holding("members"))
	g.other = person("+380500000952", "952", holding("members"))
	g.res = person("+380500000953", "953")
	return g
}

func (g *messageRig) chooseChats(dest ...string) {
	g.t.Helper()
	b, _ := json.Marshal(map[string]any{"work_chats": dest})
	if _, err := g.rt.SaveSettings(ctx, "board", b, domain.Actor{}); err != nil {
		g.t.Fatal(err)
	}
}

// waitSends waits until the bot has sent n messages and returns the last.
func (g *messageRig) waitSends(n int) sentTo {
	g.t.Helper()
	for range 500 {
		if s := g.ms.sent(); len(s) >= n {
			return s[n-1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	g.t.Fatalf("the bot sent %d messages, want %d\n%s", len(g.ms.sent()), n, logs(g.t, g.rt, "board"))
	return sentTo{}
}

func (g *messageRig) forward(from string, m domain.IncomingMessage) bool {
	g.t.Helper()
	taken, err := g.bot.OnMessage(ctx, "telegram", from, from, m)
	if err != nil {
		g.t.Fatal(err)
	}
	return taken
}

func (g *messageRig) press(from, data string) domain.ButtonReply {
	g.t.Helper()
	r, err := g.bot.OnButton(ctx, "telegram", from, "1", data)
	if err != nil {
		g.t.Fatal(err)
	}
	return r
}

func (g *messageRig) got(key string) map[string]any {
	g.t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(kv(g.t, g.env, "board", key)), &out); err != nil {
		g.t.Fatal(err)
	}
	return out
}

func TestForwardToModule(t *testing.T) {
	t.Parallel()
	g := newMessageRig(t)
	pdf := domain.IncomingFile{ID: "pdf", Name: "invoice.pdf", MIME: "application/pdf"}

	// Someone the bot does not know, and someone who may do nothing with a message, get the usual help.
	if g.forward("999", domain.IncomingMessage{Text: "x"}) || g.forward("953", domain.IncomingMessage{Text: "x"}) {
		t.Fatal("taken from someone with nothing to choose")
	}

	// Two messages sent together make one question.
	g.bot.Quiet = time.Second // a slow machine must not split them
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	if !g.forward("951", domain.IncomingMessage{Text: "Pay for the roof?", FromExternalID: "952", At: at}) ||
		!g.forward("951", domain.IncomingMessage{Files: []domain.IncomingFile{pdf}, FromExternalID: "952", At: at}) {
		t.Fatal("not taken")
	}
	menu := g.waitSends(1)
	if menu.To.ChatID != "951" || len(menu.Msg.Keyboard) != 3 || menu.Msg.Keyboard[0][0].Text != "Question to the board" ||
		!strings.Contains(menu.Msg.Text, "What should I do with this?") {
		t.Fatalf("menu = %+v", menu)
	}
	data := menu.Msg.Keyboard[0][0].Data
	// Someone else's press does nothing.
	if r := g.press("952", data); !strings.Contains(r.Text, "forward it again") {
		t.Errorf("a stranger's press = %+v", r)
	}
	if r := g.press("951", data); !strings.Contains(r.Text, "Question to the board") || len(r.Keyboard) != 0 {
		t.Fatalf("press = %+v", r)
	}
	ans := g.waitSends(2)
	if !strings.Contains(ans.Msg.Text, "Check it") || len(ans.Msg.Keyboard) != 1 ||
		!strings.HasPrefix(ans.Msg.Keyboard[0][0].WebApp, "https://house.example/tg/form/") {
		t.Fatalf("answer = %+v", ans)
	}
	got := g.got("got")
	files, _ := got["files"].([]any)
	if got["text"] != "Pay for the roof?" || got["via"] != "forward" || got["messages"] != 2.0 || got["user"] != float64(g.member.ID) ||
		got["author"] != float64(g.other.ID) || got["place"] != nil || len(files) != 1 || got["at"] != "2026-12-20T10:00:00Z" {
		t.Fatalf("event = %v", got)
	}
	// A second press of the same menu finds nothing: a message is taken once.
	if r := g.press("951", data); !strings.Contains(r.Text, "forward it again") {
		t.Errorf("second press = %+v", r)
	}

	// The file waits for the form it is prefilled into, and becomes the module's with it.
	id := int64(files[0].(map[string]any)["id"].(float64))
	if f, err := g.r.Files.File(ctx, id); err != nil || f.AttachedAt != nil || f.Owner != "module:board" {
		t.Fatalf("before the form: %+v, %v", f, err)
	}
	var key int64
	if _, err := fmt.Sscanf(ans.Msg.Keyboard[0][0].WebApp, "https://house.example/tg/form/%d", &key); err != nil {
		t.Fatal(err)
	}
	u, k, err := g.bot.FormKey(ctx, "telegram", "951", key)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := g.rt.SubmitForm(ctx, k.Module, k.Name, k.Arg, k.Values, u.ID, domain.PageSurfaceBot, "en")
	if err != nil || !rep.OK {
		t.Fatalf("form = %+v, %v", rep, err)
	}
	if f, _ := g.r.Files.File(ctx, id); f.AttachedAt == nil {
		t.Error("the form did not take the file")
	}
	// The form was on no page: the bot says what came of it, with the menu.
	if err := g.bot.AfterForm(ctx, "telegram", "951", u, k, rep); err != nil {
		t.Fatal(err)
	}
	if s := g.waitSends(3); !strings.HasPrefix(s.Msg.Text, "✅ Added") {
		t.Errorf("after the form = %q", s.Msg.Text)
	}
}

func TestForwardOutcomes(t *testing.T) {
	t.Parallel()
	g := newMessageRig(t)
	run := func(m domain.IncomingMessage) domain.OutMessage {
		t.Helper()
		n := len(g.ms.sent())
		if !g.forward("951", m) {
			t.Fatal("not taken")
		}
		menu := g.waitSends(n + 1).Msg
		if len(menu.Keyboard) == 0 {
			return menu
		}
		g.press("951", menu.Keyboard[0][0].Data)
		return g.waitSends(n + 2).Msg
	}
	png := domain.IncomingFile{ID: "png", Photo: true, MIME: "image/jpeg"}
	word := domain.IncomingFile{ID: "txt", Name: "act.docx", MIME: "application/msword"}

	// What the module keeps itself is its own at once; an author without the permission is nobody to it.
	run(domain.IncomingMessage{Text: "keep", Files: []domain.IncomingFile{png}, FromExternalID: "953"})
	var kept []struct{ ID int64 }
	if err := json.Unmarshal([]byte(kv(t, g.env, "board", "kept")), &kept); err != nil || len(kept) != 1 {
		t.Fatalf("kept %v, %v", kept, err)
	}
	if f, _ := g.r.Files.File(ctx, kept[0].ID); f.AttachedAt == nil {
		t.Error("a kept file is still waiting")
	}
	if a := g.got("got")["author"]; a != nil {
		t.Errorf("a resident's id went to the module: %v", a)
	}

	// The module's own refusal.
	if m := run(domain.IncomingMessage{Text: "refuse"}); !strings.Contains(m.Text, "⚠️ Question to the board: Not a question") {
		t.Errorf("refusal = %q", m.Text)
	}
	// A failure keeps the message for another try.
	m := run(domain.IncomingMessage{Text: "break"})
	if !strings.Contains(m.Text, "work. Please try again") || len(m.Keyboard) != 3 {
		t.Errorf("failure = %+v", m)
	}
	if r := g.press("951", m.Keyboard[0][0].Data); strings.Contains(r.Text, "again") {
		t.Errorf("retry = %+v", r)
	}
	g.waitSends(7)
	// A file the core does not store is named; the rest goes on.
	if m := run(domain.IncomingMessage{Text: "hi", Files: []domain.IncomingFile{word}}); !strings.Contains(m.Text, "act.docx") ||
		!strings.Contains(m.Text, "Check it") {
		t.Errorf("a Word file beside a text = %q", m.Text)
	}
	// Nothing any action takes: say so, without a menu.
	if m := run(domain.IncomingMessage{}); len(m.Keyboard) != 0 || !strings.Contains(m.Text, "PDF") {
		t.Errorf("a video = %+v", m)
	}

	// Switched off, it leaves the menu.
	if _, err := g.rt.SetActionsOff(ctx, "board", []string{"message:question"}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	vs, err := g.rt.MessageActionsFor(ctx, g.member.ID)
	if err != nil || len(vs) != 1 || vs[0].Name != "vote" {
		t.Errorf("after switching off = %+v, %v", vs, err)
	}
	if _, err := g.rt.SetActionsOff(ctx, "board", []string{"*"}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if g.forward("951", domain.IncomingMessage{Text: "x"}) {
		t.Error("taken with everything off")
	}
}

func TestMessageCancel(t *testing.T) {
	t.Parallel()
	g := newMessageRig(t)
	g.forward("951", domain.IncomingMessage{Text: "x"})
	kb := g.waitSends(1).Msg.Keyboard
	if r := g.press("951", kb[2][0].Data); len(r.Keyboard) != 0 || r.Text == "" {
		t.Errorf("cancel = %+v", r)
	}
	if r := g.press("951", kb[0][0].Data); !strings.Contains(r.Text, "forward it again") {
		t.Errorf("after cancel = %+v", r)
	}
}

func TestGroupCommandToModule(t *testing.T) {
	t.Parallel()
	g := newMessageRig(t)
	invoice := &domain.GroupEvent{Messenger: "telegram", ChatID: "-100", MessageID: "40", FromExternalID: "952", Kind: "document",
		Text: "Invoice for the roof", At: g.clock.t, Files: []domain.IncomingFile{{ID: "pdf", Name: "invoice.pdf", MIME: "application/pdf"}}}
	cmd := func(from, text string, reply *domain.GroupEvent) domain.GroupEvent {
		return domain.GroupEvent{Messenger: "telegram", ChatID: "-100", MessageID: "41", ThreadID: "7", FromExternalID: from, Kind: "text",
			Text: text, At: g.clock.t, Reply: reply}
	}
	nothing := func(what string, e domain.GroupEvent) {
		t.Helper()
		n := len(g.ms.sent())
		g.bot.OnGroupEvent(ctx, e)
		if s := g.ms.sent(); len(s) != n {
			t.Errorf("%s: the bot answered %+v", what, s[n:])
		}
		if _, err := g.r.InstalledModules.KVGet(ctx, "board", "vote", g.clock.Now()); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s: the module ran", what)
		}
	}
	// No chat chosen, or another one: the command is nothing.
	nothing("no chats", cmd("951", "/vote", invoice))
	g.chooseChats("chat:999")
	nothing("another chat", cmd("951", "/vote", invoice))
	g.chooseChats(fmt.Sprintf("chat:%d", g.chat.ID))
	nothing("another bot's", cmd("951", "/vote@other_bot", invoice))
	nothing("plain text", cmd("951", "vote", invoice))
	nothing("a stranger", cmd("999", "/vote", invoice))
	anon := cmd("1087968824", "/vote", invoice)
	anon.AnonymousAdmin = true
	nothing("an anonymous admin", anon)

	// Without the permission, or without a message, the person is told privately.
	g.bot.OnGroupEvent(ctx, cmd("953", "/vote", invoice))
	if s := g.waitSends(1); s.To.ChatID != "953" || !strings.Contains(s.Msg.Text, "may not") {
		t.Errorf("no access = %+v", s)
	}
	g.bot.OnGroupEvent(ctx, cmd("951", "/vote", nil))
	if s := g.waitSends(2); s.To.ChatID != "951" || !strings.Contains(s.Msg.Text, "/vote") {
		t.Errorf("no reply = %+v", s)
	}

	g.bot.OnGroupEvent(ctx, cmd("951", "/Vote@Test_Bot till Friday", invoice))
	if s := g.waitSends(3); s.To.ChatID != "951" || !strings.Contains(s.Msg.Text, "Started") {
		t.Fatalf("answer = %+v\n%s", s, logs(t, g.rt, "board"))
	}
	got := g.got("vote")
	place := fmt.Sprintf("chat:%d:%d", g.chat.ID, g.topic.ID)
	if got["via"] != "command" || got["args"] != "till Friday" || got["text"] != "Invoice for the roof" || got["place"] != place ||
		got["message"] != "40" || got["author"] != float64(g.other.ID) {
		t.Errorf("event = %v", got)
	}
	// It posts in the topic the command came from, though the admin chose the whole chat, as a reply.
	out := outbox(t, g.env, domain.ModuleOrigin("board"))
	if len(out) != 1 || out[0].To.ChatID != "-100" || out[0].To.ThreadID != "7" || out[0].Msg.ReplyTo != "40" || out[0].Msg.StoredFileID == 0 {
		t.Fatalf("posted %+v", out)
	}

	// A chat where the bot may not write gives the module no place to post to.
	g.chat.Muted = true
	if err := g.r.Chats.Update(ctx, &g.chat); err != nil {
		t.Fatal(err)
	}
	g.bot.OnGroupEvent(ctx, cmd("951", "/vote", invoice))
	g.waitSends(4)
	if n := len(outbox(t, g.env, domain.ModuleOrigin("board"))); n != 1 {
		t.Errorf("%d messages after muting", n)
	}

	// Every call is in the journal, the refused one too.
	es, _, err := g.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleAction}, Limit: 10})
	if err != nil || len(es) != 4 || es[0].Details["action"] != "message:vote" || es[0].Details["surface"] != "command" ||
		es[3].Details["result"] != domain.ActionResultForbidden {
		t.Errorf("journal = %+v, %v", es, err)
	}
}

func TestMessageCommandTaken(t *testing.T) {
	t.Parallel()
	g := newMessageRig(t)
	m := messageManifest()
	m.Code, m.Data.Own, m.Pages = "other", []string{"other.*"}, nil
	if _, err := g.rt.Install(ctx, m, messageSource, domain.Actor{}); err == nil {
		t.Fatal("installed with another module's command")
	} else if f := validationFields(t, err); f["message_actions.1.command"] != "taken" {
		t.Errorf("fields = %v", f)
	}
}

func TestMessageActionInModuleTest(t *testing.T) {
	t.Parallel()
	g := newMessageRig(t)
	m := messageManifest()
	m.Version = "1.1.0"
	if _, err := g.rt.SaveDraft(ctx, m, messageSource, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := g.rt.TestDraft(ctx, "board", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{
		{Type: "message:question"}, {Type: "message:question", Data: raw(`{"text":"Roof?"}`)}}})
	if err != nil || !res.Passed || len(res.Runs) != 2 || res.Runs[1].Answer == nil || res.Runs[1].Answer.Text != "Check it" {
		t.Fatalf("test = %+v, %v", res, err)
	}
}
