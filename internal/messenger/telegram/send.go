package telegram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Send posts m to a chat or a forum topic; failures are *domain.SendError.
func (b *Bot) Send(_ context.Context, to domain.Destination, m domain.OutMessage) (domain.SentMessage, error) {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return domain.SentMessage{}, &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	var thread int64
	if to.ThreadID != "" {
		if thread, err = strconv.ParseInt(to.ThreadID, 10, 64); err != nil {
			return domain.SentMessage{}, &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram thread id %q: %w", to.ThreadID, err)}
		}
	}
	var markup gotgbot.ReplyMarkup
	if kb, ok := keyboard(m); ok {
		markup = kb
	}
	if m.AskPhone != "" {
		markup = contactKeyboard(m.AskPhone)
	}
	var reply *gotgbot.ReplyParameters
	if id, err := strconv.ParseInt(m.ReplyTo, 10, 64); err == nil {
		reply = &gotgbot.ReplyParameters{MessageId: id, AllowSendingWithoutReply: true}
	}
	var msg *gotgbot.Message
	if m.Document != nil {
		// A PDF of the file store (#499): a document with a plain caption and the buttons.
		doc := gotgbot.InputFileByReader(m.Document.Name, bytes.NewReader(m.Document.Data))
		msg, err = b.api.SendDocument(chatID, doc, &gotgbot.SendDocumentOpts{Caption: m.Text, MessageThreadId: thread, ReplyMarkup: markup, ReplyParameters: reply,
			DisableNotification: m.Silent, RequestOpts: &gotgbot.RequestOpts{Timeout: FileTimeout}})
	} else if m.Image != nil {
		// The text is a plain caption, like a plain message: no parse mode.
		photo := gotgbot.InputFileByReader(photoName(m.Image.ContentType), bytes.NewReader(m.Image.Data))
		msg, err = b.api.SendPhoto(chatID, photo, &gotgbot.SendPhotoOpts{Caption: m.Text, MessageThreadId: thread, ReplyMarkup: markup, ReplyParameters: reply,
			DisableNotification: m.Silent, RequestOpts: &gotgbot.RequestOpts{Timeout: b.photoTimeout}})
	} else {
		msg, err = b.api.SendMessage(chatID, m.Text, &gotgbot.SendMessageOpts{MessageThreadId: thread, ReplyMarkup: markup, ReplyParameters: reply,
			ParseMode: parseMode(m), DisableNotification: m.Silent, RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}})
	}
	if err != nil {
		return domain.SentMessage{}, classify(err)
	}
	var sent domain.SentMessage
	if msg != nil {
		sent.ID = strconv.FormatInt(msg.MessageId, 10)
	}
	if m.Pin && msg != nil {
		if _, err := b.api.PinChatMessage(chatID, msg.MessageId, &gotgbot.PinChatMessageOpts{DisableNotification: true,
			RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
			// A refusal is Telegram's answer; anything else may have pinned it.
			var te *gotgbot.TelegramError
			return sent, &domain.SendError{Kind: domain.SendSentWarning, MaybePinned: !errors.As(err, &te), Err: fmt.Errorf("pin: %w", err)}
		}
	}
	return sent, nil
}

// keyboard builds the inline keyboard of m: its Keyboard rows, or one row
// per button. false when there are no buttons.
func keyboard(m domain.OutMessage) (gotgbot.InlineKeyboardMarkup, bool) {
	rows := m.Keyboard
	if rows == nil {
		for _, btn := range m.Buttons {
			rows = append(rows, []domain.LinkButton{btn})
		}
	}
	kb := gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{}}
	for _, row := range rows {
		r := make([]gotgbot.InlineKeyboardButton, 0, len(row))
		for _, btn := range row {
			b := gotgbot.InlineKeyboardButton{Text: btn.Text, Url: btn.URL}
			switch {
			case btn.WebApp != "":
				b.Url, b.WebApp = "", &gotgbot.WebAppInfo{Url: btn.WebApp}
			case btn.URL == "":
				b.CallbackData = btn.Data
			}
			r = append(r, b)
		}
		kb.InlineKeyboard = append(kb.InlineKeyboard, r)
	}
	return kb, len(kb.InlineKeyboard) > 0
}

func parseMode(m domain.OutMessage) string {
	if m.HTML {
		return "HTML"
	}
	return ""
}

// Edit replaces the text and buttons of a message the bot sent; a message
// without buttons loses the ones it had. "Not modified" is no error.
func (b *Bot) Edit(_ context.Context, to domain.Destination, messageID string, m domain.OutMessage) error {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	id, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram message id %q: %w", messageID, err)}
	}
	kb, _ := keyboard(m)
	if _, _, err := b.api.EditMessageText(&gotgbot.EditMessageTextOpts{ChatId: chatID, MessageId: id, Text: m.Text,
		ParseMode: parseMode(m), ReplyMarkup: kb, RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
		var te *gotgbot.TelegramError
		if errors.As(err, &te) && strings.Contains(strings.ToLower(te.Description), "message is not modified") {
			return nil
		}
		return classify(err)
	}
	return nil
}

var (
	_ domain.MediaEditor = (*Bot)(nil)
	_ domain.Pinner      = (*Bot)(nil)
)

// EditMedia replaces the picture, plain caption and buttons of a photo the
// bot sent (editMessageMedia). "Not modified" is no error; a message that is
// gone or may not be edited any more is SendPermanent, so the outbox can
// send it anew.
func (b *Bot) EditMedia(_ context.Context, to domain.Destination, messageID string, m domain.OutMessage) error {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	id, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram message id %q: %w", messageID, err)}
	}
	kb, _ := keyboard(m)
	var media gotgbot.InputMedia
	switch {
	case m.Document != nil:
		media = gotgbot.InputMediaDocument{Media: gotgbot.InputFileByReader(m.Document.Name, bytes.NewReader(m.Document.Data)), Caption: m.Text}
	case m.Image != nil:
		media = gotgbot.InputMediaPhoto{Media: gotgbot.InputFileByReader(photoName(m.Image.ContentType), bytes.NewReader(m.Image.Data)),
			Caption: m.Text}
	default:
		return &domain.SendError{Kind: domain.SendPermanent, Err: errors.New("a media edit without a picture")}
	}
	if _, _, err := b.api.EditMessageMedia(media, &gotgbot.EditMessageMediaOpts{ChatId: chatID, MessageId: id, ReplyMarkup: kb,
		RequestOpts: &gotgbot.RequestOpts{Timeout: b.photoTimeout}}); err != nil {
		var te *gotgbot.TelegramError
		if errors.As(err, &te) && strings.Contains(strings.ToLower(te.Description), "message is not modified") {
			return nil
		}
		return classify(err)
	}
	return nil
}

// Pin pins a message the bot sent earlier, without a notification.
func (b *Bot) Pin(_ context.Context, to domain.Destination, messageID string) error {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	id, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram message id %q: %w", messageID, err)}
	}
	if _, err := b.api.PinChatMessage(chatID, id, &gotgbot.PinChatMessageOpts{DisableNotification: true,
		RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
		return classify(err)
	}
	return nil
}

// Unpin unpins a message the bot pinned; nil when it is already gone.
func (b *Bot) Unpin(_ context.Context, to domain.Destination, messageID string) error {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	id, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram message id %q: %w", messageID, err)}
	}
	if _, err := b.api.UnpinChatMessage(chatID, &gotgbot.UnpinChatMessageOpts{MessageId: &id,
		RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
		var te *gotgbot.TelegramError
		if errors.As(err, &te) {
			desc := strings.ToLower(te.Description)
			// The message is gone (deleted, or an id Telegram no longer knows)
			// or already not pinned: there is nothing left to unpin.
			for _, gone := range []string{"message to unpin not found", "message not found", "message_id_invalid", "message is not modified"} {
				if strings.Contains(desc, gone) {
					return nil
				}
			}
		}
		return classify(err)
	}
	return nil
}

var _ domain.FileSender = (*Bot)(nil)

// SendFile posts a document to a chat, a forum topic or a person; failures
// are *domain.SendError.
func (b *Bot) SendFile(_ context.Context, to domain.Destination, f domain.OutFile) error {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	var thread int64
	if to.ThreadID != "" {
		if thread, err = strconv.ParseInt(to.ThreadID, 10, 64); err != nil {
			return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram thread id %q: %w", to.ThreadID, err)}
		}
	}
	_, err = b.api.SendDocument(chatID, gotgbot.InputFileByReader(f.Name, f.Data), &gotgbot.SendDocumentOpts{
		Caption: f.Caption, MessageThreadId: thread, RequestOpts: &gotgbot.RequestOpts{Timeout: FileTimeout}})
	if err != nil {
		return classify(err)
	}
	return nil
}

// photoName is the file name a photo is uploaded under; Telegram looks at
// its extension.
func photoName(contentType string) string {
	switch contentType {
	case "image/png":
		return "photo.png"
	case "image/webp":
		return "photo.webp"
	case "image/gif":
		return "photo.gif"
	}
	return "photo.jpg"
}

// LeaveChat makes the bot leave a chat; nil when it is already not there.
func (b *Bot) LeaveChat(_ context.Context, chatID string) error {
	id, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return fmt.Errorf("telegram chat id %q: %w", chatID, err)
	}
	if _, err := b.api.LeaveChat(id, nil); err != nil {
		if se := classify(err); se.Kind == domain.SendChatGone {
			return nil
		}
		return err
	}
	return nil
}

// timedOut reports whether a request was cut off by its timeout.
func timedOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

// classify sorts a Bot API failure into what the outbox should do.
func classify(err error) *domain.SendError {
	var te *gotgbot.TelegramError
	if !errors.As(err, &te) {
		if timedOut(err) {
			// The request may have reached Telegram before we stopped
			// waiting: no quick resend that would post it twice.
			return &domain.SendError{Kind: domain.SendRetry, RetryAfter: AmbiguousRetry,
				Err: fmt.Errorf("timed out, Telegram may have posted it already: %w", err)}
		}
		return &domain.SendError{Kind: domain.SendRetry, Err: err}
	}
	desc := strings.ToLower(te.Description)
	switch {
	case te.ResponseParams != nil && te.ResponseParams.MigrateToChatId != 0:
		return &domain.SendError{Kind: domain.SendChatMoved, NewChatID: strconv.FormatInt(te.ResponseParams.MigrateToChatId, 10), Err: err}
	case te.Code == 429:
		var after time.Duration
		if te.ResponseParams != nil {
			after = time.Duration(te.ResponseParams.RetryAfter) * time.Second
		}
		return &domain.SendError{Kind: domain.SendRetry, RetryAfter: after, Err: err}
	case te.Code >= 500:
		return &domain.SendError{Kind: domain.SendRetry, Err: err}
	case te.Code == 403, strings.Contains(desc, "chat not found"):
		return &domain.SendError{Kind: domain.SendChatGone, Err: err}
	case strings.Contains(desc, "message thread not found"), strings.Contains(desc, "topic_deleted"):
		return &domain.SendError{Kind: domain.SendThreadGone, Err: err}
	}
	return &domain.SendError{Kind: domain.SendPermanent, Err: err}
}

// DeleteSent deletes a message the bot sent; nil also when it is already gone
// (deleteMessages skips messages it cannot find). A message older than 48
// hours, or one the bot may not delete, is a SendPermanent *SendError.
func (b *Bot) DeleteSent(_ context.Context, to domain.Destination, messageID string) error {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	id, err := strconv.ParseInt(messageID, 10, 64)
	if err != nil {
		return &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram message id %q: %w", messageID, err)}
	}
	if _, err := b.api.DeleteMessages(chatID, []int64{id}, &gotgbot.DeleteMessagesOpts{
		RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}); err != nil {
		return classify(err)
	}
	return nil
}

// TagMember gives a regular member of a group the member tag tag (Bot API
// 9.5), unless they have one already: getChatMember is read first, and an
// admin, the owner, someone who left or anyone with a tag other than replace
// (when not empty) is left as they are (false), as is a member whose tag is
// tag already. The bot needs the admin right to manage tags; without it Telegram
// refuses and the result is a SendPermanent *SendError.
func (b *Bot) TagMember(_ context.Context, to domain.Destination, member, tag, replace string) (bool, error) {
	chatID, err := strconv.ParseInt(to.ChatID, 10, 64)
	if err != nil {
		return false, &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram chat id %q: %w", to.ChatID, err)}
	}
	userID, err := strconv.ParseInt(member, 10, 64)
	if err != nil {
		return false, &domain.SendError{Kind: domain.SendPermanent, Err: fmt.Errorf("telegram user id %q: %w", member, err)}
	}
	req := &gotgbot.RequestOpts{Timeout: b.sendTimeout}
	cm, err := b.api.GetChatMember(chatID, userID, &gotgbot.GetChatMemberOpts{RequestOpts: req})
	if err != nil {
		return false, classify(err)
	}
	m := cm.MergeChatMember()
	if (m.Status != "member" && m.Status != "restricted") || m.Tag == tag || (m.Tag != "" && (replace == "" || m.Tag != replace)) {
		return false, nil
	}
	if _, err := b.api.SetChatMemberTag(chatID, userID, &gotgbot.SetChatMemberTagOpts{Tag: tag, RequestOpts: req}); err != nil {
		return false, classify(err)
	}
	return true, nil
}
