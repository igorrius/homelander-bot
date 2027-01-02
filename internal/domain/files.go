package domain

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The core's one file store (#499): photos and PDFs of every feature, each named by its owner: "module:<code>" for a
// module's files, the feature for the core's own ("property", "project", "questionnaire", "request", "sign"; those
// kinds' tables only tie a file to its record). A file is uploaded first and attached when what takes it is saved; an
// upload nothing attached within a day is deleted. An attached file lives until its owner deletes it. The bytes are in
// the document store (DOCUMENTS_DIR, encrypted when DOCUMENTS_KEY is on) and backed up once, encrypted, like the
// other documents. People open a file through a link the core signs for them (FileURL); each view is journaled.

// Audit actions of the file store.
const (
	ActFileViewed  = "file.viewed"
	ActFileDeleted = "file.deleted"
)

// Owners of the core's own files.
const (
	FileOwnerProperty      = "property"
	FileOwnerProject       = "project"
	FileOwnerQuestionnaire = "questionnaire"
	FileOwnerRequest       = "request"
	FileOwnerSign          = "sign"
	FileOwnerDocuments     = "documents"
)

const (
	// fileOrphanAge is how long an upload waits to be attached before it is deleted.
	fileOrphanAge = 24 * time.Hour
	// FileURLTTL is how long a signed file link opens the file (at least; at most twice as long).
	FileURLTTL = time.Hour
	// filePendingPerPerson caps the uploads one person has waiting to be attached, per owner.
	filePendingPerPerson = 30
)

// File kinds a field may accept.
const (
	FileKindImage = "image"
	FileKindPDF   = "pdf"
	// Only the Documents module takes Word and Excel files; they are downloaded, never shown.
	FileKindWord  = "word"
	FileKindExcel = "excel"
)

// MaxStoredFile is the largest file the store holds: 25 MB, of the Documents module; every other feature takes files
// up to MaxDocumentSize.
const MaxStoredFile = 25 << 20

// FileKinds are the kinds of files a form's field may accept.
var FileKinds = []string{FileKindImage, FileKindPDF}

// StoredFile is a photo or PDF in the file store.
type StoredFile struct {
	ID int64
	// Owner is what the file belongs to, e.g. "module:board".
	Owner       string
	FileName    string
	ContentType string
	Size        int64
	SHA256      string
	StoredName  string
	UploadedBy  *int64
	UploadedAt  time.Time
	// AttachedAt is when what took the file was saved; nil: an upload nothing took yet.
	AttachedAt *time.Time
	DeletedAt  *time.Time
	BackupName string
	BackupDest string
	BackedUpAt *time.Time
}

// Ext is the file extension of the file's type.
func (f StoredFile) Ext() string { return Document{ContentType: f.ContentType}.Ext() }

// Kind is image, pdf, word or excel.
func (f StoredFile) Kind() string {
	switch f.ContentType {
	case "application/pdf":
		return FileKindPDF
	case typeDocx:
		return FileKindWord
	case typeXlsx:
		return FileKindExcel
	}
	return FileKindImage
}

// Document is the file as the document backup and restore see it.
func (f StoredFile) Document() Document {
	return Document{ID: f.ID, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size, SHA256: f.SHA256,
		StoredName: f.StoredName, BackupName: f.BackupName, BackupDest: f.BackupDest, BackedUpAt: f.BackedUpAt}
}

// StoredFileName is a file's name in the document store: "f<id>-<sha256[:16]>.<ext>".
func StoredFileName(f StoredFile) string {
	return "f" + strconv.FormatInt(f.ID, 10) + "-" + f.SHA256[:16] + "." + f.Ext()
}

// FileBackupName is the name of a file's encrypted copy: "homelander-file-<id>-<sha256[:16]>.<ext>.age".
func FileBackupName(d Document) string {
	return "homelander-file-" + strconv.FormatInt(d.ID, 10) + "-" + d.SHA256[:16] + "." + d.Ext() + ".age"
}

// ModuleFileOwner is the owner of a module's files.
func ModuleFileOwner(code string) string { return "module:" + code }

// FileUsage is how much an owner keeps.
type FileUsage struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// FileRepo stores the file store's records.
type FileRepo interface {
	FileBackupQueue
	CreateFile(ctx context.Context, f *StoredFile) error
	SetFileStoredName(ctx context.Context, id int64, name string) error
	// File returns a file by id, deleted or not.
	File(ctx context.Context, id int64) (StoredFile, error)
	// AttachFiles marks uploads taken; files already attached stay as they are.
	AttachFiles(ctx context.Context, ids []int64, at time.Time) error
	// OrphanFiles returns the live uploads nothing took, uploaded before t.
	OrphanFiles(ctx context.Context, before time.Time) ([]StoredFile, error)
	MarkFileDeleted(ctx context.Context, id int64, at time.Time) error
	// OwnerFiles returns a page of an owner's live attached files, newest first, and how many there are.
	OwnerFiles(ctx context.Context, owner string, limit, offset int) ([]StoredFile, int, error)
	// OwnerUsage counts an owner's live files (attached or waiting) and their bytes.
	OwnerUsage(ctx context.Context, owner string) (FileUsage, error)
	// PendingUploads counts the live uploads of one person for an owner that nothing took yet.
	PendingUploads(ctx context.Context, owner string, userID int64) (int, error)
	// AllFiles returns every live attached file, as documents.
	AllFiles(ctx context.Context) ([]Document, error)
}

// FileService keeps the file store: uploads, attaching, signed links, views, deletes and the cleaning of uploads
// nothing took.
type FileService struct {
	R     Repos
	Now   Clock
	Store DocumentStore
	// Secret signs the file links.
	Secret []byte
	// FileAdded wakes the document backup after an upload; may be nil.
	FileAdded func()
	// RemoveBackup removes a deleted file's backup copy where that can be done (S3); may be nil.
	RemoveBackup func(ctx context.Context, d Document) error
	Log          *slog.Logger
	small        smallPhotos
}

// fileAccepts is whether a file of contentType is one of the kinds (none: any).
func fileAccepts(kinds []string, contentType string) bool {
	if len(kinds) == 0 {
		return true
	}
	return slices.Contains(kinds, StoredFile{ContentType: contentType}.Kind())
}

// Upload stores a photo or PDF of owner for a person, before anything attaches it. accept narrows the kinds (none:
// photos and PDFs). quota, when not zero, caps the owner's files and bytes.
func (s *FileService) Upload(ctx context.Context, owner string, userID int64, in UploadFile, accept []string, quota FileUsage) (StoredFile, error) {
	if s == nil || s.Store == nil {
		return StoredFile{}, errors.New("files: no file store")
	}
	v := validation{}
	contentType, name := checkDocumentFile(v, "file", in.Data, in.Name)
	if contentType != "" && !fileAccepts(accept, contentType) {
		v.add("file", "type")
	}
	if err := v.err(); err != nil {
		return StoredFile{}, err
	}
	return s.keep(ctx, owner, userID, name, contentType, in.Data, quota)
}

// keep stores a checked upload that nothing took yet.
func (s *FileService) keep(ctx context.Context, owner string, userID int64, name, contentType string, data []byte, quota FileUsage) (StoredFile, error) {
	n, err := s.R.Files.PendingUploads(ctx, owner, userID)
	if err != nil {
		return StoredFile{}, err
	}
	if n >= filePendingPerPerson {
		return StoredFile{}, &ValidationError{Fields: map[string]string{"file": "too_many"}}
	}
	if quota.Files > 0 || quota.Bytes > 0 {
		use, err := s.R.Files.OwnerUsage(ctx, owner)
		if err != nil {
			return StoredFile{}, err
		}
		if (quota.Files > 0 && use.Files >= quota.Files) || (quota.Bytes > 0 && use.Bytes+int64(len(data)) > quota.Bytes) {
			return StoredFile{}, &ValidationError{Fields: map[string]string{"file": "quota"}}
		}
	}
	f := newFile(owner, userID, name, contentType, data, s.Now(), false)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		return putFile(ctx, s.R.Files, s.Store, &f, data)
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Store.Remove(f.StoredName)
		}
		return StoredFile{}, err
	}
	return f, nil
}

// newFile describes a checked upload of owner by a person (0: nobody known), attached now or not.
func newFile(owner string, userID int64, name, contentType string, data []byte, at time.Time, attached bool) StoredFile {
	sum := sha256.Sum256(data)
	f := StoredFile{Owner: owner, FileName: name, ContentType: contentType, Size: int64(len(data)),
		SHA256: hex.EncodeToString(sum[:]), UploadedAt: at}
	if userID > 0 {
		f.UploadedBy = &userID
	}
	if attached {
		f.AttachedAt = &at
	}
	return f
}

// putFile records f in the file store, names it f<id>-… and writes its bytes: the one way a file gets into the store.
// Call it in a transaction; when it fails after naming the file, the caller removes f.StoredName.
func putFile(ctx context.Context, r FileRepo, store DocumentStore, f *StoredFile, data []byte) error {
	if err := r.CreateFile(ctx, f); err != nil {
		return err
	}
	f.StoredName = StoredFileName(*f)
	if err := r.SetFileStoredName(ctx, f.ID, f.StoredName); err != nil {
		return err
	}
	return store.Put(f.StoredName, data)
}

// Live returns a live file of owner; ErrNotFound for any other.
func (s *FileService) Live(ctx context.Context, owner string, id int64) (StoredFile, error) {
	if s == nil || id <= 0 {
		return StoredFile{}, ErrNotFound
	}
	f, err := s.R.Files.File(ctx, id)
	if err != nil {
		return StoredFile{}, err
	}
	if f.Owner != owner || f.DeletedAt != nil || f.StoredName == "" {
		return StoredFile{}, ErrNotFound
	}
	return f, nil
}

// Attach marks uploads taken (once what names them is saved) and wakes the backup.
func (s *FileService) Attach(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.R.Files.AttachFiles(ctx, ids, s.Now()); err != nil {
		return err
	}
	if s.FileAdded != nil {
		s.FileAdded()
	}
	return nil
}

// Attached wakes the backup after uploads were attached in a transaction of their own (a module's form).
func (s *FileService) Attached() {
	if s != nil && s.FileAdded != nil {
		s.FileAdded()
	}
}

// Delete deletes a live file of owner: its record stays, marked deleted, and its bytes and backup copy go. actor is
// who asked, for the audit log.
func (s *FileService) Delete(ctx context.Context, owner string, id int64, actor AuditEntry) error {
	f, err := s.Live(ctx, owner, id)
	if err != nil {
		return err
	}
	if err := s.R.Files.MarkFileDeleted(ctx, f.ID, s.Now()); err != nil {
		return err
	}
	actor.At, actor.Action, actor.Target = s.Now(), ActFileDeleted, "file:"+strconv.FormatInt(f.ID, 10)
	actor.Details = map[string]any{"owner": f.Owner, "fileName": f.FileName, "size": f.Size}
	if err := s.R.Audit.Add(ctx, actor); err != nil {
		return err
	}
	s.drop(ctx, f)
	return nil
}

func (s *FileService) drop(ctx context.Context, f StoredFile) {
	_ = s.Store.Remove(f.StoredName)
	if f.BackedUpAt != nil && s.RemoveBackup != nil {
		_ = s.RemoveBackup(ctx, f.Document())
	}
}

// CleanUploads deletes the uploads nothing took within a day; it returns how many went.
func (s *FileService) CleanUploads(ctx context.Context) (int, error) {
	if s == nil || s.Store == nil {
		return 0, nil
	}
	fs, err := s.R.Files.OrphanFiles(ctx, s.Now().Add(-fileOrphanAge))
	if err != nil {
		return 0, err
	}
	for _, f := range fs {
		if err := s.R.Files.MarkFileDeleted(ctx, f.ID, s.Now()); err != nil {
			return 0, err
		}
		_ = s.Store.Remove(f.StoredName)
	}
	return len(fs), nil
}

// RunFileUploadsCleaner deletes, every hour until ctx ends, the uploads nothing took.
func RunFileUploadsCleaner(ctx context.Context, s *FileService, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := s.CleanUploads(ctx); err != nil {
			log.Warn("files: uploads not cleaned", "err", err)
		} else if n > 0 {
			log.Info("files: unused uploads deleted", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *FileService) sig(id, viewer, exp string) string {
	m := hmac.New(sha256.New, s.Secret)
	_, _ = io.WriteString(m, "file\x00"+id+"\x00"+viewer+"\x00"+exp)
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// FileURL is a link that opens a file for one viewer (0: nobody known, such as a module's message) for about an hour:
// "/api/v1/files/<id>?v=<viewer>&exp=<unix>&sig=<hmac>". The view is journaled to that viewer.
func (s *FileService) FileURL(id, viewer int64) string {
	ids, vs := strconv.FormatInt(id, 10), strconv.FormatInt(viewer, 10)
	exp := strconv.FormatInt(s.Now().Truncate(FileURLTTL).Add(2*FileURLTTL).Unix(), 10)
	return "/api/v1/files/" + ids + "?v=" + vs + "&exp=" + exp + "&sig=" + s.sig(ids, vs, exp)
}

// OpenSigned opens a file through a FileURL: the signature must name the file and the viewer and not have expired.
// The view goes to the audit log as the viewer's, except of the Documents module's files,
// published to be read, and of pets' photos, which lists show at once. small asks for the small copy of a photo kept to be recognised;
// other files have none and open whole.
func (s *FileService) OpenSigned(ctx context.Context, id int64, viewer, exp, sig string, small bool) (StoredFile, io.ReadCloser, error) {
	if s == nil || s.Store == nil || len(s.Secret) == 0 {
		return StoredFile{}, nil, ErrNotFound
	}
	e, err := strconv.ParseInt(exp, 10, 64)
	ids := strconv.FormatInt(id, 10)
	if err != nil || !hmac.Equal([]byte(sig), []byte(s.sig(ids, viewer, exp))) || !s.Now().Before(time.Unix(e, 0)) {
		return StoredFile{}, nil, ErrNotFound
	}
	vid, err := strconv.ParseInt(viewer, 10, 64)
	if err != nil {
		return StoredFile{}, nil, ErrNotFound
	}
	f, err := s.R.Files.File(ctx, id)
	if err != nil || f.DeletedAt != nil || f.StoredName == "" {
		return StoredFile{}, nil, ErrNotFound
	}
	entry := AuditEntry{At: s.Now(), Action: ActFileViewed, Target: "file:" + ids,
		Details: map[string]any{"owner": f.Owner, "fileName": f.FileName}}
	if vid > 0 {
		entry.ActorUserID = &vid
	} else {
		entry.ActorService = strings.TrimPrefix(f.Owner, "module:")
	}
	if f.Owner != FileOwnerDocuments && f.Owner != FileOwnerPets {
		if err := s.R.Audit.Add(ctx, entry); err != nil {
			return StoredFile{}, nil, err
		}
	}
	if small && recognisedPhotos[f.Owner] {
		if data, ok := s.smallPhoto(ctx, f); ok {
			f.Size, f.ContentType = int64(len(data)), "image/jpeg"
			return f, io.NopCloser(bytes.NewReader(data)), nil
		}
	}
	rc, err := s.Store.Open(f.StoredName)
	return f, rc, err
}

// Read loads a live file's bytes (for a message that carries it).
func (s *FileService) Read(ctx context.Context, id int64) (StoredFile, []byte, error) {
	if s == nil || s.Store == nil {
		return StoredFile{}, nil, ErrNotFound
	}
	f, err := s.R.Files.File(ctx, id)
	if err != nil {
		return StoredFile{}, nil, err
	}
	if f.DeletedAt != nil || f.StoredName == "" {
		return StoredFile{}, nil, ErrNotFound
	}
	rc, err := s.Store.Open(f.StoredName)
	if err != nil {
		return StoredFile{}, nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, MaxStoredFile+1))
	return f, data, err
}
