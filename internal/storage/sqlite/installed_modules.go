package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// InstalledModules implements domain.InstalledModuleRepo.
type InstalledModules struct{ DB DB }

var _ domain.InstalledModuleRepo = InstalledModules{}

const installedColumns = `code, version, manifest, source, enabled, settings, failures, paused_at, pause_reason,
	installed_by, installed_at, updated_at, shadow, shadow_labels, actions_off`

func scanInstalled(row interface{ Scan(...any) error }) (domain.InstalledModule, error) {
	var (
		m                             domain.InstalledModule
		manifest, settings, inst, upd string
		shadowLabels, actionsOff      string
		paused                        sql.NullString
		by                            sql.NullInt64
	)
	if err := row.Scan(&m.Code, &m.Version, &manifest, &m.Source, &m.Enabled, &settings, &m.Failures, &paused,
		&m.PauseReason, &by, &inst, &upd, &m.Shadow, &shadowLabels, &actionsOff); err != nil {
		return domain.InstalledModule{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(manifest), &m.Manifest); err != nil {
		return domain.InstalledModule{}, err
	}
	if shadowLabels != "" {
		if err := json.Unmarshal([]byte(shadowLabels), &m.ShadowLabels); err != nil {
			return domain.InstalledModule{}, err
		}
	}
	if actionsOff != "" && actionsOff != "[]" {
		if err := json.Unmarshal([]byte(actionsOff), &m.ActionsOff); err != nil {
			return domain.InstalledModule{}, err
		}
	}
	m.Settings, m.PausedAt, m.InstalledBy = json.RawMessage(settings), parseTimePtr(paused), intPtr(by)
	m.InstalledAt, m.UpdatedAt = parseTime(inst), parseTime(upd)
	return m, nil
}

// Get returns one module.
func (r InstalledModules) Get(ctx context.Context, code string) (domain.InstalledModule, error) {
	return scanInstalled(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+installedColumns+` FROM installed_modules WHERE code = ?`, code))
}

// List returns every module by code.
func (r InstalledModules) List(ctx context.Context) ([]domain.InstalledModule, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+installedColumns+` FROM installed_modules ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.InstalledModule
	for rows.Next() {
		m, err := scanInstalled(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Save inserts or replaces a module.
func (r InstalledModules) Save(ctx context.Context, m domain.InstalledModule) error {
	manifest, err := json.Marshal(m.Manifest)
	if err != nil {
		return err
	}
	settings := string(m.Settings)
	if settings == "" {
		settings = "{}"
	}
	shadowLabels := []int64{}
	if len(m.ShadowLabels) > 0 {
		shadowLabels = m.ShadowLabels
	}
	labels, err := json.Marshal(shadowLabels)
	if err != nil {
		return err
	}
	off := []string{}
	if len(m.ActionsOff) > 0 {
		off = m.ActionsOff
	}
	actionsOff, err := json.Marshal(off)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO installed_modules (`+installedColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (code) DO UPDATE SET shadow = excluded.shadow, shadow_labels = excluded.shadow_labels, actions_off = excluded.actions_off, version = excluded.version, manifest = excluded.manifest, source = excluded.source,
		enabled = excluded.enabled, settings = excluded.settings, failures = excluded.failures, paused_at = excluded.paused_at,
		pause_reason = excluded.pause_reason, installed_by = excluded.installed_by, installed_at = excluded.installed_at,
		updated_at = excluded.updated_at`,
		m.Code, m.Version, string(manifest), m.Source, m.Enabled, settings, m.Failures, fmtTimePtr(m.PausedAt), m.PauseReason,
		nullInt(m.InstalledBy), fmtTime(m.InstalledAt), fmtTime(m.UpdatedAt), m.Shadow, string(labels), string(actionsOff))
	return mapErr(err)
}

// KVGet returns a key's value unless it expired.
func (r InstalledModules) KVGet(ctx context.Context, module, key string, now time.Time) (json.RawMessage, error) {
	var v string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM module_kv WHERE module = ? AND key = ?
		AND (expires_at IS NULL OR expires_at > ?)`, module, key, fmtTime(now)).Scan(&v)
	if err != nil {
		return nil, mapErr(err)
	}
	return json.RawMessage(v), nil
}

// KVSet stores a key's value, written at at.
func (r InstalledModules) KVSet(ctx context.Context, module, key string, value json.RawMessage, expires *time.Time, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_kv (module, key, value, expires_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (module, key) DO UPDATE SET value = excluded.value, expires_at = excluded.expires_at, updated_at = excluded.updated_at`,
		module, key, string(value), fmtTimePtr(expires), fmtTime(at))
	return mapErr(err)
}

// KVList returns the module's keys that have not expired, without values, in
// key order: those starting with prefix and after the key after.
func (r InstalledModules) KVList(ctx context.Context, module, prefix, after string, limit int, now time.Time) ([]domain.ModuleKVEntry, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT key, length(CAST(value AS BLOB)), expires_at, updated_at FROM module_kv
		WHERE module = ? AND (expires_at IS NULL OR expires_at > ?) AND substr(key, 1, ?) = ? AND key > ?
		ORDER BY key LIMIT ?`, module, fmtTime(now), len(prefix), prefix, after, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleKVEntry
	for rows.Next() {
		var e domain.ModuleKVEntry
		var exp, upd sql.NullString
		if err := rows.Scan(&e.Key, &e.Size, &exp, &upd); err != nil {
			return nil, err
		}
		e.ExpiresAt, e.UpdatedAt = parseTimePtr(exp), parseTimePtr(upd)
		out = append(out, e)
	}
	return out, rows.Err()
}

// KVEntry returns a key that has not expired with its value.
func (r InstalledModules) KVEntry(ctx context.Context, module, key string, now time.Time) (domain.ModuleKVEntry, json.RawMessage, error) {
	e := domain.ModuleKVEntry{Key: key}
	var v string
	var exp, upd sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value, expires_at, updated_at FROM module_kv WHERE module = ? AND key = ?
		AND (expires_at IS NULL OR expires_at > ?)`, module, key, fmtTime(now)).Scan(&v, &exp, &upd)
	if err != nil {
		return e, nil, mapErr(err)
	}
	e.Size, e.ExpiresAt, e.UpdatedAt = len(v), parseTimePtr(exp), parseTimePtr(upd)
	return e, json.RawMessage(v), nil
}

// KVStats sums up the module's keys that have not expired.
func (r InstalledModules) KVStats(ctx context.Context, module string, now time.Time) (domain.ModuleKVStats, error) {
	var st domain.ModuleKVStats
	var largestKey sql.NullString
	q := r.DB.Q(ctx)
	err := q.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(length(CAST(value AS BLOB))), 0) FROM module_kv
		WHERE module = ? AND (expires_at IS NULL OR expires_at > ?)`, module, fmtTime(now)).Scan(&st.Keys, &st.Bytes)
	if err != nil || st.Keys == 0 {
		return st, err
	}
	err = q.QueryRowContext(ctx, `SELECT key, length(CAST(value AS BLOB)) AS n FROM module_kv
		WHERE module = ? AND (expires_at IS NULL OR expires_at > ?) ORDER BY n DESC, key LIMIT 1`, module, fmtTime(now)).Scan(&largestKey, &st.Largest)
	st.LargestKey = largestKey.String
	return st, err
}

// MemberTag is the tag last set for user in chat on the module's behalf.
func (r InstalledModules) MemberTag(ctx context.Context, module string, chat, user int64) (string, error) {
	var tag string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT tag FROM module_member_tags WHERE module = ? AND chat_id = ? AND user_id = ?`,
		module, chat, user).Scan(&tag)
	return tag, mapErr(err)
}

// SetMemberTag records the tag set for user in chat on the module's behalf.
func (r InstalledModules) SetMemberTag(ctx context.Context, module string, chat, user int64, tag string, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_member_tags (module, chat_id, user_id, tag, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (module, chat_id, user_id) DO UPDATE SET tag = excluded.tag, updated_at = excluded.updated_at`,
		module, chat, user, tag, fmtTime(at))
	return mapErr(err)
}

// KVDelete removes a key.
func (r InstalledModules) KVDelete(ctx context.Context, module, key string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_kv WHERE module = ? AND key = ?`, module, key)
	return mapErr(err)
}

// SetPageBadge implements domain.InstalledModuleRepo.
func (r InstalledModules) SetPageBadge(ctx context.Context, module, page string, count int, at time.Time) error {
	q := r.DB.Q(ctx)
	if count <= 0 {
		_, err := q.ExecContext(ctx, `DELETE FROM module_page_badges WHERE module = ? AND page = ?`, module, page)
		return mapErr(err)
	}
	_, err := q.ExecContext(ctx, `INSERT INTO module_page_badges (module, page, count, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (module, page) DO UPDATE SET count = excluded.count, updated_at = excluded.updated_at`, module, page, count, fmtTime(at))
	return mapErr(err)
}

// PageBadges implements domain.InstalledModuleRepo.
func (r InstalledModules) PageBadges(ctx context.Context) (map[string]map[string]int, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT module, page, count FROM module_page_badges`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]map[string]int{}
	for rows.Next() {
		var module, page string
		var n int
		if err := rows.Scan(&module, &page, &n); err != nil {
			return nil, err
		}
		if out[module] == nil {
			out[module] = map[string]int{}
		}
		out[module][page] = n
	}
	return out, rows.Err()
}

// KVCount counts the keys that have not expired, dropping the expired ones.
func (r InstalledModules) KVCount(ctx context.Context, module string, now time.Time) (int, error) {
	q := r.DB.Q(ctx)
	if _, err := q.ExecContext(ctx, `DELETE FROM module_kv WHERE module = ? AND expires_at <= ?`, module, fmtTime(now)); err != nil {
		return 0, err
	}
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM module_kv WHERE module = ?`, module).Scan(&n)
	return n, err
}

// Enqueue adds an event and sets its ID.
func (r InstalledModules) Enqueue(ctx context.Context, e *domain.QueuedModuleEvent) error {
	if e.State == "" {
		e.State = domain.ModuleEventPending
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_events (module, kind, payload, private, hops, attempts, state, next_at, last_error, created_at, trace, step, parent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, e.Module, e.Kind, string(e.Payload), string(e.Private), e.Hops, e.Attempts, e.State,
		fmtTime(e.NextAt), e.LastError, fmtTime(e.CreatedAt), e.Trace, e.Step, e.Parent)
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// Due returns pending events whose time has come.
func (r InstalledModules) Due(ctx context.Context, now time.Time, limit int) ([]domain.QueuedModuleEvent, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, module, kind, payload, private, hops, attempts, state, next_at, last_error, created_at, trace, step, parent
		FROM module_events WHERE state = 'pending' AND next_at <= ? ORDER BY next_at, id LIMIT ?`, fmtTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.QueuedModuleEvent
	for rows.Next() {
		var (
			e                                 domain.QueuedModuleEvent
			payload, private, next, createdAt string
		)
		if err := rows.Scan(&e.ID, &e.Module, &e.Kind, &payload, &private, &e.Hops, &e.Attempts, &e.State, &next, &e.LastError, &createdAt,
			&e.Trace, &e.Step, &e.Parent); err != nil {
			return nil, err
		}
		e.Payload, e.NextAt, e.CreatedAt = json.RawMessage(payload), parseTime(next), parseTime(createdAt)
		if private != "" {
			e.Private = json.RawMessage(private)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Done removes an event.
func (r InstalledModules) Done(ctx context.Context, id int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_events WHERE id = ?`, id)
	return mapErr(err)
}

// Retry schedules another attempt.
func (r InstalledModules) Retry(ctx context.Context, id int64, attempts int, next time.Time, lastErr string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE module_events SET attempts = ?, next_at = ?, last_error = ? WHERE id = ?`,
		attempts, fmtTime(next), lastErr, id)
	return mapErr(err)
}

// Fail marks an event failed for good.
func (r InstalledModules) Fail(ctx context.Context, id int64, attempts int, lastErr string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE module_events SET state = 'failed', attempts = ?, last_error = ? WHERE id = ?`,
		attempts, lastErr, id)
	return mapErr(err)
}

// DropPending removes a module's pending events.
func (r InstalledModules) DropPending(ctx context.Context, module string) (int, error) {
	if _, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE module_trace SET state = 'failed' WHERE module = ? AND state = 'retrying'`, module); err != nil {
		return 0, err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_events WHERE module = ? AND state = 'pending'`, module)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Backlog counts pending events and finds the oldest.
func (r InstalledModules) Backlog(ctx context.Context) (int, *time.Time, error) {
	var (
		n      int
		oldest sql.NullString
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), min(created_at) FROM module_events WHERE state = 'pending'`).Scan(&n, &oldest)
	return n, parseTimePtr(oldest), err
}

// PruneFailed removes old failed events.
func (r InstalledModules) PruneFailed(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_events WHERE state = 'failed' AND created_at < ?`, fmtTime(before))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// AddLog appends log lines.
func (r InstalledModules) AddLog(ctx context.Context, entries []domain.ModuleLogEntry) error {
	q := r.DB.Q(ctx)
	for i := range entries {
		e := &entries[i]
		attrs := string(e.Attrs)
		if attrs == "" {
			attrs = "{}"
		}
		res, err := q.ExecContext(ctx, `INSERT INTO module_log (module, at, level, run_id, message, attrs) VALUES (?, ?, ?, ?, ?, ?)`,
			e.Module, fmtTime(e.At), e.Level, e.RunID, e.Message, attrs)
		if err != nil {
			return mapErr(err)
		}
		if e.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	}
	return nil
}

// Logs returns a module's lines, newest first.
func (r InstalledModules) Logs(ctx context.Context, module string, before int64, limit int) ([]domain.ModuleLogEntry, error) {
	if before <= 0 {
		before = 1<<62 - 1
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, module, at, level, run_id, message, attrs FROM module_log
		WHERE module = ? AND id < ? ORDER BY id DESC LIMIT ?`, module, before, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleLogEntry
	for rows.Next() {
		var (
			e         domain.ModuleLogEntry
			at, attrs string
		)
		if err := rows.Scan(&e.ID, &e.Module, &at, &e.Level, &e.RunID, &e.Message, &attrs); err != nil {
			return nil, err
		}
		e.At, e.Attrs = parseTime(at), json.RawMessage(attrs)
		out = append(out, e)
	}
	return out, rows.Err()
}

// PruneLogs keeps each module's newest keep lines and drops older ones.
func (r InstalledModules) PruneLogs(ctx context.Context, keep int, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_log WHERE at < ? OR id IN (
		SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY module ORDER BY id DESC) AS n FROM module_log) WHERE n > ?)`,
		fmtTime(before), keep)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

const draftColumns = `code, version, manifest, source, hash, test, updated_by, created_at, updated_at`

func scanDraft(row interface{ Scan(...any) error }) (domain.ModuleDraft, error) {
	var (
		d                 domain.ModuleDraft
		manifest, cr, upd string
		test              sql.NullString
		by                sql.NullInt64
	)
	if err := row.Scan(&d.Code, &d.Version, &manifest, &d.Source, &d.Hash, &test, &by, &cr, &upd); err != nil {
		return domain.ModuleDraft{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(manifest), &d.Manifest); err != nil {
		return domain.ModuleDraft{}, err
	}
	if test.Valid {
		d.Test = &domain.ModuleTestSummary{}
		if err := json.Unmarshal([]byte(test.String), d.Test); err != nil {
			return domain.ModuleDraft{}, err
		}
	}
	d.UpdatedBy, d.CreatedAt, d.UpdatedAt = intPtr(by), parseTime(cr), parseTime(upd)
	return d, nil
}

// DraftGet returns one draft.
func (r InstalledModules) DraftGet(ctx context.Context, code string) (domain.ModuleDraft, error) {
	return scanDraft(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+draftColumns+` FROM module_drafts WHERE code = ?`, code))
}

// DraftList returns every draft by code.
func (r InstalledModules) DraftList(ctx context.Context) ([]domain.ModuleDraft, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+draftColumns+` FROM module_drafts ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleDraft
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DraftSave inserts or replaces a draft.
func (r InstalledModules) DraftSave(ctx context.Context, d domain.ModuleDraft) error {
	manifest, err := json.Marshal(d.Manifest)
	if err != nil {
		return err
	}
	var test sql.NullString
	if d.Test != nil {
		b, err := json.Marshal(d.Test)
		if err != nil {
			return err
		}
		test = sql.NullString{String: string(b), Valid: true}
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_drafts (`+draftColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (code) DO UPDATE SET version = excluded.version, manifest = excluded.manifest, source = excluded.source,
		hash = excluded.hash, test = excluded.test, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		d.Code, d.Version, string(manifest), d.Source, d.Hash, test, nullInt(d.UpdatedBy), fmtTime(d.CreatedAt), fmtTime(d.UpdatedAt))
	return mapErr(err)
}

// DraftDelete removes a draft.
func (r InstalledModules) DraftDelete(ctx context.Context, code string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_drafts WHERE code = ?`, code)
	return mapErr(err)
}

// VersionSave keeps an installed version, replacing a row of the same version.
func (r InstalledModules) VersionSave(ctx context.Context, v domain.ModuleVersion) error {
	manifest, err := json.Marshal(v.Manifest)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_versions (code, version, manifest, source, hash, installed_by, installed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (code, version) DO UPDATE SET manifest = excluded.manifest, source = excluded.source,
		hash = excluded.hash, installed_by = excluded.installed_by, installed_at = excluded.installed_at`,
		v.Code, v.Version, string(manifest), v.Source, v.Hash, nullInt(v.InstalledBy), fmtTime(v.InstalledAt))
	return mapErr(err)
}

func scanVersion(row interface{ Scan(...any) error }) (domain.ModuleVersion, error) {
	var (
		v              domain.ModuleVersion
		manifest, inst string
		by             sql.NullInt64
	)
	if err := row.Scan(&v.Code, &v.Version, &manifest, &v.Source, &v.Hash, &by, &inst); err != nil {
		return domain.ModuleVersion{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(manifest), &v.Manifest); err != nil {
		return domain.ModuleVersion{}, err
	}
	v.InstalledBy, v.InstalledAt = intPtr(by), parseTime(inst)
	return v, nil
}

// VersionGet returns one installed version.
func (r InstalledModules) VersionGet(ctx context.Context, code, version string) (domain.ModuleVersion, error) {
	return scanVersion(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT code, version, manifest, source, hash, installed_by, installed_at
		FROM module_versions WHERE code = ? AND version = ?`, code, version))
}

// VersionList returns a module's versions, newest install first.
func (r InstalledModules) VersionList(ctx context.Context, code string) ([]domain.ModuleVersion, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT code, version, manifest, source, hash, installed_by, installed_at
		FROM module_versions WHERE code = ? ORDER BY installed_at DESC, version DESC`, code)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleVersion
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ScheduleList returns when each module's schedule events were last looked
// at, by code and event.
func (r InstalledModules) ScheduleList(ctx context.Context) (map[[2]string]time.Time, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT code, event, last_at FROM module_schedules`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[[2]string]time.Time{}
	for rows.Next() {
		var code, event, at string
		if err := rows.Scan(&code, &event, &at); err != nil {
			return nil, err
		}
		out[[2]string{code, event}] = parseTime(at)
	}
	return out, rows.Err()
}

// ScheduleSave records when a schedule event was last looked at.
func (r InstalledModules) ScheduleSave(ctx context.Context, code, event string, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_schedules (code, event, last_at) VALUES (?, ?, ?)
		ON CONFLICT (code, event) DO UPDATE SET last_at = excluded.last_at`, code, event, fmtTime(at))
	return mapErr(err)
}

// Delete removes a module with its state, queue, log, versions and schedules.
func (r InstalledModules) Delete(ctx context.Context, code string) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM installed_modules WHERE code = ?`, code)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

const removalColumns = `code, version, name, removed_by, removed_at, delete_at`

func scanRemoval(row interface{ Scan(...any) error }) (domain.ModuleRemoval, error) {
	var (
		m                   domain.ModuleRemoval
		name, removed, dead string
		by                  sql.NullInt64
	)
	if err := row.Scan(&m.Code, &m.Version, &name, &by, &removed, &dead); err != nil {
		return domain.ModuleRemoval{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(name), &m.Name); err != nil {
		return domain.ModuleRemoval{}, err
	}
	m.RemovedBy, m.RemovedAt, m.DeleteAt = intPtr(by), parseTime(removed), parseTime(dead)
	return m, nil
}

// RemovalSave inserts or replaces a removed module's record.
func (r InstalledModules) RemovalSave(ctx context.Context, m domain.ModuleRemoval) error {
	name, err := json.Marshal(m.Name)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_removals (`+removalColumns+`) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (code) DO UPDATE SET version = excluded.version, name = excluded.name, removed_by = excluded.removed_by,
		removed_at = excluded.removed_at, delete_at = excluded.delete_at`,
		m.Code, m.Version, string(name), nullInt(m.RemovedBy), fmtTime(m.RemovedAt), fmtTime(m.DeleteAt))
	return mapErr(err)
}

// RemovalGet returns a removed module's record.
func (r InstalledModules) RemovalGet(ctx context.Context, code string) (domain.ModuleRemoval, error) {
	return scanRemoval(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+removalColumns+` FROM module_removals WHERE code = ?`, code))
}

// RemovalList returns the removed modules whose data waits, by code.
func (r InstalledModules) RemovalList(ctx context.Context) ([]domain.ModuleRemoval, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+removalColumns+` FROM module_removals ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleRemoval
	for rows.Next() {
		m, err := scanRemoval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RemovalDelete forgets a removed module's record (no error when there is none).
func (r InstalledModules) RemovalDelete(ctx context.Context, code string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_removals WHERE code = ?`, code)
	return mapErr(err)
}

// SendEnqueue saves an outgoing request and sets its ID.
func (r InstalledModules) SendEnqueue(ctx context.Context, s *domain.ModuleSend) error {
	headers, err := json.Marshal(s.Headers)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_sends (module, run_id, method, url, headers, body, sign, attempts, next_at, last_error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, s.Module, s.RunID, s.Method, s.URL, string(headers), s.Body, s.Sign, s.Attempts,
		fmtTime(s.NextAt), s.LastError, fmtTime(s.CreatedAt))
	if err != nil {
		return mapErr(err)
	}
	s.ID, err = res.LastInsertId()
	return err
}

// SendDue returns due requests of modules that are on and not paused.
func (r InstalledModules) SendDue(ctx context.Context, now time.Time, limit int) ([]domain.ModuleSend, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT s.id, s.module, s.run_id, s.method, s.url, s.headers, s.body, s.sign, s.attempts,
		s.next_at, s.last_error, s.created_at
		FROM module_sends s JOIN installed_modules m ON m.code = s.module
		WHERE s.next_at <= ? AND m.enabled = 1 AND m.paused_at IS NULL ORDER BY s.next_at, s.id LIMIT ?`, fmtTime(now), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleSend
	for rows.Next() {
		var (
			s                        domain.ModuleSend
			headers, next, createdAt string
		)
		if err := rows.Scan(&s.ID, &s.Module, &s.RunID, &s.Method, &s.URL, &headers, &s.Body, &s.Sign, &s.Attempts,
			&next, &s.LastError, &createdAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(headers), &s.Headers); err != nil {
			return nil, err
		}
		s.NextAt, s.CreatedAt = parseTime(next), parseTime(createdAt)
		out = append(out, s)
	}
	return out, rows.Err()
}

// SendDone removes a request.
func (r InstalledModules) SendDone(ctx context.Context, id int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_sends WHERE id = ?`, id)
	return mapErr(err)
}

// SendRetry schedules another attempt.
func (r InstalledModules) SendRetry(ctx context.Context, id int64, attempts int, next time.Time, lastErr string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE module_sends SET attempts = ?, next_at = ?, last_error = ? WHERE id = ?`,
		attempts, fmtTime(next), lastErr, id)
	return mapErr(err)
}

// SendCount counts a module's waiting requests.
func (r InstalledModules) SendCount(ctx context.Context, module string) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM module_sends WHERE module = ?`, module).Scan(&n)
	return n, err
}

// LocalNetworkGet reads the local network addresses modules may reach.
func (r InstalledModules) LocalNetworkGet(ctx context.Context) (domain.ModuleLocalNetwork, error) {
	var (
		raw string
		n   domain.ModuleLocalNetwork
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'modules.local_network'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	err = json.Unmarshal([]byte(raw), &n)
	return n, err
}

// LocalNetworkSave keeps the local network addresses modules may reach.
func (r InstalledModules) LocalNetworkSave(ctx context.Context, n domain.ModuleLocalNetwork, at time.Time) error {
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('modules.local_network', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(b), fmtTime(at))
	return err
}
