package domain

import (
	"context"
	"time"
)

// ChatState is where a chat stands with the system.
type ChatState string

// Chat states: new (the bot is there, nobody confirmed it), accepted (receives
// messages), left (the bot is not there any more).
const (
	ChatNew      ChatState = "new"
	ChatAccepted ChatState = "accepted"
	ChatLeft     ChatState = "left"
)

// Chat kinds and bot statuses as stored.
const (
	ChatKindGroup      = "group"
	ChatKindSupergroup = "supergroup"
	ChatKindChannel    = "channel"

	BotMember        = "member"
	BotAdministrator = "administrator"
	BotRestricted    = "restricted"
	BotUnknown       = "unknown"
)

// ChatInfo is what a messenger reports about a chat.
type ChatInfo struct {
	Messenger, ExternalID, Kind, Title string
	IsForum                            bool
}

// BotRights is the bot's own membership in a chat.
type BotRights struct {
	Status  string // member|administrator|restricted|unknown
	CanSend bool
	// CanRestrict and CanDelete are the admin rights moderation needs:
	// restricting or banning members, and deleting their messages.
	CanRestrict, CanDelete bool
}

// Chat is a group, forum or channel the bot is or was in.
type Chat struct {
	ID                                 int64
	Messenger, ExternalID, Kind, Title string
	IsForum                            bool
	State                              ChatState
	BotStatus                          string
	CanSend                            bool
	CanRestrict, CanDelete             bool // the bot's moderation rights, see BotRights
	// Muted: the bot sends nothing here; it still reads the chat and moderates.
	Muted bool
	// JoinForm (Guard Mode, #334): a stranger who asks to join gets the registration form inside the join request.
	JoinForm                    bool
	AddedByExternalID           string
	AddedByUserID, AcceptedBy   *int64
	AcceptedAt, LeaveAt, LeftAt *time.Time
	FirstSeenAt, LastSeenAt     time.Time
}

// Topic is a forum topic inside a chat. The General topic is the chat itself.
type Topic struct {
	ID, ChatID              int64
	ExternalID, Title       string
	TitleSetByAdmin, Gone   bool
	FirstSeenAt, LastSeenAt time.Time
}

// ChatRepo stores chats.
type ChatRepo interface {
	Create(ctx context.Context, c *Chat) error
	Update(ctx context.Context, c *Chat) error
	Get(ctx context.Context, id int64) (Chat, error)
	GetByExternal(ctx context.Context, messenger, externalID string) (Chat, error)
	// List returns new chats first, then accepted, then left; by title within each.
	List(ctx context.Context) ([]Chat, error)
	Delete(ctx context.Context, id int64) error
	// DueLeaves returns new chats whose leave_at has passed.
	DueLeaves(ctx context.Context, now time.Time) ([]Chat, error)
	CountByState(ctx context.Context, s ChatState) (int, error)
}

// JoinRequest is a person's pending request to join an accepted chat, by their messenger account (#389), with who
// they say they are in the messenger and how far they got with the registration form Guard Mode showed them (#391).
type JoinRequest struct {
	ID             int64
	ChatID         int64
	UserExternalID string
	Name, Username string
	At             time.Time
	// FormShownAt: Guard Mode showed the registration form inside the request; FormOpenedAt: the form was opened.
	FormShownAt, FormOpenedAt *time.Time
}

// JoinRequestRepo keeps pending join requests, so a request made before the person became an active user can be
// looked at again once they are, and admins see what waits.
type JoinRequestRepo interface {
	// Save records a request; a new request of the same account to the same chat replaces the old one.
	Save(ctx context.Context, r JoinRequest) error
	// Get returns ErrNotFound for an unknown id.
	Get(ctx context.Context, id int64) (JoinRequest, error)
	// List returns the requests made at or after since, newest first.
	List(ctx context.Context, since time.Time) ([]JoinRequest, error)
	// ListByUser returns the requests of an account in messenger made at or after since, oldest first.
	ListByUser(ctx context.Context, messenger, userExternalID string, since time.Time) ([]JoinRequest, error)
	// MarkOpened records that the account opened the form of its requests that showed one.
	MarkOpened(ctx context.Context, messenger, userExternalID string, at time.Time) error
	// Delete forgets a request; nothing happens when there is none.
	Delete(ctx context.Context, chatID int64, userExternalID string) error
	// Prune forgets requests made before t.
	Prune(ctx context.Context, before time.Time) error
}

// TopicRepo stores forum topics.
type TopicRepo interface {
	Create(ctx context.Context, t *Topic) error
	Update(ctx context.Context, t *Topic) error
	Get(ctx context.Context, id int64) (Topic, error)
	GetByExternal(ctx context.Context, chatID int64, externalID string) (Topic, error)
	ListByChat(ctx context.Context, chatID int64) ([]Topic, error)
	// MoveToChat moves topics to another chat, leaving behind those whose
	// external id already exists there.
	MoveToChat(ctx context.Context, fromChatID, toChatID int64) error
}
