package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// DocumentLibrary implements domain.DocumentLibraryRepo.
type DocumentLibrary struct{ DB DB }

var _ domain.DocumentLibraryRepo = DocumentLibrary{}

// Sections returns the sections in their order.
func (r DocumentLibrary) Sections(ctx context.Context) ([]domain.DocumentSection, error) {
	return queryAll(ctx, r.DB, func(s scanner) (domain.DocumentSection, error) {
		var x domain.DocumentSection
		return x, s.Scan(&x.ID, &x.Name)
	}, `SELECT id, name FROM document_sections ORDER BY position, id`)
}

// SaveSections makes list the sections, in its order.
func (r DocumentLibrary) SaveSections(ctx context.Context, list []domain.DocumentSection) error {
	have, err := r.Sections(ctx)
	if err != nil {
		return err
	}
	keep := map[int64]bool{}
	for i := range list {
		x := &list[i]
		if x.ID == 0 {
			err = r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO document_sections (name, position) VALUES (?, ?) RETURNING id`, x.Name, i).Scan(&x.ID)
		} else {
			_, err = r.DB.Q(ctx).ExecContext(ctx, `UPDATE document_sections SET name = ?, position = ? WHERE id = ?`, x.Name, i, x.ID)
		}
		if err != nil {
			return mapErr(err)
		}
		keep[x.ID] = true
	}
	for _, h := range have {
		if !keep[h.ID] {
			if _, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM document_sections WHERE id = ?`, h.ID); err != nil {
				return mapErr(err)
			}
		}
	}
	return nil
}

const libraryDocumentSelect = `SELECT id, code, section_id, title, description, doc_date, visibility, created_at, updated_at
	FROM community_documents WHERE deleted_at IS NULL `

func scanLibraryDocument(s scanner) (domain.CommunityDocument, error) {
	var (
		d                domain.CommunityDocument
		section          sql.NullInt64
		created, updated string
	)
	if err := s.Scan(&d.ID, &d.Code, &section, &d.Title, &d.Description, &d.Date, &d.Visibility, &created, &updated); err != nil {
		return d, mapErr(err)
	}
	d.SectionID, d.CreatedAt, d.UpdatedAt = intPtr(section), parseTime(created), parseTime(updated)
	return d, nil
}

// editions returns the live editions of one document (0: of all), the waiting first, then the latest published.
func (r DocumentLibrary) editions(ctx context.Context, document int64) (map[int64][]domain.DocumentEdition, error) {
	list, err := queryAll(ctx, r.DB, func(s scanner) (domain.DocumentEdition, error) {
		var (
			e               domain.DocumentEdition
			f               domain.StoredFile
			file, size      sql.NullInt64
			name, ct, sha   sql.NullString
			added           string
			published, gone sql.NullString
		)
		if err := s.Scan(&e.ID, &e.DocumentID, &e.URL, &added, &published, &file, &name, &ct, &size, &sha, &gone); err != nil {
			return e, mapErr(err)
		}
		e.AddedAt, e.PublishedAt = parseTime(added), parseTimePtr(published)
		if file.Valid {
			f.ID, f.Owner, f.FileName, f.ContentType, f.Size, f.SHA256 = file.Int64, domain.FileOwnerDocuments, name.String, ct.String, size.Int64, sha.String
			f.DeletedAt = parseTimePtr(gone)
			e.File = &f
		}
		return e, nil
	}, `SELECT e.id, e.document_id, e.url, e.added_at, e.published_at, f.id, f.file_name, f.content_type, f.size, f.sha256, f.deleted_at
		FROM document_editions e LEFT JOIN files f ON f.id = e.file_id
		WHERE e.deleted_at IS NULL AND (? = 0 OR e.document_id = ?)
		ORDER BY e.published_at IS NOT NULL, e.published_at DESC, e.id DESC`, document, document)
	if err != nil {
		return nil, err
	}
	out := map[int64][]domain.DocumentEdition{}
	for _, e := range list {
		out[e.DocumentID] = append(out[e.DocumentID], e)
	}
	return out, nil
}

// Documents returns every live document.
func (r DocumentLibrary) Documents(ctx context.Context) ([]domain.CommunityDocument, error) {
	docs, err := queryAll(ctx, r.DB, scanLibraryDocument, libraryDocumentSelect+`ORDER BY id`)
	if err != nil {
		return nil, err
	}
	es, err := r.editions(ctx, 0)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		docs[i].Editions = es[docs[i].ID]
	}
	return docs, nil
}

func (r DocumentLibrary) one(ctx context.Context, where string, arg any) (domain.CommunityDocument, error) {
	d, err := scanLibraryDocument(r.DB.Q(ctx).QueryRowContext(ctx, libraryDocumentSelect+where, arg))
	if err != nil {
		return d, err
	}
	es, err := r.editions(ctx, d.ID)
	d.Editions = es[d.ID]
	return d, err
}

// Document returns a live document by id.
func (r DocumentLibrary) Document(ctx context.Context, id int64) (domain.CommunityDocument, error) {
	return r.one(ctx, `AND id = ?`, id)
}

// DocumentByCode returns a live document by its permanent link's code.
func (r DocumentLibrary) DocumentByCode(ctx context.Context, code string) (domain.CommunityDocument, error) {
	return r.one(ctx, `AND code = ?`, code)
}

// CreateDocument inserts a document without editions.
func (r DocumentLibrary) CreateDocument(ctx context.Context, d *domain.CommunityDocument) error {
	return mapErr(r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO community_documents (code, section_id, title, description, doc_date, visibility, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, d.Code, nullInt(d.SectionID), d.Title, d.Description, d.Date, d.Visibility,
		fmtTime(d.CreatedAt), fmtTime(d.UpdatedAt)).Scan(&d.ID))
}

// UpdateDocument saves everything but the code and the editions.
func (r DocumentLibrary) UpdateDocument(ctx context.Context, d domain.CommunityDocument) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE community_documents SET section_id = ?, title = ?, description = ?, doc_date = ?,
		visibility = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, nullInt(d.SectionID), d.Title, d.Description, d.Date, d.Visibility,
		fmtTime(d.UpdatedAt), d.ID))
}

// DeleteDocument marks a document deleted; its row stays.
func (r DocumentLibrary) DeleteDocument(ctx context.Context, id int64, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE community_documents SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, fmtTime(at), id))
}

// AddEdition inserts an edition.
func (r DocumentLibrary) AddEdition(ctx context.Context, e *domain.DocumentEdition) error {
	var file *int64
	if e.File != nil {
		file = &e.File.ID
	}
	return mapErr(r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO document_editions (document_id, file_id, url, added_at, published_at)
		VALUES (?, ?, ?, ?, ?) RETURNING id`, e.DocumentID, nullInt(file), e.URL, fmtTime(e.AddedAt), fmtTimePtr(e.PublishedAt)).Scan(&e.ID))
}

// PublishEdition makes a waiting edition the current one.
func (r DocumentLibrary) PublishEdition(ctx context.Context, id int64, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE document_editions SET published_at = ? WHERE id = ? AND deleted_at IS NULL`, fmtTime(at), id))
}

// DeleteEdition marks an edition deleted; its row stays.
func (r DocumentLibrary) DeleteEdition(ctx context.Context, id int64, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE document_editions SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, fmtTime(at), id))
}
