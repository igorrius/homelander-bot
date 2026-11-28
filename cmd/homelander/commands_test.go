package main

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func TestKeygenCommand(t *testing.T) {
	var out bytes.Buffer
	if err := command(context.Background(), []string{"backup", "keygen"}, func(string) string { return "" }, &out, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "# public key: age1") || !strings.Contains(out.String(), "\nAGE-SECRET-KEY-1") {
		t.Errorf("output = %q", out.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	var out bytes.Buffer
	if err := command(context.Background(), []string{"frobnicate"}, func(string) string { return "" }, &out, &out); err == nil ||
		!strings.Contains(err.Error(), "usage") {
		t.Errorf("err = %v", err)
	}
}

// TestBackupAndRestoreCommands backs a database up with the CLI, changes it,
// and restores the backup: the change is gone and the old file is kept aside.
func TestBackupAndRestoreCommands(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "homelander.db")
	env := map[string]string{"DATABASE_PATH": dbPath}
	getenv := func(k string) string { return env[k] }

	exec := func(sqlText string) {
		t.Helper()
		db, err := sqlite.Open(ctx, dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if err := sqlite.Migrate(ctx, db, sqlite.Migrations); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, sqlText); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO houses (name, apartment_from, apartment_to) VALUES ('before', 1, 2)`)

	var out, errOut bytes.Buffer
	if err := command(ctx, []string{"backup"}, getenv, &out, &errOut); err != nil {
		t.Fatalf("backup: %v\n%s", err, errOut.String())
	}
	file := filepath.Join(dir, "backups", strings.TrimSpace(out.String()))
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("backup file: %v (stdout %q)", err, out.String())
	}

	exec(`UPDATE houses SET name = 'after'`)

	if err := command(ctx, []string{"restore", "--from", file}, getenv, &out, &errOut); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("restore without --yes: %v", err)
	}
	out.Reset()
	if err := command(ctx, []string{"restore", "--from", file, "--yes"}, getenv, &out, &errOut); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !strings.Contains(out.String(), "moved to") {
		t.Errorf("output = %q", out.String())
	}
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var name string
	if err := db.QueryRowContext(ctx, `SELECT name FROM houses`).Scan(&name); err != nil || name != "before" {
		t.Errorf("house after restore = %q, %v", name, err)
	}
}
