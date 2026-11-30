package domain

import (
	"context"
	"time"
)

// Destination is a place a messenger can post to: a chat, or a topic inside it.
type Destination struct {
	ChatID   string // messenger's chat id
	ThreadID string // forum topic; "" = the chat itself (General in a forum)
}

// LinkButton is a URL button under a message.
type LinkButton struct {
	Text, URL string
	// Data, when URL is empty, makes it a button the bot answers itself
	// (Telegram callback data, at most 64 bytes).
	Data string
}

// OutMessage is a message to send, already localized. With an image it is a
// photo and Text is its caption.
type OutMessage struct {
	Text    string
	Buttons []LinkButton
	// ImageAssetID is the asset sent as a photo (0: none); it is what the
	// outbox keeps, the worker loads Image from it at send time.
	ImageAssetID int64
	Image        *OutImage
	// Pin asks the messenger to pin the message once it is sent (without a
	// notification); a failed pin is a SendSentWarning, not a failed send.
	Pin bool
	// Unpin, when set, makes the row unpin the pins this origin left in the
	// row's place instead of sending anything.
	Unpin string
	// HTML says Text is Telegram HTML (<b>, <i>, <pre>); every text that did
	// not come from us must be escaped.
	HTML bool
	// Keyboard, when not nil, replaces Buttons: rows of buttons as given.
	Keyboard [][]LinkButton
	// Edit, when set, makes the row edit that message (its id) in the row's
	// place instead of sending a new one.
	Edit string
}

// OutImage is the file of a photo message, loaded from the asset store.
type OutImage struct {
	Data        []byte
	ContentType string
}

// OutboxState is where a queued message stands.
type OutboxState string

// Outbox states.
const (
	OutboxPending OutboxState = "pending"
	OutboxSent    OutboxState = "sent"
	OutboxFailed  OutboxState = "failed"
)

// OutboxItem is one message to one destination.
type OutboxItem struct {
	ID              int64
	Messenger       string
	To              Destination
	Msg             OutMessage
	Origin          string // e.g. "application:42", "test"
	LabelID, UserID *int64
	State           OutboxState
	Attempts        int
	NextAttemptAt   time.Time
	LastError       string
	CreatedAt       time.Time
	SentAt          *time.Time
}

// OutboxRepo stores queued messages.
type OutboxRepo interface {
	Add(ctx context.Context, it *OutboxItem) error
	Get(ctx context.Context, id int64) (OutboxItem, error)
	// Due returns the oldest pending row of each chat whose next attempt has
	// come, oldest first: one chat's messages go out in order.
	Due(ctx context.Context, now time.Time, limit int) ([]OutboxItem, error)
	// ListByOrigin returns the rows of one origin (e.g. "feed:3") by id.
	ListByOrigin(ctx context.Context, origin string) ([]OutboxItem, error)
	// ListByOriginPrefix returns the rows whose origin starts with prefix, by id.
	ListByOriginPrefix(ctx context.Context, prefix string) ([]OutboxItem, error)
	Update(ctx context.Context, it *OutboxItem) error
	// RepointChat moves pending rows from a chat's old id to its new one.
	RepointChat(ctx context.Context, messenger, oldChatID, newChatID string) error
	// DeleteFinishedBefore removes sent and failed rows created before t.
	DeleteFinishedBefore(ctx context.Context, t time.Time) (int, error)
}

// NotificationSettings says where the core's own notices go.
type NotificationSettings struct {
	ApplicationsLabelID *int64
}

// NotificationRepo stores NotificationSettings.
type NotificationRepo interface {
	Get(ctx context.Context) (NotificationSettings, error) // zero value when unset
	Save(ctx context.Context, s NotificationSettings) error
}
