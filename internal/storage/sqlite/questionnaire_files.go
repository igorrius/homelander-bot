package sqlite

import (
	"context"
	"database/sql"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// QuestionnaireFiles implements domain.QFileRepo: questionnaire_files ties files of the file store to answers.
type QuestionnaireFiles struct{ DB DB }

var _ domain.QFileRepo = QuestionnaireFiles{}

const qFileColumns = `k.id, k.file_id, k.questionnaire_id, k.unit, f.file_name, f.content_type, f.size, f.sha256, f.stored_name,
	f.uploaded_by, f.uploaded_at, f.deleted_at, f.backup_name, f.backup_dest, f.backed_up_at`

const qFileFrom = ` FROM questionnaire_files k JOIN files f ON f.id = k.file_id `

func scanQFile(s scanner) (domain.QFile, error) {
	var (
		f                     domain.QFile
		unit, up              string
		by                    sql.NullInt64
		deletedAt, backedUpAt sql.NullString
	)
	if err := s.Scan(&f.ID, &f.FileID, &f.QuestionnaireID, &unit, &f.FileName, &f.ContentType, &f.Size, &f.SHA256, &f.StoredName,
		&by, &up, &deletedAt, &f.BackupName, &f.BackupDest, &backedUpAt); err != nil {
		return f, mapErr(err)
	}
	u, err := domain.ParsePollUnit(unit)
	if err != nil {
		return f, err
	}
	f.Unit, f.UploadedBy, f.UploadedAt = u, intPtr(by), parseTime(up)
	f.DeletedAt, f.BackedUpAt = parseTimePtr(deletedAt), parseTimePtr(backedUpAt)
	return f, nil
}

func (r QuestionnaireFiles) files(ctx context.Context, q string, args ...any) ([]domain.QFile, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+qFileColumns+qFileFrom+q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.QFile{}
	for rows.Next() {
		f, err := scanQFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateFile ties f.FileID to a unit's answers and sets f.ID.
func (r QuestionnaireFiles) CreateFile(ctx context.Context, f *domain.QFile) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO questionnaire_files (questionnaire_id, unit, file_id) VALUES (?, ?, ?)`,
		f.QuestionnaireID, f.Unit.Key(), f.FileID)
	if err != nil {
		return mapErr(err)
	}
	f.ID, err = res.LastInsertId()
	return err
}

// FileByName returns a live file by its stored name.
func (r QuestionnaireFiles) FileByName(ctx context.Context, name string) (domain.QFile, error) {
	return scanQFile(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+qFileColumns+qFileFrom+`WHERE f.stored_name = ? AND f.deleted_at IS NULL`, name))
}

// UnitFiles returns a unit's live files in a questionnaire, oldest first.
func (r QuestionnaireFiles) UnitFiles(ctx context.Context, qid int64, unit domain.PollUnit) ([]domain.QFile, error) {
	return r.files(ctx, `WHERE k.questionnaire_id = ? AND k.unit = ? AND f.deleted_at IS NULL ORDER BY k.id`, qid, unit.Key())
}

// QuestionnaireFiles returns a questionnaire's live files, oldest first.
func (r QuestionnaireFiles) QuestionnaireFiles(ctx context.Context, qid int64) ([]domain.QFile, error) {
	return r.files(ctx, `WHERE k.questionnaire_id = ? AND f.deleted_at IS NULL AND f.stored_name <> '' ORDER BY k.id`, qid)
}
