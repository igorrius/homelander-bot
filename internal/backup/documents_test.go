package backup_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

type docEnv struct {
	t     *testing.T
	r     domain.Repos
	store *docstore.Dir
	b     *backup.DocumentBackup
	clock time.Time
	pub   string
	priv  string
	prem  int64
}

func newDocEnv(t *testing.T, publicKey bool) *docEnv {
	t.Helper()
	db := sqlitetest.New(t)
	e := &docEnv{t: t, r: sqlite.NewRepos(db), store: docstore.New(t.TempDir()), clock: at}
	e.pub, e.priv, _ = backup.Keygen()
	s := domain.DefaultBackupSettings()
	if publicKey {
		s.PublicKey = e.pub
	}
	if err := e.r.Backups.SaveSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	p := domain.Premise{Number: "1", Type: domain.PremiseApartment, SortKey: "1", Origin: domain.OriginManual}
	if err := e.r.Premises.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	e.prem = p.ID
	e.b = &backup.DocumentBackup{R: e.r, Store: e.store, Now: func() time.Time { return e.clock }, Log: silent()}
	return e
}

func (e *docEnv) settings(mod func(*domain.BackupSettings)) {
	e.t.Helper()
	s, _ := e.r.Backups.Settings(ctx)
	mod(&s)
	if err := e.r.Backups.SaveSettings(ctx, s); err != nil {
		e.t.Fatal(err)
	}
}

// storeFile puts a PDF in the file store, as an upload does.
func (e *docEnv) storeFile(owner, body string) domain.StoredFile {
	e.t.Helper()
	sum := sha256.Sum256([]byte(body))
	f := domain.StoredFile{Owner: owner, FileName: "a.pdf", ContentType: "application/pdf", Size: int64(len(body)),
		SHA256: hex.EncodeToString(sum[:]), UploadedAt: at, AttachedAt: &at}
	if err := e.r.Files.CreateFile(ctx, &f); err != nil {
		e.t.Fatal(err)
	}
	f.StoredName = domain.StoredFileName(f)
	if err := e.r.Files.SetFileStoredName(ctx, f.ID, f.StoredName); err != nil {
		e.t.Fatal(err)
	}
	if err := e.store.Put(f.StoredName, []byte(body)); err != nil {
		e.t.Fatal(err)
	}
	return f
}

// doc stores a document's file and row, as an upload does.
func (e *docEnv) doc(body string) domain.Document {
	e.t.Helper()
	f := e.storeFile(domain.FileOwnerProperty, body)
	d := domain.Document{PremiseID: e.prem, Kind: domain.DocExtract, FileID: f.ID}
	if err := e.r.Property.CreateDocument(ctx, &d); err != nil {
		e.t.Fatal(err)
	}
	return e.get(d.ID)
}

// copyName is the name of a document's backup copy.
func copyName(d domain.Document) string {
	return domain.FileBackupName(domain.Document{ID: d.FileID, SHA256: d.SHA256, ContentType: d.ContentType})
}

func (e *docEnv) get(id int64) domain.Document {
	d, err := e.r.Property.Document(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

func decrypt(t *testing.T, priv string, data []byte) string {
	t.Helper()
	id, err := age.ParseX25519Identity(priv)
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(data), id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	return string(b)
}

func TestDocumentBackupToS3(t *testing.T) {
	e := newDocEnv(t, true)
	srv, s3 := newS3(t)
	e.b.S3, e.b.Files = s3, &fakeFiles{}
	e.settings(func(s *domain.BackupSettings) { s.TelegramLabelID = 7 })
	d := e.doc("%PDF-1.4 first")
	n, err := e.b.RunOnce(ctx)
	if err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	name := copyName(d)
	if !strings.HasPrefix(name, "homelander-file-") || !strings.HasSuffix(name, ".pdf.age") {
		t.Errorf("name = %s", name)
	}
	obj, ok := srv.Object("community/documents/" + name)
	if !ok || decrypt(t, e.priv, obj) != "%PDF-1.4 first" {
		t.Fatalf("object = %v", ok)
	}
	got := e.get(d.ID)
	if got.BackupDest != "s3" || got.BackupName != name || got.BackedUpAt == nil {
		t.Errorf("row = %+v", got)
	}
	if files, _ := s3.List(ctx); len(files) != 0 {
		t.Errorf("database backup listing sees documents: %+v", files)
	}
	if n, _ := e.b.RunOnce(ctx); n != 0 {
		t.Errorf("backed up twice")
	}
	if err := e.b.Remove(ctx, got); err != nil {
		t.Fatal(err)
	}
	if _, ok := srv.Object("community/documents/" + name); ok {
		t.Error("S3 copy not removed")
	}
}

func TestDocumentBackupToTelegram(t *testing.T) {
	e := newDocEnv(t, true)
	files := &fakeFiles{}
	e.b.Files = files
	e.settings(func(s *domain.BackupSettings) { s.TelegramLabelID = 7 })
	d := e.doc("%PDF-1.4 second")
	if n, err := e.b.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if len(files.sent) != 1 || files.sent[0] != copyName(d) || e.get(d.ID).BackupDest != "telegram" {
		t.Errorf("sent = %v, row = %+v", files.sent, e.get(d.ID))
	}
}

func TestDocumentBackupWaitsWithoutKey(t *testing.T) {
	e := newDocEnv(t, false)
	_, s3 := newS3(t)
	e.b.S3 = s3
	d := e.doc("%PDF-1.4 x")
	if n, err := e.b.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	got := e.get(d.ID)
	if got.BackedUpAt != nil || got.BackupError != backup.DocWaitNoKey || got.BackupAttempts != 0 {
		t.Errorf("row = %+v", got)
	}
	st, _ := e.r.Files.BackupStats(ctx)
	if st.Waiting != 1 || st.LastError != backup.DocWaitNoKey {
		t.Errorf("stats = %+v", st)
	}
}

func TestDocumentBackupNoPlace(t *testing.T) {
	e := newDocEnv(t, true)
	d := e.doc("%PDF-1.4 x")
	if _, err := e.b.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.get(d.ID); got.BackupError != backup.DocWaitNoPlace || got.BackedUpAt != nil {
		t.Errorf("row = %+v", got)
	}
	// A place set up later: the next pass after the wait copies it.
	files := &fakeFiles{}
	e.b.Files = files
	e.settings(func(s *domain.BackupSettings) { s.TelegramLabelID = 7 })
	e.clock = e.clock.Add(2 * time.Hour)
	if n, _ := e.b.RunOnce(ctx); n != 1 {
		t.Errorf("after setup = %d", n)
	}
}

func TestDocumentBackupRetryBackoff(t *testing.T) {
	e := newDocEnv(t, true)
	e.b.Files = &fakeFiles{err: errors.New("telegram down")}
	e.settings(func(s *domain.BackupSettings) { s.TelegramLabelID = 7 })
	d := e.doc("%PDF-1.4 x")
	for i, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		if _, err := e.b.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
		got := e.get(d.ID)
		if got.BackupAttempts != i+1 || !got.NextBackupAt.Equal(e.clock.Add(wait)) || !strings.Contains(got.BackupError, "telegram down") {
			t.Fatalf("attempt %d: %+v", i+1, got)
		}
		e.clock = *got.NextBackupAt
	}
}

func TestDocumentBackupSkipsDeleted(t *testing.T) {
	e := newDocEnv(t, true)
	files := &fakeFiles{}
	e.b.Files = files
	e.settings(func(s *domain.BackupSettings) { s.TelegramLabelID = 7 })
	d := e.doc("%PDF-1.4 x")
	if err := e.r.Property.MarkDocumentDeleted(ctx, d.ID, nil, at, "wrong"); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.b.RunOnce(ctx); n != 0 || len(files.sent) != 0 {
		t.Errorf("deleted document sent")
	}
}

// encryptTo writes body encrypted to pub at path.
func encryptTo(t *testing.T, pub, path, body string) {
	t.Helper()
	r, _ := age.ParseX25519Recipient(pub) //nolint:staticcheck // SA1019: the key format the panel uses
	var buf bytes.Buffer
	w, _ := age.Encrypt(&buf, r)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreDocumentsFromFolder(t *testing.T) {
	e := newDocEnv(t, true)
	ok, bad, absent, there := e.doc("%PDF-1.4 ok"), e.doc("%PDF-1.4 bad"), e.doc("%PDF-1.4 absent"), e.doc("%PDF-1.4 there")
	for _, d := range []domain.Document{ok, bad, absent} {
		if err := e.store.Remove(d.StoredName); err != nil {
			t.Fatal(err)
		}
	}
	export := t.TempDir()
	encryptTo(t, e.pub, filepath.Join(export, "ChatExport_2026-12-01", "files", copyName(ok)), "%PDF-1.4 ok")
	encryptTo(t, e.pub, filepath.Join(export, copyName(bad)), "%PDF-1.4 tampered")
	var out bytes.Buffer
	docs, _ := e.r.Files.AllFiles(ctx)
	rep, err := backup.DocumentRestore{Store: e.store, Folder: export, Identity: e.priv, Out: &out}.Run(ctx, docs)
	if err != nil || rep != (backup.RestoreReport{Restored: 1, Present: 1, Missing: 1, Failed: 1}) {
		t.Fatalf("report = %+v, %v", rep, err)
	}
	if !e.store.Exists(ok.StoredName) || e.store.Exists(bad.StoredName) || !e.store.Exists(there.StoredName) {
		t.Error("wrong files restored")
	}
	if !strings.Contains(out.String(), "missing  "+copyName(absent)) || !strings.Contains(out.String(), "checksum") {
		t.Errorf("output = %s", out.String())
	}
}

func TestRestoreDocumentsFromS3(t *testing.T) {
	e := newDocEnv(t, true)
	_, s3 := newS3(t)
	e.b.S3 = s3
	d := e.doc("%PDF-1.4 from s3")
	if n, _ := e.b.RunOnce(ctx); n != 1 {
		t.Fatal("not backed up")
	}
	if err := e.store.Remove(d.StoredName); err != nil {
		t.Fatal(err)
	}
	docs, _ := e.r.Files.AllFiles(ctx)
	rep, err := backup.DocumentRestore{Store: e.store, S3: s3, Identity: e.priv}.Run(ctx, docs)
	if err != nil || rep.Restored != 1 || rep.Problems() != 0 {
		t.Fatalf("report = %+v, %v", rep, err)
	}
	f, _ := e.store.Open(d.StoredName)
	body, _ := io.ReadAll(f)
	_ = f.Close()
	if string(body) != "%PDF-1.4 from s3" {
		t.Errorf("body = %q", body)
	}
}

// A documents key lost: the files sealed with it are moved aside and the documents come back from the backup, sealed
// with the new key.
func TestRestoreDocumentsAfterLostKey(t *testing.T) {
	e := newDocEnv(t, true)
	_, s3 := newS3(t)
	e.b.S3 = s3
	lost, _ := docstore.ParseKey(docstore.GenerateKey())
	e.store.Crypt = docstore.NewCrypt(lost, nil)
	e.store.Crypt.SetEncrypt(true)
	d := e.doc("%PDF-1.4 sealed")
	if n, _ := e.b.RunOnce(ctx); n != 1 {
		t.Fatal("not backed up")
	}
	fresh, _ := docstore.ParseKey(docstore.GenerateKey())
	e.store.Crypt = docstore.NewCrypt(fresh, nil)
	e.store.Crypt.SetEncrypt(true)
	if e.store.Readable(d.StoredName) {
		t.Fatal("readable with another key")
	}
	docs, _ := e.r.Files.AllFiles(ctx)
	rep, err := backup.DocumentRestore{Store: e.store, S3: s3, Identity: e.priv}.Run(ctx, docs)
	if err != nil || rep.Restored != 1 || rep.Quarantined != 1 || rep.Problems() != 0 {
		t.Fatalf("report = %+v, %v", rep, err)
	}
	f, err := e.store.Open(d.StoredName)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(f)
	_ = f.Close()
	if string(body) != "%PDF-1.4 sealed" {
		t.Errorf("body = %q", body)
	}
	if st, _ := e.store.EncryptionStats(ctx); st.Sealed != 1 || st.UnknownKey != 0 {
		t.Errorf("stats = %+v", st)
	}
	if q, _ := os.ReadDir(filepath.Join(e.store.Path(), docstore.QuarantineDir)); len(q) != 1 {
		t.Errorf("quarantine = %v", q)
	}
}

// projectFile stores a project receipt's file and row, as an upload does.
func (e *docEnv) projectFile(body string) domain.ProjectFile {
	e.t.Helper()
	p := domain.Project{Title: "Cameras", Status: domain.ProjectIdea, Scope: domain.ScopeCommunity, CreatedAt: at, UpdatedAt: at}
	if err := e.r.Projects.Create(ctx, &p); err != nil {
		e.t.Fatal(err)
	}
	st := domain.ProjectStage{ProjectID: p.ID, Hidden: true, Status: domain.ProjectIdea, CreatedAt: at, UpdatedAt: at}
	if err := e.r.Projects.CreateStage(ctx, &st); err != nil {
		e.t.Fatal(err)
	}
	x := domain.Expense{ProjectID: p.ID, StageID: st.ID, What: "Camera", Amount: 100, Day: "2026-12-01", State: domain.ExpenseLive, CreatedAt: at, UpdatedAt: at}
	if err := e.r.Expenses.Create(ctx, &x); err != nil {
		e.t.Fatal(err)
	}
	sf := e.storeFile(domain.FileOwnerProject, body)
	f := domain.ProjectFile{ProjectID: p.ID, ExpenseID: &x.ID, FileID: sf.ID}
	if err := e.r.Expenses.CreateFile(ctx, &f); err != nil {
		e.t.Fatal(err)
	}
	f, err := e.r.Expenses.File(ctx, f.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return f
}

// Every kind of private file is in the one file store: one queue backs them up and one list restores them.
func TestFilesOfEveryKindShareOneBackup(t *testing.T) {
	e := newDocEnv(t, true)
	srv, s3 := newS3(t)
	e.b.S3 = s3
	d := e.doc("%PDF-1.4 a document")
	f := e.projectFile("%PDF-1.4 a receipt")
	if !strings.HasPrefix(f.StoredName, "f") || f.FileID == d.FileID {
		t.Fatalf("names: %s (document file %d, receipt file %d)", f.StoredName, d.FileID, f.FileID)
	}
	if n, err := e.b.RunOnce(ctx); err != nil || n != 2 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	name := domain.FileBackupName(f.Document())
	obj, ok := srv.Object("community/documents/" + name)
	if !strings.HasPrefix(name, "homelander-file-") || !ok || decrypt(t, e.priv, obj) != "%PDF-1.4 a receipt" {
		t.Fatalf("object %s = %v", name, ok)
	}
	st, _ := e.r.Files.BackupStats(ctx)
	if st.Total != 2 || st.BackedUp != 2 {
		t.Errorf("stats = %+v", st)
	}
	if err := e.store.Remove(f.StoredName); err != nil {
		t.Fatal(err)
	}
	files, err := e.r.Files.AllFiles(ctx)
	if err != nil || len(files) != 2 || files[1].BackupName != name {
		t.Fatalf("all files = %+v, %v", files, err)
	}
	rep, err := backup.DocumentRestore{Store: e.store, S3: s3, Identity: e.priv}.Run(ctx, files)
	if err != nil || rep.Restored != 1 || rep.Present != 1 || rep.Problems() != 0 || !e.store.Exists(f.StoredName) {
		t.Fatalf("report = %+v, %v", rep, err)
	}
}
