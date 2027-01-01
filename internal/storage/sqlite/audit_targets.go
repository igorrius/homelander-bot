package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// auditTargetKind is how the action log names one kind of target: a query by the target's id (an integer, or the
// text after the colon when byText) giving its name, whether that name is JSON of {"<locale>": "..."}, and the id of
// the record its page is under. personal kinds (people, owners, plates) are named live only, never kept in target_name.
type auditTargetKind struct {
	query    string
	byText   bool
	personal bool
}

// premiseLabel is a premise as "<house>, <number>": the house name and the premise number, as staff speak of it.
const premiseLabel = `coalesce((SELECT h.name FROM houses h WHERE h.id = p.house_id) || ', ', '') || p.number`

var auditTargetKinds = map[string]auditTargetKind{
	"house":  {query: `SELECT name, 0, 0 FROM houses WHERE id = ?`},
	"status": {query: `SELECT names, 1, 0 FROM residency_statuses WHERE id = ?`},
	"chat":   {query: `SELECT title, 0, 0 FROM chats WHERE id = ?`},
	"topic":  {query: `SELECT coalesce(c.title || ' › ', '') || t.title, 0, 0 FROM chat_topics t LEFT JOIN chats c ON c.id = t.chat_id WHERE t.id = ?`},
	"label":  {query: `SELECT name, 0, 0 FROM labels WHERE id = ?`},
	"role":   {query: `SELECT name, 0, 0 FROM roles WHERE id = ?`},
	"feed_post": {query: `SELECT CASE WHEN length(trim(body)) > 60 THEN substr(trim(body), 1, 60) || '…' ELSE trim(body) END, 0, 0
		FROM feed_posts WHERE id = ?`},
	"poll":          {query: `SELECT question, 0, 0 FROM polls WHERE id = ?`},
	"questionnaire": {query: `SELECT title, 0, 0 FROM questionnaires WHERE id = ?`},
	"project":       {query: `SELECT title, 0, 0 FROM projects WHERE id = ?`},
	"simple_page": {query: `SELECT v.title, 1, 0 FROM simple_pages s JOIN simple_page_versions v ON v.page_id = s.id
		WHERE s.id = ? AND s.deleted_at IS NULL ORDER BY (v.status = 'published') DESC, v.id DESC LIMIT 1`},
	"service":            {query: `SELECT name, 0, 0 FROM service_accounts WHERE id = ? AND user_id IS NULL`},
	"premise":            {query: `SELECT ` + premiseLabel + `, 0, 0 FROM premises p WHERE p.id = ?`},
	"ownership":          {query: `SELECT ` + premiseLabel + `, 0, p.id FROM ownerships o JOIN premises p ON p.id = o.premise_id WHERE o.id = ?`},
	"poa":                {query: `SELECT ` + premiseLabel + `, 0, p.id FROM powers_of_attorney a JOIN premises p ON p.id = a.premise_id WHERE a.id = ?`},
	"document":           {query: `SELECT f.file_name, 0, d.premise_id FROM property_documents d JOIN files f ON f.id = d.file_id WHERE d.id = ?`},
	"file":               {query: `SELECT file_name, 0, 0 FROM files WHERE id = ?`},
	"entrance":           {query: `SELECT coalesce(h.name || ', ', '') || CASE WHEN e.name <> '' THEN e.name ELSE '#' || e.number END, 0, e.house_id FROM entrances e LEFT JOIN houses h ON h.id = e.house_id WHERE e.id = ?`},
	"field":              {query: `SELECT names, 1, 0 FROM custom_fields WHERE id = ?`},
	"request":            {query: `SELECT '#' || number || ' ' || title, 0, 0 FROM requests WHERE id = ?`},
	"request_process":    {query: `SELECT name, 1, 0 FROM request_processes WHERE key = ?`, byText: true},
	"sign_document":      {query: `SELECT title, 0, 0 FROM sign_documents WHERE id = ?`},
	"meeting":            {query: `SELECT title, 0, 0 FROM meetings WHERE id = ?`},
	"proposal":           {query: `SELECT summary, 0, 0 FROM proposals WHERE id = ?`},
	"module":             {query: `SELECT json_extract(manifest, '$.name'), 1, 0 FROM installed_modules WHERE code = ?`, byText: true},
	"owner":              {query: `SELECT name, 0, 0 FROM property_owners WHERE id = ?`, personal: true},
	"vehicle":            {query: `SELECT plate_norm, 0, user_id FROM vehicles WHERE id = ?`, personal: true},
	"pet":                {query: `SELECT about, 0, user_id FROM pets WHERE id = ?`, personal: true},
	"guest_pass_type":    {query: `SELECT name, 0, 0 FROM guest_pass_types WHERE id = ?`},
	"guest_pass":         {query: `SELECT type_name, 0, 0 FROM guest_passes WHERE id = ?`},
	"community_document": {query: `SELECT title, 0, 0 FROM community_documents WHERE id = ? AND deleted_at IS NULL`},
	"sign_template":      {query: `SELECT name, 0, 0 FROM sign_templates WHERE id = ?`},
	"qr_point": {query: `SELECT CASE q.kind
		WHEN 'entrance' THEN (SELECT coalesce(h.name || ', ', '') || CASE WHEN e.name <> '' THEN e.name ELSE '#' || e.number END
			FROM entrances e LEFT JOIN houses h ON h.id = e.house_id WHERE e.id = q.entrance_id)
		WHEN 'house' THEN (SELECT name FROM houses WHERE id = q.house_id)
		WHEN 'premise' THEN (SELECT ` + premiseLabel + ` FROM premises p WHERE p.id = q.premise_id)
		ELSE q.name END, 0, 0 FROM qr_points q WHERE q.id = ?`},
	"invitation": {query: `SELECT trim(first_name || ' ' || last_name), 0, 0 FROM invitations WHERE id = ?`, personal: true},
}

// liveTarget names target as it is now; ok is false for a kind with no name, gone when the object no longer exists.
func (r Audit) liveTarget(ctx context.Context, target string) (t domain.AuditTarget, ok bool, err error) {
	kind, raw, found := strings.Cut(target, ":")
	k, known := auditTargetKinds[kind]
	if !found || !known || raw == "" {
		return t, false, nil
	}
	var arg any = raw
	if !k.byText {
		var id int64
		if err := json.Unmarshal([]byte(raw), &id); err != nil || id <= 0 {
			return t, false, nil
		}
		arg = id
	}
	var name sql.NullString
	var isJSON int
	var ref sql.NullInt64
	err = r.DB.Q(ctx).QueryRowContext(ctx, k.query, arg).Scan(&name, &isJSON, &ref)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AuditTarget{Gone: true}, true, nil
	}
	if err != nil {
		return t, false, err
	}
	t.Ref = ref.Int64
	t.Names = targetNames(name.String, isJSON == 1)
	return t, true, nil
}

// targetNames reads a name: JSON of locales, or a plain name kept under "".
func targetNames(s string, isJSON bool) domain.LocalizedText {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if isJSON {
		var m domain.LocalizedText
		if json.Unmarshal([]byte(s), &m) == nil {
			out := domain.LocalizedText{}
			for k, v := range m {
				if v = strings.TrimSpace(v); v != "" {
					out[k] = v
				}
			}
			if len(out) > 0 {
				return out
			}
		}
		return nil
	}
	return domain.LocalizedText{"": s}
}

// keptName is the last name the log kept for target: target_name, else a "name" or "title" its entries' details carry.
func (r Audit) keptName(ctx context.Context, target string) (domain.LocalizedText, error) {
	var kept, detail sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT
		(SELECT target_name FROM audit_log WHERE target = ?1 AND target_name <> '{}' ORDER BY id DESC LIMIT 1),
		(SELECT coalesce(json_extract(details, '$.name'), json_extract(details, '$.title')) FROM audit_log
			WHERE target = ?1 AND typeof(coalesce(json_extract(details, '$.name'), json_extract(details, '$.title'))) = 'text'
			ORDER BY id DESC LIMIT 1)`, target).Scan(&kept, &detail)
	if err != nil {
		return nil, err
	}
	if n := targetNames(kept.String, true); n != nil {
		return n, nil
	}
	return targetNames(detail.String, false), nil
}

// Targets implements domain.AuditRepo.
func (r Audit) Targets(ctx context.Context, targets []string) (map[string]domain.AuditTarget, error) {
	out := map[string]domain.AuditTarget{}
	for _, target := range targets {
		if _, done := out[target]; done {
			continue
		}
		t, ok, err := r.liveTarget(ctx, target)
		if err != nil {
			// One kind that can't be named leaves its targets raw, never the rest of the log.
			slog.WarnContext(ctx, "audit: naming a target failed", "target", target, "err", err)
			continue
		}
		if !ok {
			continue
		}
		if t.Gone {
			kind, _, _ := strings.Cut(target, ":")
			if !auditTargetKinds[kind].personal {
				if t.Names, err = r.keptName(ctx, target); err != nil {
					return nil, err
				}
			}
			// A built-in module has no row and is named by the panel itself; a removed one by the name it had.
			if strings.HasPrefix(target, "module:") && t.Names == nil {
				continue
			}
		}
		out[target] = t
	}
	return out, nil
}

// snapshot is the name kept with a new entry for target: its name now, or (deleted in the same step) the last one
// kept; nil for people and kinds with no name. A failed lookup never stops the entry.
func (r Audit) snapshot(ctx context.Context, target string) domain.LocalizedText {
	kind, _, _ := strings.Cut(target, ":")
	if k, known := auditTargetKinds[kind]; !known || k.personal {
		return nil
	}
	ts, err := r.Targets(ctx, []string{target})
	if err != nil {
		return nil
	}
	return ts[target].Names
}

// AuditTargetKinds are the kinds of audit target the log names, for tests.
func AuditTargetKinds() []string {
	out := make([]string, 0, len(auditTargetKinds))
	for k := range auditTargetKinds {
		out = append(out, k)
	}
	return out
}
