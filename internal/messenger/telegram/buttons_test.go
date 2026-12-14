package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fakeButtons struct {
	got   []string
	reply domain.ButtonReply
	err   error
	// seenEdits is how many message edits had happened when OnButton ran.
	seenEdits int
	api       *fakeAPI
}

func (f *fakeButtons) OnButton(_ context.Context, messenger, from, msgID, data string) (domain.ButtonReply, error) {
	f.got = append(f.got, messenger+" "+from+" "+msgID+" "+data)
	f.api.mu.Lock()
	f.seenEdits = len(f.api.mod.edits)
	f.api.mu.Unlock()
	return f.reply, f.err
}

type fakeStart struct {
	got []string
	ok  bool
}

func (f *fakeStart) OnStart(_ context.Context, messenger, from, chat, payload string) (bool, error) {
	f.got = append(f.got, messenger+" "+from+" "+chat+" "+payload)
	return f.ok, nil
}

type fakeCommand struct {
	got []string
	ok  bool
	// inMenu says who has the command in their menu; nil: nobody.
	inMenu func(domain.User) bool
}

func (f *fakeCommand) OnCommand(_ context.Context, messenger, from, chat string) (bool, error) {
	f.got = append(f.got, messenger+" "+from+" "+chat)
	return f.ok, nil
}

func (f *fakeCommand) InMenuFor(_ context.Context, u domain.User) bool {
	return f.inMenu != nil && f.inMenu(u)
}

func pollCallback(data string) gotgbot.Update {
	return gotgbot.Update{UpdateId: 9, CallbackQuery: &gotgbot.CallbackQuery{Id: "cb1", From: gotgbot.User{Id: 1000001, LanguageCode: "en"}, Data: data,
		Message: &gotgbot.Message{MessageId: 5, Chat: gotgbot.Chat{Id: 1000001, Type: "private"}, Text: "Cameras?",
			Entities:    []gotgbot.MessageEntity{{Type: "bold", Offset: 0, Length: 8}},
			ReplyMarkup: &gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{{{Text: "For", CallbackData: "poll:v:1"}}}}}}}
}

func TestButtonRouteBusyThenReply(t *testing.T) {
	r := newRig(t)
	h := &fakeButtons{api: r.api, reply: domain.ButtonReply{Toast: "Accepted", Text: "<b>Your vote: For</b>", HTML: true,
		Keyboard: [][]domain.LinkButton{{{Text: "Change vote", Data: "poll:e:1"}}}}}
	r.bot.HandleButtons("poll:", h, "bot.busy.vote")
	r.bot.HandleUpdate(ctx, pollCallback("poll:v:1"))
	if len(h.got) != 1 || h.got[0] != "telegram 1000001 5 poll:v:1" {
		t.Fatalf("handler got %v", h.got)
	}
	ed := r.api.mod.editOpts
	if h.seenEdits != 1 || len(ed) != 2 {
		t.Fatalf("edits before handler %d, total %d", h.seenEdits, len(ed))
	}
	if ed[0].Text != r.tr.T("en", "bot.busy.vote", nil, nil) || len(ed[0].ReplyMarkup.InlineKeyboard) != 0 {
		t.Errorf("busy edit = %+v", ed[0])
	}
	if ed[1].Text != "<b>Your vote: For</b>" || ed[1].ParseMode != "HTML" || ed[1].ReplyMarkup.InlineKeyboard[0][0].CallbackData != "poll:e:1" {
		t.Errorf("reply edit = %+v", ed[1])
	}
	if len(r.api.mod.answers) != 1 || r.api.mod.answers[0] != "cb1 Accepted" {
		t.Errorf("answers = %v", r.api.mod.answers)
	}
}

func TestButtonRouteKeepRestoresMessage(t *testing.T) {
	r := newRig(t)
	h := &fakeButtons{api: r.api, reply: domain.ButtonReply{Keep: true, Toast: "Polls are off"}}
	r.bot.HandleButtons("poll:", h, "bot.busy.vote")
	r.bot.HandleUpdate(ctx, pollCallback("poll:v:1"))
	ed := r.api.mod.editOpts
	if len(ed) != 2 || ed[1].Text != "Cameras?" || len(ed[1].Entities) != 1 || ed[1].ReplyMarkup.InlineKeyboard[0][0].CallbackData != "poll:v:1" {
		t.Fatalf("restore edit = %+v", ed)
	}
}

func TestButtonRouteErrorRestoresMessage(t *testing.T) {
	r := newRig(t)
	h := &fakeButtons{api: r.api, err: errors.New("db down")}
	r.bot.HandleButtons("poll:", h, "bot.busy.vote")
	r.bot.HandleUpdate(ctx, pollCallback("poll:v:1"))
	ed := r.api.mod.editOpts
	if len(ed) != 2 || ed[1].Text != "Cameras?" || len(r.api.mod.answers) != 1 {
		t.Fatalf("edits = %+v answers = %v", ed, r.api.mod.answers)
	}
}

func TestButtonFallbackPenalties(t *testing.T) {
	r := newRig(t)
	cb := &fakeCallbacks{answer: "Banned."}
	r.bot.SetCallbacks(cb)
	h := &fakeButtons{api: r.api}
	r.bot.HandleButtons("poll:", h, "")
	r.bot.HandleUpdate(ctx, callback("pen:ban:3"))
	if len(h.got) != 0 || len(cb.got) != 1 || r.api.mod.edits[0] != "Ban this person?\n\nBanned." {
		t.Fatalf("poll %v pen %v edits %v", h.got, cb.got, r.api.mod.edits)
	}
}

func TestStartPayloadRouted(t *testing.T) {
	r := newRig(t)
	s := &fakeStart{ok: true}
	r.bot.HandleStart("poll_", s)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "/start poll_5"))
	if len(s.got) != 1 || s.got[0] != "telegram 42 42 poll_5" {
		t.Fatalf("start got %v", s.got)
	}
	if n := len(r.api.messages()); n != 0 {
		t.Fatalf("handled start also asked for the contact (%d messages)", n)
	}
	s.ok = false
	r.bot.HandleUpdate(ctx, textUpdate(2, 42, "uk", "/start poll_6"))
	r.bot.HandleUpdate(ctx, textUpdate(3, 42, "uk", "/start other"))
	if len(s.got) != 2 || len(r.api.messages()) != 2 {
		t.Fatalf("start got %v, messages %d", s.got, len(r.api.messages()))
	}
}

func TestCommandRouted(t *testing.T) {
	r := newRig(t)
	c := &fakeCommand{ok: true}
	r.bot.HandleCommand("polls", c)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "/polls"))
	if len(c.got) != 1 || c.got[0] != "telegram 42 42" || len(r.api.messages()) != 0 {
		t.Fatalf("got %v, messages %d", c.got, len(r.api.messages()))
	}
	c.ok = false
	r.bot.HandleUpdate(ctx, textUpdate(2, 42, "uk", "/polls"))
	m := r.api.messages()
	if len(m) != 1 || m[0].text != r.tr.T("uk", "bot.help", nil, nil) {
		t.Fatalf("messages = %+v", m)
	}
}

func TestMenuIncludesHandledCommand(t *testing.T) {
	r := newRig(t)
	on := true
	c := &fakeCommand{inMenu: func(domain.User) bool { return on }}
	r.bot.HandleCommand("polls", c)
	u := domain.User{ID: 1, Status: domain.StatusActive, Locale: "uk"}
	if err := r.bot.SetChatMenu(ctx, "42", u); err != nil {
		t.Fatal(err)
	}
	cmds := r.api.commands["chat:42/"]
	if len(cmds) != 3 || cmds[2].Command != "polls" || cmds[2].Description != r.tr.T("uk", "bot.commands.polls", nil, nil) {
		t.Fatalf("menu = %+v", cmds)
	}
	on = false
	if err := r.bot.SetChatMenu(ctx, "42", u); err != nil {
		t.Fatal(err)
	}
	if len(r.api.commands["chat:42/"]) != 2 {
		t.Fatalf("menu with polls off = %+v", r.api.commands["chat:42/"])
	}
}

// busyButtons decides the busy text itself.
type busyButtons struct {
	fakeButtons
	busy string
}

func (f *busyButtons) BusyText(_ context.Context, _, _, _ string) string { return f.busy }

func TestButtonRouteHandlerChoosesBusyText(t *testing.T) {
	r := newRig(t)
	h := &busyButtons{fakeButtons: fakeButtons{api: r.api, reply: domain.ButtonReply{Text: "ok"}}, busy: "⏳ Приймаю…"}
	r.bot.HandleButtons("poll:", h, "bot.busy.vote")
	r.bot.HandleUpdate(ctx, pollCallback("poll:v:1"))
	if ed := r.api.mod.editOpts; len(ed) != 2 || ed[0].Text != "⏳ Приймаю…" {
		t.Fatalf("edits = %+v", ed)
	}
	h.busy = ""
	r.bot.HandleUpdate(ctx, pollCallback("poll:t:1"))
	if ed := r.api.mod.editOpts; len(ed) != 3 || ed[2].Text != "ok" {
		t.Fatalf("a press without a busy text was flashed: %+v", ed)
	}
}

// fakeDynamic has the command "board" for active people.
type fakeDynamic struct{ got []string }

func (f *fakeDynamic) MenuCommands(_ context.Context, u domain.User) []domain.MenuCommand {
	if u.Status != domain.StatusActive {
		return nil
	}
	return []domain.MenuCommand{{Name: "board", Description: "Board decisions"}}
}

func (f *fakeDynamic) OnDynamicCommand(_ context.Context, messenger, from, chat, name string) (bool, error) {
	f.got = append(f.got, messenger+" "+from+" "+chat+" "+name)
	return name == "board", nil
}

func TestDynamicCommands(t *testing.T) {
	r := newRig(t)
	d := &fakeDynamic{}
	r.bot.HandleCommand("polls", &fakeCommand{ok: true})
	r.bot.HandleDynamicCommands(d)
	u := domain.User{ID: 1, Status: domain.StatusActive, Locale: "uk"}
	if err := r.bot.SetChatMenu(ctx, "42", u); err != nil {
		t.Fatal(err)
	}
	cmds := r.api.commands["chat:42/"]
	if last := cmds[len(cmds)-1]; last.Command != "board" || last.Description != "Board decisions" {
		t.Fatalf("menu = %+v", cmds)
	}
	// A routed command never reaches it; an unknown one gets the help.
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "/polls"))
	r.bot.HandleUpdate(ctx, textUpdate(2, 42, "uk", "/Board"))
	r.bot.HandleUpdate(ctx, textUpdate(3, 42, "uk", "/nope"))
	if len(d.got) != 2 || d.got[0] != "telegram 42 42 board" || d.got[1] != "telegram 42 42 nope" {
		t.Fatalf("got %v", d.got)
	}
	m := r.api.messages()
	if len(m) != 1 || m[0].text != r.tr.T("uk", "bot.help", nil, nil) {
		t.Fatalf("messages = %+v", m)
	}
}
