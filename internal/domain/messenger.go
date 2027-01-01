package domain

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Messenger delivers texts to users and chats. Texts arrive already
// localized. Implemented by internal/messenger/telegram.
type Messenger interface {
	Type() string
	// Send posts m to a chat or topic and returns what it sent; a failure is
	// a *SendError (a SendSentWarning still comes with the SentMessage).
	Send(ctx context.Context, to Destination, m OutMessage) (SentMessage, error)
	// Unpin unpins a message the bot pinned; nil when it is unpinned or
	// already gone, a *SendError otherwise.
	Unpin(ctx context.Context, to Destination, messageID string) error
	// Edit replaces the text and buttons of a message the bot sent; nil also
	// when nothing changed, a *SendError otherwise (SendPermanent when the
	// message is gone).
	Edit(ctx context.Context, to Destination, messageID string, m OutMessage) error
	// LeaveChat makes the bot leave a chat; nil when it is already not there.
	LeaveChat(ctx context.Context, chatID string) error
	BotURL() string
}

// MediaEditor is a Messenger that can replace the picture, caption and
// buttons of a photo message it sent (OutMessage.Image is the new picture);
// nil also when nothing changed, a *SendError otherwise (SendPermanent when
// the message is gone or cannot be edited any more).
type MediaEditor interface {
	EditMedia(ctx context.Context, to Destination, messageID string, m OutMessage) error
}

// SentDeleter is a Messenger that can delete a message it sent; nil also when
// the message is already gone, a *SendError otherwise (SendPermanent when it
// may not be deleted any more).
type SentDeleter interface {
	DeleteSent(ctx context.Context, to Destination, messageID string) error
}

// MemberTagger is a Messenger that can give a group member a member tag (a
// short label by their name). It never changes a tag the member has unless
// that tag is replace (non-empty), nor tags an admin: then it sets nothing and
// gives false. A *SendError when it cannot (SendPermanent, for one, when the
// bot lacks the right).
type MemberTagger interface {
	TagMember(ctx context.Context, to Destination, member, tag, replace string) (bool, error)
}

// Pinner is a Messenger that can pin a message it sent earlier, without a
// notification; a *SendError when it cannot.
type Pinner interface {
	Pin(ctx context.Context, to Destination, messageID string) error
}

// ButtonReply is what a module answers to a pressed button: a short toast
// and what the message becomes. Keep leaves the message as it was.
type ButtonReply struct {
	Toast    string
	Text     string
	HTML     bool
	Keyboard [][]LinkButton
	Keep     bool
}

// ButtonHandler answers the buttons whose data starts with its prefix;
// ErrNotFound means the data is not one of its own. messageID is the message
// the button was under ("" when the messenger does not say).
type ButtonHandler interface {
	OnButton(ctx context.Context, messenger, fromExternalID, messageID, data string) (ButtonReply, error)
}

// ButtonBusy is a ButtonHandler that chooses the busy text of each press
// itself (in the person's language); "" shows none, for presses that only
// change what the message shows.
type ButtonBusy interface {
	BusyText(ctx context.Context, messenger, fromExternalID, data string) string
}

// StartHandler answers "/start <payload>" deep links in a private chat;
// false means not taken (the bot then answers /start as usual).
type StartHandler interface {
	OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error)
}

// TextHandler takes a private text that is not a command when the module waits for one from that person
// (a reason the bot asked for); false means not taken.
type TextHandler interface {
	OnText(ctx context.Context, messenger, fromExternalID, text string) (bool, error)
}

// LocationHandler takes a place on the map someone sent the bot in private when the module waits for one; false means
// not taken.
type LocationHandler interface {
	OnLocation(ctx context.Context, messenger, fromExternalID string, lat, lon float64) (bool, error)
}

// CommandHandler answers a private command; false means not taken (the bot
// answers with its help). InMenuFor says whether the command is in the person's
// own menu now: the same checks as the command's, which still runs them on use.
type CommandHandler interface {
	OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error)
	InMenuFor(ctx context.Context, u User) bool
}

// MenuCommand is one command in a person's bot menu: its name (without "/") and what it does.
type MenuCommand struct {
	Name        string
	Description string
}

// DynamicCommandHandler answers commands that are not known when the bot starts, such as module pages' own commands.
type DynamicCommandHandler interface {
	// MenuCommands are the person's commands now, in their language.
	MenuCommands(ctx context.Context, u User) []MenuCommand
	// OnDynamicCommand answers /name; false when it is none of the handler's commands for this person.
	OnDynamicCommand(ctx context.Context, messenger, fromExternalID, chatID, name string) (bool, error)
}

// SentMessage is what a messenger posted.
type SentMessage struct {
	ID string // the messenger's message id
}

// SendErrorKind tells the outbox what to do about a failed send.
type SendErrorKind string

// Send error kinds.
const (
	SendRetry      SendErrorKind = "retry"       // rate limit, server or network trouble
	SendChatGone   SendErrorKind = "chat_gone"   // the bot was removed or the chat does not exist
	SendThreadGone SendErrorKind = "thread_gone" // the forum topic was deleted
	SendChatMoved  SendErrorKind = "chat_moved"  // the chat has a new id (NewChatID)
	SendPermanent  SendErrorKind = "permanent"   // anything else that will not get better
	// SendSentWarning: the message was delivered, a follow-up step (pinning) failed.
	SendSentWarning SendErrorKind = "sent_warning"
)

// SendError is a classified send failure.
type SendError struct {
	Kind       SendErrorKind
	RetryAfter time.Duration
	NewChatID  string
	// MaybePinned, on a SendSentWarning, says the pin call got no answer
	// (a timeout or a network error): Telegram may have pinned it anyway.
	MaybePinned bool
	Err         error
}

func (e *SendError) Error() string { return fmt.Sprintf("send %s: %v", e.Kind, e.Err) }

// Unwrap returns the messenger's own error.
func (e *SendError) Unwrap() error { return e.Err }

// Messengers looks a messenger up by its type.
type Messengers map[string]Messenger

// Get returns the messenger of a type; ErrNotFound for an unknown one.
func (m Messengers) Get(typ string) (Messenger, error) {
	if v, ok := m[typ]; ok {
		return v, nil
	}
	return nil, fmt.Errorf("messenger %q: %w", typ, ErrNotFound)
}

// Translator renders localized texts (implemented by internal/i18n.Bundle).
type Translator interface {
	T(locale, id string, data map[string]any, count any) string
	Pick(candidates ...string) string
}

// MessageHandler takes a message someone sent the bot in private that nothing else waited for: a forwarded one, or a
// photo or document of theirs; false means not taken (the bot answers with its help).
type MessageHandler interface {
	OnMessage(ctx context.Context, messenger, fromExternalID, chatID string, m IncomingMessage) (bool, error)
}

// IncomingFile is a file someone sent the bot, or in a group it reads: the messenger's id to fetch it by, its name, the type the
// messenger reports and its size in bytes (0 when unknown). Photo says it came as a photo (compressed JPEG).
type IncomingFile struct {
	ID    string
	Name  string
	MIME  string
	Size  int64
	Photo bool
}

// FileHandler takes a file someone sent the bot in private when the module waits for one from them; false means
// not taken (the bot answers with its help).
type FileHandler interface {
	OnFile(ctx context.Context, messenger, fromExternalID string, f IncomingFile) (bool, error)
}

// FileFetcher is a Messenger that can read the files people send it: at most limit bytes, ErrFileTooBig beyond.
type FileFetcher interface {
	FetchFile(ctx context.Context, fileID string, limit int64) ([]byte, error)
}

// ErrFileTooBig says a file someone sent is over the size it may have.
var ErrFileTooBig = errors.New("file_too_big")
