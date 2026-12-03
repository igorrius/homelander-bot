package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Polls implements domain.PollRepo.
type Polls struct{ DB DB }

var _ domain.PollRepo = Polls{}

const pollColumns = `id, question, description, standard, options, multiple, max_choices, houses, statuses, labels,
	count_mode, ends_at, live_results, open_vote, show_on_site, rule_option, rule_percent, rule_base, state,
	published_at, closed_at, cancel_reason, result, dirty, reminded_at, edited_at, created_by, updated_by, created_at, updated_at, premise_types, entrances`

func jsonArg(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func scanPoll(s scanner) (domain.Poll, error) {
	var (
		p                                 domain.Poll
		options, houses, statuses, labels string
		types, entrances                  string
		count, ends, base, state          string
		cr, upd                           string
		ruleOpt, by1, by2                 sql.NullInt64
		published, closed, reminded, ed   sql.NullString
		result                            sql.NullString
	)
	if err := s.Scan(&p.ID, &p.Question, &p.Description, &p.Standard, &options, &p.Multiple, &p.MaxChoices,
		&houses, &statuses, &labels, &count, &ends, &p.LiveResults, &p.OpenVote, &p.ShowOnSite, &ruleOpt,
		&p.RulePercent, &base, &state, &published, &closed, &p.CancelReason, &result, &p.Dirty, &reminded, &ed,
		&by1, &by2, &cr, &upd, &types, &entrances); err != nil {
		return domain.Poll{}, mapErr(err)
	}
	for _, f := range []struct {
		src string
		dst any
	}{{options, &p.Options}, {houses, &p.HouseIDs}, {statuses, &p.StatusIDs}, {labels, &p.LabelIDs}, {types, &p.PremiseTypes}, {entrances, &p.EntranceIDs}} {
		if err := json.Unmarshal([]byte(f.src), f.dst); err != nil {
			return domain.Poll{}, err
		}
	}
	if result.Valid {
		p.Result = &domain.PollResult{}
		if err := json.Unmarshal([]byte(result.String), p.Result); err != nil {
			return domain.Poll{}, err
		}
	}
	if ruleOpt.Valid {
		n := int(ruleOpt.Int64)
		p.RuleOption = &n
	}
	p.Count, p.RuleBase, p.State = domain.CountMode(count), domain.RuleBase(base), domain.PollState(state)
	p.EndsAt, p.CreatedAt, p.UpdatedAt = parseTime(ends), parseTime(cr), parseTime(upd)
	p.PublishedAt, p.ClosedAt = parseTimePtr(published), parseTimePtr(closed)
	p.RemindedAt, p.EditedAt = parseTimePtr(reminded), parseTimePtr(ed)
	p.CreatedBy, p.UpdatedBy = intPtr(by1), intPtr(by2)
	return p, nil
}

// pollArgs returns the values of every column but id and created_*, in pollColumns order.
func pollArgs(p *domain.Poll) ([]any, error) {
	for _, s := range []*[]int64{&p.HouseIDs, &p.StatusIDs, &p.LabelIDs, &p.EntranceIDs} {
		if *s == nil {
			*s = []int64{}
		}
	}
	if p.Options == nil {
		p.Options = []domain.PollOption{}
	}
	if p.PremiseTypes == nil {
		p.PremiseTypes = []domain.PremiseType{}
	}
	var enc [6]string
	for i, v := range []any{p.Options, p.HouseIDs, p.StatusIDs, p.LabelIDs, p.PremiseTypes, p.EntranceIDs} {
		s, err := jsonArg(v)
		if err != nil {
			return nil, err
		}
		enc[i] = s
	}
	var result any
	if p.Result != nil {
		s, err := jsonArg(p.Result)
		if err != nil {
			return nil, err
		}
		result = s
	}
	var ruleOpt any
	if p.RuleOption != nil {
		ruleOpt = *p.RuleOption
	}
	return []any{p.Question, p.Description, p.Standard, enc[0], p.Multiple, p.MaxChoices, enc[1], enc[2], enc[3],
		string(p.Count), fmtTime(p.EndsAt), p.LiveResults, p.OpenVote, p.ShowOnSite, ruleOpt, p.RulePercent,
		string(p.RuleBase), string(p.State), fmtTimePtr(p.PublishedAt), fmtTimePtr(p.ClosedAt), p.CancelReason,
		result, p.Dirty, fmtTimePtr(p.RemindedAt), fmtTimePtr(p.EditedAt), nullInt(p.UpdatedBy), fmtTime(p.UpdatedAt), enc[4], enc[5]}, nil
}

const pollSet = `question = ?, description = ?, standard = ?, options = ?, multiple = ?, max_choices = ?, houses = ?,
	statuses = ?, labels = ?, count_mode = ?, ends_at = ?, live_results = ?, open_vote = ?, show_on_site = ?,
	rule_option = ?, rule_percent = ?, rule_base = ?, state = ?, published_at = ?, closed_at = ?, cancel_reason = ?,
	result = ?, dirty = ?, reminded_at = ?, edited_at = ?, updated_by = ?, updated_at = ?, premise_types = ?, entrances = ?`

// Create inserts p and sets its ID.
func (r Polls) Create(ctx context.Context, p *domain.Poll) error {
	if p.RuleBase == "" {
		p.RuleBase = domain.RuleOfEligible
	}
	args, err := pollArgs(p)
	if err != nil {
		return err
	}
	cols := strings.ReplaceAll(pollSet, " = ?", "")
	q := `INSERT INTO polls (` + cols + `, created_by, created_at) VALUES (?` + strings.Repeat(", ?", len(args)+1) + `)`
	res, err := r.DB.Q(ctx).ExecContext(ctx, q, append(args, nullInt(p.CreatedBy), fmtTime(p.CreatedAt))...)
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// Update writes everything but the creation fields.
func (r Polls) Update(ctx context.Context, p *domain.Poll) error {
	args, err := pollArgs(p)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE polls SET `+pollSet+` WHERE id = ?`, append(args, p.ID)...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns a poll.
func (r Polls) Get(ctx context.Context, id int64) (domain.Poll, error) {
	return scanPoll(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+pollColumns+` FROM polls WHERE id = ?`, id))
}

func (r Polls) query(ctx context.Context, q string, args ...any) ([]domain.Poll, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Poll{}
	for rows.Next() {
		p, err := scanPoll(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// List returns polls in the given states (all when empty), newest first.
func (r Polls) List(ctx context.Context, states []domain.PollState, limit, offset int) ([]domain.Poll, int, error) {
	where, args := "", []any{}
	if len(states) > 0 {
		where = ` WHERE state IN (?` + strings.Repeat(", ?", len(states)-1) + `)`
		for _, s := range states {
			args = append(args, string(s))
		}
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM polls`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	out, err := r.query(ctx, `SELECT `+pollColumns+` FROM polls`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	return out, total, err
}

// Due returns open polls whose end has come, oldest end first.
func (r Polls) Due(ctx context.Context, now time.Time) ([]domain.Poll, error) {
	return r.query(ctx, `SELECT `+pollColumns+` FROM polls WHERE state = 'open' AND ends_at <= ? ORDER BY ends_at, id`, fmtTime(now))
}

// Open returns the open polls, oldest end first.
func (r Polls) Open(ctx context.Context) ([]domain.Poll, error) {
	return r.query(ctx, `SELECT `+pollColumns+` FROM polls WHERE state = 'open' ORDER BY ends_at, id`)
}

// Delete removes a poll with its ballots, history and messages.
func (r Polls) Delete(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM polls WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanBallot(s scanner) (domain.Ballot, error) {
	var (
		b      domain.Ballot
		unit   string
		by     sql.NullInt64
		castAt string
	)
	if err := s.Scan(&b.PollID, &unit, &b.Mask, &by, &b.Via, &b.Version, &castAt); err != nil {
		return domain.Ballot{}, mapErr(err)
	}
	u, err := domain.ParsePollUnit(unit)
	if err != nil {
		return domain.Ballot{}, err
	}
	b.Unit, b.CastBy, b.CastAt = u, by.Int64, parseTime(castAt)
	return b, nil
}

const ballotColumns = `poll_id, unit, mask, cast_by, via, version, cast_at`

func userArg(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// Ballot returns a unit's ballot.
func (r Polls) Ballot(ctx context.Context, pollID int64, unit string) (domain.Ballot, error) {
	return scanBallot(r.DB.Q(ctx).QueryRowContext(ctx,
		`SELECT `+ballotColumns+` FROM poll_ballots WHERE poll_id = ? AND unit = ?`, pollID, unit))
}

// Ballots returns a poll's ballots by unit.
func (r Polls) Ballots(ctx context.Context, pollID int64) ([]domain.Ballot, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+ballotColumns+` FROM poll_ballots WHERE poll_id = ? ORDER BY unit`, pollID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Ballot{}
	for rows.Next() {
		b, err := scanBallot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// PutBallot inserts (seenVersion 0) or updates the ballot stored with seenVersion.
func (r Polls) PutBallot(ctx context.Context, b *domain.Ballot, seenVersion int) error {
	if seenVersion == 0 {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO poll_ballots (`+ballotColumns+`) VALUES (?, ?, ?, ?, ?, 1, ?)`,
			b.PollID, b.Unit.Key(), int64(b.Mask), userArg(b.CastBy), b.Via, fmtTime(b.CastAt)); err != nil {
			return mapErr(err)
		}
		b.Version = 1
		return nil
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE poll_ballots SET mask = ?, cast_by = ?, via = ?, version = ?, cast_at = ?
		WHERE poll_id = ? AND unit = ? AND version = ?`,
		int64(b.Mask), userArg(b.CastBy), b.Via, seenVersion+1, fmtTime(b.CastAt), b.PollID, b.Unit.Key(), seenVersion)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrConflict
	}
	b.Version = seenVersion + 1
	return nil
}

// AddChange records a cast or change of a ballot.
func (r Polls) AddChange(ctx context.Context, c *domain.BallotChange) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO poll_changes (poll_id, unit, from_mask, to_mask, by_user, via, at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, c.PollID, c.Unit.Key(), int64(c.From), int64(c.To), userArg(c.By), c.Via, fmtTime(c.At))
	if err != nil {
		return mapErr(err)
	}
	c.ID, err = res.LastInsertId()
	return err
}

// Changes returns the history of one unit ("" = all), oldest first.
func (r Polls) Changes(ctx context.Context, pollID int64, unit string) ([]domain.BallotChange, error) {
	q, args := `SELECT id, poll_id, unit, from_mask, to_mask, by_user, via, at FROM poll_changes WHERE poll_id = ?`, []any{pollID}
	if unit != "" {
		q, args = q+` AND unit = ?`, append(args, unit)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.BallotChange{}
	for rows.Next() {
		var (
			c     domain.BallotChange
			u, at string
			by    sql.NullInt64
		)
		if err := rows.Scan(&c.ID, &c.PollID, &u, &c.From, &c.To, &by, &c.Via, &at); err != nil {
			return nil, err
		}
		unit, err := domain.ParsePollUnit(u)
		if err != nil {
			return nil, err
		}
		c.Unit, c.By, c.At = unit, by.Int64, parseTime(at)
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddMessage records a message the bot sent for a poll.
func (r Polls) AddMessage(ctx context.Context, m *domain.PollMessage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO poll_messages (poll_id, kind, user_id, unit, messenger, chat_id,
		thread_id, message_id, superseded, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.PollID, m.Kind, nullInt(m.UserID), m.Unit, m.Messenger, m.To.ChatID, m.To.ThreadID, m.MessageID, m.Superseded,
		fmtTime(m.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	m.ID, err = res.LastInsertId()
	return err
}

// Messages returns a poll's messages of a kind ("" = all), by id.
func (r Polls) Messages(ctx context.Context, pollID int64, kind string) ([]domain.PollMessage, error) {
	q, args := `SELECT id, poll_id, kind, user_id, unit, messenger, chat_id, thread_id, message_id, superseded, created_at
		FROM poll_messages WHERE poll_id = ?`, []any{pollID}
	if kind != "" {
		q, args = q+` AND kind = ?`, append(args, kind)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.PollMessage{}
	for rows.Next() {
		var (
			m  domain.PollMessage
			u  sql.NullInt64
			at string
		)
		if err := rows.Scan(&m.ID, &m.PollID, &m.Kind, &u, &m.Unit, &m.Messenger, &m.To.ChatID, &m.To.ThreadID,
			&m.MessageID, &m.Superseded, &at); err != nil {
			return nil, err
		}
		m.UserID, m.CreatedAt = intPtr(u), parseTime(at)
		out = append(out, m)
	}
	return out, rows.Err()
}

// BallotMessage returns a person's ballot message by its id.
func (r Polls) BallotMessage(ctx context.Context, pollID, userID int64, messageID string) (domain.PollMessage, error) {
	var (
		m  domain.PollMessage
		u  sql.NullInt64
		at string
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id, poll_id, kind, user_id, unit, messenger, chat_id, thread_id, message_id,
		superseded, created_at FROM poll_messages WHERE poll_id = ? AND user_id = ? AND message_id = ? AND kind = 'ballot'
		ORDER BY id DESC LIMIT 1`, pollID, userID, messageID).
		Scan(&m.ID, &m.PollID, &m.Kind, &u, &m.Unit, &m.Messenger, &m.To.ChatID, &m.To.ThreadID, &m.MessageID, &m.Superseded, &at)
	if err != nil {
		return domain.PollMessage{}, mapErr(err)
	}
	m.UserID, m.CreatedAt = intPtr(u), parseTime(at)
	return m, nil
}

// SetMessageUnit records which unit a person's ballot message now shows.
func (r Polls) SetMessageUnit(ctx context.Context, pollID, userID int64, messageID, unit string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE poll_messages SET unit = ?
		WHERE poll_id = ? AND user_id = ? AND message_id = ? AND kind = 'ballot'`, unit, pollID, userID, messageID)
	return err
}

// SupersedeBallots marks a person's ballot messages of a poll as old.
func (r Polls) SupersedeBallots(ctx context.Context, pollID, userID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE poll_messages SET superseded = 1
		WHERE poll_id = ? AND user_id = ? AND kind = 'ballot'`, pollID, userID)
	return err
}

// KeepEligible stores the units that could vote at closing and marks the poll's units kept.
func (r Polls) KeepEligible(ctx context.Context, pollID int64, units []domain.EligibleUnit) error {
	q := r.DB.Q(ctx)
	if _, err := q.ExecContext(ctx, `DELETE FROM poll_eligible WHERE poll_id = ?`, pollID); err != nil {
		return err
	}
	for _, u := range units {
		var premise any
		if u.PremiseID != 0 {
			premise = u.PremiseID
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO poll_eligible (poll_id, unit, premise_id) VALUES (?, ?, ?)`,
			pollID, u.Unit.Key(), premise); err != nil {
			return mapErr(err)
		}
	}
	res, err := q.ExecContext(ctx, `UPDATE polls SET eligible_kept = 1 WHERE id = ?`, pollID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// KeptEligible returns the units kept at closing, and whether they were kept.
func (r Polls) KeptEligible(ctx context.Context, pollID int64) ([]domain.EligibleUnit, bool, error) {
	var kept bool
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT eligible_kept FROM polls WHERE id = ?`, pollID).Scan(&kept); err != nil {
		return nil, false, mapErr(err)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT unit, premise_id FROM poll_eligible WHERE poll_id = ? ORDER BY unit`, pollID)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.EligibleUnit
	for rows.Next() {
		var (
			key     string
			premise sql.NullInt64
		)
		if err := rows.Scan(&key, &premise); err != nil {
			return nil, false, err
		}
		u, err := domain.ParsePollUnit(key)
		if err != nil {
			return nil, false, err
		}
		out = append(out, domain.EligibleUnit{Unit: u, PremiseID: premise.Int64})
	}
	return out, kept, rows.Err()
}
