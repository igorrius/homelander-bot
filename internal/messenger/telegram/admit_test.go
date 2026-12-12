package telegram

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type admitCalls struct {
	approved, declined [][2]int64
	links              []gotgbot.CreateChatInviteLinkOpts
	err                error
	// forms and answers are the join request queries shown a Mini App and settled: "query url" and "query result".
	forms, answers []string
	// formTimeout and answerTimeout are the time limits the last such calls were given.
	formTimeout, answerTimeout time.Duration
}

func (f *fakeAPI) SendChatJoinRequestWebApp(query, url string, opts *gotgbot.SendChatJoinRequestWebAppOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.admit.formTimeout = opts.RequestOpts.Timeout
	f.admit.forms = append(f.admit.forms, query+" "+url)
	return f.admit.err == nil, f.admit.err
}

func (f *fakeAPI) AnswerChatJoinRequestQuery(query, result string, opts *gotgbot.AnswerChatJoinRequestQueryOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.admit.answerTimeout = opts.RequestOpts.Timeout
	f.admit.answers = append(f.admit.answers, query+" "+result)
	return f.admit.err == nil, f.admit.err
}

type fakeGuard struct {
	queries []string
	form    bool
}

func (g *fakeGuard) OnJoinQuery(_ context.Context, messenger, chat, user, query string) bool {
	g.queries = append(g.queries, messenger+" "+chat+" "+user+" "+query)
	return g.form
}

func TestJoinRequestQueries(t *testing.T) {
	r := newRig(t)
	j := &fakeJoins{}
	r.bot.SetJoinRequests(j)
	req := gotgbot.Update{UpdateId: 6, ChatJoinRequest: &gotgbot.ChatJoinRequest{
		Chat: gotgbot.Chat{Id: -1001, Type: "supergroup"}, From: gotgbot.User{Id: 42}, Date: 1764244800, QueryId: "q1"}}
	// Without a guard the query is queued at once; the modules still hear about the request.
	r.bot.HandleUpdate(ctx, req)
	if a := r.api.admit.answers; len(a) != 1 || a[0] != "q1 queue" || len(j.calls) != 1 {
		t.Fatalf("answers %v, modules %v", a, j.calls)
	}
	// With one, the guard answers.
	g := &fakeGuard{form: true}
	r.bot.SetJoinGuard(g)
	r.bot.HandleUpdate(ctx, req)
	if len(g.queries) != 1 || g.queries[0] != "telegram -1001 42 q1" || len(r.api.admit.answers) != 1 || len(j.calls) != 2 {
		t.Fatalf("guard %v, answers %v, modules %v", g.queries, r.api.admit.answers, j.calls)
	}
	// The admins' list of requests learns that the form was shown (#391).
	if j.calls[0].who.FormShown || !j.calls[1].who.FormShown {
		t.Errorf("form shown: %+v", j.calls)
	}
	// A request without a query (the bot is not the guard) goes to the modules only.
	req.ChatJoinRequest.QueryId = ""
	r.bot.HandleUpdate(ctx, req)
	if len(g.queries) != 1 || len(j.calls) != 3 {
		t.Errorf("no query: guard %v, modules %v", g.queries, j.calls)
	}
	if err := r.bot.ShowJoinForm(ctx, "q2", "https://example.org/register"); err != nil || r.api.admit.forms[0] != "q2 https://example.org/register" {
		t.Errorf("form = %v, %v", r.api.admit.forms, err)
	}
	// Telegram waits 10 seconds for the answer: a form that fails late still leaves time to queue the request.
	if sum := r.api.admit.formTimeout + r.api.admit.answerTimeout; r.api.admit.formTimeout == 0 || r.api.admit.answerTimeout == 0 || sum > 9*time.Second {
		t.Errorf("form %v + answer %v must fit in 10 s with room for the lookups", r.api.admit.formTimeout, r.api.admit.answerTimeout)
	}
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
	who                   domain.JoinRequester
}

type fakeJoins struct{ calls []joinCall }

func (j *fakeJoins) OnJoinRequest(_ context.Context, messenger, chat, user string, at time.Time, who domain.JoinRequester) {
	j.calls = append(j.calls, joinCall{messenger, chat, user, at, who})
}

func TestJoinRequestReported(t *testing.T) {
	r := newRig(t)
	j := &fakeJoins{}
	r.bot.SetJoinRequests(j)
	req := func(from gotgbot.User) gotgbot.Update {
		return gotgbot.Update{UpdateId: 5, ChatJoinRequest: &gotgbot.ChatJoinRequest{
			Chat: gotgbot.Chat{Id: -1001, Type: "supergroup"}, From: from, Date: 1764244800}}
	}
	r.bot.HandleUpdate(ctx, req(gotgbot.User{Id: 42, FirstName: "A", LastName: "B", Username: "ab"}))
	r.bot.HandleUpdate(ctx, req(gotgbot.User{Id: 43, IsBot: true}))
	if len(j.calls) != 1 {
		t.Fatalf("calls = %+v", j.calls)
	}
	if c := j.calls[0]; c.messenger != Type || c.chat != "-1001" || c.user != "42" || !c.at.Equal(time.Unix(1764244800, 0)) ||
		c.who != (domain.JoinRequester{Name: "A B", Username: "ab"}) {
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

func TestIsMember(t *testing.T) {
	r := newRig(t)
	r.api.mod.userMembers = map[[2]int64]gotgbot.ChatMember{}
	r.api.mod.userMembers[[2]int64{-1001, 5}] = gotgbot.ChatMemberMember{User: gotgbot.User{Id: 5}}
	r.api.mod.userMembers[[2]int64{-1001, 6}] = gotgbot.ChatMemberRestricted{User: gotgbot.User{Id: 6}, IsMember: true}
	r.api.mod.userMembers[[2]int64{-1001, 7}] = gotgbot.ChatMemberRestricted{User: gotgbot.User{Id: 7}}
	r.api.mod.userMembers[[2]int64{-1001, 8}] = gotgbot.ChatMemberLeft{User: gotgbot.User{Id: 8}}
	for user, want := range map[string]bool{"5": true, "6": true, "7": false, "8": false} {
		if got, err := r.bot.IsMember(ctx, "-1001", user); err != nil || got != want {
			t.Errorf("%s: %v, %v", user, got, err)
		}
	}
	if _, err := r.bot.IsMember(ctx, "-1001", "9"); err == nil {
		t.Error("unknown: want an error")
	}
}
