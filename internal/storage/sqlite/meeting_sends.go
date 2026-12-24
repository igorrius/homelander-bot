package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Sends lists a meeting's rules for sending reports, in order.
func (r Meetings) Sends(ctx context.Context, meetingID int64) ([]domain.MeetingSend, error) {
	out := []domain.MeetingSend{}
	err := r.each(ctx, `SELECT id, meeting_id, report, at, on_close, active, label_ids, sections, sent_on, closed_for, last_at, last_places,
		last_error FROM meeting_sends WHERE meeting_id = ? ORDER BY position, id`, meetingID, func(s scanner) error {
		var (
			x                domain.MeetingSend
			labels, sections string
			last             sql.NullString
		)
		if err := s.Scan(&x.ID, &x.MeetingID, &x.Report, &x.At, &x.OnClose, &x.Active, &labels, &sections, &x.SentOn, &x.ClosedFor, &last,
			&x.LastPlaces, &x.LastError); err != nil {
			return err
		}
		x.LastAt = parseTimePtr(last)
		if err := json.Unmarshal([]byte(labels), &x.LabelIDs); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(sections), &x.Sections); err != nil {
			return err
		}
		out = append(out, x)
		return nil
	})
	return out, err
}

// SaveSends makes a meeting's rules exactly these, in order.
func (r Meetings) SaveSends(ctx context.Context, meetingID int64, xs []domain.MeetingSend) error {
	keep := []int64{}
	for i, x := range xs {
		labels, err := json.Marshal(x.LabelIDs)
		if err != nil {
			return err
		}
		sections, err := json.Marshal(x.Sections)
		if err != nil {
			return err
		}
		args := []any{i, x.Report, x.At, x.OnClose, x.Active, string(labels), string(sections), x.SentOn, x.ClosedFor}
		if x.ID != 0 {
			if _, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE meeting_sends SET position = ?, report = ?, at = ?, on_close = ?, active = ?,
				label_ids = ?, sections = ?, sent_on = ?, closed_for = ? WHERE id = ? AND meeting_id = ?`, append(args, x.ID, meetingID)...); err != nil {
				return mapErr(err)
			}
			keep = append(keep, x.ID)
			continue
		}
		res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_sends (position, report, at, on_close, active, label_ids, sections, sent_on,
			closed_for, meeting_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, meetingID)...)
		if err != nil {
			return mapErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		keep = append(keep, id)
	}
	ids, err := json.Marshal(keep)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM meeting_sends WHERE meeting_id = ? AND id NOT IN (SELECT value FROM json_each(?))`,
		meetingID, string(ids))
	return mapErr(err)
}

// MarkSend records what came of a rule's sending.
func (r Meetings) MarkSend(ctx context.Context, x domain.MeetingSend) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE meeting_sends SET sent_on = ?, closed_for = ?, last_at = ?, last_places = ?, last_error = ?
		WHERE id = ?`, x.SentOn, x.ClosedFor, fmtTimePtr(x.LastAt), x.LastPlaces, x.LastError, x.ID)
	return mapErr(err)
}
