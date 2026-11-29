package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// PenaltyAppeals implements domain.PenaltyAppealRepo.
type PenaltyAppeals struct{ DB DB }

var _ domain.PenaltyAppealRepo = PenaltyAppeals{}

const appealColumns = `a.id, a.penalty_id, a.via, a.state, a.text, a.waiting_until, a.answer, a.decided_by, a.decided_at, a.created_at`

func scanAppeal(s scanner) (domain.PenaltyAppeal, error) {
	var (
		a                domain.PenaltyAppeal
		state, created   string
		waiting, decided sql.NullString
		by               sql.NullInt64
	)
	if err := s.Scan(&a.ID, &a.PenaltyID, &a.Via, &state, &a.Text, &waiting, &a.Answer, &by, &decided, &created); err != nil {
		return domain.PenaltyAppeal{}, mapErr(err)
	}
	a.State, a.CreatedAt = domain.AppealState(state), parseTime(created)
	a.WaitingUntil, a.DecidedAt, a.DecidedBy = parseTimePtr(waiting), parseTimePtr(decided), intPtr(by)
	return a, nil
}

// Create inserts a and sets its ID.
func (r PenaltyAppeals) Create(ctx context.Context, a *domain.PenaltyAppeal) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO penalty_appeals (penalty_id, via, state, text, waiting_until,
		answer, decided_by, decided_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.PenaltyID, a.Via, string(a.State),
		a.Text, fmtTimePtr(a.WaitingUntil), a.Answer, nullInt(a.DecidedBy), fmtTimePtr(a.DecidedAt), fmtTime(a.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	a.ID, err = res.LastInsertId()
	return err
}

// Update writes every field but the penalty.
func (r PenaltyAppeals) Update(ctx context.Context, a *domain.PenaltyAppeal) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE penalty_appeals SET via = ?, state = ?, text = ?, waiting_until = ?,
		answer = ?, decided_by = ?, decided_at = ?, created_at = ? WHERE id = ?`, a.Via, string(a.State), a.Text,
		fmtTimePtr(a.WaitingUntil), a.Answer, nullInt(a.DecidedBy), fmtTimePtr(a.DecidedAt), fmtTime(a.CreatedAt), a.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns one appeal.
func (r PenaltyAppeals) Get(ctx context.Context, id int64) (domain.PenaltyAppeal, error) {
	return scanAppeal(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+appealColumns+` FROM penalty_appeals a WHERE a.id = ?`, id))
}

// Of returns the penalty's appeal that is not expired.
func (r PenaltyAppeals) Of(ctx context.Context, penaltyID int64) (domain.PenaltyAppeal, error) {
	return scanAppeal(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+appealColumns+` FROM penalty_appeals a
		WHERE a.penalty_id = ? AND a.state <> 'expired'`, penaltyID))
}

// Waiting returns the newest waiting appeal of an account whose time has not passed.
func (r PenaltyAppeals) Waiting(ctx context.Context, messenger, externalUserID string, now time.Time) (domain.PenaltyAppeal, error) {
	return scanAppeal(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+appealColumns+` FROM penalty_appeals a
		JOIN penalties p ON p.id = a.penalty_id
		WHERE a.state = 'waiting' AND a.waiting_until > ? AND p.messenger = ? AND p.external_user_id = ?
		ORDER BY a.created_at DESC, a.id DESC LIMIT 1`, fmtTime(now), messenger, externalUserID))
}

// ExpireWaiting turns waiting appeals past their time into expired ones.
func (r PenaltyAppeals) ExpireWaiting(ctx context.Context, now time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE penalty_appeals SET state = 'expired'
		WHERE state = 'waiting' AND waiting_until <= ?`, fmtTime(now))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// List returns open appeals oldest first, then decided ones newest decision first.
func (r PenaltyAppeals) List(ctx context.Context, limit, offset int) ([]domain.PenaltyAppeal, int, int, error) {
	q := r.DB.Q(ctx)
	var total, open int
	if err := q.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(state = 'open'), 0) FROM penalty_appeals
		WHERE state IN ('open', 'accepted', 'rejected')`).Scan(&total, &open); err != nil {
		return nil, 0, 0, err
	}
	if limit <= 0 {
		limit = -1
	}
	rows, err := q.QueryContext(ctx, `SELECT `+appealColumns+` FROM penalty_appeals a
		WHERE a.state IN ('open', 'accepted', 'rejected')
		ORDER BY a.state <> 'open',
			CASE WHEN a.state = 'open' THEN a.created_at END ASC,
			a.decided_at DESC, a.id DESC
		LIMIT ? OFFSET ?`, limit, offset)
	out, err := collect(rows, err, scanAppeal)
	return out, total, open, err
}
