package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// AddPremises stores the premises of a voting that starts.
func (r Meetings) AddPremises(ctx context.Context, meetingID int64, ps []domain.MeetingPremise) error {
	for _, p := range ps {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_premises (meeting_id, premise_id, house, number, type, sort_key, area)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, meetingID, p.ID, p.House, p.Number, string(p.Type), p.SortKey, p.Area); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Premises returns the stored premises, by house and number.
func (r Meetings) Premises(ctx context.Context, meetingID int64) ([]domain.MeetingPremise, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT premise_id, house, number, type, sort_key, area FROM meeting_premises
		WHERE meeting_id = ? ORDER BY house = '', house, sort_key, premise_id`, meetingID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.MeetingPremise{}
	for rows.Next() {
		var (
			p   domain.MeetingPremise
			typ string
		)
		if err := rows.Scan(&p.ID, &p.House, &p.Number, &typ, &p.SortKey, &p.Area); err != nil {
			return nil, mapErr(err)
		}
		p.Type = domain.PremiseType(typ)
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateBallot stores a ballot with its shares, answers and files.
func (r Meetings) CreateBallot(ctx context.Context, b *domain.MeetingBallot) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_ballots (meeting_id, way, signed_on, signer, document, invalid, note,
		created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, b.MeetingID, b.Way, b.SignedOn, b.Signer, b.Document, b.Invalid,
		b.Note, nullInt(b.CreatedBy), fmtTime(b.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	if b.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	for i, s := range b.Shares {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_ballot_shares (ballot_id, position, ownership_id, owner_id,
			premise_id, owner_name, house, number, type, area, share_num, share_den) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			b.ID, i, nullID(s.OwnershipID), nullID(s.OwnerID), s.PremiseID, s.OwnerName, s.House, s.Number, string(s.Type), s.Area,
			s.Share.Num, s.Share.Den); err != nil {
			return mapErr(err)
		}
	}
	for q, a := range b.Answers {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_ballot_answers (ballot_id, question_id, answer) VALUES (?, ?, ?)`,
			b.ID, q, a); err != nil {
			return mapErr(err)
		}
	}
	ids := make([]int64, 0, len(b.Files))
	for _, f := range b.Files {
		ids = append(ids, f.ID)
	}
	return r.AddBallotFiles(ctx, b.ID, ids)
}

// AddBallotFiles ties scans to a ballot.
func (r Meetings) AddBallotFiles(ctx context.Context, id int64, fileIDs []int64) error {
	for _, f := range fileIDs {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_ballot_files (file_id, ballot_id) VALUES (?, ?)`, f, id); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// AnnulBallot takes a ballot out of the count.
func (r Meetings) AnnulBallot(ctx context.Context, id int64, by *int64, at time.Time, reason string) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE meeting_ballots SET annulled_by = ?, annulled_at = ?, annul_reason = ?
		WHERE id = ? AND annulled_at IS NULL`, nullInt(by), fmtTime(at), reason, id)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return domain.ErrConflict
	}
	return err
}

// Ballots returns every ballot of a meeting, in the order they were entered.
func (r Meetings) Ballots(ctx context.Context, meetingID int64) ([]domain.MeetingBallot, error) {
	out := []domain.MeetingBallot{}
	at := map[int64]int{}
	err := r.each(ctx, `SELECT b.id, b.way, b.signed_on, b.signer, b.document, b.invalid, b.note, b.created_by, b.created_at, b.annulled_by,
		b.annulled_at, b.annul_reason, coalesce(e.document_id, 0) FROM meeting_ballots b LEFT JOIN meeting_esheets e ON e.ballot_id = b.id
		WHERE b.meeting_id = ? ORDER BY b.id`, meetingID, func(s scanner) error {
		var (
			b        = domain.MeetingBallot{MeetingID: meetingID, Answers: map[int64]string{}}
			by, aBy  sql.NullInt64
			created  string
			annulled sql.NullString
		)
		if err := s.Scan(&b.ID, &b.Way, &b.SignedOn, &b.Signer, &b.Document, &b.Invalid, &b.Note, &by, &created, &aBy, &annulled,
			&b.AnnulReason, &b.SignDocID); err != nil {
			return err
		}
		b.CreatedBy, b.CreatedAt, b.AnnulledBy, b.AnnulledAt = intPtr(by), parseTime(created), intPtr(aBy), parseTimePtr(annulled)
		at[b.ID] = len(out)
		out = append(out, b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = r.each(ctx, `SELECT s.ballot_id, s.ownership_id, s.owner_id, s.premise_id, s.owner_name, s.house, s.number, s.type, s.area,
		s.share_num, s.share_den FROM meeting_ballot_shares s JOIN meeting_ballots b ON b.id = s.ballot_id WHERE b.meeting_id = ?
		ORDER BY s.ballot_id, s.position`, meetingID, func(s scanner) error {
		var (
			x          domain.BallotShare
			ballot     int64
			own, owner sql.NullInt64
			typ        string
		)
		if err := s.Scan(&ballot, &own, &owner, &x.PremiseID, &x.OwnerName, &x.House, &x.Number, &typ, &x.Area, &x.Share.Num,
			&x.Share.Den); err != nil {
			return err
		}
		x.OwnershipID, x.OwnerID, x.Type = own.Int64, owner.Int64, domain.PremiseType(typ)
		out[at[ballot]].Shares = append(out[at[ballot]].Shares, x)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = r.each(ctx, `SELECT a.ballot_id, a.question_id, a.answer FROM meeting_ballot_answers a JOIN meeting_ballots b
		ON b.id = a.ballot_id WHERE b.meeting_id = ?`, meetingID, func(s scanner) error {
		var (
			ballot, q int64
			a         string
		)
		if err := s.Scan(&ballot, &q, &a); err != nil {
			return err
		}
		out[at[ballot]].Answers[q] = a
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = r.each(ctx, `SELECT f.ballot_id, f.file_id FROM meeting_ballot_files f JOIN meeting_ballots b ON b.id = f.ballot_id
		WHERE b.meeting_id = ? ORDER BY f.file_id`, meetingID, func(s scanner) error {
		var ballot, f int64
		if err := s.Scan(&ballot, &f); err != nil {
			return err
		}
		out[at[ballot]].Files = append(out[at[ballot]].Files, domain.StoredFile{ID: f})
		return nil
	})
	return out, err
}

// each calls f for every row of a query about one meeting.
func (r Meetings) each(ctx context.Context, q string, meetingID int64, f func(scanner) error) error {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, meetingID)
	if err != nil {
		return mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := f(rows); err != nil {
			return mapErr(err)
		}
	}
	return rows.Err()
}
