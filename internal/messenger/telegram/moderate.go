package telegram

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

var _ domain.Moderator = (*Bot)(nil)

// Telegram reads an until_date closer than 30 s or further than 366 days as forever.
const (
	minUntil = 30 * time.Second
	maxUntil = 366 * 24 * time.Hour
)

// deleteBatch is the most ids deleteMessages takes at once.
const deleteBatch = 100

// untilDate is the until_date to send: 0 (forever) outside the range Telegram
// honours; the penalty worker lifts such penalties itself.
func untilDate(until *time.Time, now time.Time) int64 {
	if until == nil {
		return 0
	}
	if d := until.Sub(now); d <= minUntil || d > maxUntil {
		return 0
	}
	return until.Unix()
}

// chatPermissions maps p; rights outside sending (reactions, invites, …) stay
// as a member has them (Telegram caps them by the chat's defaults), so a
// penalty takes away only what it says.
func chatPermissions(p domain.Permissions) gotgbot.ChatPermissions {
	yes := true
	return gotgbot.ChatPermissions{
		CanSendMessages: p.Messages,
		CanSendAudios:   p.Media, CanSendDocuments: p.Media, CanSendPhotos: p.Media, CanSendVideos: p.Media,
		CanSendVideoNotes: p.Media, CanSendVoiceNotes: p.Media,
		CanSendOtherMessages: p.Other, CanAddWebPagePreviews: p.Previews, CanSendPolls: p.Polls,
		CanReactToMessages: &yes, CanChangeInfo: true, CanInviteUsers: true, CanPinMessages: true, CanManageTopics: &yes, CanEditTag: &yes,
	}
}

func ids(chatID, userID string) (int64, int64, error) {
	c, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return 0, 0, &domain.ModerationError{Kind: domain.ModPermanent, Err: fmt.Errorf("telegram chat id %q: %w", chatID, err)}
	}
	if userID == "" {
		return c, 0, nil
	}
	u, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		return 0, 0, &domain.ModerationError{Kind: domain.ModPermanent, Err: fmt.Errorf("telegram user id %q: %w", userID, err)}
	}
	return c, u, nil
}

func modErr(err error) error {
	if err == nil {
		return nil
	}
	return classifyModeration(err)
}

// Restrict sets what a member may send in a supergroup.
func (b *Bot) Restrict(_ context.Context, chatID, userID string, p domain.Permissions, until *time.Time) error {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return err
	}
	_, err = b.api.RestrictChatMember(c, u, chatPermissions(p), &gotgbot.RestrictChatMemberOpts{
		UseIndependentChatPermissions: true, UntilDate: untilDate(until, time.Now())})
	return modErr(err)
}

// Ban removes a member and keeps them out. Their messages stay: in a supergroup
// a ban only takes away access (whatever the Bot API says of revoke_messages),
// so the penalties delete them with Delete.
func (b *Bot) Ban(_ context.Context, chatID, userID string, until *time.Time) error {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return err
	}
	_, err = b.api.BanChatMember(c, u, &gotgbot.BanChatMemberOpts{UntilDate: untilDate(until, time.Now())})
	return modErr(err)
}

// Unban lifts a ban; it never removes a current member.
func (b *Bot) Unban(_ context.Context, chatID, userID string) error {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return err
	}
	_, err = b.api.UnbanChatMember(c, u, &gotgbot.UnbanChatMemberOpts{OnlyIfBanned: true})
	return modErr(err)
}

// Kick removes a member who may come back by an invite link: a ban lifted at once.
func (b *Bot) Kick(_ context.Context, chatID, userID string) error {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return err
	}
	if _, err := b.api.BanChatMember(c, u, &gotgbot.BanChatMemberOpts{}); err != nil {
		return modErr(err)
	}
	_, err = b.api.UnbanChatMember(c, u, &gotgbot.UnbanChatMemberOpts{})
	return modErr(err)
}

// Delete removes messages in batches; missing ones are skipped by Telegram.
func (b *Bot) Delete(_ context.Context, chatID string, messageIDs []string) error {
	c, _, err := ids(chatID, "")
	if err != nil {
		return err
	}
	msgs := make([]int64, 0, len(messageIDs))
	for _, s := range messageIDs {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return &domain.ModerationError{Kind: domain.ModPermanent, Err: fmt.Errorf("telegram message id %q: %w", s, err)}
		}
		msgs = append(msgs, id)
	}
	for len(msgs) > 0 {
		n := min(len(msgs), deleteBatch)
		if _, err := b.api.DeleteMessages(c, msgs[:n], nil); err != nil {
			return modErr(err)
		}
		msgs = msgs[n:]
	}
	return nil
}

// IsChatAdmin reports whether a user is the chat's owner or an admin.
func (b *Bot) IsChatAdmin(_ context.Context, chatID, userID string) (bool, error) {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return false, err
	}
	m, err := b.api.GetChatMember(c, u, nil)
	if err != nil {
		return false, modErr(err)
	}
	switch m.GetStatus() {
	case "creator", "administrator":
		return true, nil
	}
	return false, nil
}

// classifyModeration sorts a Bot API failure into what the penalty worker should do.
func classifyModeration(err error) *domain.ModerationError {
	var te *gotgbot.TelegramError
	if !errors.As(err, &te) {
		return &domain.ModerationError{Kind: domain.ModRetry, Err: err}
	}
	desc := strings.ToLower(te.Description)
	switch {
	case te.Code == 429:
		var after time.Duration
		if te.ResponseParams != nil {
			after = time.Duration(te.ResponseParams.RetryAfter) * time.Second
		}
		return &domain.ModerationError{Kind: domain.ModRetry, RetryAfter: after, Err: err}
	case te.Code >= 500:
		return &domain.ModerationError{Kind: domain.ModRetry, Err: err}
	case strings.Contains(desc, "is an administrator"), strings.Contains(desc, "chat owner"),
		strings.Contains(desc, "user_admin_invalid"), strings.Contains(desc, "can't restrict self"):
		return &domain.ModerationError{Kind: domain.ModRefused, Err: err}
	case strings.Contains(desc, "not enough rights"), strings.Contains(desc, "chat_admin_required"),
		strings.Contains(desc, "have no rights"):
		return &domain.ModerationError{Kind: domain.ModNoRights, Err: err}
	case strings.Contains(desc, "message can't be deleted"), strings.Contains(desc, "message to delete not found"):
		return &domain.ModerationError{Kind: domain.ModTooOld, Err: err}
	case te.Code == 403, strings.Contains(desc, "chat not found"):
		return &domain.ModerationError{Kind: domain.ModChatGone, Err: err}
	}
	return &domain.ModerationError{Kind: domain.ModPermanent, Err: err}
}
