package main

import (
	"context"
	"io"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

// TestPenaltyThroughBusEndToEnd: a group message reaches the penalties module
// through the core event bus. An admin answers a resident's message with
// /warn; the warning is issued and the admin is told privately.
func TestPenaltyThroughBusEndToEnd(t *testing.T) {
	addr := freeAddr(t)
	env := map[string]string{
		"APP_SECRET": "0123456789abcdef0123456789abcdef", "PUBLIC_URL": "https://home.example",
		"TELEGRAM_BOT_TOKEN": "1:test", "HTTP_ADDR": addr, "DATABASE_PATH": filepath.Join(t.TempDir(), "db.sqlite"),
		"BOOTSTRAP_ADMIN_PHONE": "+380500000001", "LOG_LEVEL": "error",
	}
	tg := &fakeTelegram{botAdmin: true}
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
	do(t, "PUT", base+"/api/v1/admin/modules/penalties", `{"enabled":true}`, cookie, 200)

	yard := gotgbot.Chat{Id: -1001000000005, Type: "supergroup", Title: "yard"}
	tg.pushUpdate(gotgbot.Update{MyChatMember: &gotgbot.ChatMemberUpdated{Chat: yard, From: *admin, Date: 1764244800,
		OldChatMember: member("left"), NewChatMember: member("member")}})
	rude := &gotgbot.Message{MessageId: 70, Chat: yard, From: &gotgbot.User{Id: 77, FirstName: "Rude"}, Text: "you are all idiots",
		Date: 1764244800}
	tg.push(rude)
	tg.push(&gotgbot.Message{MessageId: 71, Chat: yard, From: admin, Text: "/warn", ReplyToMessage: rude, Date: 1764244801})

	tg.waitForChat(t, 42, regexp.MustCompile(`Rude, чат «yard»`))
}
