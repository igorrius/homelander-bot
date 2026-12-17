package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Property implements domain.PropertyRepo.
type Property struct{ DB DB }

var _ domain.PropertyRepo = Property{}

func nullText(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func textPtr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := s.String
	return &v
}

// --- owners

const ownerSelect = `SELECT o.id, o.kind, o.name, o.user_id, o.notes, o.created_by, o.created_at, o.updated_at,
	(SELECT count(DISTINCT premise_id) FROM (SELECT premise_id FROM ownerships WHERE owner_id = o.id
		UNION SELECT premise_id FROM powers_of_attorney WHERE owner_id = o.id)),
	EXISTS (SELECT 1 FROM owner_tax_ids t WHERE t.owner_id = o.id)
	FROM property_owners o`

func scanOwner(s scanner) (domain.Owner, error) {
	var (
		o                    domain.Owner
		user, by             sql.NullInt64
		createdAt, updatedAt string
	)
	if err := s.Scan(&o.ID, &o.Kind, &o.Name, &user, &o.Notes, &by, &createdAt, &updatedAt, &o.Premises, &o.HasTaxID); err != nil {
		return o, mapErr(err)
	}
	o.UserID, o.CreatedBy = intPtr(user), intPtr(by)
	o.CreatedAt, o.UpdatedAt = parseTime(createdAt), parseTime(updatedAt)
	return o, nil
}

func (r Property) owners(ctx context.Context, q string, args ...any) ([]domain.Owner, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Owner{}
	for rows.Next() {
		o, err := scanOwner(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// CreateOwner inserts an owner party.
func (r Property) CreateOwner(ctx context.Context, o *domain.Owner) error {
	if o.CreatedAt.IsZero() {
		o.CreatedAt = now()
	}
	o.UpdatedAt = o.CreatedAt
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO property_owners (kind, name, user_id, notes, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, o.Kind, o.Name, nullInt(o.UserID), o.Notes, nullInt(o.CreatedBy), fmtTime(o.CreatedAt), fmtTime(o.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	o.ID, err = res.LastInsertId()
	return err
}

// UpdateOwner writes an owner's kind, name, user and notes.
func (r Property) UpdateOwner(ctx context.Context, o *domain.Owner) error {
	if o.UpdatedAt.IsZero() {
		o.UpdatedAt = now()
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE property_owners SET kind = ?, name = ?, user_id = ?, notes = ?, updated_at = ? WHERE id = ?`,
		o.Kind, o.Name, nullInt(o.UserID), o.Notes, fmtTime(o.UpdatedAt), o.ID))
}

// Owner returns an owner or domain.ErrNotFound.
func (r Property) Owner(ctx context.Context, id int64) (domain.Owner, error) {
	return scanOwner(r.DB.Q(ctx).QueryRowContext(ctx, ownerSelect+` WHERE o.id = ?`, id))
}

// Owners lists owners by name; every word of the query must be in the name or the notes.
func (r Property) Owners(ctx context.Context, f domain.OwnerFilter) ([]domain.Owner, int, error) {
	cond, args := "1 = 1", []any{}
	for _, w := range strings.Fields(strings.ToLower(f.Query)) {
		cond += ` AND (fold(o.name) LIKE ? ESCAPE '\' OR fold(o.notes) LIKE ? ESCAPE '\' OR o.id IN (SELECT ow.owner_id
			FROM custom_field_values v JOIN custom_fields cf ON cf.id = v.field_id AND cf.entity = 'ownership' AND cf.searchable = 1
			AND cf.archived = 0 JOIN ownerships ow ON ow.id = v.entity_id WHERE v.search LIKE ? ESCAPE '\'))`
		like := "%" + likeEscape(w) + "%"
		args = append(args, like, like, "%"+likeEscape(domain.NormSearch(w))+"%")
	}
	if f.FieldID != 0 && (f.FieldOp == domain.FieldMissing || f.FieldOp == domain.FieldFilled) {
		has := `EXISTS (SELECT 1 FROM custom_field_values v WHERE v.field_id = ? AND v.entity_id = ow.id)`
		if f.FieldOp == domain.FieldMissing {
			has = `NOT ` + has
		}
		cond += ` AND o.id IN (SELECT ow.owner_id FROM ownerships ow WHERE ow.state <> 'rejected'
			AND (ow.valid_to IS NULL OR ow.valid_to > ?) AND ` + has + `)`
		args = append(args, f.Today, f.FieldID)
	}
	if f.TaxHash != "" {
		cond += ` AND o.id IN (SELECT owner_id FROM owner_tax_ids WHERE hash = ?)`
		args = append(args, f.TaxHash)
	}
	if f.NoRecords {
		cond += ` AND NOT EXISTS (SELECT 1 FROM ownerships WHERE owner_id = o.id) AND NOT EXISTS (SELECT 1 FROM powers_of_attorney WHERE owner_id = o.id)`
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM property_owners o WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	out, err := r.owners(ctx, ownerSelect+` WHERE `+cond+` ORDER BY o.name COLLATE NOCASE, o.id LIMIT ? OFFSET ?`,
		append(args, limit, f.Offset)...)
	return out, total, err
}

// DeleteOwner removes an owner card.
func (r Property) DeleteOwner(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM property_owners WHERE id = ?`, id))
}

// OwnersByID returns the owners with these ids.
func (r Property) OwnersByID(ctx context.Context, ids []int64) (map[int64]domain.Owner, error) {
	out := map[int64]domain.Owner{}
	if len(ids) == 0 {
		return out, nil
	}
	list, err := r.owners(ctx, ownerSelect+` WHERE o.id IN (`+placeholders(len(ids))+`)`, int64Args(ids)...)
	for _, o := range list {
		out[o.ID] = o
	}
	return out, err
}

// OwnersByUser returns the parties linked to a user, oldest first.
func (r Property) OwnersByUser(ctx context.Context, userID int64) ([]domain.Owner, error) {
	return r.owners(ctx, ownerSelect+` WHERE o.user_id = ? ORDER BY o.id`, userID)
}

// --- records (ownerships and powers of attorney share the check columns)

const checkCols = `state, verified_by, verified_at, reject_reason, created_by, created_at, updated_at, source`

type checkScan struct {
	verifiedBy, createdBy sql.NullInt64
	verifiedAt            sql.NullString
	createdAt, updatedAt  string
}

func checkDest(state *domain.RecordState, reason *string, source *domain.RecordSource, c *checkScan) []any {
	return []any{state, &c.verifiedBy, &c.verifiedAt, reason, &c.createdBy, &c.createdAt, &c.updatedAt, source}
}

func checkArgs(state domain.RecordState, by *int64, at *time.Time, reason string, createdBy *int64, createdAt, updatedAt time.Time,
	source domain.RecordSource) []any {
	if source == "" {
		source = domain.RecordFromAdmin
	}
	return []any{state, nullInt(by), fmtTimePtr(at), reason, nullInt(createdBy), fmtTime(createdAt), fmtTime(updatedAt), source}
}

const ownershipSelect = `SELECT id, premise_id, owner_id, share_num, share_den, valid_from, valid_to, ` + checkCols + `,
	(SELECT group_concat(document_id) FROM property_document_links WHERE ownership_id = ownerships.id) FROM ownerships`

func parseIDs(s sql.NullString) []int64 {
	out := []int64{}
	if !s.Valid || s.String == "" {
		return out
	}
	for _, x := range strings.Split(s.String, ",") {
		var id int64
		for _, c := range x {
			id = id*10 + int64(c-'0')
		}
		out = append(out, id)
	}
	return out
}

func scanOwnership(s scanner) (domain.Ownership, error) {
	var (
		o       domain.Ownership
		to, ids sql.NullString
		c       checkScan
	)
	dest := append([]any{&o.ID, &o.PremiseID, &o.OwnerID, &o.Share.Num, &o.Share.Den, &o.ValidFrom, &to},
		checkDest(&o.State, &o.RejectReason, &o.Source, &c)...)
	if err := s.Scan(append(dest, &ids)...); err != nil {
		return o, mapErr(err)
	}
	o.ValidTo = textPtr(to)
	o.VerifiedBy, o.VerifiedAt, o.CreatedBy = intPtr(c.verifiedBy), parseTimePtr(c.verifiedAt), intPtr(c.createdBy)
	o.CreatedAt, o.UpdatedAt, o.DocumentIDs = parseTime(c.createdAt), parseTime(c.updatedAt), parseIDs(ids)
	return o, nil
}

func (r Property) ownerships(ctx context.Context, q string, args ...any) ([]domain.Ownership, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Ownership{}
	for rows.Next() {
		o, err := scanOwnership(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func stamp(created, updated *time.Time) {
	if created.IsZero() {
		*created = now()
	}
	if updated.IsZero() {
		*updated = *created
	}
}

// CreateOwnership inserts an ownership.
func (r Property) CreateOwnership(ctx context.Context, o *domain.Ownership) error {
	stamp(&o.CreatedAt, &o.UpdatedAt)
	args := append([]any{o.PremiseID, o.OwnerID, o.Share.Num, o.Share.Den, o.ValidFrom, nullText(o.ValidTo)},
		checkArgs(o.State, o.VerifiedBy, o.VerifiedAt, o.RejectReason, o.CreatedBy, o.CreatedAt, o.UpdatedAt, o.Source)...)
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO ownerships (premise_id, owner_id, share_num, share_den, valid_from, valid_to, `+
		checkCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	if err != nil {
		return mapErr(err)
	}
	o.ID, err = res.LastInsertId()
	return err
}

// UpdateOwnership writes an ownership's owner, share, dates and check (not its premise).
func (r Property) UpdateOwnership(ctx context.Context, o *domain.Ownership) error {
	if o.UpdatedAt.IsZero() {
		o.UpdatedAt = now()
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE ownerships SET owner_id = ?, share_num = ?, share_den = ?, valid_from = ?,
		valid_to = ?, state = ?, verified_by = ?, verified_at = ?, reject_reason = ?, updated_at = ? WHERE id = ?`,
		o.OwnerID, o.Share.Num, o.Share.Den, o.ValidFrom, nullText(o.ValidTo), o.State, nullInt(o.VerifiedBy),
		fmtTimePtr(o.VerifiedAt), o.RejectReason, fmtTime(o.UpdatedAt), o.ID))
}

// Ownership returns an ownership or domain.ErrNotFound.
func (r Property) Ownership(ctx context.Context, id int64) (domain.Ownership, error) {
	return scanOwnership(r.DB.Q(ctx).QueryRowContext(ctx, ownershipSelect+` WHERE id = ?`, id))
}

// DeleteOwnership removes an ownership and its document links.
func (r Property) DeleteOwnership(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM ownerships WHERE id = ?`, id))
}

// OwnershipsByPremise returns a premise's ownerships, current first, then by start.
func (r Property) OwnershipsByPremise(ctx context.Context, premiseID int64) ([]domain.Ownership, error) {
	return r.ownerships(ctx, ownershipSelect+` WHERE premise_id = ? ORDER BY valid_to IS NOT NULL, valid_from DESC, id`, premiseID)
}

// OwnershipsByOwner returns an owner's ownerships.
func (r Property) OwnershipsByOwner(ctx context.Context, ownerID int64) ([]domain.Ownership, error) {
	return r.ownerships(ctx, ownershipSelect+` WHERE owner_id = ? ORDER BY valid_to IS NOT NULL, valid_from DESC, id`, ownerID)
}

// OwnershipsByUser returns the ownerships of the parties linked to a user.
func (r Property) OwnershipsByUser(ctx context.Context, userID int64) ([]domain.Ownership, error) {
	return r.ownerships(ctx, ownershipSelect+` WHERE owner_id IN (SELECT id FROM property_owners WHERE user_id = ?)
		ORDER BY premise_id, valid_to IS NOT NULL, valid_from DESC, id`, userID)
}

const poaSelect = `SELECT id, premise_id, owner_id, rep_user_id, rep_name, scope, valid_from, valid_to, ` + checkCols + `,
	(SELECT group_concat(document_id) FROM property_document_links WHERE poa_id = powers_of_attorney.id) FROM powers_of_attorney`

func scanPOA(s scanner) (domain.PowerOfAttorney, error) {
	var (
		p       domain.PowerOfAttorney
		rep     sql.NullInt64
		to, ids sql.NullString
		c       checkScan
	)
	dest := append([]any{&p.ID, &p.PremiseID, &p.OwnerID, &rep, &p.RepName, &p.Scope, &p.ValidFrom, &to},
		checkDest(&p.State, &p.RejectReason, &p.Source, &c)...)
	if err := s.Scan(append(dest, &ids)...); err != nil {
		return p, mapErr(err)
	}
	p.RepUserID, p.ValidTo = intPtr(rep), textPtr(to)
	p.VerifiedBy, p.VerifiedAt, p.CreatedBy = intPtr(c.verifiedBy), parseTimePtr(c.verifiedAt), intPtr(c.createdBy)
	p.CreatedAt, p.UpdatedAt, p.DocumentIDs = parseTime(c.createdAt), parseTime(c.updatedAt), parseIDs(ids)
	return p, nil
}

func (r Property) poas(ctx context.Context, q string, args ...any) ([]domain.PowerOfAttorney, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.PowerOfAttorney{}
	for rows.Next() {
		p, err := scanPOA(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreatePOA inserts a power of attorney.
func (r Property) CreatePOA(ctx context.Context, p *domain.PowerOfAttorney) error {
	stamp(&p.CreatedAt, &p.UpdatedAt)
	args := append([]any{p.PremiseID, p.OwnerID, nullInt(p.RepUserID), p.RepName, p.Scope, p.ValidFrom, nullText(p.ValidTo)},
		checkArgs(p.State, p.VerifiedBy, p.VerifiedAt, p.RejectReason, p.CreatedBy, p.CreatedAt, p.UpdatedAt, p.Source)...)
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO powers_of_attorney (premise_id, owner_id, rep_user_id, rep_name, scope,
		valid_from, valid_to, `+checkCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// UpdatePOA writes a power of attorney's fields and check (not its premise).
func (r Property) UpdatePOA(ctx context.Context, p *domain.PowerOfAttorney) error {
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = now()
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE powers_of_attorney SET owner_id = ?, rep_user_id = ?, rep_name = ?, scope = ?,
		valid_from = ?, valid_to = ?, state = ?, verified_by = ?, verified_at = ?, reject_reason = ?, updated_at = ? WHERE id = ?`,
		p.OwnerID, nullInt(p.RepUserID), p.RepName, p.Scope, p.ValidFrom, nullText(p.ValidTo), p.State, nullInt(p.VerifiedBy),
		fmtTimePtr(p.VerifiedAt), p.RejectReason, fmtTime(p.UpdatedAt), p.ID))
}

// POA returns a power of attorney or domain.ErrNotFound.
func (r Property) POA(ctx context.Context, id int64) (domain.PowerOfAttorney, error) {
	return scanPOA(r.DB.Q(ctx).QueryRowContext(ctx, poaSelect+` WHERE id = ?`, id))
}

// DeletePOA removes a power of attorney and its document links.
func (r Property) DeletePOA(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM powers_of_attorney WHERE id = ?`, id))
}

// POAsByPremise returns a premise's powers of attorney, open-ended and latest first.
func (r Property) POAsByPremise(ctx context.Context, premiseID int64) ([]domain.PowerOfAttorney, error) {
	return r.poas(ctx, poaSelect+` WHERE premise_id = ? ORDER BY valid_to IS NOT NULL, valid_to DESC, valid_from DESC, id`, premiseID)
}

// POAsByOwner returns the powers of attorney an owner gave.
func (r Property) POAsByOwner(ctx context.Context, ownerID int64) ([]domain.PowerOfAttorney, error) {
	return r.poas(ctx, poaSelect+` WHERE owner_id = ? ORDER BY valid_to IS NOT NULL, valid_to DESC, valid_from DESC, id`, ownerID)
}

// POAsByRep returns the powers of attorney a user is the representative in.
func (r Property) POAsByRep(ctx context.Context, userID int64) ([]domain.PowerOfAttorney, error) {
	return r.poas(ctx, poaSelect+` WHERE rep_user_id = ? ORDER BY premise_id, valid_to IS NOT NULL, valid_to DESC, valid_from DESC, id`, userID)
}

// PendingBySubmitter counts the pending records a user submitted from the cabinet.
func (r Property) PendingBySubmitter(ctx context.Context, userID int64) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM ownerships WHERE created_by = ?1 AND source = 'cabinet' AND state = 'pending')
		+ (SELECT count(*) FROM powers_of_attorney WHERE created_by = ?1 AND source = 'cabinet' AND state = 'pending')`, userID).Scan(&n)
	return n, err
}

// --- queue

// queueWhere limits records (alias x, joined premise p) to the filter's house and entrance.
func queueWhere(f domain.QueueFilter) (string, []any) {
	cond, args := "x.state = 'pending'", []any{}
	if f.HouseID != nil {
		if *f.HouseID == 0 {
			cond += " AND p.house_id IS NULL"
		} else {
			cond += " AND p.house_id = ?"
			args = append(args, *f.HouseID)
		}
	}
	if f.EntranceID != nil {
		cond += " AND p.entrance_id = ?"
		args = append(args, *f.EntranceID)
	}
	return cond, args
}

// Queue returns the pending ownerships and powers of attorney, the latest changed first.
func (r Property) Queue(ctx context.Context, f domain.QueueFilter) ([]domain.QueueEntry, int, error) {
	cond, args := queueWhere(f)
	union := `SELECT 'o' AS k, x.id, x.updated_at FROM ownerships x JOIN premises p ON p.id = x.premise_id WHERE ` + cond +
		` UNION ALL SELECT 'p', x.id, x.updated_at FROM powers_of_attorney x JOIN premises p ON p.id = x.premise_id WHERE ` + cond
	both := append(append([]any{}, args...), args...)
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM (`+union+`)`, both...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, union+` ORDER BY 3 DESC, 1, 2 DESC LIMIT ? OFFSET ?`, append(both, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	type ref struct {
		kind string
		id   int64
	}
	var refs []ref
	for rows.Next() {
		var x ref
		var at string
		if err := rows.Scan(&x.kind, &x.id, &at); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}
		refs = append(refs, x)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	out := make([]domain.QueueEntry, 0, len(refs))
	for _, x := range refs {
		if x.kind == "o" {
			o, err := r.Ownership(ctx, x.id)
			if err != nil {
				return nil, 0, err
			}
			out = append(out, domain.QueueEntry{Ownership: &o})
			continue
		}
		p, err := r.POA(ctx, x.id)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, domain.QueueEntry{POA: &p})
	}
	return out, total, nil
}

// PendingCount counts the pending records.
func (r Property) PendingCount(ctx context.Context) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT (SELECT count(*) FROM ownerships WHERE state = 'pending')
		+ (SELECT count(*) FROM powers_of_attorney WHERE state = 'pending')`).Scan(&n)
	return n, err
}

// --- documents

const documentSelect = `SELECT d.id, d.premise_id, d.kind, d.file_name, d.content_type, d.size, d.sha256, d.stored_name, d.uploaded_by,
	d.uploaded_at, d.deleted_by, d.deleted_at, d.delete_reason, d.backup_name, d.backup_dest, d.backup_error, d.backed_up_at,
	d.backup_attempts, d.next_backup_at,
	(SELECT group_concat(ownership_id) FROM property_document_links WHERE document_id = d.id AND ownership_id IS NOT NULL),
	(SELECT group_concat(poa_id) FROM property_document_links WHERE document_id = d.id AND poa_id IS NOT NULL)
	FROM property_documents d`

func scanDocument(s scanner) (domain.Document, error) {
	var (
		d                               domain.Document
		upBy, delBy                     sql.NullInt64
		upAt                            string
		delAt, backedAt, nextAt, oi, pi sql.NullString
	)
	if err := s.Scan(&d.ID, &d.PremiseID, &d.Kind, &d.FileName, &d.ContentType, &d.Size, &d.SHA256, &d.StoredName, &upBy, &upAt,
		&delBy, &delAt, &d.DeleteReason, &d.BackupName, &d.BackupDest, &d.BackupError, &backedAt, &d.BackupAttempts, &nextAt,
		&oi, &pi); err != nil {
		return d, mapErr(err)
	}
	d.UploadedBy, d.DeletedBy = intPtr(upBy), intPtr(delBy)
	d.UploadedAt, d.DeletedAt, d.BackedUpAt, d.NextBackupAt = parseTime(upAt), parseTimePtr(delAt), parseTimePtr(backedAt), parseTimePtr(nextAt)
	d.OwnershipIDs, d.POAIDs = parseIDs(oi), parseIDs(pi)
	return d, nil
}

func (r Property) documents(ctx context.Context, q string, args ...any) ([]domain.Document, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Document{}
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CreateDocument inserts a document's row (its file is written by the store).
func (r Property) CreateDocument(ctx context.Context, d *domain.Document) error {
	if d.UploadedAt.IsZero() {
		d.UploadedAt = now()
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO property_documents (premise_id, kind, file_name, content_type, size, sha256,
		stored_name, uploaded_by, uploaded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.PremiseID, d.Kind, d.FileName, d.ContentType, d.Size,
		d.SHA256, d.StoredName, nullInt(d.UploadedBy), fmtTime(d.UploadedAt))
	if err != nil {
		return mapErr(err)
	}
	d.ID, err = res.LastInsertId()
	return err
}

// SetStoredName records the document's file name in the store.
func (r Property) SetStoredName(ctx context.Context, id int64, name string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE property_documents SET stored_name = ? WHERE id = ?`, name, id))
}

// Document returns a document or domain.ErrNotFound.
func (r Property) Document(ctx context.Context, id int64) (domain.Document, error) {
	return scanDocument(r.DB.Q(ctx).QueryRowContext(ctx, documentSelect+` WHERE d.id = ?`, id))
}

// DocumentsByPremise returns a premise's documents, newest first, deleted ones too.
func (r Property) DocumentsByPremise(ctx context.Context, premiseID int64) ([]domain.Document, error) {
	return r.documents(ctx, documentSelect+` WHERE d.premise_id = ? ORDER BY d.deleted_at IS NOT NULL, d.uploaded_at DESC, d.id DESC`, premiseID)
}

// Link ties a document to a record; linking twice is a no-op.
func (r Property) Link(ctx context.Context, docID int64, ownershipID, poaID *int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO property_document_links (document_id, ownership_id, poa_id) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, docID, nullInt(ownershipID), nullInt(poaID))
	return mapErr(err)
}

// Unlink removes a document's tie to a record.
func (r Property) Unlink(ctx context.Context, docID int64, ownershipID, poaID *int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM property_document_links WHERE document_id = ? AND ownership_id IS ? AND poa_id IS ?`,
		docID, nullInt(ownershipID), nullInt(poaID))
	return err
}

// MarkDocumentDeleted keeps the fact of a deleted document: who, when and why.
func (r Property) MarkDocumentDeleted(ctx context.Context, id int64, by *int64, at time.Time, reason string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE property_documents SET deleted_by = ?, deleted_at = ?, delete_reason = ?,
		next_backup_at = NULL WHERE id = ? AND deleted_at IS NULL`, nullInt(by), fmtTime(at), reason, id))
}

// AllDocuments returns every document that is not deleted, oldest first.
func (r Property) AllDocuments(ctx context.Context) ([]domain.Document, error) {
	return r.documents(ctx, documentSelect+` WHERE d.deleted_at IS NULL ORDER BY d.id`)
}

// PendingBackups returns documents waiting for their backup whose next try is due.
func (r Property) PendingBackups(ctx context.Context, at time.Time, limit int) ([]domain.Document, error) {
	return r.documents(ctx, documentSelect+` WHERE d.backed_up_at IS NULL AND d.deleted_at IS NULL AND d.stored_name <> ''
		AND (d.next_backup_at IS NULL OR d.next_backup_at <= ?) ORDER BY d.id LIMIT ?`, fmtTime(at), limit)
}

// BackupDone records a document's backup copy.
func (r Property) BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE property_documents SET backup_dest = ?, backup_name = ?, backed_up_at = ?,
		backup_error = '', next_backup_at = NULL WHERE id = ?`, dest, name, fmtTime(at), id))
}

// BackupFailed records why a document is not backed up yet and when to try again.
func (r Property) BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE property_documents SET backup_error = ?, next_backup_at = ?,
		backup_attempts = backup_attempts + ? WHERE id = ?`, msg, fmtTime(next), boolInt(counts), id))
}

// BackupStats counts the documents and their backups.
func (r Property) BackupStats(ctx context.Context) (domain.DocumentBackupStats, error) {
	var s domain.DocumentBackupStats
	var last sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(backed_up_at), count(*) - count(backed_up_at),
		(SELECT backup_error FROM property_documents WHERE deleted_at IS NULL AND backed_up_at IS NULL AND backup_error <> ''
			ORDER BY id DESC LIMIT 1)
		FROM property_documents WHERE deleted_at IS NULL`).Scan(&s.Total, &s.BackedUp, &s.Waiting, &last)
	s.LastError = last.String
	return s, err
}

// PremiseStates sums up premises' ownership on day: verified when every held record is verified, pending when one
// waits for a check, none without a held record that is not rejected.
func (r Property) PremiseStates(ctx context.Context, houseID *int64, day string) (map[int64]domain.OwnershipState, error) {
	cond, args := "1 = 1", []any{}
	if houseID != nil {
		if *houseID == 0 {
			cond = "p.house_id IS NULL"
		} else {
			cond, args = "p.house_id = ?", []any{*houseID}
		}
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT p.id,
		(SELECT count(*) FROM ownerships o WHERE o.premise_id = p.id AND o.state = 'pending' AND o.valid_from <= ?1
			AND (o.valid_to IS NULL OR o.valid_to > ?1)),
		(SELECT count(*) FROM ownerships o WHERE o.premise_id = p.id AND o.state = 'verified' AND o.valid_from <= ?1
			AND (o.valid_to IS NULL OR o.valid_to > ?1))
		FROM premises p WHERE `+strings.ReplaceAll(cond, "?", "?2"), append([]any{day}, args...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]domain.OwnershipState{}
	for rows.Next() {
		var id int64
		var pending, verified int
		if err := rows.Scan(&id, &pending, &verified); err != nil {
			return nil, err
		}
		switch {
		case pending > 0:
			out[id] = domain.OwnershipPending
		case verified > 0:
			out[id] = domain.OwnershipVerified
		default:
			out[id] = domain.OwnershipNone
		}
	}
	return out, rows.Err()
}
