package domain

import (
	"context"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposal kinds of chats and labels.
const (
	ProposalChatLeave   = "chat.leave"
	ProposalLabelDelete = "label.delete"
)

// ChatLeavePayload asks the bot to leave a chat.
type ChatLeavePayload struct {
	ChatID int64 `json:"chat_id"`
}

// LabelDeletePayload asks to delete a label.
type LabelDeletePayload struct {
	LabelID int64 `json:"label_id"`
}

// ChatLeavePreview is the chat the bot would leave.
type ChatLeavePreview struct {
	ChatID int64     `json:"chatId"`
	Title  string    `json:"title"`
	Kind   string    `json:"kind"`
	State  ChatState `json:"state"`
}

// LabelDeletePreview is the label that would go and where it hangs now.
type LabelDeletePreview struct {
	LabelID            int64  `json:"labelId"`
	Name               string `json:"name"`
	Chats              int    `json:"chats"`
	Topics             int    `json:"topics"`
	Users              int    `json:"users"`
	UsedByApplications bool   `json:"usedByApplications"`
}

// ChatProposalKinds are the proposals of chats and labels.
func ChatProposalKinds(chats *ChatService, labels *LabelService, tr *i18n.Bundle) map[string]ProposalKind {
	t := func(lang, id string, data map[string]any) string {
		if tr == nil {
			return id
		}
		return tr.T(lang, id, data, nil)
	}
	return map[string]ProposalKind{
		ProposalChatLeave: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in ChatLeavePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				ch, err := chats.R.Chats.Get(ctx, in.ChatID)
				if err != nil {
					return nil, "", err
				}
				if ch.State == ChatLeft {
					return nil, "", ErrConflict
				}
				return ChatLeavePreview{ChatID: ch.ID, Title: ch.Title, Kind: ch.Kind, State: ch.State},
					t(lang, "proposal.summary.chat_leave", map[string]any{"title": ch.Title}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in ChatLeavePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				return map[string]any{"chat_id": in.ChatID, "left": true}, chats.Leave(ctx, in.ChatID, a)
			},
		},
		ProposalLabelDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in LabelDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				l, err := labels.R.Labels.Get(ctx, in.LabelID)
				if err != nil {
					return nil, "", err
				}
				targets, err := labels.R.Labels.Targets(ctx, l.ID)
				if err != nil {
					return nil, "", err
				}
				n, err := labels.R.Notifications.Get(ctx)
				if err != nil {
					return nil, "", err
				}
				p := LabelDeletePreview{LabelID: l.ID, Name: l.Name,
					UsedByApplications: n.ApplicationsLabelID != nil && *n.ApplicationsLabelID == l.ID}
				for _, tg := range targets {
					switch tg.Type {
					case TargetChat:
						p.Chats++
					case TargetTopic:
						p.Topics++
					case TargetUser:
						p.Users++
					}
				}
				return p, t(lang, "proposal.summary.label_delete", map[string]any{"name": l.Name}), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in LabelDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				return map[string]any{"label_id": in.LabelID, "deleted": true}, labels.Delete(ctx, in.LabelID, a)
			},
		},
	}
}
