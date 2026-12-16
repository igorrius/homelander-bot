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

const signDocCols = `d.id, d.title, d.note, d.state, d.sha256, d.created_by, d.created_at, d.completed_at, d.cancelled_at, d.cancelled_by`

func scanSignDoc(s scanner, extra ...any) (domain.SignDocument, error) {
	var (
		d                    domain.SignDocument
		created              string
		completed, cancelled sql.NullString
		by, cancelledBy      sql.NullInt64
	)
	err := s.Scan(append([]any{&d.ID, &d.Title, &d.Note, &d.State, &d.SHA256, &by, &created, &completed, &cancelled,
		&cancelledBy}, extra...)...)
	if err != nil {
		return d, mapErr(err)
	}
	d.CreatedBy, d.CancelledBy = intPtr(by), intPtr(cancelledBy)
	d.CreatedAt, d.CompletedAt, d.CancelledAt = parseTime(created), parseTimePtr(completed), parseTimePtr(cancelled)
	return d, nil
}

// CreateDocument inserts a document.
func (r Signatures) CreateDocument(ctx context.Context, d *domain.SignDocument) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_documents (title, note, state, sha256, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, d.Title, d.Note, d.State, d.SHA256, nullInt(d.CreatedBy), fmtTime(d.CreatedAt))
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
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_signers (document_id, user_id, name, added_at) VALUES (?, ?, ?, ?)`,
		s.DocumentID, nullInt(s.UserID), s.Name, fmtTime(s.AddedAt))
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
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, document_id, user_id, name, added_at FROM sign_signers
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
		if err := rows.Scan(&s.ID, &s.DocumentID, &user, &s.Name, &added); err != nil {
			return nil, mapErr(err)
		}
		s.UserID, s.AddedAt = intPtr(user), parseTime(added)
		out = append(out, s)
	}
	return out, rows.Err()
}

// ---- files ----

const signFileCols = `id, document_id, kind, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at,
	backup_name, backup_dest, backed_up_at, backup_attempts`

func scanSignFile(s scanner) (domain.SignFile, domain.Document, error) {
	var (
		f            domain.SignFile
		d            domain.Document
		by           sql.NullInt64
		uploaded     string
		backedUp     sql.NullString
		bName, bDest string
		attempts     int
	)
	err := s.Scan(&f.ID, &f.DocumentID, &f.Kind, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName, &by,
		&uploaded, &bName, &bDest, &backedUp, &attempts)
	if err != nil {
		return f, d, mapErr(err)
	}
	f.UploadedBy, f.UploadedAt = intPtr(by), parseTime(uploaded)
	d = domain.Document{ID: f.ID, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size, SHA256: f.SHA256,
		StoredName: f.StoredName, UploadedBy: f.UploadedBy, UploadedAt: f.UploadedAt, BackupName: bName, BackupDest: bDest,
		BackedUpAt: parseTimePtr(backedUp), BackupAttempts: attempts}
	return f, d, nil
}

// CreateFile inserts a file.
func (r Signatures) CreateFile(ctx context.Context, f *domain.SignFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO sign_files (document_id, kind, file_name, content_type, size, sha256,
		stored_name, uploaded_by, uploaded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, f.DocumentID, f.Kind, f.FileName,
		f.ContentType, f.Size, f.SHA256, f.StoredName, nullInt(f.UploadedBy), fmtTime(f.UploadedAt))
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// SetFileStoredName records a file's name in the store.
func (r Signatures) SetFileStoredName(ctx context.Context, id int64, name string) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE sign_files SET stored_name = ? WHERE id = ?`, name, id))
}

// File returns a file.
func (r Signatures) File(ctx context.Context, id int64) (domain.SignFile, error) {
	f, _, err := scanSignFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+signFileCols+` FROM sign_files WHERE id = ?`, id))
	return f, err
}

func (r Signatures) files(ctx context.Context, q string, args ...any) ([]domain.SignFile, []domain.Document, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+signFileCols+` FROM sign_files `+q, args...)
	if err != nil {
		return nil, nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	fs, ds := []domain.SignFile{}, []domain.Document{}
	for rows.Next() {
		f, d, err := scanSignFile(rows)
		if err != nil {
			return nil, nil, err
		}
		fs, ds = append(fs, f), append(ds, d)
	}
	return fs, ds, rows.Err()
}

// Files lists a document's files, oldest first.
func (r Signatures) Files(ctx context.Context, documentID int64) ([]domain.SignFile, error) {
	fs, _, err := r.files(ctx, `WHERE document_id = ? ORDER BY id`, documentID)
	return fs, err
}

// AllFiles returns every stored file, as documents.
func (r Signatures) AllFiles(ctx context.Context) ([]domain.Document, error) {
	_, ds, err := r.files(ctx, `WHERE stored_name <> '' ORDER BY id`)
	return ds, err
}

// PendingBackups returns stored files waiting for their backup whose next try is due.
func (r Signatures) PendingBackups(ctx context.Context, at time.Time, limit int) ([]domain.Document, error) {
	_, ds, err := r.files(ctx, `WHERE backed_up_at IS NULL AND stored_name <> '' AND (next_backup_at IS NULL OR next_backup_at <= ?)
		ORDER BY id LIMIT ?`, fmtTime(at), limit)
	return ds, err
}

// BackupDone records a file's backup copy.
func (r Signatures) BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE sign_files SET backup_dest = ?, backup_name = ?, backed_up_at = ?,
		backup_error = '', next_backup_at = NULL WHERE id = ?`, dest, name, fmtTime(at), id))
}

// BackupFailed records why a file is not backed up yet and when to try again.
func (r Signatures) BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error {
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE sign_files SET backup_error = ?, next_backup_at = ?,
		backup_attempts = backup_attempts + ? WHERE id = ?`, msg, fmtTime(next), boolInt(counts), id))
}

// BackupStats counts the stored files and their backups.
func (r Signatures) BackupStats(ctx context.Context) (domain.DocumentBackupStats, error) {
	var s domain.DocumentBackupStats
	var last sql.NullString
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(backed_up_at), count(*) - count(backed_up_at),
		(SELECT backup_error FROM sign_files WHERE stored_name <> '' AND backed_up_at IS NULL AND backup_error <> ''
			ORDER BY id DESC LIMIT 1)
		FROM sign_files WHERE stored_name <> ''`).Scan(&s.Total, &s.BackedUp, &s.Waiting, &last)
	s.LastError = last.String
	return s, mapErr(err)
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
