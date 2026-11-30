// Package sqlitetest opens migrated throwaway databases for tests.
package sqlitetest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

// template is a freshly migrated database file, built once per test binary.
// Running the migrations takes ~0.5 s under -race, and most tests need a
// database of their own, so each test gets a copy of this file instead.
var template = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "sqlitetest-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "migrate.db"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(ctx, db, sqlite.Migrations); err != nil {
		return nil, fmt.Errorf("migrate template: %w", err)
	}
	// VACUUM INTO writes one self-contained file, WAL content included.
	out := filepath.Join(dir, "template.db")
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, out); err != nil {
		return nil, fmt.Errorf("snapshot template: %w", err)
	}
	return os.ReadFile(filepath.Clean(out))
})

// New opens a migrated database in t.TempDir() and closes it when the test
// ends. The database is a copy of a template migrated once per test binary.
func New(t testing.TB) sqlite.DB {
	t.Helper()
	body, err := template()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.db")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// A no-op on the copy; it still fails the test if the template ever
	// falls behind the embedded migrations.
	if err := sqlite.Migrate(ctx, db, sqlite.Migrations); err != nil {
		t.Fatal(err)
	}
	return sqlite.DB{DB: db}
}
