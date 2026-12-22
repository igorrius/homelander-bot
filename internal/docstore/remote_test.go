package docstore_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/backup/s3fake"
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

var _ docstore.Remote = (*backup.S3)(nil)

func remoteStore(t *testing.T) (*docstore.Dir, *s3fake.Server, string) {
	t.Helper()
	srv := s3fake.New(t, "bucket")
	s3, err := backup.NewS3(backup.S3Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "bucket", Prefix: "community/",
		PathStyle: "path", AccessKeyID: "id", SecretAccessKey: "secret"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "documents")
	d := docstore.New(dir)
	d.SetRemote(s3)
	return d, srv, dir
}

func readAll(t *testing.T, d *docstore.Dir, name string) string {
	t.Helper()
	f, err := d.Open(name)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer func() { _ = f.Close() }()
	b, _ := io.ReadAll(f)
	return string(b)
}

func TestRemoteFiles(t *testing.T) {
	ctx := context.Background()
	d, srv, dir := remoteStore(t)
	local, remote := "1-0123456789abcdef.pdf", "2-0123456789abcdef.png"
	if err := d.Put(local, []byte("%PDF on the server")); err != nil {
		t.Fatal(err)
	}
	if !d.UseRemote(true) {
		t.Fatal("UseRemote(true) with S3 = false")
	}
	if err := d.Put(remote, []byte("png in S3")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, remote)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new file on the server too: %v", err)
	}
	if body, ok := srv.Object("community/files/" + remote); !ok || string(body) != "png in S3" {
		t.Fatalf("S3 object = %q, %v (keys %v)", body, ok, srv.Keys())
	}
	// Both are read wherever they are.
	if readAll(t, d, local) != "%PDF on the server" || readAll(t, d, remote) != "png in S3" {
		t.Fatal("read")
	}
	if !d.Exists(remote) || !d.Exists(local) || !d.Readable(remote) {
		t.Fatal("Exists/Readable")
	}
	st, err := d.PlaceStats(ctx)
	if err != nil || st != (domain.FilePlaceStats{Server: 1, S3: 1}) {
		t.Fatalf("stats = %+v, %v", st, err)
	}

	// The move takes the server's file over, checks it and removes it from the server.
	moved := 0
	if err := d.Move(ctx, func() { moved++ }); err != nil {
		t.Fatal(err)
	}
	if st, _ := d.PlaceStats(ctx); moved != 1 || st != (domain.FilePlaceStats{S3: 2}) {
		t.Fatalf("after move to S3: %d moved, %+v", moved, st)
	}
	if readAll(t, d, local) != "%PDF on the server" {
		t.Fatal("moved file unreadable")
	}

	// Encryption works on files in S3 too.
	d.Crypt = docstore.NewCrypt(mustParse(t), nil)
	d.SetEncrypt(true)
	if err := d.Convert(ctx, true, nil); err != nil {
		t.Fatal(err)
	}
	if body, _ := srv.Object("community/files/" + remote); bytes.Contains(body, []byte("png in S3")) {
		t.Fatal("S3 copy stored in the clear after encryption")
	}
	if es, _ := d.EncryptionStats(ctx); es.Sealed != 2 || readAll(t, d, remote) != "png in S3" {
		t.Fatalf("encryption stats = %+v", es)
	}

	// Turning S3 off brings them back to the server.
	if d.UseRemote(false) {
		t.Fatal("UseRemote(false) = true")
	}
	moved = 0
	if err := d.Move(ctx, func() { moved++ }); err != nil {
		t.Fatal(err)
	}
	if st, _ := d.PlaceStats(ctx); moved != 2 || st != (domain.FilePlaceStats{Server: 2}) {
		t.Fatalf("after move back: %d moved, %+v", moved, st)
	}
	if len(srv.Keys()) != 0 {
		t.Fatalf("left in S3: %v", srv.Keys())
	}

	// Remove and quarantine reach S3.
	d.UseRemote(true)
	if err := d.Move(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(local); err != nil || d.Exists(local) {
		t.Fatalf("Remove = %v", err)
	}
	if err := d.Quarantine(remote, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if d.Exists(remote) || len(srv.Keys()) != 0 {
		t.Fatalf("after quarantine: keys %v", srv.Keys())
	}
	if _, err := os.Stat(filepath.Join(dir, docstore.QuarantineDir, remote+".100")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Open(remote); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("open missing = %v", err)
	}
}

// Counting the encrypted files must not download them: only each file's first bytes, and only once while it stays the
// same (the Backups page asks on every view).
func TestRemoteEncryptionStatsReadLittle(t *testing.T) {
	ctx := context.Background()
	d, srv, _ := remoteStore(t)
	d.UseRemote(true)
	d.Crypt = docstore.NewCrypt(mustParse(t), nil)
	const files, size = 20, 100_000
	fileName := func(i int) string { return fmt.Sprintf("f%d-0123456789abcdef.pdf", i) }
	for i := range files {
		d.SetEncrypt(i%2 == 0)
		if err := d.Put(fileName(i), bytes.Repeat([]byte("x"), size)); err != nil {
			t.Fatal(err)
		}
	}
	stats := func(want domain.DocumentCryptStats, maxGets int) {
		t.Helper()
		gets, sent := srv.Downloads()
		st, err := d.EncryptionStats(ctx)
		if err != nil || st != want {
			t.Fatalf("stats = %+v, %v; want %+v", st, err, want)
		}
		g, b := srv.Downloads()
		if g-gets > maxGets || b-sent > maxGets*1000 {
			t.Fatalf("%d downloads of %d bytes in all, want at most %d small ones", g-gets, b-sent, maxGets)
		}
	}
	stats(domain.DocumentCryptStats{Plain: 10, Sealed: 10}, files)
	stats(domain.DocumentCryptStats{Plain: 10, Sealed: 10}, 0)

	// A file replaced in S3, also by another process, is looked at again; a removed one is not counted.
	srv.SetObject("community/files/"+fileName(0), []byte("%PDF plain now"))
	stats(domain.DocumentCryptStats{Plain: 11, Sealed: 9}, 1)
	if err := d.Remove(fileName(1)); err != nil {
		t.Fatal(err)
	}
	stats(domain.DocumentCryptStats{Plain: 10, Sealed: 9}, 0)

	// An empty object has no first bytes; it is a plain file.
	srv.SetObject("community/files/"+fileName(1), nil)
	stats(domain.DocumentCryptStats{Plain: 11, Sealed: 9}, 1)
}

func TestRemoteFailureKeepsFile(t *testing.T) {
	ctx := context.Background()
	d, srv, dir := remoteStore(t)
	if err := d.Put(name, []byte("%PDF keep me")); err != nil {
		t.Fatal(err)
	}
	d.UseRemote(true)
	srv.Deny(true)
	if err := d.Move(ctx, nil); err == nil {
		t.Fatal("move with S3 refusing = nil")
	}
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatalf("file gone after a failed move: %v", err)
	}
	if err := d.Put("8-0123456789abcdef.pdf", []byte("%PDF")); err == nil {
		t.Fatal("Put with S3 refusing = nil")
	}
	srv.Deny(false)
	if err := d.Move(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if readAll(t, d, name) != "%PDF keep me" {
		t.Fatal("content")
	}
}

func TestNoRemote(t *testing.T) {
	d := docstore.New(t.TempDir())
	if d.UseRemote(true) {
		t.Fatal("UseRemote(true) without S3 = true")
	}
	if err := d.Move(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

func mustParse(t *testing.T) *docstore.Key {
	t.Helper()
	k, err := docstore.ParseKey(docstore.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	return k
}
