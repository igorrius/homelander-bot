package backup

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RestoreOptions say what to restore where.
type RestoreOptions struct {
	// From is the backup file, plain (.db) or encrypted (.db.age).
	From string
	// DatabasePath is the live database file to replace.
	DatabasePath string
	// Identity is the content of the age private key file; needed for an
	// encrypted backup.
	Identity string
	// MaxVersion is the newest migration this binary knows: a backup made by
	// a newer version is refused.
	MaxVersion int
	Now        time.Time
}

const ageHeader = "age-encryption.org/v1"

// Restore puts the backup in place of the database. The current database
// and its -wal/-shm files are moved aside, not deleted; Restore returns the
// path they were moved to ("" if there was no database). The service must
// be stopped: a running one keeps writing to the old file.
func Restore(ctx context.Context, o RestoreOptions) (aside string, err error) {
	if err := os.MkdirAll(filepath.Dir(o.DatabasePath), 0o750); err != nil {
		return "", err
	}
	tmp := o.DatabasePath + ".restore" + tmpExt
	if err := removeIfExists(tmp); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()

	encrypted, err := isAge(o.From)
	if err != nil {
		return "", err
	}
	if encrypted {
		if strings.TrimSpace(o.Identity) == "" {
			return "", errors.New("the backup is encrypted: give the private key (--identity or BACKUP_AGE_IDENTITY)")
		}
		if err := Decrypt(o.From, tmp, o.Identity); err != nil {
			return "", err
		}
	} else if err := copyFile(o.From, tmp); err != nil {
		return "", err
	}

	if err := Check(ctx, tmp); err != nil {
		return "", err
	}
	v, err := schemaVersion(ctx, tmp)
	if err != nil {
		return "", err
	}
	if v > o.MaxVersion {
		return "", fmt.Errorf("the backup has schema version %d, newer than this program's %d: restore it with a newer version", v, o.MaxVersion)
	}

	stamp := o.Now.UTC().Format(timeLayout)
	if _, err := os.Stat(o.DatabasePath); err == nil {
		aside = o.DatabasePath + ".before-restore-" + stamp
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := o.DatabasePath + suffix
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if aside == "" {
			// Only -wal/-shm left without a database: they belong to no file now.
			if err := os.Remove(src); err != nil {
				return "", err
			}
			continue
		}
		if err := os.Rename(src, aside+suffix); err != nil {
			return "", fmt.Errorf("move the current database aside: %w", err)
		}
	}
	if err := os.Rename(tmp, o.DatabasePath); err != nil {
		return aside, fmt.Errorf("put the backup in place: %w", err)
	}
	return aside, nil
}

func isAge(path string) (bool, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return strings.TrimSpace(line) == ageHeader, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func schemaVersion(ctx context.Context, path string) (int, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	var v sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT max(version) FROM schema_migrations").Scan(&v); err != nil {
		return 0, fmt.Errorf("not a Homelander database: %w", err)
	}
	return int(v.Int64), nil
}
