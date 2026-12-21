package main

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/backup/s3fake"
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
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
	exec(`INSERT INTO houses (name) VALUES ('before')`)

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

// TestRestoreFromS3 backs up with S3 set up, loses the local folder and the
// database, and restores "s3:latest" with the key: the data comes back.
func TestRestoreFromS3(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "homelander.db")
	srv := s3fake.New(t, "test-bucket")
	env := map[string]string{"DATABASE_PATH": dbPath, "BACKUP_S3_ENDPOINT": srv.URL, "BACKUP_S3_BUCKET": "test-bucket",
		"BACKUP_S3_REGION": "us-east-1", "BACKUP_S3_PREFIX": "community", "BACKUP_S3_ACCESS_KEY_ID": "test-key-id",
		"BACKUP_S3_SECRET_ACCESS_KEY": "test-secret"}
	getenv := func(k string) string { return env[k] }

	pub, priv, err := backup.Keygen()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.Migrate(ctx, db, sqlite.Migrations); err != nil {
		t.Fatal(err)
	}
	r := sqlite.NewRepos(sqlite.DB{DB: db})
	s := domain.DefaultBackupSettings()
	s.PublicKey = pub
	if err := r.Backups.SaveSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO houses (name) VALUES ('kept')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	var out, errOut bytes.Buffer
	if err := command(ctx, []string{"backup"}, getenv, &out, &errOut); err != nil {
		t.Fatalf("backup: %v\n%s", err, errOut.String())
	}
	name := strings.TrimSpace(out.String())
	if _, ok := srv.Object("community/" + name); !ok {
		t.Fatalf("%s not in S3: %v", name, srv.Keys())
	}
	out.Reset()
	if err := command(ctx, []string{"backup", "list"}, getenv, &out, &errOut); err != nil || !strings.Contains(out.String(), "s3:"+name) {
		t.Fatalf("list: %q, %v", out.String(), err)
	}

	// The disk is lost: no database, no local backups.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	env["BACKUP_AGE_IDENTITY"] = priv
	out.Reset()
	if err := command(ctx, []string{"restore", "--from", "s3:latest", "--yes"}, getenv, &out, &errOut); err != nil {
		t.Fatalf("restore: %v\n%s", err, out.String())
	}
	rdb, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rdb.Close() }()
	var house string
	if err := rdb.QueryRowContext(ctx, `SELECT name FROM houses`).Scan(&house); err != nil || house != "kept" {
		t.Errorf("house after restore = %q, %v", house, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.download")); len(left) != 0 {
		t.Errorf("download left behind: %v", left)
	}
	if err := command(ctx, []string{"restore", "--from", "s3:../etc/passwd", "--yes"}, getenv, &out, &errOut); err == nil {
		t.Error("a name that is not a backup was accepted")
	}
}

// TestRestoreDocumentsCommand brings a missing document back from a folder of Telegram copies.
func TestRestoreDocumentsCommand(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "homelander.db")
	keyFile := filepath.Join(dir, "key.txt")
	pub, priv, _ := backup.Keygen()
	if err := os.WriteFile(keyFile, []byte(priv+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"DATABASE_PATH": dbPath}
	getenv := func(k string) string { return env[k] }
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.Migrate(ctx, db, sqlite.Migrations); err != nil {
		t.Fatal(err)
	}
	r := sqlite.NewRepos(sqlite.DB{DB: db})
	p := domain.Premise{Number: "1", Type: domain.PremiseApartment, SortKey: "1", Origin: domain.OriginManual}
	if err := r.Premises.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	body := "%PDF-1.4 restored"
	store := docstore.New(filepath.Join(dir, "documents"))
	docs := &domain.PropertyService{R: r, Now: domain.SystemClock, Store: store}
	d, err := docs.Upload(ctx, domain.UploadInput{PremiseID: p.ID, Kind: domain.DocExtract, FileName: "x.pdf", Data: []byte(body)}, domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err := store.Remove(d.StoredName); err != nil {
		t.Fatal(err)
	}
	// The copy as saved from the Telegram chat.
	export := filepath.Join(dir, "export", "files")
	if err := os.MkdirAll(export, 0o700); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(filepath.Join(export, domain.FileBackupName(domain.Document{ID: d.FileID, SHA256: d.SHA256, ContentType: d.ContentType})))
	rcp, _ := age.ParseX25519Recipient(pub) //nolint:staticcheck // SA1019: the key format the panel uses
	w, _ := age.Encrypt(f, rcp)
	_, _ = w.Write([]byte(body))
	_ = w.Close()
	_ = f.Close()

	var out, errOut bytes.Buffer
	args := []string{"restore", "documents", "--from", filepath.Join(dir, "export"), "--identity", keyFile}
	if err := command(ctx, args, getenv, &out, &errOut); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("without --yes: %v", err)
	}
	if err := command(ctx, append(args, "--yes"), getenv, &out, &errOut); err != nil {
		t.Fatalf("restore documents: %v\n%s", err, out.String())
	}
	if !store.Exists(d.StoredName) || !strings.Contains(out.String(), "1 restored") {
		t.Errorf("not restored: %s", out.String())
	}
	// Run again: nothing missing, nothing to do.
	out.Reset()
	if err := command(ctx, append(args, "--yes"), getenv, &out, &errOut); err != nil || !strings.Contains(out.String(), "1 already there") {
		t.Errorf("second run: %v %s", err, out.String())
	}
}

func TestReportDemoCommand(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	// One small sample keeps the test quick under -race; the renderer's own
	// tests draw all of them.
	if err := command(context.Background(), []string{"report", "demo", "--dir", dir, "--only", "person-poll"},
		func(string) string { return "" }, &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, name := range []string{"person-poll"} {
		for _, lang := range []string{"uk", "en"} {
			for _, ext := range []string{"pdf", "png", "svg", "csv"} {
				st, err := os.Stat(filepath.Join(dir, name+"."+lang+"."+ext))
				if err != nil || st.Size() == 0 {
					t.Errorf("%s.%s.%s: %v", name, lang, ext, err)
				}
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "collection.uk.pdf")); err == nil {
		t.Error("--only drew a sample it was not asked for")
	}
	if err := command(context.Background(), []string{"report", "frobnicate"}, func(string) string { return "" }, &out, &out); err == nil {
		t.Error("an unknown report command is accepted")
	}
	if err := command(context.Background(), []string{"report", "demo", "--dir", dir, "--only", "nope"}, func(string) string { return "" }, &out, &out); err == nil {
		t.Error("an unknown sample is accepted")
	}
}
