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
	// WebApp, when set, opens this https address as a Telegram Mini App (private chats only).
	WebApp string
}

// OutMessage is a message to send, already localized. With an image it is a
// photo and Text is its caption.
type OutMessage struct {
	Text    string
	Buttons []LinkButton
	// ImageAssetID is the asset sent as a photo (0: none); it is what the
	// outbox keeps, the worker loads Image from it at send time.
	ImageAssetID int64
	// ImageFileID is an outbox file sent as a photo (0: none): a picture that
	// is not a site asset, such as a rendered report card, kept only until no
	// pending row needs it. The worker loads Image from it at send time.
	ImageFileID int64
	Image       *OutImage
	// StoredFileID is a file of the file store (#499) the message carries (0: none): a photo goes as a photo, a PDF
	// as a document, with Text as its caption. The worker loads Image or Document from it at send time.
	StoredFileID int64
	Document     *OutDocument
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
	// AskPhone, when set, is the text of the button that shares the reader's own phone, shown instead of the other
	// buttons. For messages sent at once: the outbox does not keep it.
	AskPhone string
	// Edit, when set, makes the row edit that message (its id) in the row's
	// place instead of sending a new one. With an image it replaces the
	// message's picture, caption and buttons (a media edit), and Pin pins it.
	Edit string
	// DeleteOf, when set, makes the row delete the message an earlier row
	// (this outbox id) sent in the same place instead of sending anything;
	// nothing happens when that row sent nothing.
	DeleteOf int64
	// DeleteMessage, when set, makes the row delete that message (its id in
	// the row's chat), one the bot did not send, instead of sending anything.
	DeleteMessage string
	// TagMember, when set, makes the row give that member (their account id
	// in the messenger) of the row's group the member tag Tag instead of
	// sending anything, unless they have a tag already (#329). A tag equal
	// to TagReplace, a tag the module set before, is replaced (#336).
	TagMember, Tag, TagReplace string
	// ReplyTo is the id of a message in the same chat this one answers ("": none); when that message is gone it is sent
	// without.
	ReplyTo string
	// Silent sends the message without a notification (Telegram:
	// disable_notification), such as a schedule a module posts at night.
	Silent bool
	// Resend, on a media edit, sends the message anew in the row's place when
	// the messenger refuses the edit for good (the message is gone or too old).
	Resend bool
}

// OutboxFile is a picture kept for the outbox (OutMessage.ImageFileID).
type OutboxFile struct {
	ID          int64
	Data        []byte
	ContentType string
	CreatedAt   time.Time
}

// OutDocument is the file of a document message (a PDF), loaded from the file store.
type OutDocument struct {
	Name string
	Data []byte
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
	// MessageID is the messenger's id of the message the row sent ("" until
	// it is sent, and for rows that edit, unpin or delete).
	MessageID string
}

// OutboxRepo stores queued messages.
type OutboxRepo interface {
	Add(ctx context.Context, it *OutboxItem) error
	Get(ctx context.Context, id int64) (OutboxItem, error)
	// Due returns the oldest pending row of each chat whose next attempt has
	// come, oldest first: one chat's messages go out in order.
	Due(ctx context.Context, now time.Time, limit int) ([]OutboxItem, error)
	// Backlog counts the pending rows and returns when the oldest was queued (nil: none).
	Backlog(ctx context.Context) (int, *time.Time, error)
	// ListByOrigin returns the rows of one origin (e.g. "feed:3") by id.
	ListByOrigin(ctx context.Context, origin string) ([]OutboxItem, error)
	// ListByOriginPrefix returns the rows whose origin starts with prefix, by id.
	ListByOriginPrefix(ctx context.Context, prefix string) ([]OutboxItem, error)
	Update(ctx context.Context, it *OutboxItem) error
	// RepointChat moves pending rows from a chat's old id to its new one.
	RepointChat(ctx context.Context, messenger, oldChatID, newChatID string) error
	// DeleteFinishedBefore removes sent and failed rows created before t.
	DeleteFinishedBefore(ctx context.Context, t time.Time) (int, error)
	// ReplaceMsg writes a pending row's message; ErrNotFound when the row is
	// not pending any more.
	ReplaceMsg(ctx context.Context, id int64, m OutMessage) error

	// AddFile stores a picture and sets its ID; File reads it back.
	AddFile(ctx context.Context, f *OutboxFile) error
	File(ctx context.Context, id int64) (OutboxFile, error)
	// DropFileIfUnused deletes a file no pending row points at; false when one still does.
	DropFileIfUnused(ctx context.Context, id int64) (bool, error)
	// DropUnusedFiles deletes the files created before t that no pending row points at.
	DropUnusedFiles(ctx context.Context, t time.Time) (int, error)
}

// NotificationRepo stores NotificationSettings.
type NotificationRepo interface {
	Get(ctx context.Context) (NotificationSettings, error) // zero value when unset
	Save(ctx context.Context, s NotificationSettings) error
}
