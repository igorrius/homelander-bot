package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Meetings implements domain.MeetingRepo.
type Meetings struct{ DB DB }

var _ domain.MeetingRepo = Meetings{}

const meetingCols = `id, title, organisation, held_on, held_at, place, survey_from, survey_to, intro, surveyor, state, settings, rev,
	total_area, premises, created_by, created_at, updated_at, started_by, started_at, cancelled_by, cancelled_at, cancel_reason,
	closed_by, closed_at, owners_total, invited_at, reminded_at, protocol`

func scanMeeting(s scanner) (domain.Meeting, error) {
	var (
		m                          domain.Meeting
		settings, created, updated string
		protocol                   string
		area, premises, by         sql.NullInt64
		startedBy, cBy, closedBy   sql.NullInt64
		owners                     sql.NullInt64
		started, cancelled, closed sql.NullString
		invited, reminded          sql.NullString
	)
	if err := s.Scan(&m.ID, &m.Title, &m.Organisation, &m.HeldOn, &m.HeldAt, &m.Place, &m.SurveyFrom, &m.SurveyTo, &m.Intro,
		&m.Surveyor, &m.State, &settings, &m.Rev, &area, &premises, &by, &created, &updated, &startedBy, &started, &cBy, &cancelled,
		&m.CancelReason, &closedBy, &closed, &owners, &invited, &reminded, &protocol); err != nil {
		return m, mapErr(err)
	}
	m.Settings.Tell = domain.TellVoters // settings saved before the choice existed
	if err := json.Unmarshal([]byte(settings), &m.Settings); err != nil {
		return m, err
	}
	if err := json.Unmarshal([]byte(protocol), &m.Protocol); err != nil {
		return m, err
	}
	m.TotalArea, m.VotingPremises, m.CreatedBy, m.StartedBy, m.CancelledBy = intPtr(area), intPtr(premises), intPtr(by), intPtr(startedBy), intPtr(cBy)
	m.CreatedAt, m.UpdatedAt = parseTime(created), parseTime(updated)
	m.StartedAt, m.CancelledAt, m.ClosedAt = parseTimePtr(started), parseTimePtr(cancelled), parseTimePtr(closed)
	m.InvitedAt, m.RemindedAt = parseTimePtr(invited), parseTimePtr(reminded)
	m.ClosedBy, m.OwnersTotal = intPtr(closedBy), intPtr(owners)
	if m.State == domain.MeetingOpen && m.ClosedAt != nil {
		m.State = domain.MeetingClosed
	}
	return m, nil
}

// Create inserts a meeting without its questions.
func (r Meetings) Create(ctx context.Context, m *domain.Meeting) error {
	set, err := json.Marshal(m.Settings)
	if err != nil {
		return err
	}
	m.Rev = 1
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meetings (title, organisation, held_on, held_at, place, survey_from,
		survey_to, intro, surveyor, state, settings, rev, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, m.Title, m.Organisation, m.HeldOn, m.HeldAt, m.Place, m.SurveyFrom,
		m.SurveyTo, m.Intro, m.Surveyor, m.State, string(set), m.Rev, nullInt(m.CreatedBy), fmtTime(m.CreatedAt), fmtTime(m.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	m.ID, err = res.LastInsertId()
	return err
}

// Update saves a meeting if nobody saved it since it was read.
func (r Meetings) Update(ctx context.Context, m *domain.Meeting) error {
	set, err := json.Marshal(m.Settings)
	if err != nil {
		return err
	}
	protocol, err := json.Marshal(m.Protocol)
	if err != nil {
		return err
	}
	state := m.State
	if state == domain.MeetingClosed { // stored as open with closed_at
		state = domain.MeetingOpen
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE meetings SET title = ?, organisation = ?, held_on = ?, held_at = ?, place = ?,
		survey_from = ?, survey_to = ?, intro = ?, surveyor = ?, state = ?, settings = ?, rev = rev + 1, total_area = ?, premises = ?,
		updated_at = ?, started_by = ?, started_at = ?, cancelled_by = ?, cancelled_at = ?, cancel_reason = ?,
		closed_by = ?, closed_at = ?, owners_total = ?, protocol = ?
		WHERE id = ? AND rev = ?`, m.Title, m.Organisation, m.HeldOn, m.HeldAt, m.Place, m.SurveyFrom, m.SurveyTo, m.Intro,
		m.Surveyor, state, string(set), nullInt(m.TotalArea), nullInt(m.VotingPremises), fmtTime(m.UpdatedAt), nullInt(m.StartedBy), fmtTimePtr(m.StartedAt),
		nullInt(m.CancelledBy), fmtTimePtr(m.CancelledAt), m.CancelReason,
		nullInt(m.ClosedBy), fmtTimePtr(m.ClosedAt), nullInt(m.OwnersTotal), string(protocol), m.ID, m.Rev)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrConflict
	}
	m.Rev++
	return nil
}

// Delete removes a meeting with its questions and voters.
func (r Meetings) Delete(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM meetings WHERE id = ?`, id))
}

// Get returns a meeting with its questions.
func (r Meetings) Get(ctx context.Context, id int64) (domain.Meeting, error) {
	m, err := scanMeeting(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+meetingCols+` FROM meetings WHERE id = ?`, id))
	if err != nil {
		return m, err
	}
	qs, err := r.questions(ctx, `WHERE meeting_id = ?`, id)
	m.Questions = qs[id]
	return m, err
}

// List returns every meeting with its questions, newest first.
func (r Meetings) List(ctx context.Context) ([]domain.Meeting, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+meetingCols+` FROM meetings ORDER BY id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Meeting{}
	for rows.Next() {
		m, err := scanMeeting(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	qs, err := r.questions(ctx, ``)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Questions = qs[out[i].ID]
	}
	return out, nil
}

// questions returns the questions, by meeting and in order, with their files.
func (r Meetings) questions(ctx context.Context, where string, args ...any) (map[int64][]domain.MeetingQuestion, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, meeting_id, title, resolution, counting, majority, on_sheet, withdrawn
		FROM meeting_questions `+where+` ORDER BY meeting_id, position`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]domain.MeetingQuestion{}
	for rows.Next() {
		var (
			q       domain.MeetingQuestion
			meeting int64
		)
		if err := rows.Scan(&q.ID, &meeting, &q.Title, &q.Resolution, &q.Counting, &q.Majority, &q.OnSheet, &q.Withdrawn); err != nil {
			return nil, mapErr(err)
		}
		out[meeting] = append(out[meeting], q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	ties, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT f.question_id, f.file_id FROM meeting_files f
		JOIN meeting_questions q ON q.id = f.question_id `+where+` ORDER BY f.file_id`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = ties.Close() }()
	files := map[int64][]int64{}
	for ties.Next() {
		var q, f int64
		if err := ties.Scan(&q, &f); err != nil {
			return nil, mapErr(err)
		}
		files[q] = append(files[q], f)
	}
	if err := ties.Err(); err != nil {
		return nil, err
	}
	_ = ties.Close()
	for m := range out {
		for i := range out[m] {
			for _, id := range files[out[m][i].ID] {
				f, err := Files(r).File(ctx, id)
				if err != nil {
					return nil, err
				}
				out[m][i].Files = append(out[m][i].Files, f)
			}
		}
	}
	return out, nil
}

// SaveQuestions makes the agenda exactly qs.
func (r Meetings) SaveQuestions(ctx context.Context, meetingID int64, qs []domain.MeetingQuestion) error {
	keep := []int64{}
	for i := range qs {
		q := &qs[i]
		args := []any{i + 1, q.Title, q.Resolution, q.Counting, q.Majority, boolInt(q.OnSheet), boolInt(q.Withdrawn)}
		if q.ID == 0 {
			res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_questions (position, title, resolution, counting, majority,
				on_sheet, withdrawn, meeting_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, append(args, meetingID)...)
			if err != nil {
				return mapErr(err)
			}
			if q.ID, err = res.LastInsertId(); err != nil {
				return err
			}
		} else if err := affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE meeting_questions SET position = ?, title = ?, resolution = ?,
			counting = ?, majority = ?, on_sheet = ?, withdrawn = ? WHERE id = ? AND meeting_id = ?`, append(args, q.ID, meetingID)...)); err != nil {
			return err
		}
		keep = append(keep, q.ID)
	}
	ids, err := json.Marshal(keep)
	if err != nil {
		return err
	}
	if _, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM meeting_files WHERE question_id IN
		(SELECT id FROM meeting_questions WHERE meeting_id = ?)`, meetingID); err != nil {
		return mapErr(err)
	}
	if _, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM meeting_questions WHERE meeting_id = ?
		AND id NOT IN (SELECT value FROM json_each(?))`, meetingID, string(ids)); err != nil {
		return mapErr(err)
	}
	for _, q := range qs {
		for _, f := range q.Files {
			if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_files (file_id, question_id) VALUES (?, ?)`, f.ID, q.ID); err != nil {
				return mapErr(err)
			}
		}
	}
	return nil
}

// AddVoters stores the voters of a voting that starts.
func (r Meetings) AddVoters(ctx context.Context, meetingID int64, vs []domain.MeetingVoter) error {
	for _, v := range vs {
		fields, err := json.Marshal(v.Fields)
		if err != nil {
			return err
		}
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO meeting_voters (meeting_id, ownership_id, owner_id, premise_id,
			owner_name, house, number, type, sort_key, area, share_num, share_den, rep_name, rep_from, rep_to, fields)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, meetingID, v.OwnershipID, v.OwnerID, v.PremiseID, v.OwnerName,
			v.House, v.Number, string(v.Type), v.SortKey, v.Area, v.Share.Num, v.Share.Den, v.RepName, v.RepFrom, v.RepTo,
			string(fields)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Voters returns the stored voters, by house and premise.
func (r Meetings) Voters(ctx context.Context, meetingID int64) ([]domain.MeetingVoter, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT ownership_id, owner_id, premise_id, owner_name, house, number, type, sort_key,
		area, share_num, share_den, rep_name, rep_from, rep_to, fields FROM meeting_voters WHERE meeting_id = ?
		ORDER BY house = '', house, sort_key, ownership_id`, meetingID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.MeetingVoter{}
	for rows.Next() {
		var (
			v           domain.MeetingVoter
			typ, fields string
		)
		if err := rows.Scan(&v.OwnershipID, &v.OwnerID, &v.PremiseID, &v.OwnerName, &v.House, &v.Number, &typ, &v.SortKey, &v.Area,
			&v.Share.Num, &v.Share.Den, &v.RepName, &v.RepFrom, &v.RepTo, &fields); err != nil {
			return nil, mapErr(err)
		}
		if err := json.Unmarshal([]byte(fields), &v.Fields); err != nil {
			return nil, err
		}
		v.Type = domain.PremiseType(typ)
		out = append(out, v)
	}
	return out, rows.Err()
}
