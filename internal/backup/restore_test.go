package backup_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func latest(t *testing.T) int {
	t.Helper()
	v, err := sqlite.LatestVersion(sqlite.Migrations)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// liveDB makes a "current" database with marker rows at path.
func liveDB(t *testing.T, path string, rows int) {
	t.Helper()
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(ctx, db, sqlite.Migrations); err != nil {
		t.Fatal(err)
	}
	fill(t, db, rows)
}

func TestRestorePlain(t *testing.T) {
	src := sqlitetest.New(t)
	fill(t, src.DB, 5)
	f, err := backup.Write(ctx, src.DB, t.TempDir(), at, "")
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "data", "homelander.db")
	liveDB(t, dbPath, 1)

	aside, err := backup.Restore(ctx, backup.RestoreOptions{From: f.Path, DatabasePath: dbPath, MaxVersion: latest(t), Now: at})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, dbPath); n != 5 {
		t.Errorf("restored rows = %d, want 5", n)
	}
	if !strings.Contains(aside, ".before-restore-") || count(t, aside) != 1 {
		t.Errorf("previous database not kept at %q", aside)
	}
	if _, err := os.Stat(dbPath + ".restore.tmp"); !os.IsNotExist(err) {
		t.Error("temporary file left behind")
	}
}

func TestRestoreEncrypted(t *testing.T) {
	src := sqlitetest.New(t)
	fill(t, src.DB, 4)
	pub, priv, _ := backup.Keygen()
	f, err := backup.Write(ctx, src.DB, t.TempDir(), at, pub)
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "homelander.db")
	o := backup.RestoreOptions{From: f.Path, DatabasePath: dbPath, MaxVersion: latest(t), Now: at}
	if _, err := backup.Restore(ctx, o); err == nil || !strings.Contains(err.Error(), "private key") {
		t.Fatalf("without a key: %v", err)
	}
	o.Identity = "# a key file\n" + priv + "\n"
	aside, err := backup.Restore(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	if aside != "" {
		t.Errorf("aside = %q with no previous database", aside)
	}
	if n := count(t, dbPath); n != 4 {
		t.Errorf("restored rows = %d", n)
	}
}

func TestRestoreRefusesNewerSchemaAndJunk(t *testing.T) {
	src := sqlitetest.New(t)
	f, err := backup.Write(ctx, src.DB, t.TempDir(), at, "")
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "homelander.db")
	liveDB(t, dbPath, 2)
	if _, err := backup.Restore(ctx, backup.RestoreOptions{From: f.Path, DatabasePath: dbPath, MaxVersion: latest(t) - 1, Now: at}); err == nil ||
		!strings.Contains(err.Error(), "newer") {
		t.Fatalf("newer schema: %v", err)
	}
	junk := filepath.Join(t.TempDir(), "junk.db")
	if err := os.WriteFile(junk, []byte("not a database at all, just text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(ctx, backup.RestoreOptions{From: junk, DatabasePath: dbPath, MaxVersion: latest(t), Now: at}); err == nil {
		t.Fatal("junk restored")
	}
	other := filepath.Join(t.TempDir(), "other.db")
	db, _ := sql.Open("sqlite", "file:"+other)
	_, _ = db.ExecContext(ctx, `CREATE TABLE x (a)`)
	_ = db.Close()
	if _, err := backup.Restore(ctx, backup.RestoreOptions{From: other, DatabasePath: dbPath, MaxVersion: latest(t), Now: at}); err == nil {
		t.Fatal("a non-Homelander database restored")
	}
	// The live database is untouched after every refusal.
	if n := count(t, dbPath); n != 2 {
		t.Errorf("live rows = %d, want 2", n)
	}
}
