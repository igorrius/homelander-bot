package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Questionnaires implements domain.QuestionnaireRepo.
type Questionnaires struct{ DB DB }

var _ domain.QuestionnaireRepo = Questionnaires{}

const questionnaireColumns = `id, title, description, schema, audience, houses, entrances, statuses, premise_types,
	target_labels, labels, allow_edit, results_visible, ends_at, state, published_at, closed_at, cancel_reason,
	created_by, updated_by, created_at, updated_at, reminded_at, announce_only`

func scanQuestionnaire(s scanner) (domain.Questionnaire, error) {
	var (
		q                                  domain.Questionnaire
		schema, audience, state, cr, upd   string
		houses, entrances, statuses, types string
		targets, labels                    string
		ends, published, closed, reminded  sql.NullString
		by1, by2                           sql.NullInt64
	)
	if err := s.Scan(&q.ID, &q.Title, &q.Description, &schema, &audience, &houses, &entrances, &statuses, &types,
		&targets, &labels, &q.AllowEdit, &q.ResultsVisible, &ends, &state, &published, &closed, &q.CancelReason,
		&by1, &by2, &cr, &upd, &reminded, &q.AnnounceOnly); err != nil {
		return domain.Questionnaire{}, mapErr(err)
	}
	for _, f := range []struct {
		src string
		dst any
	}{{schema, &q.Schema}, {houses, &q.HouseIDs}, {entrances, &q.EntranceIDs}, {statuses, &q.StatusIDs},
		{types, &q.PremiseTypes}, {targets, &q.TargetLabelIDs}, {labels, &q.LabelIDs}} {
		if err := json.Unmarshal([]byte(f.src), f.dst); err != nil {
			return domain.Questionnaire{}, err
		}
	}
	if q.Schema.Pages == nil {
		q.Schema.Pages = []domain.QPage{}
	}
	q.Audience, q.State = domain.QAudience(audience), domain.QState(state)
	q.EndsAt, q.PublishedAt, q.ClosedAt, q.RemindedAt = parseTimePtr(ends), parseTimePtr(published), parseTimePtr(closed), parseTimePtr(reminded)
	q.CreatedBy, q.UpdatedBy = intPtr(by1), intPtr(by2)
	q.CreatedAt, q.UpdatedAt = parseTime(cr), parseTime(upd)
	return q, nil
}

const questionnaireSet = `title = ?, description = ?, schema = ?, audience = ?, houses = ?, entrances = ?, statuses = ?,
	premise_types = ?, target_labels = ?, labels = ?, allow_edit = ?, results_visible = ?, ends_at = ?, state = ?,
	published_at = ?, closed_at = ?, cancel_reason = ?, reminded_at = ?, announce_only = ?, updated_by = ?, updated_at = ?`

func questionnaireArgs(q *domain.Questionnaire) ([]any, error) {
	for _, s := range []*[]int64{&q.HouseIDs, &q.EntranceIDs, &q.StatusIDs, &q.TargetLabelIDs, &q.LabelIDs} {
		if *s == nil {
			*s = []int64{}
		}
	}
	if q.PremiseTypes == nil {
		q.PremiseTypes = []domain.PremiseType{}
	}
	if q.Schema.Pages == nil {
		q.Schema.Pages = []domain.QPage{}
	}
	var enc [7]string
	for i, v := range []any{q.Schema, q.HouseIDs, q.EntranceIDs, q.StatusIDs, q.PremiseTypes, q.TargetLabelIDs, q.LabelIDs} {
		s, err := jsonArg(v)
		if err != nil {
			return nil, err
		}
		enc[i] = s
	}
	return []any{q.Title, q.Description, enc[0], string(q.Audience), enc[1], enc[2], enc[3], enc[4], enc[5], enc[6],
		q.AllowEdit, q.ResultsVisible, fmtTimePtr(q.EndsAt), string(q.State), fmtTimePtr(q.PublishedAt),
		fmtTimePtr(q.ClosedAt), q.CancelReason, fmtTimePtr(q.RemindedAt), q.AnnounceOnly, nullInt(q.UpdatedBy), fmtTime(q.UpdatedAt)}, nil
}

// Create inserts q and sets its ID.
func (r Questionnaires) Create(ctx context.Context, q *domain.Questionnaire) error {
	args, err := questionnaireArgs(q)
	if err != nil {
		return err
	}
	cols := strings.ReplaceAll(questionnaireSet, " = ?", "")
	stmt := `INSERT INTO questionnaires (` + cols + `, created_by, created_at) VALUES (?` + strings.Repeat(", ?", len(args)+1) + `)`
	res, err := r.DB.Q(ctx).ExecContext(ctx, stmt, append(args, nullInt(q.CreatedBy), fmtTime(q.CreatedAt))...)
	if err != nil {
		return mapErr(err)
	}
	q.ID, err = res.LastInsertId()
	return err
}

// Update writes everything but the creation fields.
func (r Questionnaires) Update(ctx context.Context, q *domain.Questionnaire) error {
	args, err := questionnaireArgs(q)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE questionnaires SET `+questionnaireSet+` WHERE id = ?`, append(args, q.ID)...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns one questionnaire.
func (r Questionnaires) Get(ctx context.Context, id int64) (domain.Questionnaire, error) {
	return scanQuestionnaire(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+questionnaireColumns+` FROM questionnaires WHERE id = ?`, id))
}

func (r Questionnaires) query(ctx context.Context, q string, args ...any) ([]domain.Questionnaire, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Questionnaire{}
	for rows.Next() {
		x, err := scanQuestionnaire(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// List returns questionnaires in the given states (all when empty), newest first.
func (r Questionnaires) List(ctx context.Context, states []domain.QState, limit, offset int) ([]domain.Questionnaire, int, error) {
	where, args := "", []any{}
	if len(states) > 0 {
		where = ` WHERE state IN (?` + strings.Repeat(", ?", len(states)-1) + `)`
		for _, s := range states {
			args = append(args, string(s))
		}
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM questionnaires`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	out, err := r.query(ctx, `SELECT `+questionnaireColumns+` FROM questionnaires`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	return out, total, err
}

// Due returns open questionnaires whose end has come, oldest end first.
func (r Questionnaires) Due(ctx context.Context, now time.Time) ([]domain.Questionnaire, error) {
	return r.query(ctx, `SELECT `+questionnaireColumns+` FROM questionnaires
		WHERE state = 'open' AND ends_at IS NOT NULL AND ends_at <= ? ORDER BY ends_at, id`, fmtTime(now))
}

// Delete removes a questionnaire with its responses.
func (r Questionnaires) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM questionnaires WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

const responseColumns = `id, questionnaire_id, unit, premise_id, answers, state, by_user, via, created_at, updated_at, submitted_at`

func scanResponse(s scanner) (domain.QResponse, error) {
	var (
		x                    domain.QResponse
		unit, answers, state string
		cr, upd              string
		premise, by          sql.NullInt64
		submitted            sql.NullString
	)
	if err := s.Scan(&x.ID, &x.QuestionnaireID, &unit, &premise, &answers, &state, &by, &x.Via, &cr, &upd, &submitted); err != nil {
		return domain.QResponse{}, mapErr(err)
	}
	u, err := domain.ParsePollUnit(unit)
	if err != nil {
		return domain.QResponse{}, err
	}
	if err := json.Unmarshal([]byte(answers), &x.Answers); err != nil {
		return domain.QResponse{}, err
	}
	if x.Answers == nil {
		x.Answers = map[string]domain.QAnswer{}
	}
	x.Unit, x.PremiseID, x.By, x.State = u, intPtr(premise), intPtr(by), domain.QResponseState(state)
	x.CreatedAt, x.UpdatedAt, x.SubmittedAt = parseTime(cr), parseTime(upd), parseTimePtr(submitted)
	return x, nil
}

// Response returns a unit's response.
func (r Questionnaires) Response(ctx context.Context, qid int64, unit domain.PollUnit) (domain.QResponse, error) {
	return scanResponse(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+responseColumns+` FROM questionnaire_responses
		WHERE questionnaire_id = ? AND unit = ?`, qid, unit.Key()))
}

// SaveResponse inserts or replaces a unit's response.
func (r Questionnaires) SaveResponse(ctx context.Context, x *domain.QResponse) error {
	if x.Answers == nil {
		x.Answers = map[string]domain.QAnswer{}
	}
	answers, err := jsonArg(x.Answers)
	if err != nil {
		return err
	}
	row := r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO questionnaire_responses
		(questionnaire_id, unit, premise_id, answers, state, by_user, via, created_at, updated_at, submitted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (questionnaire_id, unit) DO UPDATE SET premise_id = excluded.premise_id, answers = excluded.answers,
			state = excluded.state, by_user = excluded.by_user, via = excluded.via, updated_at = excluded.updated_at,
			submitted_at = excluded.submitted_at
		RETURNING id`,
		x.QuestionnaireID, x.Unit.Key(), nullInt(x.PremiseID), answers, string(x.State), nullInt(x.By), x.Via,
		fmtTime(x.CreatedAt), fmtTime(x.UpdatedAt), fmtTimePtr(x.SubmittedAt))
	return mapErr(row.Scan(&x.ID))
}

// Responses returns every response of a questionnaire, by unit.
func (r Questionnaires) Responses(ctx context.Context, qid int64) ([]domain.QResponse, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+responseColumns+` FROM questionnaire_responses
		WHERE questionnaire_id = ? ORDER BY unit`, qid)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.QResponse{}
	for rows.Next() {
		x, err := scanResponse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// CountResponses returns how many responses are submitted and how many are drafts.
func (r Questionnaires) CountResponses(ctx context.Context, qid int64) (submitted, drafts int, err error) {
	err = r.DB.Q(ctx).QueryRowContext(ctx, `SELECT
		coalesce(sum(state = 'submitted'), 0), coalesce(sum(state = 'draft'), 0)
		FROM questionnaire_responses WHERE questionnaire_id = ?`, qid).Scan(&submitted, &drafts)
	return submitted, drafts, err
}
