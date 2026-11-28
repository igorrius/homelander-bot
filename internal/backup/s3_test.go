package backup_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/backup/s3fake"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

// Synthetic values only; the fake checks no signatures.
func newS3(t *testing.T) (*s3fake.Server, *backup.S3) {
	t.Helper()
	srv := s3fake.New(t, "test-bucket")
	s3, err := backup.NewS3(backup.S3Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "test-bucket",
		Prefix: "community/", PathStyle: "path", AccessKeyID: "test-key-id", SecretAccessKey: "test-secret"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return srv, s3
}

func TestS3PutListGetDelete(t *testing.T) {
	srv, s3 := newS3(t)
	dir := t.TempDir()
	// Bigger than one chunk of a streaming upload.
	body := bytes.Repeat([]byte("homelander backup "), 40000)
	f := backup.File{Name: "homelander-20261128T030000Z.db.age", Path: filepath.Join(dir, "b"), Time: at, Encrypted: true}
	if err := os.WriteFile(f.Path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s3.Put(ctx, f); err != nil {
		t.Fatal(err)
	}
	if got, _ := srv.Object("community/" + f.Name); !bytes.Equal(got, body) {
		t.Fatalf("stored %d bytes, want %d", len(got), len(body))
	}
	srv.SetObject("community/notes.txt", []byte("not a backup"))
	srv.SetObject("community/older/homelander-20261127T030000Z.db.age", []byte("nested"))
	srv.SetObject("other/homelander-20261127T030000Z.db.age", []byte("other prefix"))

	files, err := s3.List(ctx)
	if err != nil || len(files) != 1 || files[0].Name != f.Name || !files[0].Encrypted || !files[0].Time.Equal(at) {
		t.Fatalf("list = %+v, %v", files, err)
	}
	dst := filepath.Join(dir, "down")
	if err := s3.Get(ctx, f.Name, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, body) {
		t.Error("downloaded content differs")
	}
	if err := s3.Delete(ctx, f.Name); err != nil {
		t.Fatal(err)
	}
	if _, ok := srv.Object("community/" + f.Name); ok {
		t.Error("not deleted")
	}
}

func TestS3Test(t *testing.T) {
	srv, s3 := newS3(t)
	if err := s3.Test(ctx, at); err != nil {
		t.Fatal(err)
	}
	if keys := srv.Keys(); len(keys) != 0 {
		t.Errorf("test object left behind: %v", keys)
	}
	srv.Deny(true)
	err := s3.Test(ctx, at)
	if err == nil || !strings.Contains(err.Error(), "AccessDenied") || strings.Contains(err.Error(), "test-secret") {
		t.Errorf("err = %v", err)
	}
}

func s3Engine(t *testing.T, publicKey string) (*s3fake.Server, *backup.Engine, domain.Repos, *time.Time) {
	t.Helper()
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	srv, s3 := newS3(t)
	clock := at
	e := &backup.Engine{DB: db.DB, R: r, Dir: t.TempDir(), Now: func() time.Time { return clock }, Log: silent(), S3: s3}
	s := domain.DefaultBackupSettings()
	s.KeepDaily, s.KeepWeekly, s.KeepMonthly, s.PublicKey = 2, 0, 0, publicKey
	if err := r.Backups.SaveSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	return srv, e, r, &clock
}

func TestEngineCopiesToS3AndPrunes(t *testing.T) {
	pub, _, _ := backup.Keygen()
	srv, e, r, clock := s3Engine(t, pub)
	for i := 0; i < 3; i++ {
		*clock = at.AddDate(0, 0, i)
		run, err := e.RunOnce(ctx, domain.BackupBySchedule)
		if err != nil || run.Status != domain.BackupOK {
			t.Fatalf("run %d: %+v %v", i, run, err)
		}
		if len(run.Destinations) != 2 || run.Destinations[1].Name != "s3" || !run.Destinations[1].OK {
			t.Fatalf("destinations = %+v", run.Destinations)
		}
	}
	want := []string{"community/homelander-20261129T030000Z.db.age", "community/homelander-20261130T030000Z.db.age"}
	if got := srv.Keys(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("S3 keeps %v, want %v", got, want)
	}

	// Turned off in the panel: nothing more goes to S3.
	s, _ := r.Backups.Settings(ctx)
	s.S3Enabled = false
	_ = r.Backups.SaveSettings(ctx, s)
	*clock = at.AddDate(0, 0, 3)
	run, _ := e.RunOnce(ctx, domain.BackupBySchedule)
	if len(run.Destinations) != 1 || len(srv.Keys()) != 2 {
		t.Errorf("sent while off: %+v, %v", run.Destinations, srv.Keys())
	}
}

func TestEngineS3NeedsEncryption(t *testing.T) {
	srv, e, _, _ := s3Engine(t, "")
	run, err := e.RunOnce(ctx, domain.BackupBySchedule)
	if err != nil || run.Status != domain.BackupPartial || !strings.Contains(run.Error, "not encrypted") {
		t.Fatalf("run = %+v, %v", run, err)
	}
	if len(srv.Keys()) != 0 {
		t.Errorf("an unencrypted copy left the server: %v", srv.Keys())
	}
	if files, _ := backup.List(e.Dir); len(files) != 1 {
		t.Errorf("local copy missing: %+v", files)
	}
}

func TestEngineS3FailureIsPartial(t *testing.T) {
	pub, _, _ := backup.Keygen()
	srv, e, r, _ := s3Engine(t, pub)
	srv.Deny(true)
	run, err := e.RunOnce(ctx, domain.BackupBySchedule)
	if err != nil || run.Status != domain.BackupPartial || !strings.HasPrefix(run.Error, "s3: ") {
		t.Fatalf("run = %+v, %v", run, err)
	}
	runs, _ := r.Backups.Runs(ctx, 1)
	if runs[0].Status != domain.BackupPartial || len(runs[0].Destinations) != 2 || runs[0].Destinations[1].OK {
		t.Errorf("recorded %+v", runs[0])
	}
	// The local copy was written, so it still counts as a backup.
	if last, _ := r.Backups.LastOK(ctx); last == nil || last.Status != domain.BackupPartial {
		t.Errorf("last written = %+v", last)
	}
}
