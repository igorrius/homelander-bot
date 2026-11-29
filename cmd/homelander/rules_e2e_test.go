package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

// TestRulesEndToEnd runs the service with a fake Telegram: an admin publishes
// a rules page and makes it the default; /rules in a forum topic answers there
// with the page link, and "Send to chat" posts and pins it.
func TestRulesEndToEnd(t *testing.T) {
	addr := freeAddr(t)
	env := map[string]string{
		"APP_SECRET": "0123456789abcdef0123456789abcdef", "PUBLIC_URL": "https://home.example",
		"TELEGRAM_BOT_TOKEN": "1:test", "HTTP_ADDR": addr, "DATABASE_PATH": filepath.Join(t.TempDir(), "db.sqlite"),
		"BOOTSTRAP_ADMIN_PHONE": "+380500000001", "LOG_LEVEL": "error",
	}
	tg := &fakeTelegram{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runWith(ctx, func(k string) string { return env[k] }, io.Discard, func(string) (telegram.API, error) { return tg, nil })
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("runWith = %v", err)
		}
	}()
	base := "http://" + addr
	waitUp(t, base+"/healthz")

	admin := &gotgbot.User{Id: 42, FirstName: "Admin", LanguageCode: "uk"}
	tg.push(&gotgbot.Message{MessageId: 1, Chat: gotgbot.Chat{Id: 42, Type: "private"}, From: admin,
		Contact: &gotgbot.Contact{PhoneNumber: "380500000001", UserId: 42}})
	tg.waitFor(t, regexp.MustCompile(`/admin`))
	post(t, base+"/api/v1/auth/code", `{"phone":"+380500000001"}`, "", 202)
	code := tg.waitFor(t, regexp.MustCompile(`\b\d{6}\b`))
	cookie := post(t, base+"/api/v1/auth/verify", `{"phone":"+380500000001","code":"`+code+`"}`, "", 200).cookie

	yard := gotgbot.Chat{Id: -1001000000005, Type: "supergroup", Title: "yard", IsForum: true}
	tg.pushUpdate(gotgbot.Update{MyChatMember: &gotgbot.ChatMemberUpdated{Chat: yard, From: *admin, Date: 1764244800,
		OldChatMember: member("left"), NewChatMember: member("member")}})
	var chats []struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
		Muted bool   `json:"muted"`
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		_ = json.Unmarshal(do(t, "GET", base+"/api/v1/admin/chats", "", cookie, 200), &chats)
		if len(chats) == 1 && chats[0].State == "accepted" {
			break
		}
	}
	if len(chats) != 1 {
		t.Fatalf("chats = %+v", chats)
	}
	do(t, "POST", fmt.Sprintf("%s/api/v1/admin/chats/%d/unmute", base, chats[0].ID), "", cookie, 204)

	var created struct {
		Page    struct{ ID int64 } `json:"page"`
		DraftID int64              `json:"draftId"`
	}
	_ = json.Unmarshal(post(t, base+"/api/v1/admin/simple-pages", `{"slug":"rules","visibility":"public","title":{"uk":"Правила чату"}}`, cookie, 201).body, &created)
	var v struct {
		UpdatedAt string `json:"updatedAt"`
	}
	draft := fmt.Sprintf("%s/api/v1/admin/simple-pages/versions/%d", base, created.DraftID)
	_ = json.Unmarshal(do(t, "GET", draft, "", cookie, 200), &v)
	do(t, "PATCH", draft, `{"body":{"uk":"1. Будьте ввічливі"},"updatedAt":"`+v.UpdatedAt+`"}`, cookie, 200)
	post(t, draft+"/publish", "", cookie, 200)
	do(t, "PUT", base+"/api/v1/admin/simple-pages/settings", fmt.Sprintf(`{"defaultRulesPageId":%d,"rulesOverrides":[]}`, created.Page.ID), cookie, 200)

	// A resident asks in a forum topic: the answer goes to that topic.
	tg.push(&gotgbot.Message{MessageId: 80, Chat: yard, From: &gotgbot.User{Id: 77, FirstName: "Resident"}, Text: "/rules",
		MessageThreadId: 5, IsTopicMessage: true, Date: 1764244800})
	m := tg.waitForChat(t, yard.Id, regexp.MustCompile(`Правила чату`))
	if m.thread != 5 {
		t.Fatalf("answer = %+v", m)
	}

	// The admin sends the link to the chat through a label, pinned.
	var l struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/labels", `{"name":"residents","description":""}`, cookie, 201), &l)
	do(t, "PUT", fmt.Sprintf("%s/api/v1/admin/chats/%d/labels", base, chats[0].ID), fmt.Sprintf(`{"labelIds":[%d]}`, l.ID), cookie, 204)
	post(t, fmt.Sprintf("%s/api/v1/admin/simple-pages/%d/send", base, created.Page.ID), fmt.Sprintf(`{"labelIds":[%d],"text":"Нові правила","pin":true}`, l.ID), cookie, 200)
	tg.waitForChat(t, yard.Id, regexp.MustCompile(`^Нові правила$`))
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		tg.mu.Lock()
		n := len(tg.pins)
		tg.mu.Unlock()
		if n == 1 {
			return
		}
	}
	t.Fatal("the message was not pinned")
}
