package sqlite

import (
	"context"
	"database/sql"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const statusPostColumns = `project_id, posted_at, posted_by, pin, first_outbox_id, edited_at, final_at`

func scanStatusPost(s scanner) (domain.StatusPost, error) {
	var (
		sp            domain.StatusPost
		by            sql.NullInt64
		posted        string
		edited, final sql.NullString
	)
	if err := s.Scan(&sp.ProjectID, &posted, &by, &sp.Pin, &sp.FirstOutboxID, &edited, &final); err != nil {
		return sp, mapErr(err)
	}
	sp.PostedAt, sp.PostedBy = parseTime(posted), intPtr(by)
	sp.EditedAt, sp.FinalAt = parseTimePtr(edited), parseTimePtr(final)
	return sp, nil
}

// StatusPost returns the project's current status posting.
func (r Projects) StatusPost(ctx context.Context, projectID int64) (domain.StatusPost, error) {
	return scanStatusPost(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+statusPostColumns+` FROM project_status_posts WHERE project_id = ?`, projectID))
}

// SaveStatusPost inserts or replaces the project's status posting.
func (r Projects) SaveStatusPost(ctx context.Context, sp domain.StatusPost) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_status_posts (`+statusPostColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (project_id) DO UPDATE SET posted_at = excluded.posted_at, posted_by = excluded.posted_by, pin = excluded.pin,
		first_outbox_id = excluded.first_outbox_id, edited_at = excluded.edited_at, final_at = excluded.final_at`,
		sp.ProjectID, fmtTime(sp.PostedAt), nullInt(sp.PostedBy), sp.Pin, sp.FirstOutboxID, fmtTimePtr(sp.EditedAt), fmtTimePtr(sp.FinalAt))
	return mapErr(err)
}

// LiveStatusPosts returns the postings without their final state, by project id.
func (r Projects) LiveStatusPosts(ctx context.Context) ([]domain.StatusPost, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+statusPostColumns+` FROM project_status_posts WHERE final_at IS NULL ORDER BY project_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.StatusPost{}
	for rows.Next() {
		sp, err := scanStatusPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

const projectMessageColumns = `id, project_id, messenger, chat_id, thread_id, message_id, outbox_id, text, state, created_at, edited_at`

// AddMessage records a chat copy of a status message and sets its ID.
func (r Projects) AddMessage(ctx context.Context, m *domain.ProjectMessage) error {
	if m.State == "" {
		m.State = domain.MessageLive
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO project_messages (project_id, messenger, chat_id, thread_id, message_id, outbox_id,
		text, state, created_at, edited_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ProjectID, m.Messenger, m.To.ChatID, m.To.ThreadID, m.MessageID, m.OutboxID, m.Text, string(m.State), fmtTime(m.CreatedAt), fmtTimePtr(m.EditedAt))
	if err != nil {
		return mapErr(err)
	}
	m.ID, err = res.LastInsertId()
	return err
}

// Messages returns the project's chat copies in a state ("" = all), by id.
func (r Projects) Messages(ctx context.Context, projectID int64, state domain.ProjectMessageState) ([]domain.ProjectMessage, error) {
	q, args := `SELECT `+projectMessageColumns+` FROM project_messages WHERE project_id = ?`, []any{projectID}
	if state != "" {
		q, args = q+` AND state = ?`, append(args, string(state))
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ProjectMessage{}
	for rows.Next() {
		var (
			m       domain.ProjectMessage
			state   string
			created string
			edited  sql.NullString
		)
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.Messenger, &m.To.ChatID, &m.To.ThreadID, &m.MessageID, &m.OutboxID, &m.Text, &state,
			&created, &edited); err != nil {
			return nil, err
		}
		m.State, m.CreatedAt, m.EditedAt = domain.ProjectMessageState(state), parseTime(created), parseTimePtr(edited)
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateMessage writes a copy's text, state and edit time.
func (r Projects) UpdateMessage(ctx context.Context, m domain.ProjectMessage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE project_messages SET text = ?, state = ?, edited_at = ? WHERE id = ?`,
		m.Text, string(m.State), fmtTimePtr(m.EditedAt), m.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
