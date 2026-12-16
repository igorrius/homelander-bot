package sqlite

import (
	"context"
	"database/sql"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// PersonNotes implements domain.PersonNoteRepo.
type PersonNotes struct{ DB DB }

var _ domain.PersonNoteRepo = PersonNotes{}

// Get returns the staff note about the person.
func (r PersonNotes) Get(ctx context.Context, userID int64) (domain.PersonNote, error) {
	var (
		n       domain.PersonNote
		by      sql.NullInt64
		updated string
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT user_id, body, updated_by, updated_at FROM person_notes WHERE user_id = ?`,
		userID).Scan(&n.UserID, &n.Body, &by, &updated)
	if err != nil {
		return domain.PersonNote{}, mapErr(err)
	}
	if by.Valid {
		n.UpdatedBy = &by.Int64
	}
	n.UpdatedAt = parseTime(updated)
	return n, nil
}

// Set writes the staff note about the person.
func (r PersonNotes) Set(ctx context.Context, n domain.PersonNote, search string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO person_notes (user_id, body, search, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (user_id) DO UPDATE SET body = excluded.body, search = excluded.search,
		updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		n.UserID, n.Body, search, n.UpdatedBy, fmtTime(n.UpdatedAt))
	return mapErr(err)
}

// Delete removes the staff note about the person, if any.
func (r PersonNotes) Delete(ctx context.Context, userID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM person_notes WHERE user_id = ?`, userID)
	return mapErr(err)
}
