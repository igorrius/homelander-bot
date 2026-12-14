package telegram

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// fakeRules answers RulesLink from a table keyed by "chat/thread"; "" is the default.
type fakeRules struct {
	mu    sync.Mutex
	links map[string]domain.RulesLink
	asked []string
}

func (f *fakeRules) RulesLink(_ context.Context, _, chatID, threadID string) (domain.RulesLink, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := chatID + "/" + threadID
	f.asked = append(f.asked, key)
	if l, ok := f.links[key]; ok {
		return l, true, nil
	}
	if chatID != "" {
		if l, ok := f.links[chatID+"/"]; ok {
			return l, true, nil
		}
	}
	l, ok := f.links[""]
	return l, ok, nil
}

func (f *fakeRules) HasDefault(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.links[""]
	return ok, nil
}

const yardID = -1001000000001

func groupCommand(text string, thread int64) gotgbot.Update {
	return gotgbot.Update{UpdateId: 1, Message: &gotgbot.Message{MessageId: 70, MessageThreadId: thread, IsTopicMessage: thread != 0, Date: 1764244800,
		Chat: gotgbot.Chat{Id: yardID, Type: "supergroup", Title: "yard", IsForum: true},
		From: &gotgbot.User{Id: 1000002, FirstName: "Resident"}, Text: text}}
}

func rulesRig(t *testing.T) (*rig, *fakeRules, *time.Time) {
	t.Helper()
	r := newRig(t)
	r.chats.known = map[string]bool{"-1001000000001": true}
	r.chats.accepted = map[string]bool{"-1001000000001": true}
	rules := &fakeRules{links: map[string]domain.RulesLink{"": {Title: "Правила чату", URL: "https://example.com/p/rules", Locale: "uk"}}}
	r.bot.SetRules(rules)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	r.bot.now = func() time.Time { return now }
	return r, rules, &now
}

func TestRulesInAcceptedGroup(t *testing.T) {
	r, _, _ := rulesRig(t)
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 30))
	got := r.api.messages()
	if len(got) != 1 || got[0].chatID != yardID || !strings.Contains(got[0].text, "Правила чату") || got[0].opts.MessageThreadId != 30 {
		t.Fatalf("sent = %+v", got)
	}
	// Moderation processes the members' data: the answer says where the policy is.
	if !strings.Contains(got[0].text, "https://example.com/p/privacy") {
		t.Errorf("no policy link: %q", got[0].text)
	}
	kb, ok := got[0].opts.ReplyMarkup.(gotgbot.InlineKeyboardMarkup)
	if !ok || kb.InlineKeyboard[0][0].Url != "https://example.com/p/rules" {
		t.Fatalf("markup = %+v", got[0].opts.ReplyMarkup)
	}
	if len(r.sink.msgs) != 0 {
		t.Fatal("/rules reached the sink")
	}
}

func TestRulesAtBotUsername(t *testing.T) {
	r, _, _ := rulesRig(t)
	r.bot.HandleUpdate(ctx, groupCommand("/rules@test_bot", 0))
	if len(r.api.messages()) != 1 {
		t.Fatal("no answer to /rules@bot")
	}
}

func TestRulesNotAcceptedIgnored(t *testing.T) {
	r, _, _ := rulesRig(t)
	r.chats.accepted = map[string]bool{}
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	if len(r.api.messages()) != 0 {
		t.Fatal("answered in a chat that is not accepted")
	}
}

func TestRulesNoLinkSilent(t *testing.T) {
	r, rules, _ := rulesRig(t)
	rules.links = map[string]domain.RulesLink{}
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	if len(r.api.messages()) != 0 {
		t.Fatal("answered without a rules page")
	}
}

func TestRulesRateLimited(t *testing.T) {
	r, _, now := rulesRig(t)
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	*now = now.Add(59 * time.Second)
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	if n := len(r.api.messages()); n != 1 {
		t.Fatalf("answers within a minute = %d", n)
	}
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 30)) // another topic has its own minute
	*now = now.Add(2 * time.Second)
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	if n := len(r.api.messages()); n != 3 {
		t.Fatalf("answers = %d", n)
	}
}

func TestRulesPassesChatAndThread(t *testing.T) {
	r, rules, _ := rulesRig(t)
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 30))
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	if strings.Join(rules.asked, ",") != "-1001000000001/30,-1001000000001/" {
		t.Fatalf("asked = %v", rules.asked)
	}
}

func TestRulesPrivateDefault(t *testing.T) {
	r, rules, _ := rulesRig(t)
	r.bot.HandleUpdate(ctx, textUpdate(1, 77, "uk", "/rules"))
	got := r.api.messages()
	if len(got) != 1 || got[0].chatID != 77 || !strings.Contains(got[0].text, "Правила чату") || rules.asked[0] != "/" {
		t.Fatalf("sent = %+v asked %v", got, rules.asked)
	}
	rules.links = map[string]domain.RulesLink{}
	r.bot.HandleUpdate(ctx, textUpdate(2, 78, "uk", "/rules"))
	if got := r.api.messages(); len(got) != 2 || strings.Contains(got[1].text, "Правила чату") {
		t.Fatalf("no rules: sent = %+v", got)
	}
}

func TestRulesHTTPURLInText(t *testing.T) {
	r, rules, _ := rulesRig(t)
	rules.links = map[string]domain.RulesLink{"": {Title: "Правила", URL: "http://localhost:8080/p/rules", Locale: "uk"}}
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 0))
	got := r.api.messages()
	if len(got) != 1 || !strings.Contains(got[0].text, "http://localhost:8080/p/rules") || got[0].opts.ReplyMarkup != nil {
		t.Fatalf("sent = %+v", got)
	}
}

func TestSetCommandsGroupMenuWhenDefault(t *testing.T) {
	r, rules, _ := rulesRig(t)
	if err := r.bot.SetCommands(ctx); err != nil {
		t.Fatal(err)
	}
	if g := r.api.commands["groups/"]; len(g) != 1 || g[0].Command != "rules" {
		t.Fatalf("group menu = %+v", r.api.commands)
	}
	u := domain.User{ID: 1, Status: domain.StatusActive}
	if err := r.bot.SetChatMenu(ctx, "42", u); err != nil {
		t.Fatal(err)
	}
	priv := r.api.commands["chat:42/"]
	if len(priv) != 3 || priv[2].Command != "rules" {
		t.Fatalf("private menu = %+v", priv)
	}
	rules.links = map[string]domain.RulesLink{}
	if err := r.bot.SetCommands(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.bot.SetChatMenu(ctx, "42", u); err != nil {
		t.Fatal(err)
	}
	if len(r.api.commands["chat:42/"]) != 2 || !strings.Contains(strings.Join(r.api.deleted2, ","), "groups/") {
		t.Fatalf("after removing the default: %+v deleted %v", r.api.commands, r.api.deleted2)
	}
}

// A reply in a forum's General topic carries a thread id but is not a topic
// message: it is the chat itself, so the chat's rules apply.
func TestRulesGeneralTopicReplyIsTheChat(t *testing.T) {
	r, rules, _ := rulesRig(t)
	u := groupCommand("/rules", 0)
	u.Message.MessageThreadId, u.Message.IsTopicMessage = 61, false
	r.bot.HandleUpdate(ctx, u)
	got := r.api.messages()
	if len(got) != 1 || strings.Join(rules.asked, ",") != "-1001000000001/" || (got[0].opts != nil && got[0].opts.MessageThreadId != 0) {
		t.Fatalf("asked %v sent %+v", rules.asked, got)
	}
}

func TestMutedChatGetsNoRulesButStillReachesSink(t *testing.T) {
	r, _, _ := rulesRig(t)
	r.chats.muted = map[string]bool{"-1001000000001": true}
	r.bot.HandleUpdate(ctx, groupCommand("/rules", 30))
	if got := r.api.messages(); len(got) != 0 {
		t.Fatalf("muted chat got %+v", got)
	}
	if len(r.sink.msgs) != 0 {
		t.Fatal("/rules reached the sink")
	}
	r.bot.HandleUpdate(ctx, groupCommand("hello", 30))
	if len(r.sink.msgs) != 1 {
		t.Fatalf("sink got %d messages, want 1 (moderation still reads a muted chat)", len(r.sink.msgs))
	}
}
