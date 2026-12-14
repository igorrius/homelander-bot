package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Menus implements domain.MenuQueueRepo.
type Menus struct{ DB DB }

var _ domain.MenuQueueRepo = Menus{}

// menuUpsert queues the Telegram chats the select names; a queued user is due again at once, with no failures.
const menuUpsert = `INSERT INTO bot_menu_queue (user_id, chat_id, not_before, attempts)
	SELECT c.user_id, c.chat_id, ?, 0 FROM channels c WHERE c.type = 'telegram' AND %s
	ON CONFLICT (user_id) DO UPDATE SET chat_id = excluded.chat_id, not_before = excluded.not_before, attempts = 0`

// Enqueue queues the menus of the users with a Telegram chat.
func (r Menus) Enqueue(ctx context.Context, userIDs ...int64) error {
	for _, id := range userIDs {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, fmt.Sprintf(menuUpsert, "c.user_id = ?"), fmtTime(now()), id); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// EnqueueAll queues the menu of every Telegram chat.
func (r Menus) EnqueueAll(ctx context.Context) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, fmt.Sprintf(menuUpsert, "true"), fmtTime(now()))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Due returns the menus never tried yet and those whose wait is over, oldest first.
func (r Menus) Due(ctx context.Context, at time.Time, limit int) ([]domain.MenuJob, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT user_id, chat_id, attempts, not_before FROM bot_menu_queue
		WHERE attempts = 0 OR not_before <= ? ORDER BY not_before, user_id LIMIT ?`, fmtTime(at), limit)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.MenuJob
	for rows.Next() {
		var j domain.MenuJob
		var nb string
		if err := rows.Scan(&j.UserID, &j.ChatID, &j.Attempts, &nb); err != nil {
			return nil, mapErr(err)
		}
		j.NotBefore = parseTime(nb)
		out = append(out, j)
	}
	return out, mapErr(rows.Err())
}

// Done deletes the job's row unless it was queued again since.
func (r Menus) Done(ctx context.Context, j domain.MenuJob) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM bot_menu_queue WHERE user_id = ? AND not_before = ? AND attempts = ?`,
		j.UserID, fmtTime(j.NotBefore), j.Attempts)
	return mapErr(err)
}

// Later puts the job's menu off until notBefore and counts a failure, unless it was queued again since.
func (r Menus) Later(ctx context.Context, j domain.MenuJob, notBefore time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE bot_menu_queue SET not_before = ?, attempts = attempts + 1
		WHERE user_id = ? AND not_before = ? AND attempts = ?`,
		fmtTime(notBefore), j.UserID, fmtTime(j.NotBefore), j.Attempts)
	return mapErr(err)
}
