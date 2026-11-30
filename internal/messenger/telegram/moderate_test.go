package telegram

import (
	"errors"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type restrictCall struct {
	chat, user int64
	perms      gotgbot.ChatPermissions
	opts       *gotgbot.RestrictChatMemberOpts
}

type modCalls struct {
	restricts   []restrictCall
	bans        []gotgbot.BanChatMemberOpts
	unbans      []gotgbot.UnbanChatMemberOpts
	deletes     [][]int64
	modErr      error
	userMembers map[[2]int64]gotgbot.ChatMember
	answers     []string
	edits       []string
	editOpts    []*gotgbot.EditMessageTextOpts
	editErr     error
}

func (f *fakeAPI) RestrictChatMember(chat, user int64, p gotgbot.ChatPermissions, o *gotgbot.RestrictChatMemberOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mod.restricts = append(f.mod.restricts, restrictCall{chat, user, p, o})
	return f.mod.modErr == nil, f.mod.modErr
}

func (f *fakeAPI) BanChatMember(_, _ int64, o *gotgbot.BanChatMemberOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mod.bans = append(f.mod.bans, *o)
	return f.mod.modErr == nil, f.mod.modErr
}

func (f *fakeAPI) UnbanChatMember(_, _ int64, o *gotgbot.UnbanChatMemberOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mod.unbans = append(f.mod.unbans, *o)
	return f.mod.modErr == nil, f.mod.modErr
}

func (f *fakeAPI) DeleteMessages(_ int64, ids []int64, _ *gotgbot.DeleteMessagesOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mod.deletes = append(f.mod.deletes, ids)
	return f.mod.modErr == nil, f.mod.modErr
}

func TestRestrictMapsPermissions(t *testing.T) {
	r := newRig(t)
	mute := domain.Permissions{}
	if err := r.bot.Restrict(ctx, "-1001", "42", mute, nil); err != nil {
		t.Fatal(err)
	}
	c := r.api.mod.restricts[0]
	p := c.perms
	if c.chat != -1001 || c.user != 42 || !c.opts.UseIndependentChatPermissions {
		t.Fatalf("call = %+v", c)
	}
	if p.CanSendMessages || p.CanSendAudios || p.CanSendDocuments || p.CanSendPhotos || p.CanSendVideos ||
		p.CanSendVideoNotes || p.CanSendVoiceNotes || p.CanSendOtherMessages || p.CanAddWebPagePreviews || p.CanSendPolls {
		t.Errorf("mute leaves a send right: %+v", p)
	}
	if p.CanReactToMessages == nil || !*p.CanReactToMessages || !p.CanInviteUsers {
		t.Errorf("mute takes more than sending: %+v", p)
	}
	noMedia := domain.AllPermissions
	noMedia.Media, noMedia.Other, noMedia.Previews = false, false, false
	_ = r.bot.Restrict(ctx, "-1001", "42", noMedia, nil)
	if p := r.api.mod.restricts[1].perms; !p.CanSendMessages || p.CanSendPhotos || p.CanSendOtherMessages || !p.CanSendPolls {
		t.Errorf("no media = %+v", p)
	}
}

func TestUntilDate(t *testing.T) {
	soon := time.Now().Add(10 * time.Minute)
	far := time.Now().Add(400 * 24 * time.Hour)
	past := time.Now().Add(10 * time.Second)
	for _, tc := range []struct {
		until *time.Time
		want  int64
	}{{&soon, soon.Unix()}, {&far, 0}, {nil, 0}, {&past, 0}} {
		if got := untilDate(tc.until, time.Now()); got != tc.want {
			t.Errorf("untilDate(%v) = %d, want %d", tc.until, got, tc.want)
		}
	}
}

func TestDeleteBatches(t *testing.T) {
	r := newRig(t)
	ids := make([]string, 250)
	for i := range ids {
		ids[i] = string(rune('0'+i%10)) + "0"
	}
	if err := r.bot.Delete(ctx, "-1001", ids); err != nil {
		t.Fatal(err)
	}
	if d := r.api.mod.deletes; len(d) != 3 || len(d[0]) != 100 || len(d[1]) != 100 || len(d[2]) != 50 {
		t.Errorf("batches = %d", len(d))
	}
}

func TestKickBansThenUnbans(t *testing.T) {
	r := newRig(t)
	if err := r.bot.Kick(ctx, "-1001", "42"); err != nil {
		t.Fatal(err)
	}
	if len(r.api.mod.bans) != 1 || len(r.api.mod.unbans) != 1 || r.api.mod.unbans[0].OnlyIfBanned {
		t.Errorf("bans %+v unbans %+v", r.api.mod.bans, r.api.mod.unbans)
	}
	_ = r.bot.Unban(ctx, "-1001", "42")
	if !r.api.mod.unbans[1].OnlyIfBanned {
		t.Error("Unban must only lift a ban")
	}
}

func TestIsChatAdmin(t *testing.T) {
	r := newRig(t)
	r.api.mod.userMembers = map[[2]int64]gotgbot.ChatMember{
		{-1001, 7}: gotgbot.ChatMemberOwner{User: gotgbot.User{Id: 7}},
		{-1001, 8}: gotgbot.ChatMemberMember{User: gotgbot.User{Id: 8}},
	}
	if ok, err := r.bot.IsChatAdmin(ctx, "-1001", "7"); err != nil || !ok {
		t.Errorf("owner = %v, %v", ok, err)
	}
	if ok, err := r.bot.IsChatAdmin(ctx, "-1001", "8"); err != nil || ok {
		t.Errorf("member = %v, %v", ok, err)
	}
}

func TestClassifyModerationErrors(t *testing.T) {
	tg := func(code int, desc string) error { return &gotgbot.TelegramError{Code: code, Description: desc} }
	retry := &gotgbot.TelegramError{Code: 429, Description: "Too Many Requests", ResponseParams: &gotgbot.ResponseParameters{RetryAfter: 7}}
	for _, tc := range []struct {
		err  error
		want domain.ModerationErrorKind
	}{
		{tg(400, "Bad Request: user is an administrator of the chat"), domain.ModRefused},
		{tg(400, "Bad Request: can't remove chat owner"), domain.ModRefused},
		{tg(400, "Bad Request: not enough rights to restrict/unrestrict chat member"), domain.ModNoRights},
		{tg(400, "Bad Request: CHAT_ADMIN_REQUIRED"), domain.ModNoRights},
		{retry, domain.ModRetry},
		{tg(502, "Bad Gateway"), domain.ModRetry},
		{tg(400, "Bad Request: chat not found"), domain.ModChatGone},
		{tg(403, "Forbidden: bot was kicked from the supergroup chat"), domain.ModChatGone},
		{tg(400, "Bad Request: message can't be deleted"), domain.ModTooOld},
		{tg(400, "Bad Request: message to delete not found"), domain.ModTooOld},
		{tg(400, "Bad Request: method is available only for supergroups"), domain.ModPermanent},
		{errors.New("connection reset"), domain.ModRetry},
	} {
		got := classifyModeration(tc.err)
		if got.Kind != tc.want {
			t.Errorf("%v → %s, want %s", tc.err, got.Kind, tc.want)
		}
	}
	if got := classifyModeration(retry); got.RetryAfter != 7*time.Second {
		t.Errorf("retry after = %v", got.RetryAfter)
	}
}
