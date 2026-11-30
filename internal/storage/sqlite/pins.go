package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Pins implements domain.PinRepo.
type Pins struct{ DB DB }

var _ domain.PinRepo = Pins{}

const pinColumns = `id, origin, messenger, chat_id, thread_id, message_id, outbox_id, user_id, pinned_at, unpinned_at, unpin_error`

func scanPin(s scanner) (domain.PinnedMessage, error) {
	var (
		p        domain.PinnedMessage
		outbox   sql.NullInt64
		user     sql.NullInt64
		pinned   string
		unpinned sql.NullString
	)
	if err := s.Scan(&p.ID, &p.Origin, &p.Messenger, &p.To.ChatID, &p.To.ThreadID, &p.MessageID, &outbox, &user, &pinned,
		&unpinned, &p.UnpinError); err != nil {
		return domain.PinnedMessage{}, mapErr(err)
	}
	p.OutboxID, p.UserID, p.PinnedAt, p.UnpinnedAt = intPtr(outbox), intPtr(user), parseTime(pinned), parseTimePtr(unpinned)
	return p, nil
}

// Add inserts p and sets its ID.
func (r Pins) Add(ctx context.Context, p *domain.PinnedMessage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO pinned_messages (origin, messenger, chat_id, thread_id, message_id,
		outbox_id, user_id, pinned_at, unpinned_at, unpin_error) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Origin, p.Messenger, p.To.ChatID, p.To.ThreadID, p.MessageID, nullInt(p.OutboxID), nullInt(p.UserID), fmtTime(p.PinnedAt),
		fmtTimePtr(p.UnpinnedAt), p.UnpinError)
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

func (r Pins) list(ctx context.Context, where string, args ...any) ([]domain.PinnedMessage, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+pinColumns+` FROM pinned_messages WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.PinnedMessage{}
	for rows.Next() {
		p, err := scanPin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ByOrigin returns all pins of an origin.
func (r Pins) ByOrigin(ctx context.Context, origin string) ([]domain.PinnedMessage, error) {
	return r.list(ctx, `origin = ?`, origin)
}

// Active returns the pins of an origin not yet unpinned.
func (r Pins) Active(ctx context.Context, origin string) ([]domain.PinnedMessage, error) {
	return r.list(ctx, `origin = ? AND unpinned_at IS NULL`, origin)
}

// ActiveAt returns the not yet unpinned pins of an origin in one place.
func (r Pins) ActiveAt(ctx context.Context, origin, messenger string, to domain.Destination) ([]domain.PinnedMessage, error) {
	return r.list(ctx, `origin = ? AND messenger = ? AND chat_id = ? AND thread_id = ? AND unpinned_at IS NULL`,
		origin, messenger, to.ChatID, to.ThreadID)
}

// MarkUnpinned records that a pin is gone, or that unpinning it failed for good.
func (r Pins) MarkUnpinned(ctx context.Context, id int64, at time.Time, errText string) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE pinned_messages SET unpinned_at = ?, unpin_error = ? WHERE id = ?`,
		fmtTime(at), errText, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// DeleteUnpinnedBefore removes pins unpinned before t.
func (r Pins) DeleteUnpinnedBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM pinned_messages WHERE unpinned_at IS NOT NULL AND unpinned_at < ?`, fmtTime(t))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
