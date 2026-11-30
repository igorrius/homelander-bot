package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

const usage = `usage:
  homelander                 run the service
  homelander backup          take one database backup with the stored settings
  homelander backup keygen   print a new age key pair for encrypted backups
  homelander backup list     list the backups in the local folder and in S3
  homelander restore --from <file | s3:<name> | s3:latest> [--identity <key file>] --yes
                             replace the database with a backup (service stopped)
  homelander demo [--addr 127.0.0.1:8090] [--lang uk|en] [--dir <folder>]
                             run a made-up community on a throwaway database with an offline
                             Telegram, for screenshots and trying the panel; never with real data`

// command runs a subcommand. They need only DATABASE_PATH (and BACKUP_DIR and
// the BACKUP_S3_* variables), not the service's secrets.
func command(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	switch args[0] {
	case "backup":
		switch strings.Join(args[1:], " ") {
		case "":
			return backupCmd(ctx, getenv, stdout, stderr)
		case "keygen":
			return keygen(stdout)
		case "list":
			return listCmd(ctx, getenv, stdout)
		default:
			return errors.New(usage)
		}
	case "restore":
		return restoreCmd(ctx, args[1:], getenv, stdout, stderr)
	case "demo":
		return runDemo(ctx, args[1:], stdout, stderr)
	case "help", "-h", "--help":
		_, err := fmt.Fprintln(stdout, usage)
		return err
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

func keygen(stdout io.Writer) error {
	pub, priv, err := backup.Keygen()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "# created: %s\n# public key: %s\n%s\n", time.Now().UTC().Format(time.RFC3339), pub, priv)
	return err
}

func backupCmd(ctx context.Context, getenv func(string) string, stdout, stderr io.Writer) error {
	dbPath := config.DatabasePath(getenv)
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("database %s: %w", dbPath, err)
	}
	rawDB, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = rawDB.Close() }()
	if err := sqlite.Migrate(ctx, rawDB, sqlite.Migrations); err != nil {
		return err
	}
	e := &backup.Engine{DB: rawDB, R: sqlite.NewRepos(sqlite.DB{DB: rawDB}), Dir: config.BackupDir(getenv, dbPath),
		Now: domain.SystemClock, Log: slog.New(slog.NewTextHandler(stderr, nil))}
	s3, err := s3From(getenv)
	if err != nil {
		return err
	}
	if s3 != nil {
		e.S3 = s3
	}
	run, err := e.RunOnce(ctx, domain.BackupByCLI)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, run.File)
	if err == nil && run.Status == domain.BackupPartial {
		err = fmt.Errorf("the backup was written locally, but %s", run.Error)
	}
	return err
}

// s3From connects to the S3 storage in the BACKUP_S3_* variables; nil if
// they are not set.
func s3From(getenv func(string) string) (*backup.S3, error) {
	cfg, err := config.LoadBackupS3(getenv)
	if err != nil || !cfg.Configured() {
		return nil, err
	}
	return backup.NewS3(backup.S3Config(cfg), nil)
}

// s3Info is what the admin panel shows of the S3 storage.
func s3Info(c config.BackupS3) *domain.BackupS3Info {
	return &domain.BackupS3Info{Endpoint: c.Endpoint, Region: c.Region, Bucket: c.Bucket, Prefix: c.Prefix}
}

func listCmd(ctx context.Context, getenv func(string) string, stdout io.Writer) error {
	local, err := backup.List(config.BackupDir(getenv, config.DatabasePath(getenv)))
	if err != nil {
		return err
	}
	for _, f := range local {
		if _, err := fmt.Fprintf(stdout, "local  %s\n", f.Name); err != nil {
			return err
		}
	}
	s3, err := s3From(getenv)
	if err != nil || s3 == nil {
		return err
	}
	remote, err := s3.List(ctx)
	if err != nil {
		return err
	}
	for _, f := range remote {
		if _, err := fmt.Fprintf(stdout, "s3     s3:%s\n", f.Name); err != nil {
			return err
		}
	}
	return nil
}

// fetchS3 downloads the backup "s3:<name>" or "s3:latest" next to the
// database and returns the local file; the caller removes it.
func fetchS3(ctx context.Context, from, dbPath string, getenv func(string) string) (string, error) {
	s3, err := s3From(getenv)
	if err != nil {
		return "", err
	}
	if s3 == nil {
		return "", errors.New("--from s3:… needs the BACKUP_S3_* variables")
	}
	name := strings.TrimPrefix(from, "s3:")
	if name == "latest" {
		files, err := s3.List(ctx)
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", errors.New("no backups in S3")
		}
		name = files[0].Name
	}
	if _, ok := backup.ParseName(name); !ok {
		return "", fmt.Errorf("%q is not a backup's name (homelander-<time>.db or .db.age)", name)
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return "", err
	}
	dst := filepath.Join(filepath.Dir(dbPath), name+".download")
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := s3.Get(ctx, name, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func restoreCmd(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "backup file (.db or .db.age), s3:<name> or s3:latest")
	identityFile := fs.String("identity", "", "age private key file; default: the BACKUP_AGE_IDENTITY variable")
	yes := fs.Bool("yes", false, "confirm: the current database is replaced (it is moved aside, not deleted)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("restore: --from is required\n" + usage)
	}
	if !*yes {
		return errors.New("restore replaces the database; stop the service and add --yes")
	}
	identity := strings.TrimSpace(getenv("BACKUP_AGE_IDENTITY"))
	if *identityFile != "" {
		raw, err := os.ReadFile(*identityFile)
		if err != nil {
			return fmt.Errorf("identity: %w", err)
		}
		identity = string(raw)
	}
	latest, err := sqlite.LatestVersion(sqlite.Migrations)
	if err != nil {
		return err
	}
	dbPath := config.DatabasePath(getenv)
	file := *from
	if strings.HasPrefix(*from, "s3:") {
		if file, err = fetchS3(ctx, *from, dbPath, getenv); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
		defer func() { _ = os.Remove(file) }()
		_, _ = fmt.Fprintf(stdout, "downloaded %s\n", filepath.Base(strings.TrimSuffix(file, ".download")))
	}
	aside, err := backup.Restore(ctx, backup.RestoreOptions{From: file, DatabasePath: dbPath, Identity: identity,
		MaxVersion: latest, Now: time.Now()})
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	if aside != "" {
		_, _ = fmt.Fprintf(stdout, "the previous database was moved to %s\n", aside)
	}
	_, err = fmt.Fprintf(stdout, "restored %s to %s; start the service to finish (migrations run on start)\n", *from, dbPath)
	return err
}
