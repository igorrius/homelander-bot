package sqlite_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/storage"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func TestNestedUndoesOnlyItself(t *testing.T) {
	t.Parallel()
	db, ctx := sqlitetest.New(t), context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE nest (v TEXT)`); err != nil {
		t.Fatal(err)
	}
	var ran []string
	add := func(ctx context.Context, v string) {
		t.Helper()
		if _, err := db.Q(ctx).ExecContext(ctx, `INSERT INTO nest VALUES (?)`, v); err != nil {
			t.Fatal(err)
		}
		storage.AfterCommit(ctx, func() { ran = append(ran, v) })
	}
	boom := errors.New("boom")
	err := db.InTx(ctx, func(ctx context.Context) error {
		add(ctx, "before")
		if err := db.Nested(ctx, func(ctx context.Context) error {
			add(ctx, "kept")
			return db.Nested(ctx, func(ctx context.Context) error { add(ctx, "deep"); return nil })
		}); err != nil {
			return err
		}
		if err := db.Nested(ctx, func(ctx context.Context) error {
			if err := db.Nested(ctx, func(ctx context.Context) error { add(ctx, "lost with its outer"); return nil }); err != nil {
				return err
			}
			add(ctx, "lost")
			return boom
		}); !errors.Is(err, boom) {
			t.Errorf("err %v", err)
		}
		add(ctx, "after")
		if len(ran) != 0 {
			t.Errorf("ran before the commit: %v", ran)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	rows, err := db.QueryContext(ctx, `SELECT v FROM nest ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"before", "kept", "deep", "after"}
	if !slices.Equal(got, want) || !slices.Equal(ran, want) {
		t.Errorf("rows %v, hooks %v, want %v", got, ran, want)
	}
}
