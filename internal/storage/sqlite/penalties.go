package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Penalties implements domain.PenaltyRepo.
type Penalties struct{ DB DB }

var _ domain.PenaltyRepo = Penalties{}

const penaltyColumns = `p.id, p.kind, p.messenger, p.external_user_id, p.name_snapshot, p.username_snapshot, p.starts_at,
	p.ends_at, p.rules_page_id, p.rules_edition, p.rules_anchor, p.note, p.evidence, p.issued_by, p.issued_via,
	p.source_chat_id, p.source_message_id, p.confirm_by, p.annulled_at, p.created_at`

func scanPenalty(s scanner) (domain.Penalty, error) {
	var (
		p                         domain.Penalty
		kind, starts, created     string
		ends, evidence, confirm   sql.NullString
		annulled                  sql.NullString
		page, edition, by, source sql.NullInt64
	)
	if err := s.Scan(&p.ID, &kind, &p.Messenger, &p.ExternalUserID, &p.NameSnapshot, &p.UsernameSnapshot, &starts,
		&ends, &page, &edition, &p.RulesAnchor, &p.Note, &evidence, &by, &p.IssuedVia,
		&source, &p.SourceMessageID, &confirm, &annulled, &created); err != nil {
		return domain.Penalty{}, mapErr(err)
	}
	p.Kind, p.StartsAt, p.CreatedAt = domain.PenaltyKind(kind), parseTime(starts), parseTime(created)
	p.EndsAt, p.ConfirmBy, p.AnnulledAt = parseTimePtr(ends), parseTimePtr(confirm), parseTimePtr(annulled)
	p.RulesPageID, p.IssuedBy, p.SourceChatID = intPtr(page), intPtr(by), intPtr(source)
	if edition.Valid {
		v := int(edition.Int64)
		p.RulesEdition = &v
	}
	if evidence.Valid {
		p.Evidence = &domain.Evidence{}
		if err := json.Unmarshal([]byte(evidence.String), p.Evidence); err != nil {
			return domain.Penalty{}, err
		}
		p.Evidence.At = p.Evidence.At.UTC()
	}
	return p, nil
}

func penaltyArgs(p *domain.Penalty) ([]any, error) {
	var evidence any
	if p.Evidence != nil {
		b, err := json.Marshal(p.Evidence)
		if err != nil {
			return nil, err
		}
		evidence = string(b)
	}
	var edition any
	if p.RulesEdition != nil {
		edition = *p.RulesEdition
	}
	return []any{string(p.Kind), p.Messenger, p.ExternalUserID, p.NameSnapshot, p.UsernameSnapshot, fmtTime(p.StartsAt),
		fmtTimePtr(p.EndsAt), nullInt(p.RulesPageID), edition, p.RulesAnchor, p.Note, evidence, nullInt(p.IssuedBy), p.IssuedVia,
		nullInt(p.SourceChatID), p.SourceMessageID, fmtTimePtr(p.ConfirmBy), fmtTimePtr(p.AnnulledAt)}, nil
}

// Create inserts p and sets its ID.
func (r Penalties) Create(ctx context.Context, p *domain.Penalty) error {
	args, err := penaltyArgs(p)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO penalties (kind, messenger, external_user_id, name_snapshot,
		username_snapshot, starts_at, ends_at, rules_page_id, rules_edition, rules_anchor, note, evidence, issued_by,
		issued_via, source_chat_id, source_message_id, confirm_by, annulled_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, fmtTime(p.CreatedAt))...)
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// Get returns one penalty.
func (r Penalties) Get(ctx context.Context, id int64) (domain.Penalty, error) {
	return scanPenalty(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+penaltyColumns+` FROM penalties p WHERE p.id = ?`, id))
}

// Update writes every field but the creation time.
func (r Penalties) Update(ctx context.Context, p *domain.Penalty) error {
	args, err := penaltyArgs(p)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE penalties SET kind = ?, messenger = ?, external_user_id = ?,
		name_snapshot = ?, username_snapshot = ?, starts_at = ?, ends_at = ?, rules_page_id = ?, rules_edition = ?,
		rules_anchor = ?, note = ?, evidence = ?, issued_by = ?, issued_via = ?, source_chat_id = ?, source_message_id = ?,
		confirm_by = ?, annulled_at = ? WHERE id = ?`, append(args, p.ID)...)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func collect[T any](rows *sql.Rows, err error, scan func(scanner) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// List returns penalties newest first and the total count.
func (r Penalties) List(ctx context.Context, f domain.PenaltyFilter) ([]domain.Penalty, int, error) {
	where, args := "1 = 1", []any{}
	if f.ExternalUserID != "" {
		where, args = where+" AND p.messenger = ? AND p.external_user_id = ?", append(args, f.Messenger, f.ExternalUserID)
	}
	if !f.CreatedFrom.IsZero() {
		where, args = where+" AND p.created_at >= ?", append(args, fmtTime(f.CreatedFrom))
	}
	if f.ActiveOnly {
		where += " AND EXISTS (SELECT 1 FROM penalty_chats c WHERE c.penalty_id = p.id AND c.state IN ('active', 'pending'))"
	}
	q := r.DB.Q(ctx)
	var total int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM penalties p WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	rows, err := q.QueryContext(ctx, `SELECT `+penaltyColumns+` FROM penalties p WHERE `+where+
		` ORDER BY p.created_at DESC, p.id DESC LIMIT ? OFFSET ?`, append(args, limit, f.Offset)...)
	out, err := collect(rows, err, scanPenalty)
	return out, total, err
}

const penaltyChatColumns = `c.id, c.penalty_id, c.chat_id, c.state, c.ends_at, c.lifted_by, c.lifted_at, c.lift_reason`

func scanPenaltyChat(s scanner) (domain.PenaltyChat, error) {
	var (
		c            domain.PenaltyChat
		state        string
		ends, lifted sql.NullString
		by           sql.NullInt64
	)
	if err := s.Scan(&c.ID, &c.PenaltyID, &c.ChatID, &state, &ends, &by, &lifted, &c.LiftReason); err != nil {
		return domain.PenaltyChat{}, mapErr(err)
	}
	c.State, c.EndsAt, c.LiftedBy, c.LiftedAt = domain.PenaltyState(state), parseTimePtr(ends), intPtr(by), parseTimePtr(lifted)
	return c, nil
}

// AddChat inserts c and sets its ID.
func (r Penalties) AddChat(ctx context.Context, c *domain.PenaltyChat) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO penalty_chats (penalty_id, chat_id, state, ends_at, lifted_by,
		lifted_at, lift_reason) VALUES (?, ?, ?, ?, ?, ?, ?)`, c.PenaltyID, c.ChatID, string(c.State), fmtTimePtr(c.EndsAt),
		nullInt(c.LiftedBy), fmtTimePtr(c.LiftedAt), c.LiftReason)
	if err != nil {
		return mapErr(err)
	}
	c.ID, err = res.LastInsertId()
	return err
}

// UpdateChat writes a row's state and lift fields.
func (r Penalties) UpdateChat(ctx context.Context, c *domain.PenaltyChat) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE penalty_chats SET state = ?, ends_at = ?, lifted_by = ?, lifted_at = ?,
		lift_reason = ? WHERE id = ?`, string(c.State), fmtTimePtr(c.EndsAt), nullInt(c.LiftedBy), fmtTimePtr(c.LiftedAt), c.LiftReason, c.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetChat returns one row.
func (r Penalties) GetChat(ctx context.Context, id int64) (domain.PenaltyChat, error) {
	return scanPenaltyChat(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+penaltyChatColumns+` FROM penalty_chats c WHERE c.id = ?`, id))
}

// Chats returns the rows of one penalty by id.
func (r Penalties) Chats(ctx context.Context, penaltyID int64) ([]domain.PenaltyChat, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+penaltyChatColumns+` FROM penalty_chats c WHERE c.penalty_id = ? ORDER BY c.id`, penaltyID)
	return collect(rows, err, scanPenaltyChat)
}

// ActiveIn returns the active rows of one person in one chat with their penalties.
func (r Penalties) ActiveIn(ctx context.Context, chatID int64, messenger, externalUserID string) ([]domain.PenaltyChat, []domain.Penalty, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+penaltyChatColumns+`
		FROM penalty_chats c JOIN penalties p ON p.id = c.penalty_id
		WHERE c.chat_id = ? AND c.state = 'active' AND p.messenger = ? AND p.external_user_id = ? ORDER BY c.id`,
		chatID, messenger, externalUserID)
	cs, err := collect(rows, err, scanPenaltyChat)
	if err != nil {
		return nil, nil, err
	}
	ps := make([]domain.Penalty, len(cs))
	for i, c := range cs {
		if ps[i], err = r.Get(ctx, c.PenaltyID); err != nil {
			return nil, nil, err
		}
	}
	return cs, ps, nil
}

// DueExpiries returns active rows whose end has come.
func (r Penalties) DueExpiries(ctx context.Context, now time.Time) ([]domain.PenaltyChat, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+penaltyChatColumns+` FROM penalty_chats c
		WHERE c.state = 'active' AND c.ends_at IS NOT NULL AND c.ends_at <= ? ORDER BY c.ends_at, c.id`, fmtTime(now))
	return collect(rows, err, scanPenaltyChat)
}

// DueConfirmations returns penalties past their confirmation time with a pending row.
func (r Penalties) DueConfirmations(ctx context.Context, now time.Time) ([]domain.Penalty, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+penaltyColumns+` FROM penalties p
		WHERE p.confirm_by IS NOT NULL AND p.confirm_by <= ?
		AND EXISTS (SELECT 1 FROM penalty_chats c WHERE c.penalty_id = p.id AND c.state = 'pending') ORDER BY p.id`, fmtTime(now))
	return collect(rows, err, scanPenalty)
}

// AnyActive reports whether any row is active or pending.
func (r Penalties) AnyActive(ctx context.Context) (bool, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM penalty_chats WHERE state IN ('active', 'pending'))`).Scan(&n)
	return n == 1, err
}

const penaltyActionColumns = `id, penalty_chat_id, op, message_ids, state, attempts, next_attempt_at, last_error, created_at`

func scanPenaltyAction(s scanner) (domain.PenaltyAction, error) {
	var (
		a                    domain.PenaltyAction
		ids, state, next, cr string
	)
	if err := s.Scan(&a.ID, &a.PenaltyChatID, &a.Op, &ids, &state, &a.Attempts, &next, &a.LastError, &cr); err != nil {
		return domain.PenaltyAction{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(ids), &a.MessageIDs); err != nil {
		return domain.PenaltyAction{}, err
	}
	if len(a.MessageIDs) == 0 {
		a.MessageIDs = nil
	}
	a.State, a.NextAttemptAt, a.CreatedAt = domain.OutboxState(state), parseTime(next), parseTime(cr)
	return a, nil
}

func idsArg(ids []string) (string, error) {
	if ids == nil {
		ids = []string{}
	}
	b, err := json.Marshal(ids)
	return string(b), err
}

// AddAction inserts a and sets its ID.
func (r Penalties) AddAction(ctx context.Context, a *domain.PenaltyAction) error {
	ids, err := idsArg(a.MessageIDs)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO penalty_actions (penalty_chat_id, op, message_ids, state, attempts,
		next_attempt_at, last_error, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, a.PenaltyChatID, a.Op, ids, string(a.State),
		a.Attempts, fmtTime(a.NextAttemptAt), a.LastError, fmtTime(a.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	a.ID, err = res.LastInsertId()
	return err
}

// UpdateAction writes an action's delivery fields.
func (r Penalties) UpdateAction(ctx context.Context, a *domain.PenaltyAction) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE penalty_actions SET state = ?, attempts = ?, next_attempt_at = ?,
		last_error = ? WHERE id = ?`, string(a.State), a.Attempts, fmtTime(a.NextAttemptAt), a.LastError, a.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// DueActions returns pending actions whose time has come, oldest first.
func (r Penalties) DueActions(ctx context.Context, now time.Time, limit int) ([]domain.PenaltyAction, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+penaltyActionColumns+` FROM penalty_actions
		WHERE state = 'pending' AND next_attempt_at <= ? ORDER BY id LIMIT ?`, fmtTime(now), limit)
	return collect(rows, err, scanPenaltyAction)
}

// Actions returns every action of one row by id.
func (r Penalties) Actions(ctx context.Context, penaltyChatID int64) ([]domain.PenaltyAction, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+penaltyActionColumns+` FROM penalty_actions WHERE penalty_chat_id = ? ORDER BY id`, penaltyChatID)
	return collect(rows, err, scanPenaltyAction)
}

// LogMessage records a group message id; a repeat is ignored.
func (r Penalties) LogMessage(ctx context.Context, chatID int64, messageID, threadID, fromExternalID string, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO chat_recent_messages (chat_id, message_id, thread_id, from_external_id, at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, chatID, messageID, threadID, fromExternalID, fmtTime(at))
	return err
}

// RecentMessages returns one person's message ids in a chat since a time, oldest first.
func (r Penalties) RecentMessages(ctx context.Context, chatID int64, fromExternalID string, since time.Time) ([]string, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT message_id FROM chat_recent_messages
		WHERE chat_id = ? AND from_external_id = ? AND at >= ? ORDER BY at, rowid`, chatID, fromExternalID, fmtTime(since))
	return collect(rows, err, func(s scanner) (string, error) {
		var id string
		return id, s.Scan(&id)
	})
}

// PruneMessages deletes ids logged before a time and returns how many.
func (r Penalties) PruneMessages(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM chat_recent_messages WHERE at < ?`, fmtTime(before))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// SeeMember records or refreshes a member seen in a chat.
func (r Penalties) SeeMember(ctx context.Context, m domain.SeenMember) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO chat_members_seen (chat_id, messenger, external_user_id, name, username, last_seen_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (chat_id, messenger, external_user_id)
		DO UPDATE SET name = excluded.name, username = excluded.username, last_seen_at = excluded.last_seen_at`,
		m.ChatID, m.Messenger, m.ExternalUserID, m.Name, m.Username, fmtTime(m.LastSeenAt))
	return err
}

// SeenMembers returns where one account was seen, most recent first.
func (r Penalties) SeenMembers(ctx context.Context, messenger, externalUserID string) ([]domain.SeenMember, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT chat_id, messenger, external_user_id, name, username, last_seen_at
		FROM chat_members_seen WHERE messenger = ? AND external_user_id = ? ORDER BY last_seen_at DESC`, messenger, externalUserID)
	return collect(rows, err, scanSeen)
}

// AllSeen returns every member seen in any chat, most recent first.
func (r Penalties) AllSeen(ctx context.Context) ([]domain.SeenMember, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT chat_id, messenger, external_user_id, name, username, last_seen_at
		FROM chat_members_seen ORDER BY last_seen_at DESC`)
	return collect(rows, err, scanSeen)
}

func scanSeen(s scanner) (domain.SeenMember, error) {
	var (
		m    domain.SeenMember
		last string
	)
	if err := s.Scan(&m.ChatID, &m.Messenger, &m.ExternalUserID, &m.Name, &m.Username, &last); err != nil {
		return m, err
	}
	m.LastSeenAt = parseTime(last)
	return m, nil
}
