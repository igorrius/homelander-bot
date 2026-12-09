package telegram

import (
	"context"
	"strconv"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

var _ domain.ChatAdmitter = (*Bot)(nil)

// JoinRequests hears about people asking to join a chat (#328).
type JoinRequests interface {
	OnJoinRequest(ctx context.Context, messenger, chatExternalID, userExternalID string, at time.Time)
}

// SetJoinRequests sets who hears about join requests; nil: nobody, they wait for the chat's admins.
func (b *Bot) SetJoinRequests(j JoinRequests) { b.joins = j }

func (b *Bot) handleJoinRequest(ctx context.Context, r *gotgbot.ChatJoinRequest) {
	if b.joins == nil || r.From.IsBot {
		return
	}
	b.joins.OnJoinRequest(ctx, Type, strconv.FormatInt(r.Chat.Id, 10), strconv.FormatInt(r.From.Id, 10), time.Unix(r.Date, 0).UTC())
}

// ApproveJoin lets a person who asked to join into the chat.
func (b *Bot) ApproveJoin(_ context.Context, chatID, userID string) error {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return err
	}
	_, err = b.api.ApproveChatJoinRequest(c, u, nil)
	return modErr(err)
}

// DeclineJoin turns a person's request to join down.
func (b *Bot) DeclineJoin(_ context.Context, chatID, userID string) error {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return err
	}
	_, err = b.api.DeclineChatJoinRequest(c, u, nil)
	return modErr(err)
}

// InviteLink makes a link that lets one person in until expires.
func (b *Bot) InviteLink(_ context.Context, chatID, name string, expires time.Time) (string, error) {
	c, _, err := ids(chatID, "")
	if err != nil {
		return "", err
	}
	l, err := b.api.CreateChatInviteLink(c, &gotgbot.CreateChatInviteLinkOpts{Name: name, ExpireDate: expires.Unix(), MemberLimit: 1})
	if err != nil {
		return "", modErr(err)
	}
	return l.InviteLink, nil
}
