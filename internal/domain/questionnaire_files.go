package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxQUnitFiles caps the files one unit keeps in one questionnaire (live ones).
const maxQUnitFiles = 60

// QFile is a photo or PDF a respondent attached to a files question. Its bytes are in the document store
// (DOCUMENTS_DIR) as q<id>-<sha256[:16]>.<ext>; like Property's documents and the projects' files it is backed up
// once, encrypted. A file no answer refers to any more is deleted when the response is saved.
type QFile struct {
	ID              int64
	QuestionnaireID int64
	Unit            PollUnit
	FileName        string
	ContentType     string
	Size            int64
	SHA256          string
	StoredName      string
	UploadedBy      *int64
	UploadedAt      time.Time
	DeletedAt       *time.Time
	BackupName      string
	BackupDest      string
	BackedUpAt      *time.Time
}

// Ext is the file extension of the file's type.
func (f QFile) Ext() string { return documentExt[f.ContentType] }

// Document is the file as the document backup and restore see it.
func (f QFile) Document() Document {
	return Document{ID: f.ID, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size, SHA256: f.SHA256, StoredName: f.StoredName,
		BackupName: f.BackupName, BackupDest: f.BackupDest, BackedUpAt: f.BackedUpAt}
}

// StoredQuestionnaireFileName is a questionnaire file's name in the document store: "q<id>-<sha256[:16]>.<ext>".
func StoredQuestionnaireFileName(f QFile) string {
	return "q" + strconv.FormatInt(f.ID, 10) + "-" + f.SHA256[:16] + "." + f.Ext()
}

// QuestionnaireFileBackupName is the name of a questionnaire file's encrypted copy:
// "homelander-qfile-<id>-<sha256[:16]>.<ext>.age".
func QuestionnaireFileBackupName(d Document) string {
	return "homelander-qfile-" + strconv.FormatInt(d.ID, 10) + "-" + d.SHA256[:16] + "." + d.Ext() + ".age"
}

// QFileRepo stores the files of questionnaire responses.
type QFileRepo interface {
	FileBackupQueue
	CreateFile(ctx context.Context, f *QFile) error
	SetFileStoredName(ctx context.Context, id int64, name string) error
	// FileByName returns a live file by its stored name.
	FileByName(ctx context.Context, name string) (QFile, error)
	// UnitFiles returns a unit's live files in a questionnaire, oldest first.
	UnitFiles(ctx context.Context, qid int64, unit PollUnit) ([]QFile, error)
	// QuestionnaireFiles returns a questionnaire's live files, oldest first.
	QuestionnaireFiles(ctx context.Context, qid int64) ([]QFile, error)
	MarkFileDeleted(ctx context.Context, id int64, at time.Time) error
	// AllFiles returns every live file, as documents.
	AllFiles(ctx context.Context) ([]Document, error)
}

// Upload stores a photo or PDF for a files question of one of the user's units, before the answer refers to it.
func (s *QuestionnaireService) Upload(ctx context.Context, qid, userID int64, unit PollUnit, question string, in UploadFile) (QFile, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return QFile{}, err
	}
	if s.Store == nil {
		return QFile{}, errors.New("questionnaires: no file store")
	}
	v := validation{}
	contentType, name := checkDocumentFile(v, "file", in.Data, in.Name)
	if err := v.err(); err != nil {
		return QFile{}, err
	}
	var f QFile
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		q, err := s.R.Questionnaires.Get(ctx, qid)
		if err != nil {
			return err
		}
		if q.State != QOpen || (q.EndsAt != nil && !s.Now().Before(*q.EndsAt)) {
			return ErrQuestionnaireClosed
		}
		if x, ok := q.Question(question); !ok || x.Type != QFiles {
			return &ValidationError{Fields: map[string]string{"question": "invalid"}}
		}
		units, err := s.Units(ctx, q, userID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(units, func(e EligibleUnit) bool { return e.Unit == unit }) {
			return ErrForbidden
		}
		if prev, err := s.R.Questionnaires.Response(ctx, qid, unit); err == nil && prev.State == QRSubmitted && !q.AllowEdit {
			return ErrConflict
		}
		have, err := s.R.QuestionnaireFiles.UnitFiles(ctx, qid, unit)
		if err != nil {
			return err
		}
		if len(have) >= maxQUnitFiles {
			return &ValidationError{Fields: map[string]string{"file": "too_many"}}
		}
		sum := sha256.Sum256(in.Data)
		f = QFile{QuestionnaireID: qid, Unit: unit, FileName: name, ContentType: contentType, Size: int64(len(in.Data)),
			SHA256: hex.EncodeToString(sum[:]), UploadedBy: &userID, UploadedAt: s.Now()}
		if err := s.R.QuestionnaireFiles.CreateFile(ctx, &f); err != nil {
			return err
		}
		f.StoredName = StoredQuestionnaireFileName(f)
		if err := s.R.QuestionnaireFiles.SetFileStoredName(ctx, f.ID, f.StoredName); err != nil {
			return err
		}
		return s.Store.Put(f.StoredName, in.Data)
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Store.Remove(f.StoredName)
		}
		return QFile{}, err
	}
	if s.FileAdded != nil {
		s.FileAdded()
	}
	return f, nil
}

// OpenFile opens a response's file for a holder of questionnaires.manage, or for a user who answers for the file's
// unit. A manager opening a file of a unit they don't answer for is written to the audit log as a.
func (s *QuestionnaireService) OpenFile(ctx context.Context, qid int64, name string, user User, a Actor) (QFile, io.ReadCloser, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return QFile{}, nil, err
	}
	if s.Store == nil || !strings.HasPrefix(name, "q") {
		return QFile{}, nil, ErrNotFound
	}
	f, err := s.R.QuestionnaireFiles.FileByName(ctx, name)
	if err != nil {
		return QFile{}, nil, err
	}
	if f.QuestionnaireID != qid {
		return QFile{}, nil, ErrNotFound
	}
	q, err := s.R.Questionnaires.Get(ctx, qid)
	if err != nil {
		return QFile{}, nil, err
	}
	units, err := s.Units(ctx, q, user.ID)
	if err != nil {
		return QFile{}, nil, err
	}
	own := slices.ContainsFunc(units, func(e EligibleUnit) bool { return e.Unit == f.Unit })
	if !own && !user.Can(PermQuestionnairesManage) {
		return QFile{}, nil, ErrNotFound
	}
	rc, err := s.Store.Open(f.StoredName)
	if err != nil || own {
		return f, rc, err
	}
	if err := s.audit(ctx, a, ActQuestionnaireFileViewed, qid, map[string]any{"file": f.ID, "fileName": f.FileName,
		"unit": f.Unit.Key()}); err != nil {
		_ = rc.Close()
		return QFile{}, nil, err
	}
	return f, rc, nil
}

// unitFiles returns a unit's live files, for checking answers.
func (s *QuestionnaireService) unitFiles(ctx context.Context, qid int64, unit PollUnit) ([]QFile, error) {
	if s.R.QuestionnaireFiles == nil {
		return nil, nil
	}
	return s.R.QuestionnaireFiles.UnitFiles(ctx, qid, unit)
}

// dropUnused deletes the unit's files no answer refers to and returns their stored names, to remove from the store
// once the transaction is done.
func (s *QuestionnaireService) dropUnused(ctx context.Context, files []QFile, answers map[string]QAnswer) ([]string, error) {
	used := map[string]bool{}
	for _, a := range answers {
		for _, n := range a.Files {
			used[n] = true
		}
	}
	var gone []string
	for _, f := range files {
		if used[f.StoredName] {
			continue
		}
		if err := s.R.QuestionnaireFiles.MarkFileDeleted(ctx, f.ID, s.Now()); err != nil {
			return nil, err
		}
		if f.BackedUpAt != nil && s.RemoveBackup != nil {
			// A copy that can't be removed now stays encrypted; the file itself is gone.
			_ = s.RemoveBackup(ctx, f.Document())
		}
		gone = append(gone, f.StoredName)
	}
	return gone, nil
}

// QUnitView is a unit a user answers for, with what describes its premise and its response so far.
type QUnitView struct {
	Unit      PollUnit
	PremiseID int64
	// The premise: house ("" for a community premise), number, type, entrance and floor (nil: not known).
	HouseName      string
	Number         string
	Type           PremiseType
	EntranceNumber int
	EntranceName   string
	Floor          *int
	Response       *QResponse
	// ByName is who saved the response last; ByMe says it was the viewer.
	ByName string
	ByMe   bool
	// Files are the unit's live files, by stored name.
	Files []QFile
}

// MyUnits returns the units a user answers for in q, with their premises and responses.
func (s *QuestionnaireService) MyUnits(ctx context.Context, q Questionnaire, userID int64) ([]QUnitView, error) {
	units, err := s.Units(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	out := make([]QUnitView, 0, len(units))
	for _, e := range units {
		v := QUnitView{Unit: e.Unit, PremiseID: e.PremiseID}
		if e.PremiseID != 0 {
			p, err := s.R.Premises.Get(ctx, e.PremiseID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			v.Number, v.Type, v.EntranceNumber, v.EntranceName, v.Floor = p.Number, p.Type, p.EntranceNumber, p.EntranceName, p.Floor
			if p.HouseID != 0 {
				h, err := s.R.Houses.Get(ctx, p.HouseID)
				if err != nil && !errors.Is(err, ErrNotFound) {
					return nil, err
				}
				v.HouseName = h.Name
			}
		}
		r, err := s.R.Questionnaires.Response(ctx, q.ID, e.Unit)
		switch {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return nil, err
		default:
			v.Response = &r
			if r.By != nil {
				v.ByMe = *r.By == userID
				if by, err := s.R.Users.Get(ctx, *r.By); err == nil {
					v.ByName = strings.TrimSpace(by.FirstName + " " + by.LastName)
				}
			}
		}
		if v.Files, err = s.unitFiles(ctx, q.ID, e.Unit); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// MyQuestionnaire is a questionnaire a user answers, with their units.
type MyQuestionnaire struct {
	Questionnaire Questionnaire
	Units         []QUnitView
}

// Mine returns the questionnaires a user answers: open ones (tab "open") or finished ones they answered
// ("finished"), newest first.
func (s *QuestionnaireService) Mine(ctx context.Context, userID int64, tab string) ([]MyQuestionnaire, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return nil, err
	}
	states := []QState{QOpen}
	if tab == "finished" {
		states = []QState{QClosed}
	} else if tab != "open" {
		return nil, &ValidationError{Fields: map[string]string{"tab": "invalid"}}
	}
	list, _, err := s.R.Questionnaires.List(ctx, states, 200, 0)
	if err != nil {
		return nil, err
	}
	out := []MyQuestionnaire{}
	for _, q := range list {
		units, err := s.MyUnits(ctx, q, userID)
		if err != nil {
			return nil, err
		}
		if len(units) == 0 {
			continue
		}
		if tab == "finished" && !slices.ContainsFunc(units, func(u QUnitView) bool { return u.Response != nil && u.Response.State == QRSubmitted }) {
			continue
		}
		out = append(out, MyQuestionnaire{Questionnaire: q, Units: units})
	}
	return out, nil
}
