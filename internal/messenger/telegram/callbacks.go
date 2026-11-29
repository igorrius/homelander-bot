package telegram

import (
	"context"
	"strconv"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Callbacks answers buttons pressed under the bot's private texts.
type Callbacks interface {
	// OnCallback returns the short answer to show; an error means nothing to say.
	OnCallback(ctx context.Context, messenger, fromExternalID, data string) (string, error)
	// OnPenaltiesCommand answers /penalties in a private chat; ErrForbidden
	// for someone who may not use it.
	OnPenaltiesCommand(ctx context.Context, messenger, fromExternalID string) error
	// OnPrivateText offers a private text that is not a command (an appeal
	// the bot waits for); false = not taken, answer as usual.
	OnPrivateText(ctx context.Context, messenger, fromExternalID, text string) (bool, error)
}

// SetCallbacks sets who answers pressed buttons.
func (b *Bot) SetCallbacks(c Callbacks) { b.callbacks = c }

// handleCallback answers a pressed button and, when there is an answer,
// writes it under the message and removes the buttons so it is not pressed twice.
func (b *Bot) handleCallback(ctx context.Context, q *gotgbot.CallbackQuery) {
	var answer string
	if b.callbacks != nil {
		var err error
		answer, err = b.callbacks.OnCallback(ctx, Type, strconv.FormatInt(q.From.Id, 10), q.Data)
		if err != nil {
			b.log.Warn("telegram callback not handled", "data", q.Data, "err", err)
			answer = ""
		}
	}
	if _, err := b.api.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{Text: answer}); err != nil {
		b.log.Warn("telegram callback not answered", "err", err)
	}
	var m *gotgbot.Message
	switch v := q.Message.(type) {
	case gotgbot.Message:
		m = &v
	case *gotgbot.Message:
		m = v
	}
	if answer == "" || m == nil {
		return
	}
	text := m.Text + "\n\n" + answer
	if _, _, err := b.api.EditMessageText(&gotgbot.EditMessageTextOpts{ChatId: m.Chat.Id, MessageId: m.MessageId, Text: text}); err != nil {
		b.log.Warn("telegram callback message not edited", "err", err)
	}
}

// Members hears about member changes made by hand in a chat.
type Members interface {
	MemberChanged(ctx context.Context, messenger, chatExternalID, userExternalID, byExternalID string, now domain.Permissions, banned bool) error
}

// SetMembers sets who hears about member changes.
func (b *Bot) SetMembers(m Members) { b.members = m }

// handleChatMember reports a member change somebody else made; the bot's own
// changes are ours already. A member who left says nothing about rights.
func (b *Bot) handleChatMember(ctx context.Context, u *gotgbot.ChatMemberUpdated) {
	if b.members == nil || u.From.Id == b.botID || u.Chat.Type == "private" {
		return
	}
	m := u.NewChatMember.MergeChatMember()
	var (
		now    domain.Permissions
		banned bool
	)
	switch m.Status {
	case "creator", "administrator", "member":
		now = domain.AllPermissions
	case "restricted":
		now = domain.Permissions{Messages: m.CanSendMessages, Other: m.CanSendOtherMessages, Previews: m.CanAddWebPagePreviews,
			Polls: m.CanSendPolls, Media: m.CanSendPhotos || m.CanSendVideos || m.CanSendDocuments || m.CanSendAudios}
	case "kicked":
		banned = true
	case "left":
		// Unbanned by hand: kicked → left. Any other leaving says nothing about rights.
		if u.OldChatMember.GetStatus() != "kicked" {
			return
		}
		now = domain.AllPermissions
	default:
		return
	}
	err := b.members.MemberChanged(ctx, Type, strconv.FormatInt(u.Chat.Id, 10), strconv.FormatInt(m.User.Id, 10),
		strconv.FormatInt(u.From.Id, 10), now, banned)
	if err != nil {
		b.log.Error("telegram member change not recorded", "chat", u.Chat.Id, "err", err)
	}
}
