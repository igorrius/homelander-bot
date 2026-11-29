package telegram

import (
	"context"
	"strconv"

	"github.com/PaulSonOfLars/gotgbot/v2"
)

// Callbacks answers buttons pressed under the bot's private texts.
type Callbacks interface {
	// OnCallback returns the short answer to show; an error means nothing to say.
	OnCallback(ctx context.Context, messenger, fromExternalID, data string) (string, error)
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
