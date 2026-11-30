package main

import (
	"regexp"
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
}

type sentMsg struct {
	chat   int64
	thread int64
	text   string
}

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
			for _, row := range kb.InlineKeyboard {
				for _, b := range row {
					if b.Url != "" {
						f.buttons = append(f.buttons, sentMsg{chat, thread, b.Url})
					}
				}
			}
		}
	}
	f.sentTo = append(f.sentTo, sentMsg{chat, thread, text})
	return &gotgbot.Message{}, nil
}

// SendPhoto records a photo as a sent message with its caption, marked "[photo] ".
func (f *offlineTelegram) SendPhoto(chat int64, _ gotgbot.InputFileOrString, o *gotgbot.SendPhotoOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	text := "[photo] " + o.Caption
	f.sent = append(f.sent, text)
	f.sentTo = append(f.sentTo, sentMsg{chat, o.MessageThreadId, text})
	return &gotgbot.Message{}, nil
}

// SendDocument records a file as a sent message with its name, marked "[file] ".
func (f *offlineTelegram) SendDocument(chat int64, d gotgbot.InputFileOrString, o *gotgbot.SendDocumentOpts) (*gotgbot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name := ""
	if nf, ok := d.(*gotgbot.FileReader); ok {
		name = nf.Name
	}
	text := "[file] " + name
	f.sent = append(f.sent, text)
	f.sentTo = append(f.sentTo, sentMsg{chat, o.MessageThreadId, text})
	return &gotgbot.Message{}, nil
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

func (f *offlineTelegram) EditMessageText(*gotgbot.EditMessageTextOpts) (*gotgbot.Message, bool, error) {
	return nil, true, nil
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
