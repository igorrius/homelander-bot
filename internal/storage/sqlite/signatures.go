package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Signatures implements domain.SignRepo.
type Signatures struct{ DB DB }

var _ domain.SignRepo = Signatures{}

// ---- documents ----

const signDocCols = `d.id, d.title, d.note, d.state, d.sha256, d.created_by, d.created_at, d.completed_at, d.cancelled_at, d.cancelled_by, d.source`

func scanSignDoc(s scanner, extra ...any) (domain.SignDocument, error) {
	var (
		d                    domain.SignDocument
		created              string
		completed, cancelled sql.NullString
		by, cancelledBy      sql.NullInt64
	)
	err := s.Scan(append([]any{&d.ID, &d.Title, &d.Note, &d.State, &d.SHA256, &by, &created, &completed, &cancelled,
		&cancelledBy, &d.Source}, extra...)...)
	if err != nil {
		return d, mapErr(err)
	}
	d.CreatedBy, d.CancelledBy = intPtr(by), intPtr(cancelledBy)
	d.CreatedAt, d.CompletedAt, d.CancelledAt = parseTime(created), parseTimePtr(completed), parseTimePtr(cancelled)
	return d, nil
}

// CreateDocument inserts a document.
func (r Signatures) CreateDocument(ctx context.Context, d *domain.SignDocument) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_documents (title, note, state, sha256, created_by, created_at, source)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, d.Title, d.Note, d.State, d.SHA256, nullInt(d.CreatedBy), fmtTime(d.CreatedAt), d.Source)
	if err != nil {
		return mapErr(err)
	}
	d.ID, err = res.LastInsertId()
	return err
}

// Document returns a document.
func (r Signatures) Document(ctx context.Context, id int64) (domain.SignDocument, error) {
	return scanSignDoc(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+signDocCols+` FROM sign_documents d WHERE d.id = ?`, id))
}

// UpdateDocument changes a document's state (its texts and PDF never change).
func (r Signatures) UpdateDocument(ctx context.Context, d domain.SignDocument) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE sign_documents SET state = ?, completed_at = ?, cancelled_at = ?,
		cancelled_by = ? WHERE id = ?`, d.State, fmtTimePtr(d.CompletedAt), fmtTimePtr(d.CancelledAt), nullInt(d.CancelledBy), d.ID))
}

// signDocCounts are a document's signers, valid signatures and signatures waiting for confirmation.
const signDocCounts = `(SELECT count(*) FROM sign_signers s WHERE s.document_id = d.id),
	(SELECT count(DISTINCT g.signer_id) FROM sign_signatures g WHERE g.document_id = d.id AND g.status = 'valid'),
	(SELECT count(*) FROM sign_signatures g WHERE g.document_id = d.id AND g.status = 'confirm')`

func (r Signatures) summaries(ctx context.Context, q string, args ...any) ([]domain.SignDocSummary, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+signDocCols+`, `+signDocCounts+` FROM sign_documents d `+q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SignDocSummary{}
	for rows.Next() {
		var s domain.SignDocSummary
		if s.SignDocument, err = scanSignDoc(rows, &s.Signers, &s.Signed, &s.Confirm); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Documents lists every document, newest first.
func (r Signatures) Documents(ctx context.Context) ([]domain.SignDocSummary, error) {
	return r.summaries(ctx, `ORDER BY d.id DESC`)
}

// DocumentsOf lists the documents a person must sign, not cancelled ones, newest first.
func (r Signatures) DocumentsOf(ctx context.Context, userID int64) ([]domain.SignDocSummary, error) {
	return r.summaries(ctx, `WHERE d.state <> 'cancelled' AND EXISTS (SELECT 1 FROM sign_signers s
		WHERE s.document_id = d.id AND s.user_id = ?) ORDER BY d.id DESC`, userID)
}

// ---- signers ----

// AddSigner inserts a signer.
func (r Signatures) AddSigner(ctx context.Context, s *domain.SignSigner) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_signers (document_id, user_id, name, added_at, role) VALUES (?, ?, ?, ?, ?)`,
		s.DocumentID, nullInt(s.UserID), s.Name, fmtTime(s.AddedAt), s.Role)
	if err != nil {
		return mapErr(err)
	}
	s.ID, err = res.LastInsertId()
	return err
}

// RemoveSigner deletes a signer.
func (r Signatures) RemoveSigner(ctx context.Context, id int64) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM sign_signers WHERE id = ?`, id))
}

// Signers lists a document's signers in the order they were added.
func (r Signatures) Signers(ctx context.Context, documentID int64) ([]domain.SignSigner, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, document_id, user_id, name, added_at, role FROM sign_signers
		WHERE document_id = ? ORDER BY id`, documentID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SignSigner{}
	for rows.Next() {
		var (
			s     domain.SignSigner
			user  sql.NullInt64
			added string
		)
		if err := rows.Scan(&s.ID, &s.DocumentID, &user, &s.Name, &added, &s.Role); err != nil {
			return nil, mapErr(err)
		}
		s.UserID, s.AddedAt = intPtr(user), parseTime(added)
		out = append(out, s)
	}
	return out, rows.Err()
}

// ---- files ----

// signFileCols are a module file: sign_files ties a file of the file store (#499) to a document.
const signFileCols = `k.id, k.file_id, k.document_id, k.kind, f.file_name, f.content_type, f.size, f.sha256, f.stored_name,
	f.uploaded_by, f.uploaded_at`

const signFileFrom = ` FROM sign_files k JOIN files f ON f.id = k.file_id `

func scanSignFile(s scanner) (domain.SignFile, error) {
	var (
		f        domain.SignFile
		by       sql.NullInt64
		uploaded string
	)
	if err := s.Scan(&f.ID, &f.FileID, &f.DocumentID, &f.Kind, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName,
		&by, &uploaded); err != nil {
		return f, mapErr(err)
	}
	f.UploadedBy, f.UploadedAt = intPtr(by), parseTime(uploaded)
	return f, nil
}

// CreateFile ties f.FileID to its document and sets f.ID.
func (r Signatures) CreateFile(ctx context.Context, f *domain.SignFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_files (document_id, kind, file_id) VALUES (?, ?, ?)`,
		f.DocumentID, f.Kind, f.FileID)
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// File returns a file.
func (r Signatures) File(ctx context.Context, id int64) (domain.SignFile, error) {
	return scanSignFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+signFileCols+signFileFrom+`WHERE k.id = ?`, id))
}

// Files lists a document's files, oldest first.
func (r Signatures) Files(ctx context.Context, documentID int64) ([]domain.SignFile, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+signFileCols+signFileFrom+`WHERE k.document_id = ? ORDER BY k.id`, documentID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SignFile{}
	for rows.Next() {
		f, err := scanSignFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---- signatures ----

const signSigCols = `id, document_id, signer_id, file_id, status, reason, detail, format, cert_name, cert_issuer, cert_serial,
	qualified, qscd, signing_time, tax_hash, report, uploaded_by, uploaded_at, checked_at, check_attempts, next_check_at,
	reviewed_by, reviewed_at`

func scanSignSig(s scanner) (domain.SignSignature, error) {
	var (
		g                                  domain.SignSignature
		qualified, qscd                    int
		signing, checked, next, reviewedAt sql.NullString
		report, uploaded                   string
		by, reviewedBy                     sql.NullInt64
	)
	err := s.Scan(&g.ID, &g.DocumentID, &g.SignerID, &g.FileID, &g.Status, &g.Reason, &g.Detail, &g.Format, &g.CertName,
		&g.CertIssuer, &g.CertSerial, &qualified, &qscd, &signing, &g.TaxHash, &report, &by, &uploaded, &checked,
		&g.CheckAttempts, &next, &reviewedBy, &reviewedAt)
	if err != nil {
		return g, mapErr(err)
	}
	g.Qualified, g.QSCD = qualified != 0, qscd != 0
	g.SigningTime, g.CheckedAt, g.NextCheckAt = parseTimePtr(signing), parseTimePtr(checked), parseTimePtr(next)
	g.UploadedBy, g.UploadedAt = intPtr(by), parseTime(uploaded)
	g.ReviewedBy, g.ReviewedAt = intPtr(reviewedBy), parseTimePtr(reviewedAt)
	if report != "" {
		g.Report = []byte(report)
	}
	return g, nil
}

// CreateSignature inserts a signature.
func (r Signatures) CreateSignature(ctx context.Context, g *domain.SignSignature) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_signatures (document_id, signer_id, file_id, status, reason,
		detail, format, cert_name, cert_issuer, cert_serial, qualified, qscd, signing_time, tax_hash, report, uploaded_by,
		uploaded_at, checked_at, check_attempts, next_check_at, reviewed_by, reviewed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.DocumentID, g.SignerID, g.FileID, g.Status, g.Reason, g.Detail, g.Format, g.CertName, g.CertIssuer, g.CertSerial,
		boolInt(g.Qualified), boolInt(g.QSCD), fmtTimePtr(g.SigningTime), g.TaxHash, string(g.Report), nullInt(g.UploadedBy),
		fmtTime(g.UploadedAt), fmtTimePtr(g.CheckedAt), g.CheckAttempts, fmtTimePtr(g.NextCheckAt), nullInt(g.ReviewedBy),
		fmtTimePtr(g.ReviewedAt))
	if err != nil {
		return mapErr(err)
	}
	g.ID, err = res.LastInsertId()
	return err
}

// UpdateSignature stores a signature's check and review.
func (r Signatures) UpdateSignature(ctx context.Context, g domain.SignSignature) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE sign_signatures SET status = ?, reason = ?, detail = ?, format = ?,
		cert_name = ?, cert_issuer = ?, cert_serial = ?, qualified = ?, qscd = ?, signing_time = ?, tax_hash = ?, report = ?,
		checked_at = ?, check_attempts = ?, next_check_at = ?, reviewed_by = ?, reviewed_at = ? WHERE id = ?`,
		g.Status, g.Reason, g.Detail, g.Format, g.CertName, g.CertIssuer, g.CertSerial, boolInt(g.Qualified), boolInt(g.QSCD),
		fmtTimePtr(g.SigningTime), g.TaxHash, string(g.Report), fmtTimePtr(g.CheckedAt), g.CheckAttempts,
		fmtTimePtr(g.NextCheckAt), nullInt(g.ReviewedBy), fmtTimePtr(g.ReviewedAt), g.ID))
}

// Signature returns a signature.
func (r Signatures) Signature(ctx context.Context, id int64) (domain.SignSignature, error) {
	return scanSignSig(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+signSigCols+` FROM sign_signatures WHERE id = ?`, id))
}

func (r Signatures) signatures(ctx context.Context, q string, args ...any) ([]domain.SignSignature, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+signSigCols+` FROM sign_signatures `+q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.SignSignature{}
	for rows.Next() {
		g, err := scanSignSig(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Signatures lists a document's signatures, oldest first.
func (r Signatures) Signatures(ctx context.Context, documentID int64) ([]domain.SignSignature, error) {
	return r.signatures(ctx, `WHERE document_id = ? ORDER BY id`, documentID)
}

// DueChecks returns the signatures still checking whose next try is due.
func (r Signatures) DueChecks(ctx context.Context, at time.Time, limit int) ([]domain.SignSignature, error) {
	return r.signatures(ctx, `WHERE status = 'checking' AND (next_check_at IS NULL OR next_check_at <= ?) ORDER BY id LIMIT ?`,
		fmtTime(at), limit)
}

// ---- identities ----

func scanSignIdentity(s scanner) (domain.SignIdentity, error) {
	var (
		id domain.SignIdentity
		by sql.NullInt64
		at string
	)
	if err := s.Scan(&id.UserID, &id.TaxHash, &id.CertName, &by, &at); err != nil {
		return id, mapErr(err)
	}
	id.ConfirmedBy, id.ConfirmedAt = intPtr(by), parseTime(at)
	return id, nil
}

const signIdentityCols = `user_id, tax_hash, cert_name, confirmed_by, confirmed_at`

// Identity returns a person's confirmed certificate.
func (r Signatures) Identity(ctx context.Context, userID int64) (domain.SignIdentity, error) {
	return scanSignIdentity(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+signIdentityCols+` FROM sign_identities WHERE user_id = ?`, userID))
}

// IdentityByHash returns whoever's identity has the tax hash.
func (r Signatures) IdentityByHash(ctx context.Context, taxHash string) (domain.SignIdentity, error) {
	return scanSignIdentity(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+signIdentityCols+` FROM sign_identities WHERE tax_hash = ?`, taxHash))
}

// SetIdentity stores a person's confirmed certificate.
func (r Signatures) SetIdentity(ctx context.Context, id domain.SignIdentity) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_identities (user_id, tax_hash, cert_name, confirmed_by, confirmed_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (user_id) DO UPDATE SET tax_hash = excluded.tax_hash, cert_name = excluded.cert_name,
		confirmed_by = excluded.confirmed_by, confirmed_at = excluded.confirmed_at`,
		id.UserID, id.TaxHash, id.CertName, nullInt(id.ConfirmedBy), fmtTime(id.ConfirmedAt))
	return mapErr(err)
}

// DeleteIdentity forgets a person's confirmed certificate; none is not an error.
func (r Signatures) DeleteIdentity(ctx context.Context, userID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM sign_identities WHERE user_id = ?`, userID)
	return mapErr(err)
}
