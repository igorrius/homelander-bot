package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Outbox implements domain.OutboxRepo.
type Outbox struct{ DB DB }

// RegTokens implements domain.RegTokenRepo.
type RegTokens struct{ DB DB }

// Notifications implements domain.NotificationRepo under the "notifications" settings key.
type Notifications struct{ DB DB }

var (
	_ domain.OutboxRepo       = Outbox{}
	_ domain.RegTokenRepo     = RegTokens{}
	_ domain.NotificationRepo = Notifications{}
)

const outboxColumns = `id, messenger, chat_id, thread_id, payload, origin, label_id, user_id, state, attempts,
	next_attempt_at, last_error, created_at, sent_at, message_id`

type payloadJSON struct {
	Text    string       `json:"text"`
	Buttons []buttonJSON `json:"buttons,omitempty"`
	Image   int64        `json:"image,omitempty"` // asset id of a photo
	Pin     bool         `json:"pin,omitempty"`
	Unpin   string       `json:"unpin,omitempty"` // the origin whose pins this row removes
	HTML    bool         `json:"html,omitempty"`
	// Keyboard rows replace Buttons when set.
	Keyboard [][]buttonJSON `json:"keyboard,omitempty"`
	Edit     string         `json:"edit,omitempty"` // the message id this row edits
	File     int64          `json:"file,omitempty"` // outbox file of a photo
	// Stored is a file of the file store the message carries (#499).
	Stored   int64 `json:"stored_file,omitempty"`
	Resend   bool  `json:"resend,omitempty"`
	Silent   bool  `json:"silent,omitempty"`
	DeleteOf int64 `json:"delete_of,omitempty"` // the outbox row whose message this row deletes
	// DeleteMessage is a message id in the row's chat this row deletes.
	DeleteMessage string `json:"delete_message,omitempty"`
	// TagMember is a member of the row's group to give the tag Tag.
	TagMember string `json:"tag_member,omitempty"`
	Tag       string `json:"tag,omitempty"`
	// TagReplace is the member's tag that Tag may replace.
	TagReplace string `json:"tag_replace,omitempty"`
	ReplyTo    string `json:"reply_to,omitempty"` // the message id this one answers
}

type buttonJSON struct {
	Text   string `json:"text"`
	URL    string `json:"url"`
	Data   string `json:"data,omitempty"`
	WebApp string `json:"web_app,omitempty"`
}

func encodePayload(m domain.OutMessage) (string, error) {
	p := payloadJSON{Text: m.Text, Image: m.ImageAssetID, Pin: m.Pin, Unpin: m.Unpin, HTML: m.HTML, Edit: m.Edit,
		File: m.ImageFileID, Stored: m.StoredFileID, Resend: m.Resend, Silent: m.Silent, DeleteOf: m.DeleteOf, DeleteMessage: m.DeleteMessage,
		TagMember: m.TagMember, Tag: m.Tag, TagReplace: m.TagReplace, ReplyTo: m.ReplyTo}
	for _, b := range m.Buttons {
		p.Buttons = append(p.Buttons, buttonJSON(b))
	}
	for _, row := range m.Keyboard {
		r := make([]buttonJSON, 0, len(row))
		for _, b := range row {
			r = append(r, buttonJSON(b))
		}
		p.Keyboard = append(p.Keyboard, r)
	}
	raw, err := json.Marshal(p)
	return string(raw), err
}

func scanOutbox(s scanner) (domain.OutboxItem, error) {
	var (
		it                     domain.OutboxItem
		payload, next, created string
		labelID, userID        sql.NullInt64
		sent                   sql.NullString
	)
	if err := s.Scan(&it.ID, &it.Messenger, &it.To.ChatID, &it.To.ThreadID, &payload, &it.Origin, &labelID, &userID,
		&it.State, &it.Attempts, &next, &it.LastError, &created, &sent, &it.MessageID); err != nil {
		return domain.OutboxItem{}, mapErr(err)
	}
	var p payloadJSON
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return domain.OutboxItem{}, err
	}
	it.Msg.Text, it.Msg.ImageAssetID, it.Msg.Pin, it.Msg.Unpin = p.Text, p.Image, p.Pin, p.Unpin
	it.Msg.HTML, it.Msg.Edit, it.Msg.ImageFileID, it.Msg.Resend = p.HTML, p.Edit, p.File, p.Resend
	it.Msg.StoredFileID = p.Stored
	it.Msg.ReplyTo = p.ReplyTo
	it.Msg.DeleteOf, it.Msg.DeleteMessage, it.Msg.Silent = p.DeleteOf, p.DeleteMessage, p.Silent
	it.Msg.TagMember, it.Msg.Tag, it.Msg.TagReplace = p.TagMember, p.Tag, p.TagReplace
	for _, b := range p.Buttons {
		it.Msg.Buttons = append(it.Msg.Buttons, domain.LinkButton(b))
	}
	for _, row := range p.Keyboard {
		r := make([]domain.LinkButton, 0, len(row))
		for _, b := range row {
			r = append(r, domain.LinkButton(b))
		}
		it.Msg.Keyboard = append(it.Msg.Keyboard, r)
	}
	it.LabelID, it.UserID = intPtr(labelID), intPtr(userID)
	it.NextAttemptAt, it.CreatedAt, it.SentAt = parseTime(next), parseTime(created), parseTimePtr(sent)
	return it, nil
}

// Add inserts it and sets its ID.
func (r Outbox) Add(ctx context.Context, it *domain.OutboxItem) error {
	payload, err := encodePayload(it.Msg)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO outbox (messenger, chat_id, thread_id, payload, origin, label_id,
		user_id, state, attempts, next_attempt_at, last_error, created_at, sent_at, message_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.Messenger, it.To.ChatID, it.To.ThreadID, payload, it.Origin, nullInt(it.LabelID), nullInt(it.UserID), string(it.State),
		it.Attempts, fmtTime(it.NextAttemptAt), it.LastError, fmtTime(it.CreatedAt), fmtTimePtr(it.SentAt), it.MessageID)
	if err != nil {
		return mapErr(err)
	}
	it.ID, err = res.LastInsertId()
	return err
}

// Get returns one row.
func (r Outbox) Get(ctx context.Context, id int64) (domain.OutboxItem, error) {
	return scanOutbox(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+outboxColumns+` FROM outbox WHERE id = ?`, id))
}

// Due returns, for each chat, its oldest pending row if that row's next
// attempt has come; oldest first.
func (r Outbox) Due(ctx context.Context, now time.Time, limit int) ([]domain.OutboxItem, error) {
	// Only the oldest pending row of each chat is a candidate, so a chat gets
	// its messages in order and a backlog in one chat does not hide others.
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+outboxColumns+` FROM outbox o
		WHERE state = 'pending' AND next_attempt_at <= ? AND NOT EXISTS (SELECT 1 FROM outbox p
			WHERE p.state = 'pending' AND p.messenger = o.messenger AND p.chat_id = o.chat_id AND p.id < o.id)
		ORDER BY id LIMIT ?`, fmtTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.OutboxItem
	for rows.Next() {
		it, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Backlog counts the pending rows and returns when the oldest was queued.
func (r Outbox) Backlog(ctx context.Context) (int, *time.Time, error) {
	var n int
	var oldest sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), min(created_at) FROM outbox WHERE state = 'pending'`).
		Scan(&n, &oldest)
	return n, parseTimePtr(oldest), err
}

// ListByOrigin returns the rows of one origin by id.
func (r Outbox) ListByOrigin(ctx context.Context, origin string) ([]domain.OutboxItem, error) {
	return r.list(ctx, `origin = ?`, origin)
}

// ListByOriginPrefix returns the rows whose origin starts with prefix, by id.
func (r Outbox) ListByOriginPrefix(ctx context.Context, prefix string) ([]domain.OutboxItem, error) {
	return r.list(ctx, `substr(origin, 1, ?) = ?`, len(prefix), prefix)
}

func (r Outbox) list(ctx context.Context, where string, args ...any) ([]domain.OutboxItem, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+outboxColumns+` FROM outbox WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.OutboxItem{}
	for rows.Next() {
		it, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Update writes destination, state and delivery fields.
func (r Outbox) Update(ctx context.Context, it *domain.OutboxItem) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE outbox SET chat_id = ?, thread_id = ?, state = ?, attempts = ?,
		next_attempt_at = ?, last_error = ?, sent_at = ?, message_id = ? WHERE id = ?`, it.To.ChatID, it.To.ThreadID, string(it.State),
		it.Attempts, fmtTime(it.NextAttemptAt), it.LastError, fmtTimePtr(it.SentAt), it.MessageID, it.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// RepointChat moves pending rows from a chat's old id to its new one.
func (r Outbox) RepointChat(ctx context.Context, messenger, oldChatID, newChatID string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE outbox SET chat_id = ? WHERE messenger = ? AND chat_id = ? AND state = 'pending'`,
		newChatID, messenger, oldChatID)
	return err
}

// DeleteFinishedBefore removes sent and failed rows created before t.
func (r Outbox) DeleteFinishedBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM outbox WHERE state IN ('sent', 'failed') AND created_at < ?`, fmtTime(t))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ReplaceMsg writes a pending row's message.
func (r Outbox) ReplaceMsg(ctx context.Context, id int64, m domain.OutMessage) error {
	payload, err := encodePayload(m)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE outbox SET payload = ? WHERE id = ? AND state = 'pending'`, payload, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// AddFile stores a picture for the outbox and sets its ID.
func (r Outbox) AddFile(ctx context.Context, f *domain.OutboxFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO outbox_files (data, content_type, created_at) VALUES (?, ?, ?)`,
		f.Data, f.ContentType, fmtTime(f.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// File reads a picture of the outbox.
func (r Outbox) File(ctx context.Context, id int64) (domain.OutboxFile, error) {
	var (
		f       domain.OutboxFile
		created string
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id, data, content_type, created_at FROM outbox_files WHERE id = ?`, id).
		Scan(&f.ID, &f.Data, &f.ContentType, &created)
	if err != nil {
		return domain.OutboxFile{}, mapErr(err)
	}
	f.CreatedAt = parseTime(created)
	return f, nil
}

// fileUnused is true for a file no pending row points at.
const fileUnused = `NOT EXISTS (SELECT 1 FROM outbox o WHERE o.state = 'pending' AND json_extract(o.payload, '$.file') = outbox_files.id)`

// DropFileIfUnused deletes a file no pending row points at.
func (r Outbox) DropFileIfUnused(ctx context.Context, id int64) (bool, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM outbox_files WHERE id = ? AND `+fileUnused, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DropUnusedFiles deletes the files created before t that no pending row points at.
func (r Outbox) DropUnusedFiles(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM outbox_files WHERE created_at < ? AND `+fileUnused, fmtTime(t))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// regTokenColumns lists columns, not credentials.
const regTokenColumns = `id, token_hash, channel_type, external_id, chat_id, username, phone, expires_at, used_at, created_at` //nolint:gosec // column names

// Create inserts t and sets its ID.
func (r RegTokens) Create(ctx context.Context, t *domain.RegistrationToken) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO registration_tokens (token_hash, channel_type, external_id, chat_id,
		username, phone, expires_at, used_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, t.TokenHash, t.ChannelType,
		t.ExternalID, t.ChatID, t.Username, t.Phone, fmtTime(t.ExpiresAt), fmtTimePtr(t.UsedAt), fmtTime(t.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	t.ID, err = res.LastInsertId()
	return err
}

// GetByHash finds a token by its hash.
func (r RegTokens) GetByHash(ctx context.Context, hash []byte) (domain.RegistrationToken, error) {
	var (
		t                domain.RegistrationToken
		expires, created string
		used             sql.NullString
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+regTokenColumns+` FROM registration_tokens WHERE token_hash = ?`, hash).
		Scan(&t.ID, &t.TokenHash, &t.ChannelType, &t.ExternalID, &t.ChatID, &t.Username, &t.Phone, &expires, &used, &created)
	if err != nil {
		return domain.RegistrationToken{}, mapErr(err)
	}
	t.ExpiresAt, t.UsedAt, t.CreatedAt = parseTime(expires), parseTimePtr(used), parseTime(created)
	return t, nil
}

// CurrentFor finds the newest unused token of a messenger account.
func (r RegTokens) CurrentFor(ctx context.Context, channelType, externalID string) (domain.RegistrationToken, error) {
	var (
		t                domain.RegistrationToken
		expires, created string
		used             sql.NullString
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+regTokenColumns+` FROM registration_tokens
		WHERE channel_type = ? AND external_id = ? AND used_at IS NULL ORDER BY id DESC LIMIT 1`, channelType, externalID).
		Scan(&t.ID, &t.TokenHash, &t.ChannelType, &t.ExternalID, &t.ChatID, &t.Username, &t.Phone, &expires, &used, &created)
	if err != nil {
		return domain.RegistrationToken{}, mapErr(err)
	}
	t.ExpiresAt, t.UsedAt, t.CreatedAt = parseTime(expires), parseTimePtr(used), parseTime(created)
	return t, nil
}

// MarkUsed stamps a token used.
func (r RegTokens) MarkUsed(ctx context.Context, id int64, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE registration_tokens SET used_at = ? WHERE id = ?`, fmtTime(at), id)
	return err
}

// InvalidateFor marks every unused token of a messenger account used.
func (r RegTokens) InvalidateFor(ctx context.Context, channelType, externalID string, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE registration_tokens SET used_at = ?
		WHERE channel_type = ? AND external_id = ? AND used_at IS NULL`, fmtTime(at), channelType, externalID)
	return err
}

// DeleteExpiredBefore removes tokens that expired before t.
func (r RegTokens) DeleteExpiredBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM registration_tokens WHERE expires_at < ?`, fmtTime(t))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

type noticeRouteJSON struct {
	To       string  `json:"to"`
	LabelIDs []int64 `json:"labelIds,omitempty"`
}

type notificationsJSON struct {
	Routes map[string]noticeRouteJSON `json:"routes,omitempty"`
	// ApplicationsLabelID is how the applications' label was kept before notices had routes; read only.
	ApplicationsLabelID *int64 `json:"applicationsLabelId,omitempty"`
}

// Get returns the settings; the zero value when nothing was saved.
func (r Notifications) Get(ctx context.Context) (domain.NotificationSettings, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'notifications'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return domain.NotificationSettings{}, nil
	} else if err != nil {
		return domain.NotificationSettings{}, err
	}
	var v notificationsJSON
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return domain.NotificationSettings{}, err
	}
	out := domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{}}
	for kind, x := range v.Routes {
		out.Routes[kind] = domain.NoticeRoute{To: x.To, LabelIDs: x.LabelIDs}
	}
	if _, ok := out.Routes[domain.NoticeApplications]; !ok && v.ApplicationsLabelID != nil {
		out.Routes[domain.NoticeApplications] = domain.NoticeRoute{To: domain.NoticeToLabels, LabelIDs: []int64{*v.ApplicationsLabelID}}
	}
	return out, nil
}

// Save writes the settings.
func (r Notifications) Save(ctx context.Context, s domain.NotificationSettings) error {
	v := notificationsJSON{Routes: map[string]noticeRouteJSON{}}
	for kind, x := range s.Routes {
		v.Routes[kind] = noticeRouteJSON{To: x.To, LabelIDs: x.LabelIDs}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('notifications', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(now()))
	return err
}
