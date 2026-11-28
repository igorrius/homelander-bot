package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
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
  homelander restore --from <file> [--identity <key file>] --yes
                             replace the database with a backup (service stopped)`

// command runs a subcommand. They need only DATABASE_PATH (and BACKUP_DIR),
// not the service's secrets.
func command(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	switch args[0] {
	case "backup":
		if len(args) > 1 && args[1] == "keygen" {
			return keygen(stdout)
		}
		if len(args) > 1 {
			return errors.New(usage)
		}
		return backupCmd(ctx, getenv, stdout, stderr)
	case "restore":
		return restoreCmd(ctx, args[1:], getenv, stdout, stderr)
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
	run, err := e.RunOnce(ctx, domain.BackupByCLI)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, run.File)
	return err
}

func restoreCmd(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "backup file (.db or .db.age)")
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
	aside, err := backup.Restore(ctx, backup.RestoreOptions{From: *from, DatabasePath: dbPath, Identity: identity,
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
