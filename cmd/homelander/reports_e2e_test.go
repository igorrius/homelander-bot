package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

// photosIn are the captions of the photos sent to chat, and the media edits there, marked "[photo] ".
func (f *fakeTelegram) photoTexts(chat int64) (sent, edited []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.sentTo {
		if m.chat == chat && strings.HasPrefix(m.text, "[photo] ") {
			sent = append(sent, m.text)
		}
	}
	for _, m := range f.edits {
		if m.chat == chat && strings.HasPrefix(m.text, "[photo] ") {
			edited = append(edited, m.text)
		}
	}
	return sent, edited
}

func (f *fakeTelegram) waitPhotos(t *testing.T, chat int64, sent, edited int) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		s, e := f.photoTexts(chat)
		if len(s) >= sent && len(e) >= edited {
			return
		}
	}
	s, e := f.photoTexts(chat)
	t.Fatalf("photos in %d: sent %q, edited %q; want %d and %d", chat, s, e, sent, edited)
}

// TestReportCardsEndToEnd runs the service with a fake Telegram and the real renderer: an admin posts a poll's
// report card to the yard chat (a PNG with a caption and a button to the poll in the bot), posts it again (the card
// is edited in place), a resident gets the PDF from 📊 Report in the bot, and the admin posts from the bot with the
// confirm step. With HOMELANDER_REPORTS_DUMP set, what the bot sent is written there (the PR walkthrough).
func TestReportCardsEndToEnd(t *testing.T) {
	addr := freeAddr(t)
	env := map[string]string{
		"APP_SECRET": "0123456789abcdef0123456789abcdef", "PUBLIC_URL": "http://localhost:8080",
		"TELEGRAM_BOT_TOKEN": "1:test", "HTTP_ADDR": addr, "DATABASE_PATH": filepath.Join(t.TempDir(), "db.sqlite"),
		"BOOTSTRAP_ADMIN_PHONE": "+380500000001", "LOG_LEVEL": "error",
	}
	tg := &fakeTelegram{dumpDir: os.Getenv("HOMELANDER_REPORTS_DUMP")}
	if tg.dumpDir != "" {
		if err := os.MkdirAll(tg.dumpDir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runWith(ctx, func(k string) string { return env[k] }, io.Discard, func(string) (telegram.API, error) { return tg, nil })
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

	house := mkHouse(t, base, cookie, "1")
	flat5 := premiseID(t, base, house, 5)
	var statuses []struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(do(t, "GET", base+"/api/v1/admin/statuses", "", cookie, 200), &statuses)
	owner := statuses[0].ID
	resident := gotgbot.User{Id: 1001, FirstName: "Olena", LanguageCode: "uk"}
	// Invited with flat 5 and activated without Telegram, then linked in the bot.
	var created struct {
		Invitation struct{ ID int64 } `json:"invitation"`
	}
	_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/invitations", fmt.Sprintf(`{"phone":"+380500000101","firstName":"Olena","lastName":"K","premises":[{"premiseId":%d,"statusId":%d}]}`,
		flat5, owner), cookie, 201), &created)
	do(t, "POST", fmt.Sprintf("%s/api/v1/admin/invitations/%d/activate", base, created.Invitation.ID), "", cookie, 200)
	tg.push(&gotgbot.Message{MessageId: 10, Chat: gotgbot.Chat{Id: resident.Id, Type: "private"}, From: &resident,
		Contact: &gotgbot.Contact{PhoneNumber: "380500000101", UserId: resident.Id, FirstName: "Olena"}})
	tg.waitForChat(t, resident.Id, regexp.MustCompile(`.`))

	yard := gotgbot.Chat{Id: -1001000000005, Type: "supergroup", Title: "Двір"}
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
	_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/labels", `{"name":"мешканці","description":""}`, cookie, 201), &label)
	do(t, "PUT", fmt.Sprintf("%s/api/v1/admin/chats/%d/labels", base, chats[0].ID), fmt.Sprintf(`{"labelIds":[%d]}`, label.ID), cookie, 204)

	// Polls start off in a new community.
	do(t, "PUT", base+"/api/v1/admin/modules/polls", `{"enabled":true}`, cookie, 200)
	var poll struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(do(t, "POST", base+"/api/v1/admin/polls", fmt.Sprintf(`{"question":"Встановити камери у дворі?","statusIds":[%d],"labelIds":[%d],"endsAt":%q}`,
		owner, label.ID, time.Now().Add(72*time.Hour).UTC().Format(time.RFC3339)), cookie, 201), &poll)
	do(t, "POST", fmt.Sprintf("%s/api/v1/admin/polls/%d/publish", base, poll.ID), "", cookie, 200)
	tg.waitForChat(t, yard.Id, regexp.MustCompile(`Встановити камери`))
	tg.pressWhenThere(t, resident.Id, "За", resident)
	tg.waitEdit(t, resident.Id, regexp.MustCompile(`Ваш голос: За`))

	// The admin panel: the dialog's preview, then the card.
	postPath := fmt.Sprintf("%s/api/v1/admin/reports/poll/%d/post", base, poll.ID)
	if pv := string(do(t, "GET", postPath, "", cookie, 200)); !strings.Contains(pv, `"title":"Двір"`) || !strings.Contains(pv, `"cards":0`) {
		t.Fatalf("preview = %s", pv)
	}
	if r := string(do(t, "POST", postPath, `{"pin":false}`, cookie, 200)); r != `{"chats":1,"replaced":0}`+"\n" {
		t.Fatalf("post = %q", r)
	}
	tg.waitPhotos(t, yard.Id, 1, 0)
	if s, _ := tg.photoTexts(yard.Id); !strings.HasPrefix(s[0], "[photo] 📊 Встановити камери у дворі?\nЯвка 100% (1 з 1)") {
		t.Fatalf("caption = %q", s[0])
	}
	// Again, pinned: the card is replaced in place.
	if r := string(do(t, "POST", postPath, `{"pin":true}`, cookie, 200)); r != `{"chats":1,"replaced":1}`+"\n" {
		t.Fatalf("repost = %q", r)
	}
	tg.waitPhotos(t, yard.Id, 1, 1)
	if s, _ := tg.photoTexts(yard.Id); len(s) != 1 {
		t.Fatalf("a repost sent a new card: %q", s)
	}

	// The resident: 📊 Report under the ballot sends the open PDF privately.
	tg.pressWhenThere(t, resident.Id, "📊 Звіт", resident)
	tg.waitForChat(t, resident.Id, regexp.MustCompile(fmt.Sprintf(`\[file\] poll-%d-report-open\.pdf`, poll.ID)))
	if tg.dumpDir != "" {
		pdfs, _ := filepath.Glob(filepath.Join(tg.dumpDir, "*-document.pdf"))
		if len(pdfs) == 0 {
			t.Fatal("no PDF in the dump")
		}
		if raw, _ := os.ReadFile(pdfs[len(pdfs)-1]); !bytes.HasPrefix(raw, []byte("%PDF")) {
			t.Fatal("the dumped document is not a PDF")
		}
	}

	// The admin in the bot: the poll's card (no ballot: the admin does not vote), 📣, the confirm step, post.
	tg.push(&gotgbot.Message{MessageId: 2, Chat: gotgbot.Chat{Id: 42, Type: "private"}, From: admin, Text: fmt.Sprintf("/start poll_%d", poll.ID)})
	tg.pressWhenThere(t, 42, "📣 Звіт у чати", *admin)
	tg.waitForChat(t, 42, regexp.MustCompile(`Надіслати картку звіту:`))
	tg.pressWhenThere(t, 42, "📌 Надіслати й закріпити", *admin)
	tg.waitEdit(t, 42, regexp.MustCompile(`Картку звіту надіслано: 1 адресат`))
	tg.waitPhotos(t, yard.Id, 1, 2)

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
