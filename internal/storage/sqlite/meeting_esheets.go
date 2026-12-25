package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const esheetCols = `e.id, e.meeting_id, e.document_id, e.user_id, e.signer, e.shares, e.answers, e.created_at, e.ballot_id, e.refused,
	d.state, coalesce((SELECT g.status FROM sign_signatures g WHERE g.document_id = d.id ORDER BY g.id DESC LIMIT 1), '')`

func scanESheet(s scanner) (domain.MeetingESheet, error) {
	var (
		e                        domain.MeetingESheet
		user, ballot             sql.NullInt64
		shares, answers, created string
	)
	if err := s.Scan(&e.ID, &e.MeetingID, &e.DocumentID, &user, &e.Signer, &shares, &answers, &created, &ballot, &e.Refused, &e.DocState,
		&e.SigStatus); err != nil {
		return e, mapErr(err)
	}
	e.UserID, e.BallotID, e.CreatedAt = intPtr(user), ballot.Int64, parseTime(created)
	if err := json.Unmarshal([]byte(shares), &e.Ownerships); err != nil {
		return e, err
	}
	return e, json.Unmarshal([]byte(answers), &e.Answers)
}

// CreateESheet inserts a sheet made in the cabinet.
func (r Meetings) CreateESheet(ctx context.Context, e *domain.MeetingESheet) error {
	shares, err := json.Marshal(e.Ownerships)
	if err != nil {
		return err
	}
	answers, err := json.Marshal(e.Answers)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_esheets (meeting_id, document_id, user_id, signer, shares, answers, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, e.MeetingID, e.DocumentID, nullInt(e.UserID), e.Signer, string(shares), string(answers), fmtTime(e.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// ESheets lists a meeting's sheets made in the cabinet, oldest first.
func (r Meetings) ESheets(ctx context.Context, meetingID int64) ([]domain.MeetingESheet, error) {
	out := []domain.MeetingESheet{}
	err := r.each(ctx, `SELECT `+esheetCols+` FROM meeting_esheets e JOIN sign_documents d ON d.id = e.document_id
		WHERE e.meeting_id = ? ORDER BY e.id`, meetingID, func(s scanner) error {
		e, err := scanESheet(s)
		out = append(out, e)
		return err
	})
	return out, err
}

// ESheet returns the sheet of a document for signature.
func (r Meetings) ESheet(ctx context.Context, docID int64) (domain.MeetingESheet, error) {
	return scanESheet(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+esheetCols+` FROM meeting_esheets e
		JOIN sign_documents d ON d.id = e.document_id WHERE e.document_id = ?`, docID))
}

// SettleESheet records the ballot a sheet became, or why it does not count.
func (r Meetings) SettleESheet(ctx context.Context, id, ballotID int64, refused string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE meeting_esheets SET ballot_id = ?, refused = ? WHERE id = ?`,
		nullID(ballotID), refused, id))
}

// SetTold records the bot's messages to the voters.
func (r Meetings) SetTold(ctx context.Context, id int64, invited, reminded *time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE meetings SET invited_at = coalesce(?, invited_at),
		reminded_at = coalesce(?, reminded_at) WHERE id = ?`, fmtTimePtr(invited), fmtTimePtr(reminded), id))
}

// Countersigns lists the counted sheets signed in the cabinet, each with the best of the surveyor's signatures under it.
func (r Meetings) Countersigns(ctx context.Context, meetingID int64) ([]domain.MeetingCountersign, error) {
	out := []domain.MeetingCountersign{}
	err := r.each(ctx, `SELECT b.id, e.document_id, coalesce(g.status, ''), coalesce(g.reason, '') FROM meeting_ballots b
		JOIN meeting_esheets e ON e.ballot_id = b.id
		LEFT JOIN sign_signatures g ON g.id = (SELECT x.id FROM sign_signatures x JOIN sign_signers s ON s.id = x.signer_id
			WHERE x.document_id = e.document_id AND s.role = 'surveyor' ORDER BY x.status = 'rejected', x.id DESC LIMIT 1)
		WHERE b.meeting_id = ? AND b.invalid = '' AND b.annulled_at IS NULL ORDER BY b.id`,
		meetingID, func(s scanner) error {
			var c domain.MeetingCountersign
			err := s.Scan(&c.BallotID, &c.DocumentID, &c.Status, &c.Reason)
			out = append(out, c)
			return err
		})
	return out, err
}
