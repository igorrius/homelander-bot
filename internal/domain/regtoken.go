package domain

import (
	"context"
	"time"
)

// RegistrationToken is a link the bot handed out to apply with a proven phone.
type RegistrationToken struct {
	ID                                               int64
	TokenHash                                        []byte
	ChannelType, ExternalID, ChatID, Username, Phone string
	ExpiresAt                                        time.Time
	UsedAt                                           *time.Time
	CreatedAt                                        time.Time
}

// RegTokenRepo stores registration tokens.
type RegTokenRepo interface {
	Create(ctx context.Context, t *RegistrationToken) error
	GetByHash(ctx context.Context, hash []byte) (RegistrationToken, error)
	// CurrentFor is the newest unused token of a messenger account (issuing one
	// marks the older ones used, so there is at most one); ErrNotFound when none.
	CurrentFor(ctx context.Context, channelType, externalID string) (RegistrationToken, error)
	MarkUsed(ctx context.Context, id int64, at time.Time) error
	// InvalidateFor marks every unused token of a messenger account used.
	InvalidateFor(ctx context.Context, channelType, externalID string, at time.Time) error
	// DeleteExpiredBefore removes tokens that expired before t; they hold
	// proven phones of people who may never apply.
	DeleteExpiredBefore(ctx context.Context, t time.Time) (int, error)
}

// MessengerAccount names an account by its messenger and the messenger's own
// id, as a messenger proved it (e.g. a Telegram Mini App's signed launch data).
type MessengerAccount struct {
	Type, ExternalID string
}
