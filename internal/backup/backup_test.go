package backup_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

var ctx = context.Background()

var at = time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC)

func silent() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// fill creates a table with n rows.
func fill(t *testing.T, db *sql.DB, n int) {
	t.Helper()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if _, err := db.ExecContext(ctx, `INSERT INTO t (v) VALUES ('row')`); err != nil {
			t.Fatal(err)
		}
	}
}

func count(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM t`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWritePlainWhileWriting(t *testing.T) {
	db := sqlitetest.New(t)
	fill(t, db.DB, 100)
	dir := t.TempDir()

	// Keep writing while the snapshot is taken: the copy must still be consistent.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = db.ExecContext(ctx, `INSERT INTO t (v) VALUES ('more')`)
			}
		}
	}()
	f, err := backup.Write(ctx, db.DB, dir, at, "")
	close(stop)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if f.Encrypted || f.Name != "homelander-20261128T030000Z.db" {
		t.Fatalf("file = %+v", f)
	}
	if err := backup.Check(ctx, f.Path); err != nil {
		t.Fatal(err)
	}
	if n := count(t, f.Path); n < 100 {
		t.Errorf("snapshot has %d rows, want at least the 100 committed before it", n)
	}
	if fi, _ := os.Stat(f.Path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("folder has %d files, want only the backup", len(entries))
	}
}

func TestWriteEncryptedRoundTrip(t *testing.T) {
	db := sqlitetest.New(t)
	fill(t, db.DB, 3)
	dir := t.TempDir()
	pub, priv, err := backup.Keygen()
	if err != nil {
		t.Fatal(err)
	}
	f, err := backup.Write(ctx, db.DB, dir, at, pub)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Encrypted || !strings.HasSuffix(f.Name, ".db.age") {
		t.Fatalf("file = %+v", f)
	}
	raw, _ := os.ReadFile(f.Path)
	if strings.Contains(string(raw), "SQLite format") {
		t.Fatal("encrypted backup contains the plain SQLite header")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("folder has %d files, want only the encrypted backup (no plain leftover)", len(entries))
	}
	out := filepath.Join(t.TempDir(), "plain.db")
	if err := backup.Decrypt(f.Path, out, priv); err != nil {
		t.Fatal(err)
	}
	if n := count(t, out); n != 3 {
		t.Errorf("decrypted rows = %d", n)
	}
	_, other, _ := backup.Keygen()
	if err := backup.Decrypt(f.Path, filepath.Join(t.TempDir(), "x.db"), other); err == nil {
		t.Error("decrypted with the wrong key")
	}
}

func TestWriteRejectsBadKey(t *testing.T) {
	db := sqlitetest.New(t)
	dir := t.TempDir()
	if _, err := backup.Write(ctx, db.DB, dir, at, "age1notakey"); err == nil {
		t.Fatal("bad key accepted")
	}
	if files, _ := backup.List(dir); len(files) != 0 {
		t.Errorf("left %v", files)
	}
}

func TestListIgnoresOtherFiles(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"homelander-20261127T030000Z.db", "homelander-20261128T030000Z.db.age",
		"homelander-20261128T090000Z.db.tmp", "homelander-garbage.db", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := backup.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != "homelander-20261128T030000Z.db.age" || !files[0].Encrypted || files[1].Encrypted {
		t.Fatalf("files = %+v", files)
	}
	if files, err := backup.List(filepath.Join(dir, "missing")); err != nil || files != nil {
		t.Errorf("missing folder: %v %v", files, err)
	}
}

func TestRetain(t *testing.T) {
	// Every 12 hours for 120 days, newest first.
	var files []backup.File
	for i := 0; i < 240; i++ {
		files = append(files, backup.File{Name: "f", Time: at.Add(-time.Duration(i) * 12 * time.Hour)})
	}
	removed := backup.Retain(files, 7, 4, 6)
	kept := map[time.Time]bool{}
	for _, f := range files {
		kept[f.Time] = true
	}
	for _, f := range removed {
		delete(kept, f.Time)
	}
	if !kept[files[0].Time] {
		t.Error("newest removed")
	}
	// 7 daily (the newest of each of 7 days) + weekly and monthly ones beyond
	// them; overlaps are counted once, so at most 7+4+6.
	if len(kept) < 7 || len(kept) > 17 {
		t.Errorf("kept %d backups", len(kept))
	}
	for tm := range kept {
		if at.Sub(tm) > 6*31*24*time.Hour {
			t.Errorf("kept %v, older than six months", tm)
		}
	}
	// The newest of each day: Nov 27 has 15:00 and 03:00, only 15:00 stays.
	if !kept[at.Add(-12*time.Hour)] || kept[at.Add(-24*time.Hour)] {
		t.Error("want the newer of two backups on the same day kept, the older removed")
	}
	if got := backup.Retain(files[:1], 1, 0, 0); len(got) != 0 {
		t.Errorf("single backup removed: %v", got)
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 10; i++ {
		n := "homelander-" + at.AddDate(0, 0, -i).Format("20060102T150405Z") + ".db"
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	n, err := backup.Prune(dir, 3, 0, 0)
	if err != nil || n != 7 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	files, _ := backup.List(dir)
	if len(files) != 3 || !files[0].Time.Equal(at) {
		t.Errorf("left %+v", files)
	}
}

func TestEngineRunOnce(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	dir := t.TempDir()
	clock := at
	e := &backup.Engine{DB: db.DB, R: r, Dir: dir, Now: func() time.Time { return clock }, Log: silent()}
	if err := r.Backups.SaveSettings(ctx, domain.BackupSettings{Enabled: true, EveryHours: 24, AtHour: 3, KeepDaily: 2}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		clock = at.AddDate(0, 0, i)
		run, err := e.RunOnce(ctx, domain.BackupByAdmin)
		if err != nil || run.Status != domain.BackupOK || run.Size == 0 || run.File == "" {
			t.Fatalf("run %d: %+v %v", i, run, err)
		}
	}
	files, _ := backup.List(dir)
	if len(files) != 2 {
		t.Errorf("kept %d backups, want 2 (KeepDaily)", len(files))
	}
	runs, _ := r.Backups.Runs(ctx, 10)
	if len(runs) != 3 || runs[0].Status != domain.BackupOK || len(runs[0].Destinations) != 1 || !runs[0].Destinations[0].OK {
		t.Fatalf("runs = %+v", runs)
	}
	entries, _, _ := r.Audit.List(ctx, domain.AuditFilter{Limit: 10})
	if len(entries) != 3 || entries[0].Action != domain.ActBackupFinished || entries[0].ActorUserID != nil {
		t.Errorf("audit = %+v", entries)
	}
}

func TestEngineRecordsFailure(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	// A file where the folder should be: the backup cannot be written.
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := &backup.Engine{DB: db.DB, R: r, Dir: blocker, Now: func() time.Time { return at }, Log: silent()}
	if _, err := e.RunOnce(ctx, domain.BackupBySchedule); err == nil {
		t.Fatal("no error")
	}
	runs, _ := r.Backups.Runs(ctx, 1)
	if len(runs) != 1 || runs[0].Status != domain.BackupFailed || runs[0].Error == "" || runs[0].FinishedAt == nil {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestEngineCatchesUpOnStart(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	dir := t.TempDir()
	// A run left "running" by a crash.
	if _, err := r.Backups.StartRun(ctx, domain.BackupRun{StartedAt: at.Add(-48 * time.Hour), Trigger: domain.BackupBySchedule}); err != nil {
		t.Fatal(err)
	}
	e := &backup.Engine{DB: db.DB, R: r, Dir: dir, Now: func() time.Time { return at.Add(time.Hour) }, Log: silent(), Scheduled: true}
	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { e.Run(c); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if files, _ := backup.List(dir); len(files) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no backup taken on start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	runs, _ := r.Backups.Runs(ctx, 10)
	if len(runs) != 2 || runs[1].Status != domain.BackupFailed || !strings.Contains(runs[1].Error, "interrupted") {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestEngineTrigger(t *testing.T) {
	e := &backup.Engine{}
	if !e.Trigger() || e.Trigger() {
		t.Error("want the first trigger queued and the second refused")
	}
}
