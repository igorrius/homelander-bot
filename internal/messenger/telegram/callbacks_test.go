package telegram

import (
	"context"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

type fakeCallbacks struct {
	got    []string
	answer string
	err    error
}

func (f *fakeCallbacks) OnCallback(_ context.Context, messenger, from, data string) (string, error) {
	f.got = append(f.got, messenger+" "+from+" "+data)
	return f.answer, f.err
}

func (f *fakeAPI) AnswerCallbackQuery(id string, o *gotgbot.AnswerCallbackQueryOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mod.answers = append(f.mod.answers, id+" "+o.Text)
	return true, nil
}

func (f *fakeAPI) EditMessageText(o *gotgbot.EditMessageTextOpts) (*gotgbot.Message, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mod.edits = append(f.mod.edits, o.Text)
	return nil, true, nil
}

func callback(data string) gotgbot.Update {
	return gotgbot.Update{UpdateId: 9, CallbackQuery: &gotgbot.CallbackQuery{Id: "cb1", From: gotgbot.User{Id: 1000001}, Data: data,
		Message: &gotgbot.Message{MessageId: 5, Chat: gotgbot.Chat{Id: 1000001, Type: "private"}, Text: "Ban this person?"}}}
}

func TestCallbackAnsweredAndMessageEdited(t *testing.T) {
	r := newRig(t)
	cb := &fakeCallbacks{answer: "Banned."}
	r.bot.SetCallbacks(cb)
	r.bot.HandleUpdate(ctx, callback("pen:ban:3"))
	if len(cb.got) != 1 || cb.got[0] != "telegram 1000001 pen:ban:3" {
		t.Fatalf("callbacks = %v", cb.got)
	}
	if len(r.api.mod.answers) != 1 || r.api.mod.answers[0] != "cb1 Banned." {
		t.Errorf("answers = %v", r.api.mod.answers)
	}
	if len(r.api.mod.edits) != 1 || r.api.mod.edits[0] != "Ban this person?\n\nBanned." {
		t.Errorf("edits = %v", r.api.mod.edits)
	}
}

func TestCallbackWithoutHandlerIsAnswered(t *testing.T) {
	r := newRig(t)
	r.bot.HandleUpdate(ctx, callback("pen:ban:3"))
	if len(r.api.mod.answers) != 1 || len(r.api.mod.edits) != 0 {
		t.Errorf("answers %v edits %v", r.api.mod.answers, r.api.mod.edits)
	}
}
