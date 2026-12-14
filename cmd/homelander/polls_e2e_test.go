package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

// pinsIn counts the pins made in a chat.
func (f *fakeTelegram) pinsIn(chat int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.pins {
		if c == chat {
			n++
		}
	}
	return n
}

// pressWhenThere waits for a button whose text contains label in chat and presses it.
func (f *fakeTelegram) pressWhenThere(t *testing.T, chat int64, label string, from gotgbot.User) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if f.press(chat, label, from) {
			return
		}
	}
	t.Fatalf("no %q button in %d; buttons %+v", label, chat, f.callbacks)
}

// waitEdit waits for an edit of a message in chat to a text matching re.
func (f *fakeTelegram) waitEdit(t *testing.T, chat int64, re *regexp.Regexp) {
	t.Helper()
	// 30 s: an edit can follow a report card the bot draws first (a PNG), which
	// under -race with the whole suite running in parallel takes well over 10 s.
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		f.mu.Lock()
		for _, e := range f.edits {
			if e.chat == chat && re.MatchString(e.text) {
				f.mu.Unlock()
				return
			}
		}
		f.mu.Unlock()
	}
	t.Fatalf("no edit in %d matching %s; edits %+v", chat, re, f.edits)
}

// TestPollEndToEnd runs the service with a fake Telegram: an owners' poll
// goes to the owners privately and pinned to the yard chat; two owners of
// one flat vote with buttons (the second confirms the change); closing
// posts the results and the cabinet shows them.
func TestPollEndToEnd(t *testing.T) {
	addr := freeAddr(t)
	env := map[string]string{
		"APP_SECRET": "0123456789abcdef0123456789abcdef", "PUBLIC_URL": "http://localhost:8080",
		"TELEGRAM_BOT_TOKEN": "1:test", "HTTP_ADDR": addr, "DATABASE_PATH": filepath.Join(t.TempDir(), "db.sqlite"),
		"BOOTSTRAP_ADMIN_PHONE": "+380500000001", "LOG_LEVEL": "error",
	}
	tg := &fakeTelegram{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runWith(ctx, func(k string) string { return env[k] }, io.Discard, func(string) (telegram.API, error) { return tg, nil })
	}()
	base := "http://" + addr
	waitUp(t, base+"/healthz")

	admin := &gotgbot.User{Id: 42, FirstName: "Admin", LanguageCode: "en"}
	tg.push(&gotgbot.Message{MessageId: 1, Chat: gotgbot.Chat{Id: 42, Type: "private"}, From: admin,
		Contact: &gotgbot.Contact{PhoneNumber: "380500000001", UserId: 42}})
	tg.waitFor(t, regexp.MustCompile(`/admin`))
	post(t, base+"/api/v1/auth/code", `{"phone":"+380500000001"}`, "", 202)
	code := tg.waitFor(t, regexp.MustCompile(`\b\d{6}\b`))
	cookie := post(t, base+"/api/v1/auth/verify", `{"phone":"+380500000001","code":"`+code+`"}`, "", 200).cookie

	house := mkHouse(t, base, cookie, "1")
	flat5 := premiseID(t, base, house, 5)
	var statuses []struct {
		ID   int64  `json:"id"`
		Code string `json:"code"`
	}
	_ = json.Unmarshal(do(t, "GET", base+"/api/v1/admin/statuses", "", cookie, 200), &statuses)
	owner := statuses[0].ID

	// Two owners of flat 5, invited and activated without Telegram, then linked in the bot.
	people := []gotgbot.User{{Id: 1001, FirstName: "Olena", LanguageCode: "en"}, {Id: 1002, FirstName: "Taras", LanguageCode: "en"}}
	for i, p := range people {
		phone := fmt.Sprintf("+38050000010%d", i+1)
		var created struct {
			Invitation struct{ ID int64 } `json:"invitation"`
		}
		_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/invitations", fmt.Sprintf(`{"phone":%q,"firstName":%q,"lastName":"K","premises":[{"premiseId":%d,"statusId":%d}]}`,
			phone, p.FirstName, flat5, owner), cookie, 201), &created)
		do(t, "POST", fmt.Sprintf("%s/api/v1/admin/invitations/%d/activate", base, created.Invitation.ID), "", cookie, 200)
		tg.push(&gotgbot.Message{MessageId: 10 + int64(i), Chat: gotgbot.Chat{Id: p.Id, Type: "private"}, From: &p,
			Contact: &gotgbot.Contact{PhoneNumber: strings.TrimPrefix(phone, "+"), UserId: p.Id, FirstName: p.FirstName}})
		tg.waitForChat(t, p.Id, regexp.MustCompile(`.`))
	}

	// The yard chat carries the residents label.
	yard := gotgbot.Chat{Id: -1001000000005, Type: "supergroup", Title: "yard"}
	tg.pushUpdate(gotgbot.Update{MyChatMember: &gotgbot.ChatMemberUpdated{Chat: yard, From: *admin, Date: 1764244800,
		OldChatMember: member("left"), NewChatMember: member("member")}})
	var chats []struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		_ = json.Unmarshal(do(t, "GET", base+"/api/v1/admin/chats", "", cookie, 200), &chats)
		if len(chats) == 1 && chats[0].State == "accepted" {
			break
		}
	}
	do(t, "POST", fmt.Sprintf("%s/api/v1/admin/chats/%d/unmute", base, chats[0].ID), "", cookie, 204)
	var label struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/labels", `{"name":"residents","description":""}`, cookie, 201), &label)
	do(t, "PUT", fmt.Sprintf("%s/api/v1/admin/chats/%d/labels", base, chats[0].ID), fmt.Sprintf(`{"labelIds":[%d]}`, label.ID), cookie, 204)

	// Polls start off in a new community.
	do(t, "PUT", base+"/api/v1/admin/modules/polls", `{"enabled":true}`, cookie, 200)
	var poll struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/polls", fmt.Sprintf(`{"question":"Cameras in the yard?","statusIds":[%d],"labelIds":[%d],"endsAt":%q}`,
		owner, label.ID, time.Now().Add(72*time.Hour).UTC().Format(time.RFC3339)), cookie, 201), &poll)
	do(t, "POST", fmt.Sprintf("%s/api/v1/admin/polls/%d/publish", base, poll.ID), "", cookie, 200)

	tg.waitForChat(t, yard.Id, regexp.MustCompile(`Cameras in the yard\?`))
	if n := tg.pinsIn(yard.Id); n != 1 {
		t.Fatalf("pins in the yard = %d", n)
	}
	tg.pressWhenThere(t, people[0].Id, "За", people[0])
	tg.waitEdit(t, people[0].Id, regexp.MustCompile(`Ваш голос: За`))
	tg.pressWhenThere(t, people[1].Id, "Проти", people[1])
	tg.waitEdit(t, people[1].Id, regexp.MustCompile(`вже проголосувала`))
	tg.pressWhenThere(t, people[1].Id, "Так", people[1])
	tg.waitEdit(t, people[1].Id, regexp.MustCompile(`Ваш голос: Проти`))

	do(t, "POST", fmt.Sprintf("%s/api/v1/admin/polls/%d/close", base, poll.ID), "", cookie, 200)
	tg.waitForChat(t, yard.Id, regexp.MustCompile(`(?s)Підсумки.*Проти`))
	tg.waitEdit(t, yard.Id, regexp.MustCompile(`Голосування завершено`))

	var detail struct {
		State  string `json:"state"`
		Result struct {
			Counts []int `json:"counts"`
		} `json:"result"`
	}
	_ = json.Unmarshal(do(t, "GET", fmt.Sprintf("%s/api/v1/admin/polls/%d", base, poll.ID), "", cookie, 200), &detail)
	if detail.State != "closed" || fmt.Sprint(detail.Result.Counts) != "[0 1]" {
		t.Fatalf("poll = %+v", detail)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runWith = %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("runWith did not stop")
	}
}
