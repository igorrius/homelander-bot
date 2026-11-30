package domain

import (
	"context"
	"time"
)

// PinnedMessage is a message the bot pinned, recorded so it can be unpinned
// later. Only pinned messages are recorded.
type PinnedMessage struct {
	ID         int64
	Origin     string // the outbox origin that asked for the pin, e.g. "feed:5"
	Messenger  string
	To         Destination
	MessageID  string
	OutboxID   *int64 // the row that sent it, while the outbox keeps it
	UserID     *int64 // the person, when it is a private chat
	PinnedAt   time.Time
	UnpinnedAt *time.Time // set when unpinned, or when unpinning failed for good
	UnpinError string     // why unpinning failed; "" when it worked
}

// PinRepo stores pinned messages.
type PinRepo interface {
	Add(ctx context.Context, p *PinnedMessage) error
	// ByOrigin returns all pins of an origin, by id.
	ByOrigin(ctx context.Context, origin string) ([]PinnedMessage, error)
	// Active returns the pins of an origin not yet unpinned, by id.
	Active(ctx context.Context, origin string) ([]PinnedMessage, error)
	// ActiveAt returns the not yet unpinned pins of an origin in one place.
	ActiveAt(ctx context.Context, origin, messenger string, to Destination) ([]PinnedMessage, error)
	MarkUnpinned(ctx context.Context, id int64, at time.Time, errText string) error
	// DeleteUnpinnedBefore removes pins unpinned before t.
	DeleteUnpinnedBefore(ctx context.Context, t time.Time) (int, error)
}
