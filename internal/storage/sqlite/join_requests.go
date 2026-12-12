package sqlite

import (
	"context"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// JoinRequests implements domain.JoinRequestRepo.
type JoinRequests struct{ DB DB }

var _ domain.JoinRequestRepo = JoinRequests{}

// Save records a pending request, or moves the time of one already recorded.
func (r JoinRequests) Save(ctx context.Context, jr domain.JoinRequest) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO chat_join_requests (chat_id, user_external_id, requested_at) VALUES (?, ?, ?)
		ON CONFLICT (chat_id, user_external_id) DO UPDATE SET requested_at = excluded.requested_at`,
		jr.ChatID, jr.UserExternalID, fmtTime(jr.At))
	return mapErr(err)
}

// ListByUser returns the pending requests of a messenger account made at or after since, oldest first.
func (r JoinRequests) ListByUser(ctx context.Context, messenger, userExternalID string, since time.Time) ([]domain.JoinRequest, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT j.chat_id, j.user_external_id, j.requested_at
		FROM chat_join_requests j JOIN chats c ON c.id = j.chat_id
		WHERE c.messenger = ? AND j.user_external_id = ? AND j.requested_at >= ?
		ORDER BY j.requested_at, j.chat_id`, messenger, userExternalID, fmtTime(since))
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.JoinRequest
	for rows.Next() {
		var (
			jr domain.JoinRequest
			at string
		)
		if err := rows.Scan(&jr.ChatID, &jr.UserExternalID, &at); err != nil {
			return nil, mapErr(err)
		}
		jr.At = parseTime(at)
		out = append(out, jr)
	}
	return out, mapErr(rows.Err())
}

// Delete forgets a request; nothing happens when there is none.
func (r JoinRequests) Delete(ctx context.Context, chatID int64, userExternalID string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM chat_join_requests WHERE chat_id = ? AND user_external_id = ?`,
		chatID, userExternalID)
	return mapErr(err)
}

// Prune forgets requests made before t.
func (r JoinRequests) Prune(ctx context.Context, before time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM chat_join_requests WHERE requested_at < ?`, fmtTime(before))
	return mapErr(err)
}
