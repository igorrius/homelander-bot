package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Privacy implements domain.PrivacyRepo.
type Privacy struct{ DB DB }

var _ domain.PrivacyRepo = Privacy{}

const rulesetColumns = `id, version, source_pack, pack_version, controller, rules, state, created_by, created_at, published_by, published_at`

func scanRuleset(s scanner) (domain.Ruleset, error) {
	var (
		r                      domain.Ruleset
		controller, rules      string
		createdBy, publishedBy sql.NullInt64
		created                string
		published              sql.NullString
	)
	if err := s.Scan(&r.ID, &r.Version, &r.SourcePack, &r.PackVersion, &controller, &rules, &r.State, &createdBy, &created,
		&publishedBy, &published); err != nil {
		return domain.Ruleset{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(controller), &r.Controller); err != nil {
		return domain.Ruleset{}, err
	}
	if err := json.Unmarshal([]byte(rules), &r.Rules); err != nil {
		return domain.Ruleset{}, err
	}
	r.CreatedBy, r.PublishedBy = intPtr(createdBy), intPtr(publishedBy)
	r.CreatedAt, r.PublishedAt = parseTime(created), parseTimePtr(published)
	return r, nil
}

// PublishedRuleset returns the ruleset in force.
func (p Privacy) PublishedRuleset(ctx context.Context) (domain.Ruleset, error) {
	return scanRuleset(p.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+rulesetColumns+` FROM privacy_rulesets WHERE state = 'published'`))
}

// CreateRuleset inserts r with the next version.
func (p Privacy) CreateRuleset(ctx context.Context, r *domain.Ruleset) error {
	q := p.DB.Q(ctx)
	controller, err := json.Marshal(r.Controller)
	if err != nil {
		return err
	}
	rules, err := json.Marshal(r.Rules)
	if err != nil {
		return err
	}
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM privacy_rulesets`).Scan(&r.Version); err != nil {
		return err
	}
	if r.State == domain.PrivacyPublished {
		if _, err := q.ExecContext(ctx, `UPDATE privacy_rulesets SET state = 'superseded' WHERE state = 'published'`); err != nil {
			return err
		}
	}
	res, err := q.ExecContext(ctx, `INSERT INTO privacy_rulesets (version, source_pack, pack_version, controller, rules, state,
		created_by, created_at, published_by, published_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Version, r.SourcePack, r.PackVersion, string(controller), string(rules), r.State, nullInt(r.CreatedBy),
		fmtTime(r.CreatedAt), nullInt(r.PublishedBy), fmtTimePtr(r.PublishedAt))
	if err != nil {
		return mapErr(err)
	}
	r.ID, err = res.LastInsertId()
	return err
}

const privacyDocColumns = `id, ruleset_id, kind, purpose, locale, version, body, sha256, material, state, created_by, created_at, published_at`

func scanPrivacyDocument(s scanner) (domain.PrivacyDocument, error) {
	var (
		d         domain.PrivacyDocument
		material  int
		createdBy sql.NullInt64
		created   string
		published sql.NullString
	)
	if err := s.Scan(&d.ID, &d.RulesetID, &d.Kind, &d.Purpose, &d.Locale, &d.Version, &d.Body, &d.SHA256, &material, &d.State,
		&createdBy, &created, &published); err != nil {
		return domain.PrivacyDocument{}, mapErr(err)
	}
	d.Material, d.CreatedBy = material == 1, intPtr(createdBy)
	d.CreatedAt, d.PublishedAt = parseTime(created), parseTimePtr(published)
	return d, nil
}

// CreateDocument inserts d with the next version of its kind, purpose and locale.
func (p Privacy) CreateDocument(ctx context.Context, d *domain.PrivacyDocument) error {
	q := p.DB.Q(ctx)
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM privacy_documents
		WHERE kind = ? AND purpose = ? AND locale = ?`, d.Kind, d.Purpose, d.Locale).Scan(&d.Version); err != nil {
		return err
	}
	if d.State == domain.PrivacyPublished {
		if _, err := q.ExecContext(ctx, `UPDATE privacy_documents SET state = 'superseded'
			WHERE kind = ? AND purpose = ? AND locale = ? AND state = 'published'`, d.Kind, d.Purpose, d.Locale); err != nil {
			return err
		}
	}
	res, err := q.ExecContext(ctx, `INSERT INTO privacy_documents (ruleset_id, kind, purpose, locale, version, body, sha256,
		material, state, created_by, created_at, published_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.RulesetID, d.Kind, d.Purpose, d.Locale, d.Version, d.Body, d.SHA256, boolInt(d.Material), d.State,
		nullInt(d.CreatedBy), fmtTime(d.CreatedAt), fmtTimePtr(d.PublishedAt))
	if err != nil {
		return mapErr(err)
	}
	d.ID, err = res.LastInsertId()
	return err
}

// Document returns one document.
func (p Privacy) Document(ctx context.Context, id int64) (domain.PrivacyDocument, error) {
	return scanPrivacyDocument(p.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+privacyDocColumns+` FROM privacy_documents WHERE id = ?`, id))
}

// CurrentDocument returns the published version.
func (p Privacy) CurrentDocument(ctx context.Context, kind, purpose, locale string) (domain.PrivacyDocument, error) {
	return scanPrivacyDocument(p.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+privacyDocColumns+` FROM privacy_documents
		WHERE kind = ? AND purpose = ? AND locale = ? AND state = 'published'`, kind, purpose, locale))
}

// NewerVersion reports whether a version was published after since.
func (p Privacy) NewerVersion(ctx context.Context, kind, purpose string, since time.Time, materialOnly bool) (bool, error) {
	var n int
	err := p.DB.Q(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM privacy_documents
		WHERE kind = ? AND purpose = ? AND state <> 'draft' AND published_at > ? AND (? = 0 OR material = 1)`,
		kind, purpose, fmtTime(since), boolInt(materialOnly)).Scan(&n)
	return n > 0, err
}

const eventColumns = `id, user_id, subject_ref, purpose, action, document_id, rule, ruleset_id, target, via, by_user, evidence, at`

func scanEvent(s scanner) (domain.ConsentEvent, error) {
	var (
		e                   domain.ConsentEvent
		userID, doc, byUser sql.NullInt64
		rule, evidence, at  string
	)
	if err := s.Scan(&e.ID, &userID, &e.SubjectRef, &e.Purpose, &e.Action, &doc, &rule, &e.RulesetID, &e.Target, &e.Via,
		&byUser, &evidence, &at); err != nil {
		return domain.ConsentEvent{}, mapErr(err)
	}
	if err := json.Unmarshal([]byte(rule), &e.Rule); err != nil {
		return domain.ConsentEvent{}, err
	}
	if err := json.Unmarshal([]byte(evidence), &e.Evidence); err != nil {
		return domain.ConsentEvent{}, err
	}
	e.UserID, e.DocumentID, e.ByUser, e.At = intPtr(userID), intPtr(doc), intPtr(byUser), parseTime(at)
	return e, nil
}

// AddEvent appends e to the consent log.
func (p Privacy) AddEvent(ctx context.Context, e *domain.ConsentEvent) error {
	rule, err := json.Marshal(e.Rule)
	if err != nil {
		return err
	}
	ev := e.Evidence
	if ev == nil {
		ev = map[string]any{}
	}
	evidence, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	res, err := p.DB.Q(ctx).ExecContext(ctx, `INSERT INTO consent_events (user_id, subject_ref, purpose, action, document_id,
		rule, ruleset_id, target, via, by_user, evidence, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullInt(e.UserID), e.SubjectRef, e.Purpose, e.Action, nullInt(e.DocumentID), string(rule), e.RulesetID, e.Target,
		e.Via, nullInt(e.ByUser), string(evidence), fmtTime(e.At))
	if err != nil {
		return mapErr(err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// LastEvent returns a user's latest given / withdrawn / expired event for a purpose.
func (p Privacy) LastEvent(ctx context.Context, userID int64, purpose string) (domain.ConsentEvent, error) {
	return scanEvent(p.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+eventColumns+` FROM consent_events
		WHERE user_id = ? AND purpose = ? AND action <> 'attested' ORDER BY id DESC LIMIT 1`, userID, purpose))
}

// Events returns a user's consent log, oldest first.
func (p Privacy) Events(ctx context.Context, userID int64) ([]domain.ConsentEvent, error) {
	rows, err := p.DB.Q(ctx).QueryContext(ctx, `SELECT `+eventColumns+` FROM consent_events WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ConsentEvent
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
