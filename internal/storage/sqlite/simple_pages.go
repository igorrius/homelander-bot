package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// SimplePages implements domain.SimplePageRepo.
type SimplePages struct{ DB DB }

var _ domain.SimplePageRepo = SimplePages{}

const simplePageColumns = `id, slug, visibility, created_by, created_at, updated_at, deleted_at`

func scanSimplePage(s scanner) (domain.SimplePage, error) {
	var (
		p                domain.SimplePage
		vis              string
		createdBy        sql.NullInt64
		created, updated string
		deleted          sql.NullString
	)
	if err := s.Scan(&p.ID, &p.Slug, &vis, &createdBy, &created, &updated, &deleted); err != nil {
		return domain.SimplePage{}, mapErr(err)
	}
	p.Visibility, p.CreatedBy = domain.Visibility(vis), intPtr(createdBy)
	p.CreatedAt, p.UpdatedAt, p.DeletedAt = parseTime(created), parseTime(updated), parseTimePtr(deleted)
	return p, nil
}

// CreatePage inserts p and sets its ID.
func (r SimplePages) CreatePage(ctx context.Context, p *domain.SimplePage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO simple_pages (slug, visibility, created_by, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?)`, p.Slug, string(p.Visibility), nullInt(p.CreatedBy), fmtTime(p.CreatedAt), fmtTime(p.UpdatedAt), fmtTimePtr(p.DeletedAt))
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// UpdatePage writes slug, visibility, updated_at and deleted_at.
func (r SimplePages) UpdatePage(ctx context.Context, p *domain.SimplePage) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE simple_pages SET slug = ?, visibility = ?, updated_at = ?, deleted_at = ? WHERE id = ?`,
		p.Slug, string(p.Visibility), fmtTime(p.UpdatedAt), fmtTimePtr(p.DeletedAt), p.ID)
	return affected(res, err)
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// GetPage returns a page, deleted or not.
func (r SimplePages) GetPage(ctx context.Context, id int64) (domain.SimplePage, error) {
	return scanSimplePage(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+simplePageColumns+` FROM simple_pages WHERE id = ?`, id))
}

// PageBySlug returns a page by its slug, deleted or not.
func (r SimplePages) PageBySlug(ctx context.Context, slug string) (domain.SimplePage, error) {
	return scanSimplePage(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+simplePageColumns+` FROM simple_pages WHERE slug = ?`, slug))
}

// ListPages returns pages that are not deleted, by slug.
func (r SimplePages) ListPages(ctx context.Context) ([]domain.SimplePage, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+simplePageColumns+` FROM simple_pages WHERE deleted_at IS NULL ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SimplePage{}
	for rows.Next() {
		p, err := scanSimplePage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const simpleVersionColumns = `id, page_id, status, edition, title, body, note, created_by, created_via, updated_by,
	created_at, updated_at, published_by, published_at, publish_locale`

func scanSimpleVersion(s scanner) (domain.SimplePageVersion, error) {
	var (
		v                                 domain.SimplePageVersion
		status, title, body               string
		edition                           sql.NullInt64
		createdBy, updatedBy, publishedBy sql.NullInt64
		created, updated                  string
		published                         sql.NullString
	)
	if err := s.Scan(&v.ID, &v.PageID, &status, &edition, &title, &body, &v.Note, &createdBy, &v.CreatedVia, &updatedBy,
		&created, &updated, &publishedBy, &published, &v.PublishLocale); err != nil {
		return domain.SimplePageVersion{}, mapErr(err)
	}
	v.Status = domain.PageStatus(status)
	if edition.Valid {
		n := int(edition.Int64)
		v.Edition = &n
	}
	if err := json.Unmarshal([]byte(title), &v.Title); err != nil {
		return v, err
	}
	if err := json.Unmarshal([]byte(body), &v.Body); err != nil {
		return v, err
	}
	v.CreatedBy, v.UpdatedBy, v.PublishedBy = intPtr(createdBy), intPtr(updatedBy), intPtr(publishedBy)
	v.CreatedAt, v.UpdatedAt, v.PublishedAt = parseTime(created), parseTime(updated), parseTimePtr(published)
	return v, nil
}

func localizedJSON(t domain.LocalizedText) (string, error) {
	if t == nil {
		t = domain.LocalizedText{}
	}
	b, err := json.Marshal(t)
	return string(b), err
}

func editionArg(e *int) any {
	if e == nil {
		return nil
	}
	return *e
}

// CreateVersion inserts v and sets its ID.
func (r SimplePages) CreateVersion(ctx context.Context, v *domain.SimplePageVersion) error {
	title, err := localizedJSON(v.Title)
	if err != nil {
		return err
	}
	body, err := localizedJSON(v.Body)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO simple_page_versions (page_id, status, edition, title, body, note,
		created_by, created_via, updated_by, created_at, updated_at, published_by, published_at, publish_locale)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.PageID, string(v.Status), editionArg(v.Edition), title, body, v.Note, nullInt(v.CreatedBy), v.CreatedVia,
		nullInt(v.UpdatedBy), fmtTime(v.CreatedAt), fmtTime(v.UpdatedAt), nullInt(v.PublishedBy), fmtTimePtr(v.PublishedAt), v.PublishLocale)
	if err != nil {
		return mapErr(err)
	}
	v.ID, err = res.LastInsertId()
	return err
}

// UpdateVersion writes every field but page_id, created_*.
func (r SimplePages) UpdateVersion(ctx context.Context, v *domain.SimplePageVersion) error {
	title, err := localizedJSON(v.Title)
	if err != nil {
		return err
	}
	body, err := localizedJSON(v.Body)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE simple_page_versions SET status = ?, edition = ?, title = ?, body = ?,
		note = ?, created_via = ?, updated_by = ?, updated_at = ?, published_by = ?, published_at = ?, publish_locale = ? WHERE id = ?`,
		string(v.Status), editionArg(v.Edition), title, body, v.Note, v.CreatedVia, nullInt(v.UpdatedBy), fmtTime(v.UpdatedAt),
		nullInt(v.PublishedBy), fmtTimePtr(v.PublishedAt), v.PublishLocale, v.ID)
	return affected(res, err)
}

// DeleteVersion removes a version.
func (r SimplePages) DeleteVersion(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM simple_page_versions WHERE id = ?`, id)
	return affected(res, err)
}

// GetVersion returns one version.
func (r SimplePages) GetVersion(ctx context.Context, id int64) (domain.SimplePageVersion, error) {
	return scanSimpleVersion(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+simpleVersionColumns+` FROM simple_page_versions WHERE id = ?`, id))
}

// Versions returns a page's versions, newest first.
func (r SimplePages) Versions(ctx context.Context, pageID int64) ([]domain.SimplePageVersion, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+simpleVersionColumns+` FROM simple_page_versions WHERE page_id = ? ORDER BY id DESC`, pageID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SimplePageVersion{}
	for rows.Next() {
		v, err := scanSimpleVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Live returns the published version of a page.
func (r SimplePages) Live(ctx context.Context, pageID int64) (domain.SimplePageVersion, error) {
	return scanSimpleVersion(r.DB.Q(ctx).QueryRowContext(ctx,
		`SELECT `+simpleVersionColumns+` FROM simple_page_versions WHERE page_id = ? AND status = 'published'`, pageID))
}

// ByEdition returns the version that has an edition number.
func (r SimplePages) ByEdition(ctx context.Context, pageID int64, edition int) (domain.SimplePageVersion, error) {
	return scanSimpleVersion(r.DB.Q(ctx).QueryRowContext(ctx,
		`SELECT `+simpleVersionColumns+` FROM simple_page_versions WHERE page_id = ? AND edition = ?`, pageID, edition))
}

// MaxEdition returns the highest edition of a page, 0 when none.
func (r SimplePages) MaxEdition(ctx context.Context, pageID int64) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT COALESCE(MAX(edition), 0) FROM simple_page_versions WHERE page_id = ?`, pageID).Scan(&n)
	return n, err
}
