package telegram

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type buttonRoute struct {
	prefix  string
	h       domain.ButtonHandler
	busyKey string
}

type startRoute struct {
	prefix string
	h      domain.StartHandler
}

type commandRoute struct {
	name string
	h    domain.CommandHandler
}

// HandleButtons routes presses whose data starts with prefix to h. With a
// busyKey the message first turns into that text, without buttons, so it
// cannot be pressed again while h works. Set it before the bot runs.
func (b *Bot) HandleButtons(prefix string, h domain.ButtonHandler, busyKey string) {
	b.buttons = append(b.buttons, buttonRoute{prefix, h, busyKey})
}

// HandleStart routes "/start <payload>" with a payload starting with prefix to h.
func (b *Bot) HandleStart(prefix string, h domain.StartHandler) {
	b.starts = append(b.starts, startRoute{prefix, h})
}

// HandleText offers private texts that are not commands to h, before the penalties' appeal.
func (b *Bot) HandleText(h domain.TextHandler) {
	b.texts = append(b.texts, h)
}

// HandleDynamicCommands offers h the private commands no route takes, and adds h's commands to each person's menu.
func (b *Bot) HandleDynamicCommands(h domain.DynamicCommandHandler) {
	b.dynamic = append(b.dynamic, h)
}

// HandleCommand routes the private command /name to h.
func (b *Bot) HandleCommand(name string, h domain.CommandHandler) {
	b.commands = append(b.commands, commandRoute{name, h})
}

// routeButton answers a press a routed handler owns; false when none does.
func (b *Bot) routeButton(ctx context.Context, q *gotgbot.CallbackQuery) bool {
	var route *buttonRoute
	for i := range b.buttons {
		if strings.HasPrefix(q.Data, b.buttons[i].prefix) {
			route = &b.buttons[i]
			break
		}
	}
	if route == nil {
		return false
	}
	m := callbackMessage(q)
	busy := ""
	if bb, ok := route.h.(domain.ButtonBusy); ok {
		busy = bb.BusyText(ctx, Type, strconv.FormatInt(q.From.Id, 10), q.Data)
	} else if route.busyKey != "" {
		busy = b.tr.T(b.tr.Pick(q.From.LanguageCode), route.busyKey, nil, nil)
	}
	if m != nil && busy != "" {
		b.editRaw(m, &gotgbot.EditMessageTextOpts{Text: busy})
	}
	msgID := ""
	if m != nil {
		msgID = strconv.FormatInt(m.MessageId, 10)
	}
	reply, err := route.h.OnButton(ctx, Type, strconv.FormatInt(q.From.Id, 10), msgID, q.Data)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			b.log.Warn("telegram button not handled", "data", q.Data, "err", err)
		}
		reply = domain.ButtonReply{Keep: true}
	}
	if _, err := b.api.AnswerCallbackQuery(q.Id, &gotgbot.AnswerCallbackQueryOpts{Text: reply.Toast}); err != nil {
		b.log.Warn("telegram callback not answered", "err", err)
	}
	switch {
	case m == nil:
	case reply.Keep:
		if busy != "" { // put back what the busy text replaced
			opts := &gotgbot.EditMessageTextOpts{Text: m.Text, Entities: m.Entities}
			if m.ReplyMarkup != nil {
				opts.ReplyMarkup = *m.ReplyMarkup
			}
			b.editRaw(m, opts)
		}
	default:
		kb, _ := keyboard(domain.OutMessage{Keyboard: reply.Keyboard})
		b.editRaw(m, &gotgbot.EditMessageTextOpts{Text: reply.Text, ParseMode: parseMode(domain.OutMessage{HTML: reply.HTML}),
			ReplyMarkup: kb})
	}
	return true
}

// editRaw edits the message a button was pressed under; "not modified" is fine.
func (b *Bot) editRaw(m *gotgbot.Message, o *gotgbot.EditMessageTextOpts) {
	o.ChatId, o.MessageId = m.Chat.Id, m.MessageId
	o.RequestOpts = &gotgbot.RequestOpts{Timeout: b.sendTimeout}
	if _, _, err := b.api.EditMessageText(o); err != nil {
		var te *gotgbot.TelegramError
		if !errors.As(err, &te) || !strings.Contains(strings.ToLower(te.Description), "message is not modified") {
			b.log.Warn("telegram button message not edited", "err", err)
		}
	}
}

func callbackMessage(q *gotgbot.CallbackQuery) *gotgbot.Message {
	switch v := q.Message.(type) {
	case gotgbot.Message:
		return &v
	case *gotgbot.Message:
		return v
	}
	return nil
}

// routeStart offers "/start <payload>" to its handler; true when it was taken.
func (b *Bot) routeStart(ctx context.Context, m *gotgbot.Message) bool {
	payload, ok := strings.CutPrefix(m.Text, "/start ")
	if !ok {
		return false
	}
	payload = strings.TrimSpace(payload)
	for _, r := range b.starts {
		if !strings.HasPrefix(payload, r.prefix) {
			continue
		}
		taken, err := r.h.OnStart(ctx, Type, strconv.FormatInt(m.From.Id, 10), strconv.FormatInt(m.Chat.Id, 10), payload)
		if err != nil {
			b.log.Warn("telegram start payload not handled", "payload", payload, "err", err)
		}
		return taken && err == nil
	}
	return false
}

// routeCommand runs a routed private command; handled is false when the
// text is none of them, taken false when its handler did not take it.
func (b *Bot) routeCommand(ctx context.Context, m *gotgbot.Message) (handled, taken bool) {
	for _, r := range b.commands {
		if !b.isCommand(m.Text, r.name) {
			continue
		}
		ok, err := r.h.OnCommand(ctx, Type, strconv.FormatInt(m.From.Id, 10), strconv.FormatInt(m.Chat.Id, 10))
		if err != nil {
			b.log.Warn("telegram command not handled", "command", r.name, "err", err)
		}
		return true, ok && err == nil
	}
	name, ok := b.commandName(m.Text)
	if !ok {
		return false, false
	}
	for _, h := range b.dynamic {
		ok, err := h.OnDynamicCommand(ctx, Type, strconv.FormatInt(m.From.Id, 10), strconv.FormatInt(m.Chat.Id, 10), name)
		if err != nil {
			b.log.Warn("telegram command not handled", "command", name, "err", err)
			return true, false
		}
		if ok {
			return true, true
		}
	}
	return false, false
}

// commandName is the command of a text ("/board" or "/board@thisbot"), lowercased; false for any other text.
func (b *Bot) commandName(text string) (string, bool) {
	word, _, _ := strings.Cut(text, " ")
	name, ok := strings.CutPrefix(word, "/")
	if !ok || name == "" {
		return "", false
	}
	if n, at, found := strings.Cut(name, "@"); found {
		if !strings.EqualFold(at, b.username) {
			return "", false
		}
		name = n
	}
	return strings.ToLower(name), true
}

// menuCommandsFor are the routed commands in u's menu now.
func (b *Bot) menuCommandsFor(ctx context.Context, lang string, u domain.User) []gotgbot.BotCommand {
	var out []gotgbot.BotCommand
	for _, r := range b.commands {
		if r.h.InMenuFor(ctx, u) {
			out = append(out, gotgbot.BotCommand{Command: r.name, Description: b.tr.T(lang, "bot.commands."+r.name, nil, nil)})
		}
	}
	for _, h := range b.dynamic {
		for _, c := range h.MenuCommands(ctx, u) {
			out = append(out, gotgbot.BotCommand{Command: c.Name, Description: c.Description})
		}
	}
	return out
}
