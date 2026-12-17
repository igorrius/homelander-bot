package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Audit implements domain.AuditRepo.
type Audit struct{ DB DB }

var _ domain.AuditRepo = Audit{}

// Add appends an entry.
func (r Audit) Add(ctx context.Context, e domain.AuditEntry) error {
	details := []byte("{}")
	if len(e.Details) > 0 {
		var err error
		if details, err = json.Marshal(e.Details); err != nil {
			return err
		}
	}
	if e.At.IsZero() {
		e.At = now()
	}
	if len(e.TargetName) == 0 {
		e.TargetName = r.snapshot(ctx, e.Target)
	}
	name := []byte("{}")
	if len(e.TargetName) > 0 {
		var err error
		if name, err = json.Marshal(e.TargetName); err != nil {
			return err
		}
	}
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO audit_log (at, actor_user_id, actor_service, action, target, details, ip, target_name)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, fmtTime(e.At), nullInt(e.ActorUserID), nullStr(e.ActorService), e.Action, e.Target, string(details), e.IP,
		string(name))
	return err
}

// List returns entries newest first and the total count.
func (r Audit) List(ctx context.Context, f domain.AuditFilter) ([]domain.AuditEntry, int, error) {
	where, args := "1 = 1", []any{}
	if f.TargetUserID != nil {
		where, args = "target = ?", append(args, domain.UserTarget(*f.TargetUserID))
	}
	if f.Target != "" {
		where, args = where+" AND target = ?", append(args, f.Target)
	}
	if len(f.Actions) > 0 {
		where += " AND action IN (?" + strings.Repeat(", ?", len(f.Actions)-1) + ")"
		for _, a := range f.Actions {
			args = append(args, a)
		}
	}
	if len(f.ActionPrefixes) > 0 {
		ors := make([]string, len(f.ActionPrefixes))
		for i, p := range f.ActionPrefixes {
			ors[i] = "substr(action, 1, ?) = ?"
			args = append(args, len(p), p)
		}
		where += " AND (" + strings.Join(ors, " OR ") + ")"
	}
	for _, p := range f.HideTargetPrefixes {
		where, args = where+" AND substr(target, 1, ?) <> ?", append(args, len(p), p)
	}
	if f.Via != "" {
		where, args = where+" AND json_extract(details, '$.via') = ?", append(args, f.Via)
	}
	if f.Grant != 0 {
		where, args = where+" AND json_extract(details, '$.grant') = ?", append(args, f.Grant)
	}
	if !f.Since.IsZero() {
		where, args = where+" AND at >= ?", append(args, fmtTime(f.Since))
	}
	if !f.Until.IsZero() {
		where, args = where+" AND at < ?", append(args, fmtTime(f.Until))
	}
	q := r.DB.Q(ctx)
	var total int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM audit_log WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	rows, err := q.QueryContext(ctx, `SELECT id, at, actor_user_id, coalesce(actor_service, ''), action, target, details, ip, target_name FROM audit_log
		WHERE `+where+` ORDER BY at DESC, id DESC LIMIT ? OFFSET ?`, append(args, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var at, details, name string
		var actor sql.NullInt64
		if err := rows.Scan(&e.ID, &at, &actor, &e.ActorService, &e.Action, &e.Target, &details, &e.IP, &name); err != nil {
			return nil, 0, err
		}
		e.TargetName = targetNames(name, true)
		e.At, e.ActorUserID = parseTime(at), intPtr(actor)
		if err := json.Unmarshal([]byte(details), &e.Details); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}
