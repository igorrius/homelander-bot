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
	PenaltyDone             PenaltyState = "done"               // a one-off kind (warning, kick, delete) carried out
)

// Ways a penalty was issued.
const (
	ViaTelegram = "telegram"
	ViaPanel    = "panel"
	ViaCabinet  = "cabinet" // an appeal written in the cabinet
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
	RulesAnchor                    string // the cited item numbers, comma-separated ("2.2,4.1"); see RuleAnchors
	Note                           string
	Evidence                       *Evidence
	IssuedBy                       *int64
	IssuedVia                      string // ViaTelegram | ViaPanel
	SourceChatID                   *int64
	SourceMessageID                string
	ConfirmBy                      *time.Time // set while a /ban waits for the admin's answer
	AnnulledAt                     *time.Time // set when an appeal was accepted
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
	Messenger, ExternalUserID string    // both or neither
	ActiveOnly                bool      // only penalties with an active or pending chat row
	CreatedFrom               time.Time // only penalties created at or after it (zero = all)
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
	// AllSeen returns every member seen in any chat, most recent first.
	AllSeen(ctx context.Context) ([]SeenMember, error)
}

// AppealState is where an appeal stands.
type AppealState string

// Appeal states. A waiting appeal is the bot waiting for the person's text.
const (
	AppealWaiting  AppealState = "waiting"
	AppealOpen     AppealState = "open"
	AppealAccepted AppealState = "accepted"
	AppealRejected AppealState = "rejected"
	AppealExpired  AppealState = "expired" // the text never came; does not count
)

// PenaltyAppeal is the punished person saying a penalty was unfair.
type PenaltyAppeal struct {
	ID, PenaltyID int64
	Via           string // ViaTelegram | ViaCabinet
	State         AppealState
	Text, Answer  string
	WaitingUntil  *time.Time // while waiting: the bot takes the person's text until then
	DecidedBy     *int64
	DecidedAt     *time.Time
	CreatedAt     time.Time
}

// PenaltyAppealRepo stores appeals; a penalty has at most one that is not expired.
type PenaltyAppealRepo interface {
	// Create inserts a; ErrConflict when the penalty already has an appeal that is not expired.
	Create(ctx context.Context, a *PenaltyAppeal) error
	Update(ctx context.Context, a *PenaltyAppeal) error
	Get(ctx context.Context, id int64) (PenaltyAppeal, error)
	// Of returns the penalty's appeal that is not expired; ErrNotFound when none.
	Of(ctx context.Context, penaltyID int64) (PenaltyAppeal, error)
	// Waiting returns the newest waiting appeal of an account whose time has not passed; ErrNotFound when none.
	Waiting(ctx context.Context, messenger, externalUserID string, now time.Time) (PenaltyAppeal, error)
	// ExpireWaiting turns waiting appeals past their time into expired ones and returns how many.
	ExpireWaiting(ctx context.Context, now time.Time) (int, error)
	// List returns open and decided appeals, open first (oldest first), then decided (newest decision
	// first), with their total and the number of open ones; limit 0 = all.
	List(ctx context.Context, limit, offset int) (items []PenaltyAppeal, total, open int, err error)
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
	ActPenaltyExtended         = "penalty.extended" // the end changed, later or earlier
	ActPenaltyAppealed         = "penalty.appealed"
	ActPenaltyAppealAccepted   = "penalty.appeal_accepted"
	ActPenaltyAppealRejected   = "penalty.appeal_rejected"
)

// PenaltyTarget is the audit target of a penalty.
func PenaltyTarget(id int64) string { return "penalty:" + strconv.FormatInt(id, 10) }

// Permissions is what a restricted member may still send; false = taken away.
type Permissions struct {
	Messages bool // text messages
	Media    bool // photos, videos, audio, documents, voice and video notes
	Other    bool // stickers, GIFs, games, inline bots
	Previews bool // link previews
	Polls    bool
}

// AllPermissions is a member with nothing taken away.
var AllPermissions = Permissions{Messages: true, Media: true, Other: true, Previews: true, Polls: true}

// ModerationErrorKind tells the penalty worker what to do about a failed call.
type ModerationErrorKind string

// Moderation error kinds.
const (
	ModRetry     ModerationErrorKind = "retry"     // rate limit, server or network trouble
	ModRefused   ModerationErrorKind = "refused"   // the target is the chat owner or an admin
	ModNoRights  ModerationErrorKind = "no_rights" // the bot lacks the admin right
	ModChatGone  ModerationErrorKind = "chat_gone" // the bot is not in the chat any more
	ModTooOld    ModerationErrorKind = "too_old"   // the message cannot be deleted (gone or older than 48 h)
	ModPermanent ModerationErrorKind = "permanent" // anything else that will not get better
)

// ModerationError is a classified moderation failure.
type ModerationError struct {
	Kind       ModerationErrorKind
	RetryAfter time.Duration
	Err        error
}

func (e *ModerationError) Error() string {
	return "moderation " + string(e.Kind) + ": " + e.Err.Error()
}

// Unwrap returns the messenger's own error.
func (e *ModerationError) Unwrap() error { return e.Err }

// Moderator restricts, removes and cleans up after members of a chat.
// Implemented by internal/messenger/telegram; failures are *ModerationError.
type Moderator interface {
	// Restrict sets what a member may send; until nil = forever.
	Restrict(ctx context.Context, chatID, userID string, p Permissions, until *time.Time) error
	// Ban removes a member and keeps them out; until nil = forever.
	Ban(ctx context.Context, chatID, userID string, until *time.Time) error
	// Unban lets a banned member come back (they do not return by themselves).
	Unban(ctx context.Context, chatID, userID string) error
	// Kick removes a member who may come back by an invite link.
	Kick(ctx context.Context, chatID, userID string) error
	// Delete removes messages; missing ones are skipped.
	Delete(ctx context.Context, chatID string, messageIDs []string) error
	// IsChatAdmin reports whether a user is the chat's owner or an admin.
	IsChatAdmin(ctx context.Context, chatID, userID string) (bool, error)
}
