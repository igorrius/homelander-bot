// Package backup takes consistent snapshots of the live SQLite database,
// encrypts them with age when a public key is set, stores them in a local
// folder and keeps a daily/weekly/monthly history.
//
// A snapshot is written with VACUUM INTO, SQLite's online copy into a new
// file: it reads inside one read transaction, so the copy is consistent while
// the service keeps writing (WAL mode), and it never catches a half-written
// page the way copying a live database file can. Every snapshot passes
// PRAGMA integrity_check before it gets its final name, so a file named like a
// backup is always a complete one.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	_ "modernc.org/sqlite" // registers the "sqlite" driver used to check a snapshot
)

const (
	prefix     = "homelander-"
	plainExt   = ".db"
	ageExt     = ".db.age"
	tmpExt     = ".tmp"
	timeLayout = "20060102T150405Z"
)

// File is one backup in the local folder.
type File struct {
	Name      string
	Path      string
	Time      time.Time
	Encrypted bool
}

// Snapshot writes a checked copy of db to path, which must not exist.
func Snapshot(ctx context.Context, db *sql.DB, path string) error {
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("write snapshot: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("restrict snapshot: %w", err)
	}
	if err := Check(ctx, path); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// Check opens the SQLite file at path read-only and runs PRAGMA
// integrity_check on it.
func Check(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return fmt.Errorf("open snapshot: %w", err)
	}
	defer func() { _ = db.Close() }()
	var res string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&res); err != nil {
		return fmt.Errorf("check snapshot: %w", err)
	}
	if res != "ok" {
		return fmt.Errorf("snapshot failed the integrity check: %s", res)
	}
	return nil
}

// Write takes a snapshot of db into dir, encrypted to publicKey unless it is
// empty, and returns the finished file. Nothing with a backup's name is left
// behind on failure.
func Write(ctx context.Context, db *sql.DB, dir string, at time.Time, publicKey string) (File, error) {
	var recipient age.Recipient
	if publicKey != "" {
		r, err := age.ParseX25519Recipient(publicKey) //nolint:staticcheck // SA1019: admins hold X25519 keys; post-quantum keys are a separate change
		if err != nil {
			return File{}, fmt.Errorf("public key: %w", err)
		}
		recipient = r
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return File{}, fmt.Errorf("create backup folder: %w", err)
	}
	f := File{Time: at.UTC().Truncate(time.Second), Encrypted: recipient != nil}
	ext := plainExt
	if f.Encrypted {
		ext = ageExt
	}
	f.Name = prefix + f.Time.Format(timeLayout) + ext
	f.Path = filepath.Join(dir, f.Name)

	snap := filepath.Join(dir, prefix+f.Time.Format(timeLayout)+plainExt+tmpExt)
	if err := removeIfExists(snap); err != nil {
		return File{}, err
	}
	if err := Snapshot(ctx, db, snap); err != nil {
		return File{}, err
	}
	if recipient == nil {
		if err := os.Rename(snap, f.Path); err != nil {
			_ = os.Remove(snap)
			return File{}, fmt.Errorf("name backup: %w", err)
		}
		return f, nil
	}
	defer func() { _ = os.Remove(snap) }()
	enc := f.Path + tmpExt
	if err := encryptFile(snap, enc, recipient); err != nil {
		_ = os.Remove(enc)
		return File{}, err
	}
	if err := os.Rename(enc, f.Path); err != nil {
		_ = os.Remove(enc)
		return File{}, fmt.Errorf("name backup: %w", err)
	}
	return f, nil
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove leftover file: %w", err)
	}
	return nil
}

func encryptFile(src, dst string, r age.Recipient) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return fmt.Errorf("encrypt backup: %w", err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("encrypt backup: %w", err)
	}
	w, err := age.Encrypt(out, r)
	if err == nil {
		_, err = io.Copy(w, in)
	}
	if err == nil {
		err = w.Close()
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("encrypt backup: %w", err)
	}
	return nil
}

// Decrypt writes the plaintext of the age file src to dst (created, mode
// 0600) with the identities in identity (the contents of a key file).
func Decrypt(src, dst, identity string) error {
	ids, err := age.ParseIdentities(strings.NewReader(identity))
	if err != nil {
		return fmt.Errorf("private key: %w", err)
	}
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	r, err := age.Decrypt(in, ids...)
	if err != nil {
		return fmt.Errorf("decrypt backup: %w", err)
	}
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("decrypt backup: %w", err)
	}
	return nil
}

// Keygen returns a new age key pair: the public key ("age1…") for the panel
// and the private key ("AGE-SECRET-KEY-1…") for the owner to keep.
func Keygen() (public, private string, err error) {
	id, err := age.GenerateX25519Identity() //nolint:staticcheck // SA1019: the key format admins already use; post-quantum keys are a separate change
	if err != nil {
		return "", "", err
	}
	return id.Recipient().String(), id.String(), nil
}

// List returns the backups in dir, newest first. Other files, including
// unfinished .tmp ones, are ignored; a missing folder has no backups.
func List(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list backups: %w", err)
	}
	var out []File
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if f, ok := ParseName(e.Name()); ok {
			f.Path = filepath.Join(dir, f.Name)
			out = append(out, f)
		}
	}
	sortNewestFirst(out)
	return out, nil
}

// ParseName reads a backup's file name ("homelander-<time>.db[.age]"); false
// for any other name.
func ParseName(name string) (File, bool) {
	if !strings.HasPrefix(name, prefix) {
		return File{}, false
	}
	stamp, encrypted := strings.TrimPrefix(name, prefix), false
	switch {
	case strings.HasSuffix(stamp, ageExt):
		stamp, encrypted = strings.TrimSuffix(stamp, ageExt), true
	case strings.HasSuffix(stamp, plainExt):
		stamp = strings.TrimSuffix(stamp, plainExt)
	default:
		return File{}, false
	}
	t, err := time.Parse(timeLayout, stamp)
	if err != nil {
		return File{}, false
	}
	return File{Name: name, Time: t, Encrypted: encrypted}, true
}

func sortNewestFirst(files []File) {
	slices.SortFunc(files, func(a, b File) int { return b.Time.Compare(a.Time) })
}

// Retain picks the backups to keep from files (newest first): the newest
// one always, plus the newest backup of each of the last daily days, weekly
// ISO weeks and monthly months that have backups. It returns the rest.
func Retain(files []File, daily, weekly, monthly int) (remove []File) {
	keep := make([]bool, len(files))
	if len(files) > 0 {
		keep[0] = true
	}
	bucket := func(n int, key func(time.Time) string) {
		seen := map[string]bool{}
		for i, f := range files {
			k := key(f.Time.UTC())
			if seen[k] {
				continue
			}
			if len(seen) == n {
				return
			}
			seen[k] = true
			keep[i] = true
		}
	}
	bucket(daily, func(t time.Time) string { return t.Format("2006-01-02") })
	bucket(weekly, func(t time.Time) string { y, w := t.ISOWeek(); return fmt.Sprintf("%d-W%02d", y, w) })
	bucket(monthly, func(t time.Time) string { return t.Format("2006-01") })
	for i, f := range files {
		if !keep[i] {
			remove = append(remove, f)
		}
	}
	return remove
}

// Prune deletes the backups in dir that Retain does not keep and returns how
// many it deleted.
func Prune(dir string, daily, weekly, monthly int) (int, error) {
	files, err := List(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range Retain(files, daily, weekly, monthly) {
		if err := os.Remove(f.Path); err != nil {
			return n, fmt.Errorf("remove old backup: %w", err)
		}
		n++
	}
	return n, nil
}
