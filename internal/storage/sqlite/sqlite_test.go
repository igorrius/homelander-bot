package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/storage"
)

func openTemp(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestOpenCreatesDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "db.sqlite")
	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file not created: %v", err)
	}
}

func TestOpenSetsPragmas(t *testing.T) {
	db := openTemp(t)
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	var fk int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys = %d, want 1", fk)
	}
}

func TestInTxRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	raw := openTemp(t)
	if err := Migrate(ctx, raw, Migrations); err != nil {
		t.Fatal(err)
	}
	db := DB{DB: raw}
	insert := func(ctx context.Context, key string) error {
		_, err := db.Q(ctx).ExecContext(ctx,
			`INSERT INTO settings(key, value, updated_at) VALUES (?, '1', '2026-01-01T00:00:00Z')`, key)
		return err
	}
	boom := errors.New("boom")
	err := db.InTx(ctx, func(ctx context.Context) error {
		if err := insert(ctx, "rolled-back"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("InTx error = %v, want boom", err)
	}
	if err := db.InTx(ctx, func(ctx context.Context) error {
		// A nested InTx joins the outer transaction.
		return db.InTx(ctx, func(ctx context.Context) error { return insert(ctx, "kept") })
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := raw.QueryRow(`SELECT count(*) FROM settings WHERE key = 'rolled-back'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("rolled-back row count = %d (%v), want 0", n, err)
	}
	if err := raw.QueryRow(`SELECT count(*) FROM settings WHERE key = 'kept'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("kept row count = %d (%v), want 1", n, err)
	}
}

func TestAfterCommitRunsOnlyAfterTheOutermostCommit(t *testing.T) {
	ctx := context.Background()
	raw := openTemp(t)
	if err := Migrate(ctx, raw, Migrations); err != nil {
		t.Fatal(err)
	}
	db := DB{DB: raw}
	var ran []string
	seen := func(ctx context.Context, name string) func() {
		return func() {
			// Run after the commit: the row is there for a reader outside the transaction.
			var n int
			_ = raw.QueryRowContext(ctx, `SELECT count(*) FROM settings WHERE key = ?`, name).Scan(&n)
			ran = append(ran, name+map[bool]string{true: ":saved", false: ":missing"}[n == 1])
		}
	}
	insert := func(ctx context.Context, key string) error {
		_, err := db.Q(ctx).ExecContext(ctx,
			`INSERT INTO settings(key, value, updated_at) VALUES (?, '1', '2026-01-01T00:00:00Z')`, key)
		return err
	}
	err := db.InTx(ctx, func(ctx context.Context) error {
		if err := insert(ctx, "outer"); err != nil {
			return err
		}
		storage.AfterCommit(ctx, seen(ctx, "outer"))
		return db.InTx(ctx, func(ctx context.Context) error {
			if err := insert(ctx, "inner"); err != nil {
				return err
			}
			storage.AfterCommit(ctx, seen(ctx, "inner"))
			if len(ran) != 0 {
				t.Errorf("hooks ran inside the transaction: %v", ran)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"outer:saved", "inner:saved"}; !slices.Equal(ran, want) {
		t.Fatalf("ran = %v, want %v", ran, want)
	}

	ran = nil
	_ = db.InTx(ctx, func(ctx context.Context) error {
		storage.AfterCommit(ctx, func() { ran = append(ran, "rolled back") })
		return errors.New("boom")
	})
	storage.AfterCommit(ctx, func() { ran = append(ran, "no transaction") })
	if want := []string{"no transaction"}; !slices.Equal(ran, want) {
		t.Fatalf("ran = %v, want %v", ran, want)
	}
}

// A hook that writes gets a ctx outside the spent transaction: through the transaction's own ctx the write
// would fail (#336, the bus:user.activated of an approval never reached the modules).
func TestAfterCommitCtxWritesOutsideTheTransaction(t *testing.T) {
	ctx := context.Background()
	raw := openTemp(t)
	if err := Migrate(ctx, raw, Migrations); err != nil {
		t.Fatal(err)
	}
	db := DB{DB: raw}
	var hookErr error
	ran := false
	err := db.InTx(ctx, func(ctx context.Context) error {
		storage.AfterCommitCtx(ctx, func(ctx context.Context) {
			ran = true
			_, hookErr = db.Q(ctx).ExecContext(ctx,
				`INSERT INTO settings(key, value, updated_at) VALUES ('after', '1', '2026-01-01T00:00:00Z')`)
		})
		return nil
	})
	if err != nil || !ran || hookErr != nil {
		t.Fatalf("InTx = %v, ran %v, hook write = %v", err, ran, hookErr)
	}
}
