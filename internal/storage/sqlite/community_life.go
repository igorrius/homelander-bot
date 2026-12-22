package sqlite

import (
	"context"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// CommunityLife implements domain.CommunityLifeRepo.
type CommunityLife struct{ DB DB }

// CountMessage adds one message to a chat's (and topic's) day.
func (r CommunityLife) CountMessage(ctx context.Context, day string, chatID int64, threadID string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO chat_activity (day, chat_id, thread_id, messages) VALUES (?, ?, ?, 1)
		ON CONFLICT (day, chat_id, thread_id) DO UPDATE SET messages = messages + 1`, day, chatID, threadID)
	return mapErr(err)
}

// ChatActivity returns the counts of the accepted chats from a day on, oldest first.
func (r CommunityLife) ChatActivity(ctx context.Context, sinceDay string) ([]domain.ChatActivity, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT a.day, a.chat_id, c.title, coalesce(t.title, ''), a.messages
		FROM chat_activity a JOIN chats c ON c.id = a.chat_id
		LEFT JOIN chat_topics t ON t.chat_id = a.chat_id AND t.external_id = a.thread_id AND a.thread_id <> ''
		WHERE a.day >= ? AND c.state = 'accepted' ORDER BY a.day, a.chat_id, a.thread_id`, sinceDay)
	return collect(rows, err, func(s scanner) (domain.ChatActivity, error) {
		var a domain.ChatActivity
		return a, s.Scan(&a.Day, &a.ChatID, &a.Chat, &a.Topic, &a.Messages)
	})
}

// ChatActivitySince returns the first counted day of the accepted chats, "" when nothing was counted yet.
func (r CommunityLife) ChatActivitySince(ctx context.Context) (string, error) {
	var day string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT coalesce(min(a.day), '') FROM chat_activity a
		JOIN chats c ON c.id = a.chat_id WHERE c.state = 'accepted'`).Scan(&day)
	return day, mapErr(err)
}

// Writers counts the accounts last seen writing in the accepted chats since a time.
func (r CommunityLife) Writers(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(DISTINCT s.messenger || ':' || s.external_user_id)
		FROM chat_members_seen s JOIN chats c ON c.id = s.chat_id
		WHERE s.last_seen_at >= ? AND c.state = 'accepted'`, fmtTime(since)).Scan(&n)
	return n, mapErr(err)
}

// UnregisteredWriters returns the accounts seen writing in the accepted chats since a time that no user has linked,
// one row per chat, most recent first.
func (r CommunityLife) UnregisteredWriters(ctx context.Context, since time.Time) ([]domain.SeenMember, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT s.chat_id, s.messenger, s.external_user_id, s.name, s.username, s.last_seen_at
		FROM chat_members_seen s JOIN chats c ON c.id = s.chat_id
		WHERE s.last_seen_at >= ? AND c.state = 'accepted'
		AND NOT EXISTS (SELECT 1 FROM channels l WHERE l.type = s.messenger AND l.external_id = s.external_user_id)
		ORDER BY s.last_seen_at DESC, s.external_user_id, s.chat_id`, fmtTime(since))
	return collect(rows, err, scanSeen)
}

// FirstResidents returns, per premise with counted residents, when the first of them was registered there.
func (r CommunityLife) FirstResidents(ctx context.Context) (map[int64]time.Time, error) {
	type first struct {
		id int64
		at time.Time
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT r.premise_id, min(r.created_at) FROM residencies r
		JOIN users u ON u.id = r.user_id WHERE u.status IN ('pending_approval', 'awaiting_activation', 'active') GROUP BY 1`)
	list, err := collect(rows, err, func(s scanner) (first, error) {
		var (
			f  first
			at string
		)
		if err := s.Scan(&f.id, &at); err != nil {
			return f, err
		}
		f.at = parseTime(at)
		return f, nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make(map[int64]time.Time, len(list))
	for _, f := range list {
		out[f.id] = f.at
	}
	return out, nil
}

func (r CommunityLife) times(ctx context.Context, q string, args ...any) ([]time.Time, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	return collect(rows, err, func(s scanner) (time.Time, error) {
		var at string
		if err := s.Scan(&at); err != nil {
			return time.Time{}, err
		}
		return parseTime(at), nil
	})
}

// CarsAdded returns when each registered car was added.
func (r CommunityLife) CarsAdded(ctx context.Context) ([]time.Time, error) {
	return r.times(ctx, `SELECT created_at FROM vehicles`)
}

// RequestsFiled returns when each request filed since a time was filed.
func (r CommunityLife) RequestsFiled(ctx context.Context, since time.Time) ([]time.Time, error) {
	return r.times(ctx, `SELECT created_at FROM requests WHERE created_at >= ?`, fmtTime(since))
}

// UnassignedRequests counts the open requests nobody works on.
func (r CommunityLife) UnassignedRequests(ctx context.Context) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM requests q WHERE q.closed_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM request_assignees a WHERE a.request_id = q.id)`).Scan(&n)
	return n, mapErr(err)
}
