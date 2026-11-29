package domain

import (
	"context"
	"strconv"
	"time"
)

// PenaltiesCode is the penalties module's code.
const PenaltiesCode = "penalties"

// PenaltyKind is what a penalty does.
type PenaltyKind string

// Penalty kinds. A delete-only record keeps deletions in the history too.
const (
	PenaltyWarning PenaltyKind = "warning"
	PenaltyMute    PenaltyKind = "mute"     // reads, cannot write
	PenaltyNoMedia PenaltyKind = "no_media" // writes text, no media, stickers or links
	PenaltyKick    PenaltyKind = "kick"
	PenaltyBan     PenaltyKind = "ban"
	PenaltyDelete  PenaltyKind = "delete"
)

// PenaltyState is where a penalty stands in one chat.
type PenaltyState string

// Penalty states of a PenaltyChat.
const (
	PenaltyPending          PenaltyState = "pending" // a /ban waiting for the admin's answer
	PenaltyActive           PenaltyState = "active"
	PenaltyExpired          PenaltyState = "expired"
	PenaltyLifted           PenaltyState = "lifted"             // by an admin
	PenaltyLiftedInTelegram PenaltyState = "lifted_in_telegram" // changed by hand in the messenger
	PenaltyReplaced         PenaltyState = "replaced"           // a newer penalty of the same kind took over
	PenaltyFailed           PenaltyState = "failed"             // the messenger refused
	PenaltyCancelled        PenaltyState = "cancelled"          // a /ban the admin did not confirm
)

// Ways a penalty was issued.
const (
	ViaTelegram = "telegram"
	ViaPanel    = "panel"
)

// Evidence is a copy of the punished message, for admins only. No media files.
type Evidence struct {
	Kind      string    `json:"kind"` // text, photo, video, sticker, voice, document, other
	Text      string    `json:"text"`
	At        time.Time `json:"at"`
	ChatID    int64     `json:"chatId"`
	MessageID string    `json:"messageId"`
}

// Penalty is one decision about one messenger account; where it applies and
// how it stands there is in its PenaltyChat rows.
type Penalty struct {
	ID                             int64
	Kind                           PenaltyKind
	Messenger, ExternalUserID      string
	NameSnapshot, UsernameSnapshot string
	StartsAt                       time.Time
	EndsAt                         *time.Time // as issued; nil = forever, or not timed
	RulesPageID                    *int64     // rule citation (chat rules module); nil in phase 1
	RulesEdition                   *int
	RulesAnchor                    string
	Note                           string
	Evidence                       *Evidence
	IssuedBy                       *int64
	IssuedVia                      string // ViaTelegram | ViaPanel
	SourceChatID                   *int64
	SourceMessageID                string
	ConfirmBy                      *time.Time // set while a /ban waits for the admin's answer
	CreatedAt                      time.Time
}

// PenaltyChat is a penalty in one chat, with its own state and end.
type PenaltyChat struct {
	ID, PenaltyID, ChatID int64
	State                 PenaltyState
	EndsAt                *time.Time
	LiftedBy              *int64
	LiftedAt              *time.Time
	LiftReason            string // admin, expired, telegram, replaced, refused:<kind>
}

// Penalty action operations.
const (
	OpApply  = "apply"
	OpLift   = "lift"
	OpDelete = "delete"
	OpNotify = "notify"
)

// PenaltyAction is one messenger call the worker carries out for a PenaltyChat.
type PenaltyAction struct {
	ID, PenaltyChatID int64
	Op                string
	MessageIDs        []string // for OpDelete
	State             OutboxState
	Attempts          int
	NextAttemptAt     time.Time
	LastError         string
	CreatedAt         time.Time
}

// SeenMember is a messenger account the bot saw writing in a chat.
type SeenMember struct {
	ChatID                    int64
	Messenger, ExternalUserID string
	Name, Username            string
	LastSeenAt                time.Time
}

// PenaltyFilter narrows a penalty listing.
type PenaltyFilter struct {
	Messenger, ExternalUserID string // both or neither
	ActiveOnly                bool   // only penalties with an active or pending chat row
	Limit, Offset             int
}

// PenaltyRepo stores penalties, their chat rows, the action queue, the
// 48-hour message id log and the members seen in chats.
type PenaltyRepo interface {
	Create(ctx context.Context, p *Penalty) error
	Get(ctx context.Context, id int64) (Penalty, error)
	Update(ctx context.Context, p *Penalty) error
	// List returns penalties newest first and the total count.
	List(ctx context.Context, f PenaltyFilter) ([]Penalty, int, error)

	AddChat(ctx context.Context, c *PenaltyChat) error
	UpdateChat(ctx context.Context, c *PenaltyChat) error
	GetChat(ctx context.Context, id int64) (PenaltyChat, error)
	Chats(ctx context.Context, penaltyID int64) ([]PenaltyChat, error)
	// ActiveIn returns the active rows of one person in one chat and, at the
	// same index, their penalties.
	ActiveIn(ctx context.Context, chatID int64, messenger, externalUserID string) ([]PenaltyChat, []Penalty, error)
	// DueExpiries returns active rows whose end has come.
	DueExpiries(ctx context.Context, now time.Time) ([]PenaltyChat, error)
	// DueConfirmations returns penalties whose confirmation time passed while a row is still pending.
	DueConfirmations(ctx context.Context, now time.Time) ([]Penalty, error)
	// AnyActive reports whether any row is active or pending.
	AnyActive(ctx context.Context) (bool, error)

	AddAction(ctx context.Context, a *PenaltyAction) error
	UpdateAction(ctx context.Context, a *PenaltyAction) error
	// DueActions returns pending actions whose time has come, oldest first.
	DueActions(ctx context.Context, now time.Time, limit int) ([]PenaltyAction, error)
	Actions(ctx context.Context, penaltyChatID int64) ([]PenaltyAction, error)

	LogMessage(ctx context.Context, chatID int64, messageID, threadID, fromExternalID string, at time.Time) error
	// RecentMessages returns the ids of one person's messages in a chat since a time, oldest first.
	RecentMessages(ctx context.Context, chatID int64, fromExternalID string, since time.Time) ([]string, error)
	PruneMessages(ctx context.Context, before time.Time) (int, error)

	// SeeMember records or refreshes a member seen in a chat.
	SeeMember(ctx context.Context, m SeenMember) error
	SeenMembers(ctx context.Context, messenger, externalUserID string) ([]SeenMember, error)
}

// Penalty audit actions.
const (
	ActPenaltyIssued           = "penalty.issued"
	ActPenaltyLifted           = "penalty.lifted"
	ActPenaltyExpired          = "penalty.expired"
	ActPenaltyLiftedInTelegram = "penalty.lifted_in_telegram"
	ActPenaltyFailed           = "penalty.failed"
	ActPenaltyMessagesDeleted  = "penalty.messages_deleted"
	ActPenaltyCancelled        = "penalty.cancelled"
)

// PenaltyTarget is the audit target of a penalty.
func PenaltyTarget(id int64) string { return "penalty:" + strconv.FormatInt(id, 10) }
