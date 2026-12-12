package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// JoinRequests implements domain.JoinRequestRepo.
type JoinRequests struct{ DB DB }

var _ domain.JoinRequestRepo = JoinRequests{}

const joinRequestColumns = `j.rowid, j.chat_id, j.user_external_id, j.name, j.username, j.requested_at, j.form_shown_at, j.form_opened_at`

func scanJoinRequest(s scanner) (domain.JoinRequest, error) {
	var (
		jr            domain.JoinRequest
		at            string
		shown, opened sql.NullString
	)
	if err := s.Scan(&jr.ID, &jr.ChatID, &jr.UserExternalID, &jr.Name, &jr.Username, &at, &shown, &opened); err != nil {
		return domain.JoinRequest{}, mapErr(err)
	}
	jr.At, jr.FormShownAt, jr.FormOpenedAt = parseTime(at), parseTimePtr(shown), parseTimePtr(opened)
	return jr, nil
}

// Save records a request; a new request of the same account to the same chat replaces the old one.
func (r JoinRequests) Save(ctx context.Context, jr domain.JoinRequest) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO chat_join_requests
		(chat_id, user_external_id, name, username, requested_at, form_shown_at, form_opened_at) VALUES (?, ?, ?, ?, ?, ?, NULL)
		ON CONFLICT (chat_id, user_external_id) DO UPDATE SET name = excluded.name, username = excluded.username,
			requested_at = excluded.requested_at, form_shown_at = excluded.form_shown_at, form_opened_at = NULL`,
		jr.ChatID, jr.UserExternalID, jr.Name, jr.Username, fmtTime(jr.At), fmtTimePtr(jr.FormShownAt))
	return mapErr(err)
}

// Get returns ErrNotFound for an unknown id.
func (r JoinRequests) Get(ctx context.Context, id int64) (domain.JoinRequest, error) {
	return scanJoinRequest(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+joinRequestColumns+` FROM chat_join_requests j WHERE j.rowid = ?`, id))
}

// List returns the requests made at or after since, newest first.
func (r JoinRequests) List(ctx context.Context, since time.Time) ([]domain.JoinRequest, error) {
	return r.query(ctx, `SELECT `+joinRequestColumns+` FROM chat_join_requests j WHERE j.requested_at >= ?
		ORDER BY j.requested_at DESC, j.rowid DESC`, fmtTime(since))
}

// ListByUser returns the pending requests of a messenger account made at or after since, oldest first.
func (r JoinRequests) ListByUser(ctx context.Context, messenger, userExternalID string, since time.Time) ([]domain.JoinRequest, error) {
	return r.query(ctx, `SELECT `+joinRequestColumns+` FROM chat_join_requests j JOIN chats c ON c.id = j.chat_id
		WHERE c.messenger = ? AND j.user_external_id = ? AND j.requested_at >= ?
		ORDER BY j.requested_at, j.chat_id`, messenger, userExternalID, fmtTime(since))
}

func (r JoinRequests) query(ctx context.Context, q string, args ...any) ([]domain.JoinRequest, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.JoinRequest
	for rows.Next() {
		jr, err := scanJoinRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, jr)
	}
	return out, mapErr(rows.Err())
}

// MarkOpened records that the account opened the form of its requests that showed one (the first time only).
func (r JoinRequests) MarkOpened(ctx context.Context, messenger, userExternalID string, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE chat_join_requests SET form_opened_at = ?
		WHERE user_external_id = ? AND form_shown_at IS NOT NULL AND form_opened_at IS NULL
		AND chat_id IN (SELECT id FROM chats WHERE messenger = ?)`, fmtTime(at), userExternalID, messenger)
	return mapErr(err)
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
