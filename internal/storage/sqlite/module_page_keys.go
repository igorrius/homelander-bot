package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// PageKeys implements domain.PageKeyRepo.
type PageKeys struct{ DB DB }

var _ domain.PageKeyRepo = PageKeys{}

// Put keeps a key's target for a person and returns its id.
func (r PageKeys) Put(ctx context.Context, userID int64, target string) (int64, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_page_keys (user_id, target, created_at) VALUES (?, ?, ?)`,
		userID, target, fmtTime(now()))
	if err != nil {
		return 0, mapErr(err)
	}
	return res.LastInsertId()
}

// Get returns a key's person and target; ErrNotFound for none.
func (r PageKeys) Get(ctx context.Context, id int64) (int64, string, error) {
	var userID int64
	var target string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT user_id, target FROM module_page_keys WHERE id = ?`, id).Scan(&userID, &target)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", domain.ErrNotFound
	}
	return userID, target, mapErr(err)
}

// Prune deletes the keys made before t.
func (r PageKeys) Prune(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_page_keys WHERE created_at < ?`, fmtTime(before))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
