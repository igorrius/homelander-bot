package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

// offlineTelegram stands in for the Bot API without a network: it serves queued updates and
// records what the bot sent. Tests and the demo use it.
type offlineTelegram struct {
	username string // "test_bot" when empty
	botAdmin bool   // GetChatMember reports the bot as an administrator that may restrict and delete
	mu       sync.Mutex
	queue    []gotgbot.Update
	sent     []string
	sentTo   []sentMsg
	buttons  []sentMsg // addresses of link buttons, searched by await
	nextID   int64
	pins     []int64 // chats a message was pinned in
	msgSeq   int64   // the last message id given out
	// callbacks are the bot's callback buttons, by the message they are under.
	callbacks []callbackButton
	edits     []sentMsg // texts messages were edited to
	// dumpDir, when set, gets a JSON file for everything the bot sends or edits (and the photo or document it
	// carries): what Telegram would show, for walkthroughs (homelander demo --telegram-dump).
	dumpDir string
	dumpSeq int
}

// dumpButton is one inline button as the dump writes it.
type dumpButton struct {
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
	Data string `json:"data,omitempty"`
}

// dumpEntry is one call the bot made, as the dump writes it.
type dumpEntry struct {
	Seq       int            `json:"seq"`
	Kind      string         `json:"kind"` // message, photo, document, edit, media_edit
	Chat      int64          `json:"chat"`
	Thread    int64          `json:"thread,omitempty"`
	MessageID int64          `json:"messageId,omitempty"`
	Text      string         `json:"text"`
	HTML      bool           `json:"html,omitempty"`
	Buttons   [][]dumpButton `json:"buttons,omitempty"`
	File      string         `json:"file,omitempty"` // the photo or document beside the JSON
}

func dumpKeyboard(markup any) [][]dumpButton {
	kb, ok := markup.(gotgbot.InlineKeyboardMarkup)
	if !ok {
		return nil
	}
	var out [][]dumpButton
	for _, row := range kb.InlineKeyboard {
		var r []dumpButton
		for _, b := range row {
			url := b.Url
			if b.WebApp != nil {
				url = b.WebApp.Url
			}
			r = append(r, dumpButton{Text: b.Text, URL: url, Data: b.CallbackData})
		}
		out = append(out, r)
	}
	return out
}

// readFile reads an uploaded file's name and bytes ("" and nil for a file id or URL).
func readFile(in gotgbot.InputFileOrString) (string, []byte) {
	nf, ok := in.(*gotgbot.FileReader)
	if !ok {
		return "", nil
	}
	data, _ := io.ReadAll(nf.Data)
	return nf.Name, data
}

// dump writes one entry (and its file) when dumpDir is set; the lock is held.
func (f *offlineTelegram) dump(e dumpEntry, name string, data []byte) {
	if f.dumpDir == "" {
		return
	}
	f.dumpSeq++
	e.Seq = f.dumpSeq
	base := fmt.Sprintf("%03d-%s", e.Seq, e.Kind)
	if data != nil {
		e.File = base + filepath.Ext(name)
		_ = os.WriteFile(filepath.Join(f.dumpDir, e.File), data, 0o600)
	}
	raw, _ := json.MarshalIndent(e, "", "  ")
	_ = os.WriteFile(filepath.Join(f.dumpDir, base+".json"), raw, 0o600)
}

type sentMsg struct {
	chat   int64
	thread int64
	text   string
}

// callbackButton is a button the bot answers itself, under message id in chat.
type callbackButton struct {
	chat, id   int64
	text, data string
}

// keep records the callback buttons of a keyboard under message id.
func (f *offlineTelegram) keep(chat, id int64, kb gotgbot.InlineKeyboardMarkup) {
	for _, row := range kb.InlineKeyboard {
		for _, b := range row {
			if b.CallbackData != "" {
				f.callbacks = append(f.callbacks, callbackButton{chat, id, b.Text, b.CallbackData})
			}
		}
	}
}

// NoFloodLimits tells runWith that nothing here limits how fast the bot may send: no Telegram is behind it.
func (f *offlineTelegram) NoFloodLimits() {}

func (f *offlineTelegram) GetMe(*gotgbot.GetMeOpts) (*gotgbot.User, error) {
	name := f.username
	if name == "" {
		name = "test_bot"
	}
	return &gotgbot.User{Id: 1, Username: name, IsBot: true}, nil
}

func (f *offlineTelegram) GetUpdates(*gotgbot.GetUpdatesOpts) ([]gotgbot.Update, error) {
	f.mu.Lock()
	q := f.queue
	f.queue = nil
	f.mu.Unlock()
	if len(q) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	return q, nil
}

func (f *offlineTelegram) SendMessage(chat int64, text string, o *gotgbot.SendMessageOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, text)
	var thread int64
	if o != nil {
		thread = o.MessageThreadId
		// With an https PUBLIC_URL links come as buttons: keep their addresses for await.
		if kb, ok := o.ReplyMarkup.(gotgbot.InlineKeyboardMarkup); ok {
			f.keep(chat, f.msgSeq+1, kb)
			for _, row := range kb.InlineKeyboard {
				for _, b := range row {
					if b.Url != "" {
						f.buttons = append(f.buttons, sentMsg{chat, thread, b.Url})
					}
					if b.WebApp != nil {
						f.buttons = append(f.buttons, sentMsg{chat, thread, b.WebApp.Url})
					}
				}
			}
		}
	}
	f.sentTo = append(f.sentTo, sentMsg{chat, thread, text})
	f.msgSeq++
	if o != nil {
		f.dump(dumpEntry{Kind: "message", Chat: chat, Thread: thread, MessageID: f.msgSeq, Text: text, HTML: o.ParseMode == "HTML",
			Buttons: dumpKeyboard(o.ReplyMarkup)}, "", nil)
	}
	return &gotgbot.Message{MessageId: f.msgSeq, Chat: gotgbot.Chat{Id: chat}}, nil
}

// SendPhoto records a photo as a sent message with its caption, marked "[photo] ".
func (f *offlineTelegram) SendPhoto(chat int64, p gotgbot.InputFileOrString, o *gotgbot.SendPhotoOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	text := "[photo] " + o.Caption
	f.sent = append(f.sent, text)
	f.sentTo = append(f.sentTo, sentMsg{chat, o.MessageThreadId, text})
	f.msgSeq++
	if kb, ok := o.ReplyMarkup.(gotgbot.InlineKeyboardMarkup); ok {
		f.keep(chat, f.msgSeq, kb)
	}
	name, data := readFile(p)
	f.dump(dumpEntry{Kind: "photo", Chat: chat, Thread: o.MessageThreadId, MessageID: f.msgSeq, Text: o.Caption,
		Buttons: dumpKeyboard(o.ReplyMarkup)}, name, data)
	return &gotgbot.Message{MessageId: f.msgSeq, Chat: gotgbot.Chat{Id: chat}}, nil
}

// SendDocument records a file as a sent message with its name, marked "[file] ".
func (f *offlineTelegram) SendDocument(chat int64, d gotgbot.InputFileOrString, o *gotgbot.SendDocumentOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, data := readFile(d)
	text := "[file] " + name
	f.sent = append(f.sent, text)
	f.sentTo = append(f.sentTo, sentMsg{chat, o.MessageThreadId, text})
	f.msgSeq++
	f.dump(dumpEntry{Kind: "document", Chat: chat, Thread: o.MessageThreadId, MessageID: f.msgSeq, Text: o.Caption + "\n[" + name + "]"},
		name, data)
	return &gotgbot.Message{MessageId: f.msgSeq, Chat: gotgbot.Chat{Id: chat}}, nil
}

func (f *offlineTelegram) SetWebhook(string, *gotgbot.SetWebhookOpts) (bool, error) { return true, nil }
func (f *offlineTelegram) DeleteWebhook(*gotgbot.DeleteWebhookOpts) (bool, error)   { return true, nil }

func (f *offlineTelegram) SetMyCommands([]gotgbot.BotCommand, *gotgbot.SetMyCommandsOpts) (bool, error) {
	return true, nil
}
func (f *offlineTelegram) DeleteMyCommands(*gotgbot.DeleteMyCommandsOpts) (bool, error) {
	return true, nil
}
func (f *offlineTelegram) LeaveChat(int64, *gotgbot.LeaveChatOpts) (bool, error) { return true, nil }
func (f *offlineTelegram) PinChatMessage(chat, _ int64, _ *gotgbot.PinChatMessageOpts) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pins = append(f.pins, chat)
	return true, nil
}

// UnpinChatMessage accepts every unpin: the demo keeps no pinned state.
func (f *offlineTelegram) UnpinChatMessage(int64, *gotgbot.UnpinChatMessageOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) SendChatJoinRequestWebApp(string, string, *gotgbot.SendChatJoinRequestWebAppOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) AnswerChatJoinRequestQuery(string, string, *gotgbot.AnswerChatJoinRequestQueryOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) SetChatMemberTag(int64, int64, *gotgbot.SetChatMemberTagOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) GetChatMember(_ int64, user int64, _ *gotgbot.GetChatMemberOpts) (gotgbot.ChatMember, error) {
	if f.botAdmin && user == 1 {
		return gotgbot.ChatMemberAdministrator{User: gotgbot.User{Id: 1, IsBot: true},
			CanRestrictMembers: true, CanDeleteMessages: true, CanPinMessages: true}, nil
	}
	return gotgbot.ChatMemberMember{}, nil
}

func (f *offlineTelegram) RestrictChatMember(int64, int64, gotgbot.ChatPermissions, *gotgbot.RestrictChatMemberOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) BanChatMember(int64, int64, *gotgbot.BanChatMemberOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) UnbanChatMember(int64, int64, *gotgbot.UnbanChatMemberOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) DeleteMessages(int64, []int64, *gotgbot.DeleteMessagesOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) AnswerCallbackQuery(string, *gotgbot.AnswerCallbackQueryOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) EditMessageText(o *gotgbot.EditMessageTextOpts) (*gotgbot.Message, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edits = append(f.edits, sentMsg{o.ChatId, 0, o.Text})
	f.keep(o.ChatId, o.MessageId, o.ReplyMarkup)
	f.dump(dumpEntry{Kind: "edit", Chat: o.ChatId, MessageID: o.MessageId, Text: o.Text, HTML: o.ParseMode == "HTML",
		Buttons: dumpKeyboard(o.ReplyMarkup)}, "", nil)
	return nil, true, nil
}

// EditMessageMedia records a media edit as an edit with its caption, marked "[photo] ".
func (f *offlineTelegram) EditMessageMedia(m gotgbot.InputMedia, o *gotgbot.EditMessageMediaOpts) (*gotgbot.Message, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	caption, name, data := "", "", []byte(nil)
	if ph, ok := m.(gotgbot.InputMediaPhoto); ok {
		caption = ph.Caption
		name, data = readFile(ph.Media)
	}
	f.edits = append(f.edits, sentMsg{o.ChatId, 0, "[photo] " + caption})
	f.keep(o.ChatId, o.MessageId, o.ReplyMarkup)
	f.dump(dumpEntry{Kind: "media_edit", Chat: o.ChatId, MessageID: o.MessageId, Text: caption, Buttons: dumpKeyboard(o.ReplyMarkup)}, name, data)
	return nil, true, nil
}

// pressPoll waits for a vote button of poll id whose text contains label in
// chat and presses it; false when none came in time.
func (f *offlineTelegram) pressPoll(chat, id int64, label string, from gotgbot.User, wait time.Duration) bool {
	prefix := "poll:v:" + strconv.FormatInt(id, 10) + ":"
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		f.mu.Lock()
		var hit *callbackButton
		for i := len(f.callbacks) - 1; i >= 0; i-- {
			if b := f.callbacks[i]; b.chat == chat && strings.HasPrefix(b.data, prefix) && strings.Contains(b.text, label) {
				hit = &b
				break
			}
		}
		f.mu.Unlock()
		if hit != nil {
			f.pushUpdate(gotgbot.Update{CallbackQuery: &gotgbot.CallbackQuery{Id: "cb", From: from, Data: hit.data,
				Message: &gotgbot.Message{MessageId: hit.id, Chat: gotgbot.Chat{Id: chat, Type: "private"}}}})
			return true
		}
	}
	return false
}

// press pushes a press of the newest button under a message in chat whose
// text contains label, from user; false when there is none.
func (f *offlineTelegram) press(chat int64, label string, from gotgbot.User) bool {
	f.mu.Lock()
	var hit *callbackButton
	for i := len(f.callbacks) - 1; i >= 0; i-- {
		if b := f.callbacks[i]; b.chat == chat && strings.Contains(b.text, label) {
			hit = &b
			break
		}
	}
	f.mu.Unlock()
	if hit == nil {
		return false
	}
	f.pushUpdate(gotgbot.Update{CallbackQuery: &gotgbot.CallbackQuery{Id: "cb", From: from, Data: hit.data,
		Message: &gotgbot.Message{MessageId: hit.id, Chat: gotgbot.Chat{Id: chat, Type: "private"}}}})
	return true
}

func (f *offlineTelegram) push(m *gotgbot.Message) { f.pushUpdate(gotgbot.Update{Message: m}) }

func (f *offlineTelegram) pushUpdate(u gotgbot.Update) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	u.UpdateId = f.nextID
	f.queue = append(f.queue, u)
}

// await waits for a message to chat matching re and returns the matched text.
func (f *offlineTelegram) await(chat int64, re *regexp.Regexp, d time.Duration) (string, bool) {
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		f.mu.Lock()
		for _, m := range append(f.sentTo[:len(f.sentTo):len(f.sentTo)], f.buttons...) {
			if m.chat == chat {
				if s := re.FindString(m.text); s != "" {
					f.mu.Unlock()
					return s, true
				}
			}
		}
		f.mu.Unlock()
	}
	return "", false
}

func (f *offlineTelegram) ApproveChatJoinRequest(int64, int64, *gotgbot.ApproveChatJoinRequestOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) DeclineChatJoinRequest(int64, int64, *gotgbot.DeclineChatJoinRequestOpts) (bool, error) {
	return true, nil
}

func (f *offlineTelegram) CreateChatInviteLink(int64, *gotgbot.CreateChatInviteLinkOpts) (*gotgbot.ChatInviteLink, error) {
	return &gotgbot.ChatInviteLink{InviteLink: "https://t.me/+offline"}, nil
}
