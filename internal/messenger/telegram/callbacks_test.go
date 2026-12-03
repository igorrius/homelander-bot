package telegram

import (
	"context"
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fakeCallbacks struct {
	got     []string
	answer  string
	err     error
	listErr error
	taken   bool // OnPrivateText takes the text
}

func (f *fakeCallbacks) OnPrivateText(_ context.Context, messenger, from, text string) (bool, error) {
	f.got = append(f.got, messenger+" "+from+" text "+text)
	return f.taken, nil
}

func (f *fakeCallbacks) OnPenaltiesCommand(_ context.Context, messenger, from string) error {
	f.got = append(f.got, messenger+" "+from+" /penalties")
	return f.listErr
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
	if f.mod.editErr != nil {
		return nil, false, f.mod.editErr
	}
	f.mod.edits = append(f.mod.edits, o.Text)
	f.mod.editOpts = append(f.mod.editOpts, o)
	return nil, true, nil
}

type mediaEdit struct {
	media gotgbot.InputMediaPhoto
	data  []byte
	opts  *gotgbot.EditMessageMediaOpts
}

func (f *fakeAPI) EditMessageMedia(m gotgbot.InputMedia, o *gotgbot.EditMessageMediaOpts) (*gotgbot.Message, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.mod.editErr != nil {
		return nil, false, f.mod.editErr
	}
	ph, _ := m.(gotgbot.InputMediaPhoto)
	e := mediaEdit{media: ph, opts: o}
	if nf, ok := ph.Media.(*gotgbot.FileReader); ok {
		e.data, _ = io.ReadAll(nf.Data)
	}
	f.mediaEdits = append(f.mediaEdits, e)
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

type fakeMembers struct{ got []string }

func (f *fakeMembers) MemberChanged(_ context.Context, messenger, chat, user, by string, now domain.Permissions, banned bool) error {
	f.got = append(f.got, fmt.Sprintf("%s %s %s by %s %+v banned=%v", messenger, chat, user, by, now, banned))
	return nil
}

func memberUpdate(from int64, status gotgbot.ChatMember) gotgbot.Update {
	return gotgbot.Update{UpdateId: 10, ChatMember: &gotgbot.ChatMemberUpdated{
		Chat: gotgbot.Chat{Id: -1001, Type: "supergroup"}, From: gotgbot.User{Id: from},
		OldChatMember: gotgbot.ChatMemberRestricted{User: gotgbot.User{Id: 42}},
		NewChatMember: status}}
}

func TestReconcileUpdates(t *testing.T) {
	r := newRig(t)
	m := &fakeMembers{}
	r.bot.SetMembers(m)
	r.bot.HandleUpdate(ctx, memberUpdate(7, gotgbot.ChatMemberMember{User: gotgbot.User{Id: 42}}))
	r.bot.HandleUpdate(ctx, memberUpdate(7, gotgbot.ChatMemberRestricted{User: gotgbot.User{Id: 42}, IsMember: true, CanSendMessages: true}))
	r.bot.HandleUpdate(ctx, memberUpdate(7, gotgbot.ChatMemberBanned{User: gotgbot.User{Id: 42}}))
	r.bot.HandleUpdate(ctx, memberUpdate(7, gotgbot.ChatMemberLeft{User: gotgbot.User{Id: 42}}))
	want := []string{
		"telegram -1001 42 by 7 {Messages:true Media:true Other:true Previews:true Polls:true} banned=false",
		"telegram -1001 42 by 7 {Messages:true Media:false Other:false Previews:false Polls:false} banned=false",
		"telegram -1001 42 by 7 {Messages:false Media:false Other:false Previews:false Polls:false} banned=true",
	}
	if !slices.Equal(m.got, want) {
		t.Errorf("got\n%v\nwant\n%v", m.got, want)
	}
}

func TestReconcileIgnoresOwnBot(t *testing.T) {
	r := newRig(t)
	m := &fakeMembers{}
	r.bot.SetMembers(m)
	r.bot.HandleUpdate(ctx, memberUpdate(1, gotgbot.ChatMemberMember{User: gotgbot.User{Id: 42}})) // 1 is the test bot
	if len(m.got) != 0 {
		t.Errorf("own change reported: %v", m.got)
	}
}

func TestReconcileManualUnban(t *testing.T) {
	r := newRig(t)
	m := &fakeMembers{}
	r.bot.SetMembers(m)
	u := memberUpdate(7, gotgbot.ChatMemberLeft{User: gotgbot.User{Id: 42}})
	u.ChatMember.OldChatMember = gotgbot.ChatMemberBanned{User: gotgbot.User{Id: 42}}
	r.bot.HandleUpdate(ctx, u)
	want := "telegram -1001 42 by 7 {Messages:true Media:true Other:true Previews:true Polls:true} banned=false"
	if len(m.got) != 1 || m.got[0] != want {
		t.Errorf("got %v", m.got)
	}
}

func TestPrivatePenaltiesCommand(t *testing.T) {
	r := newRig(t)
	cb := &fakeCallbacks{}
	r.bot.SetCallbacks(cb)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "/penalties"))
	if len(cb.got) != 1 || cb.got[0] != "telegram 42 /penalties" || len(r.api.messages()) != 0 {
		t.Fatalf("callbacks %v messages %+v", cb.got, r.api.messages())
	}
	cb.listErr = domain.ErrForbidden
	r.bot.HandleUpdate(ctx, textUpdate(2, 43, "uk", "/penalties"))
	if msgs := r.api.messages(); len(msgs) != 1 || msgs[0].text != r.tr.T("uk", "bot.help", nil, nil) {
		t.Errorf("non-admin answer = %+v", msgs)
	}
}

func TestPrivateTextGoesToAppeals(t *testing.T) {
	r := newRig(t)
	cb := &fakeCallbacks{taken: true}
	r.bot.SetCallbacks(cb)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "it was a joke"))
	if len(cb.got) != 1 || cb.got[0] != "telegram 42 text it was a joke" || len(r.api.messages()) != 0 {
		t.Fatalf("taken: callbacks %v messages %+v", cb.got, r.api.messages())
	}
	cb.taken = false
	r.bot.HandleUpdate(ctx, textUpdate(2, 42, "uk", "hello"))
	if msgs := r.api.messages(); len(cb.got) != 2 || len(msgs) != 1 || msgs[0].text != r.tr.T("uk", "bot.help", nil, nil) {
		t.Fatalf("not taken: callbacks %v messages %+v", cb.got, msgs)
	}
	r.bot.HandleUpdate(ctx, textUpdate(3, 42, "uk", "/unknown"))
	r.bot.HandleUpdate(ctx, textUpdate(4, 42, "uk", ""))
	if len(cb.got) != 2 || len(r.api.messages()) != 3 {
		t.Fatalf("commands and empty text: callbacks %v messages %d", cb.got, len(r.api.messages()))
	}
}

type fakeText struct {
	got   []string
	taken bool
}

func (f *fakeText) OnText(_ context.Context, messenger, from, text string) (bool, error) {
	f.got = append(f.got, messenger+" "+from+" "+text)
	return f.taken, nil
}

func TestPrivateTextModulesFirst(t *testing.T) {
	r := newRig(t)
	cb := &fakeCallbacks{taken: true}
	r.bot.SetCallbacks(cb)
	reason := &fakeText{taken: true}
	r.bot.HandleText(reason)
	r.bot.HandleUpdate(ctx, textUpdate(1, 42, "uk", "No such payment"))
	if len(reason.got) != 1 || reason.got[0] != "telegram 42 No such payment" || len(cb.got) != 0 {
		t.Fatalf("taken by the module: module %v callbacks %v", reason.got, cb.got)
	}
	reason.taken = false
	r.bot.HandleUpdate(ctx, textUpdate(2, 42, "uk", "an appeal"))
	if len(reason.got) != 2 || len(cb.got) != 1 {
		t.Fatalf("not taken: module %v callbacks %v", reason.got, cb.got)
	}
	r.bot.HandleUpdate(ctx, textUpdate(3, 42, "uk", "/help"))
	if len(reason.got) != 2 {
		t.Errorf("a command reached the module: %v", reason.got)
	}
}
