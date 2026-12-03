package sqlite

import (
	"context"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Dialog returns the person's bot dialog, expired or not.
func (r Projects) Dialog(ctx context.Context, messenger, externalID string) (domain.ProjectDialog, error) {
	d := domain.ProjectDialog{Messenger: messenger, ExternalID: externalID}
	var until string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT user_id, project_id, kind, step, data, chat_id, message_id, message_text, seq, until
		FROM project_bot_dialogs WHERE messenger = ? AND external_id = ?`, messenger, externalID).
		Scan(&d.UserID, &d.ProjectID, &d.Kind, &d.Step, &d.Data, &d.ChatID, &d.MessageID, &d.MessageText, &d.Seq, &until)
	if err != nil {
		return d, mapErr(err)
	}
	d.Until = parseTime(until)
	return d, nil
}

// SaveDialog makes d the person's one dialog.
func (r Projects) SaveDialog(ctx context.Context, d domain.ProjectDialog) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR REPLACE INTO project_bot_dialogs (messenger, external_id, user_id, project_id,
		kind, step, data, chat_id, message_id, message_text, seq, until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.Messenger, d.ExternalID, d.UserID, d.ProjectID, d.Kind, d.Step, d.Data, d.ChatID, d.MessageID, d.MessageText, d.Seq, fmtTime(d.Until))
	return mapErr(err)
}

// DropDialog forgets the person's dialog.
func (r Projects) DropDialog(ctx context.Context, messenger, externalID string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM project_bot_dialogs WHERE messenger = ? AND external_id = ?`, messenger, externalID)
	return err
}
