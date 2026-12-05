package telegram

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// RulesProvider tells the bot which rules page a chat has (the Pages module).
type RulesProvider interface {
	// RulesLink: chatID and threadID are Telegram ids; "" chat is a private chat, "" thread the chat itself.
	RulesLink(ctx context.Context, messenger, chatID, threadID string) (domain.RulesLink, bool, error)
	HasDefault(ctx context.Context) (bool, error)
}

// rulesEvery is how often /rules is answered per chat or topic; calls in between are ignored.
const rulesEvery = time.Minute

// SetRules makes the bot answer /rules; nil turns it off.
func (b *Bot) SetRules(r RulesProvider) {
	b.rulesMu.Lock()
	defer b.rulesMu.Unlock()
	b.rules = r
}

func (b *Bot) rulesProvider() RulesProvider {
	b.rulesMu.Lock()
	defer b.rulesMu.Unlock()
	return b.rules
}

// rulesAllowed reports whether key (chat/thread) may get an answer now, and
// remembers the answer.
func (b *Bot) rulesAllowed(key string) bool {
	b.rulesMu.Lock()
	defer b.rulesMu.Unlock()
	now := b.now()
	if last, ok := b.rulesAt[key]; ok && now.Sub(last) < rulesEvery {
		return false
	}
	if b.rulesAt == nil {
		b.rulesAt = map[string]time.Time{}
	}
	for k, at := range b.rulesAt { // keep the map small
		if now.Sub(at) >= rulesEvery {
			delete(b.rulesAt, k)
		}
	}
	b.rulesAt[key] = now
	return true
}

// handleRules answers /rules with the chat's or topic's rules page; it says
// nothing when there is none or it was asked within the last minute.
func (b *Bot) handleRules(ctx context.Context, m *gotgbot.Message, chatID, threadID string) bool {
	p := b.rulesProvider()
	if p == nil {
		return false
	}
	link, ok, err := p.RulesLink(ctx, Type, chatID, threadID)
	if err != nil {
		b.log.Error("telegram rules link failed", "chat", m.Chat.Id, "err", err)
		return false
	}
	if !ok || !b.rulesAllowed(strconv.FormatInt(m.Chat.Id, 10)+"/"+threadID) {
		return ok
	}
	lang := b.tr.Pick(link.Locale)
	text := b.tr.T(lang, "pages.rules.message", map[string]any{"Title": link.Title}, nil)
	opts := &gotgbot.SendMessageOpts{RequestOpts: &gotgbot.RequestOpts{Timeout: b.sendTimeout}}
	if threadID != "" {
		opts.MessageThreadId, _ = strconv.ParseInt(threadID, 10, 64)
	}
	// Telegram refuses buttons with other than https links.
	if strings.HasPrefix(link.URL, "https://") {
		opts.ReplyMarkup = gotgbot.InlineKeyboardMarkup{InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: b.tr.T(lang, "pages.openRules", nil, nil), Url: link.URL}}}}
	} else {
		text += "\n" + link.URL
	}
	// The chat is moderated, which is processing its members' data: say where the policy is.
	if b.publicURL != "" {
		text += "\n\n" + b.tr.T(lang, "pages.rules.privacy", map[string]any{"URL": b.publicURL + domain.PolicyPath}, nil)
	}
	if _, err := b.api.SendMessage(m.Chat.Id, text, opts); err != nil {
		b.log.Warn("telegram rules answer failed", "chat", m.Chat.Id, "err", err)
	}
	return true
}

// setGroupMenu offers /rules in groups while there is a default rules page,
// and removes the group menu otherwise.
func (b *Bot) setGroupMenu(rules bool) error {
	langs := append([]string{""}, b.tr.Supported()...)
	for _, lang := range langs {
		var err error
		if rules && (lang == "" || slices.Contains(b.tr.Enabled(), lang)) {
			l := lang
			if l == "" {
				l = b.tr.Default()
			}
			_, err = b.api.SetMyCommands([]gotgbot.BotCommand{{Command: "rules", Description: b.tr.T(l, "bot.commands.rules", nil, nil)}},
				&gotgbot.SetMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllGroupChats{}, LanguageCode: lang})
		} else {
			_, err = b.api.DeleteMyCommands(&gotgbot.DeleteMyCommandsOpts{Scope: gotgbot.BotCommandScopeAllGroupChats{}, LanguageCode: lang})
		}
		if err != nil {
			return fmt.Errorf("telegram group menu %q: %w", lang, err)
		}
	}
	return nil
}
