package telegram

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

type admitCalls struct {
	approved, declined [][2]int64
	links              []gotgbot.CreateChatInviteLinkOpts
	err                error
}

func (f *fakeAPI) ApproveChatJoinRequest(chat, user int64, _ *gotgbot.ApproveChatJoinRequestOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.admit.approved = append(f.admit.approved, [2]int64{chat, user})
	return f.admit.err == nil, f.admit.err
}

func (f *fakeAPI) DeclineChatJoinRequest(chat, user int64, _ *gotgbot.DeclineChatJoinRequestOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.admit.declined = append(f.admit.declined, [2]int64{chat, user})
	return f.admit.err == nil, f.admit.err
}

func (f *fakeAPI) CreateChatInviteLink(_ int64, o *gotgbot.CreateChatInviteLinkOpts) (*gotgbot.ChatInviteLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.admit.err != nil {
		return nil, f.admit.err
	}
	f.admit.links = append(f.admit.links, *o)
	return &gotgbot.ChatInviteLink{InviteLink: "https://t.me/+abc"}, nil
}

type joinCall struct {
	messenger, chat, user string
	at                    time.Time
}

type fakeJoins struct{ calls []joinCall }

func (j *fakeJoins) OnJoinRequest(_ context.Context, messenger, chat, user string, at time.Time) {
	j.calls = append(j.calls, joinCall{messenger, chat, user, at})
}

func TestJoinRequestReported(t *testing.T) {
	r := newRig(t)
	j := &fakeJoins{}
	r.bot.SetJoinRequests(j)
	req := func(from gotgbot.User) gotgbot.Update {
		return gotgbot.Update{UpdateId: 5, ChatJoinRequest: &gotgbot.ChatJoinRequest{
			Chat: gotgbot.Chat{Id: -1001, Type: "supergroup"}, From: from, Date: 1764244800}}
	}
	r.bot.HandleUpdate(ctx, req(gotgbot.User{Id: 42, FirstName: "A"}))
	r.bot.HandleUpdate(ctx, req(gotgbot.User{Id: 43, IsBot: true}))
	if len(j.calls) != 1 {
		t.Fatalf("calls = %+v", j.calls)
	}
	if c := j.calls[0]; c.messenger != Type || c.chat != "-1001" || c.user != "42" || !c.at.Equal(time.Unix(1764244800, 0)) {
		t.Errorf("call = %+v", c)
	}
}

func TestApproveDeclineInvite(t *testing.T) {
	r := newRig(t)
	if err := r.bot.ApproveJoin(ctx, "-1001", "42"); err != nil {
		t.Fatal(err)
	}
	if err := r.bot.DeclineJoin(ctx, "-1001", "43"); err != nil {
		t.Fatal(err)
	}
	exp := time.Unix(1765000000, 0)
	link, err := r.bot.InviteLink(ctx, "-1001", "admit", exp)
	if err != nil || link != "https://t.me/+abc" {
		t.Fatalf("link = %q, %v", link, err)
	}
	a := r.api.admit
	if len(a.approved) != 1 || a.approved[0] != [2]int64{-1001, 42} || len(a.declined) != 1 || a.declined[0] != [2]int64{-1001, 43} {
		t.Errorf("approved %v, declined %v", a.approved, a.declined)
	}
	if o := a.links[0]; o.MemberLimit != 1 || o.ExpireDate != exp.Unix() || o.Name != "admit" || o.CreatesJoinRequest {
		t.Errorf("link opts = %+v", o)
	}
	r.api.admit.err = errors.New("Bad Request: not enough rights")
	if err := r.bot.ApproveJoin(ctx, "-1001", "42"); err == nil {
		t.Error("approve: want an error")
	}
	if _, err := r.bot.InviteLink(ctx, "-1001", "admit", exp); err == nil {
		t.Error("invite: want an error")
	}
}
