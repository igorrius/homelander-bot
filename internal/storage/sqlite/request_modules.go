package sqlite

import (
	"context"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// SetModuleKey keeps a module's own key of what a request is about.
func (r Requests) SetModuleKey(ctx context.Context, id int64, key string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE requests SET module_key = ? WHERE id = ?`, key, id))
}

// OpenByModuleKey returns the open request a module filed under key; one merged into another stands for its main
// request while that is open. ErrNotFound: none.
func (r Requests) OpenByModuleKey(ctx context.Context, module, key string) (domain.Request, error) {
	return scanRequest(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+requestCols+` FROM requests WHERE closed_at IS NULL AND id IN (
		SELECT coalesce(duplicate_of, id) FROM requests WHERE author_module = ? AND module_key = ? AND module_key <> '')
		ORDER BY id DESC LIMIT 1`, module, key))
}

// CountModuleFiledSince counts the requests a module filed since t.
func (r Requests) CountModuleFiledSince(ctx context.Context, module string, t time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM requests WHERE author_module = ? AND created_at >= ?`,
		module, fmtTime(t)).Scan(&n)
	return n, mapErr(err)
}
