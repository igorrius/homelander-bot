package telegram

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/domain"
)

var (
	_ domain.ChatAdmitter   = (*Bot)(nil)
	_ domain.ChatMembership = (*Bot)(nil)
	_ domain.ChatRemover    = (*Bot)(nil)
)

// JoinRequests hears about people asking to join a chat (#328).
type JoinRequests interface {
	OnJoinRequest(ctx context.Context, messenger, chatExternalID, userExternalID string, at time.Time, who domain.JoinRequester)
}

// SetJoinRequests sets who hears about join requests; nil: nobody, they wait for the chat's admins.
func (b *Bot) SetJoinRequests(j JoinRequests) { b.joins = j }

// JoinGuard answers the join request queries Telegram sends while the bot is a group's guard (Guard Mode, #334).
type JoinGuard interface {
	OnJoinQuery(ctx context.Context, messenger, chatExternalID, userExternalID, queryID string) bool
}

// SetJoinGuard sets who answers join request queries; nil: each one is queued for the chat's admins at once.
func (b *Bot) SetJoinGuard(g JoinGuard) { b.guard = g }

var _ domain.JoinQueries = (*Bot)(nil)

// Telegram gives the bot 10 seconds to answer a join request query (Bot API, ChatJoinRequest.query_id). Showing the
// form and, should that fail, queueing the request must both fit in them, so each call gets its own share.
const (
	joinFormTimeout   = 5 * time.Second
	joinAnswerTimeout = 3 * time.Second
)

// ShowJoinForm opens url as a Mini App for the person behind a join request query.
func (b *Bot) ShowJoinForm(_ context.Context, queryID, url string) error {
	_, err := b.api.SendChatJoinRequestWebApp(queryID, url, &gotgbot.SendChatJoinRequestWebAppOpts{
		RequestOpts: &gotgbot.RequestOpts{Timeout: joinFormTimeout}})
	return err
}

// AnswerJoinQuery settles a join request query: "queue" leaves the request to the chat's admins.
func (b *Bot) AnswerJoinQuery(_ context.Context, queryID, result string) error {
	_, err := b.api.AnswerChatJoinRequestQuery(queryID, result, &gotgbot.AnswerChatJoinRequestQueryOpts{
		RequestOpts: &gotgbot.RequestOpts{Timeout: joinAnswerTimeout}})
	return err
}

// handleJoinRequest answers a guard's query first (Telegram waits 10 seconds for it), then tells the modules.
func (b *Bot) handleJoinRequest(ctx context.Context, r *gotgbot.ChatJoinRequest) {
	shown := false
	if r.QueryId != "" {
		if b.guard != nil {
			shown = b.guard.OnJoinQuery(ctx, Type, strconv.FormatInt(r.Chat.Id, 10), strconv.FormatInt(r.From.Id, 10), r.QueryId)
		} else if err := b.AnswerJoinQuery(ctx, r.QueryId, domain.JoinQueue); err != nil {
			b.log.Warn("telegram join request query not answered", "err", err)
		}
	}
	if b.joins == nil || r.From.IsBot {
		return
	}
	who := domain.JoinRequester{Name: strings.TrimSpace(r.From.FirstName + " " + r.From.LastName), Username: r.From.Username, FormShown: shown}
	b.joins.OnJoinRequest(ctx, Type, strconv.FormatInt(r.Chat.Id, 10), strconv.FormatInt(r.From.Id, 10), time.Unix(r.Date, 0).UTC(), who)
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

// IsMember reports whether the user is in the chat now: its owner, an admin, a member, or restricted but still in it.
func (b *Bot) IsMember(_ context.Context, chatID, userID string) (bool, error) {
	c, u, err := ids(chatID, userID)
	if err != nil {
		return false, err
	}
	cm, err := b.api.GetChatMember(c, u, nil)
	if err != nil {
		return false, modErr(err)
	}
	m := cm.MergeChatMember()
	switch m.Status {
	case "creator", "administrator", "member":
		return true, nil
	case "restricted":
		return m.IsMember, nil
	}
	return false, nil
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
