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
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

const usage = `usage:
  homelander                 run the service
  homelander backup          take one database backup with the stored settings
  homelander backup keygen   print a new age key pair for encrypted backups
  homelander backup list     list the backups in the local folder and in S3
  homelander restore --from <file | s3:<name> | s3:latest> [--identity <key file>] --yes
                             replace the database with a backup (service stopped); with S3 set up,
                             the documents (ownership papers, project files) missing on the volume come back from S3 too
  homelander restore documents --from <folder | s3> [--identity <key file>] --yes
                             bring back the documents (ownership papers, project files) missing in DOCUMENTS_DIR: from S3, or
                             from a folder of files saved from the Telegram backup chat
  homelander demo [--addr 127.0.0.1:8090] [--lang uk|en] [--dir <folder>]
                             run a made-up community on a throwaway database with an offline
                             Telegram, for screenshots and trying the panel; never with real data
  homelander report demo [--dir <folder>] [--only poll,collection,large-house,person-poll,poll-houses]
                             draw sample reports from made-up data (UK and EN) as PDF, PNG, SVG and CSV`

// command runs a subcommand. They need only DATABASE_PATH (and BACKUP_DIR,
// DOCUMENTS_DIR and the BACKUP_S3_* variables), not the service's secrets.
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
		if len(args) > 1 && args[1] == "documents" {
			return restoreDocumentsCmd(ctx, args[2:], getenv, stdout, stderr)
		}
		return restoreCmd(ctx, args[1:], getenv, stdout, stderr)
	case "demo":
		return runDemo(ctx, args[1:], stdout, stderr)
	case "report":
		return reportCmd(ctx, args[1:], stdout, stderr)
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
	identity, err := readIdentity(*identityFile, getenv)
	if err != nil {
		return err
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
	if _, err := fmt.Fprintf(stdout, "restored %s to %s; start the service to finish (migrations run on start)\n", *from, dbPath); err != nil {
		return err
	}
	return afterRestore(ctx, dbPath, identity, getenv, stdout)
}

func readIdentity(file string, getenv func(string) string) (string, error) {
	identity := strings.TrimSpace(getenv("BACKUP_AGE_IDENTITY"))
	if file != "" {
		raw, err := os.ReadFile(file) //nolint:gosec // G304: the admin names the key file
		if err != nil {
			return "", fmt.Errorf("identity: %w", err)
		}
		identity = string(raw)
	}
	return identity, nil
}

// restoredDocuments lists the documents a database knows (none before the property module existed).
func restoredDocuments(ctx context.Context, dbPath string) ([]domain.Document, error) {
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'property_documents'`).Scan(&n); err != nil || n == 0 {
		return nil, err
	}
	docs, err := sqlite.Property{DB: sqlite.DB{DB: db}}.AllDocuments(ctx)
	if err != nil {
		return nil, err
	}
	// The projects' files (receipts, closing photos) are in the same folder and backed up the same way.
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'project_files'`).Scan(&n); err != nil || n == 0 {
		return docs, err
	}
	files, err := sqlite.Expenses{DB: sqlite.DB{DB: db}}.AllFiles(ctx)
	if err != nil {
		return nil, err
	}
	docs = append(docs, files...)
	// And the photos and files of questionnaire answers.
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'questionnaire_files'`).Scan(&n); err != nil || n == 0 {
		return docs, err
	}
	qfiles, err := sqlite.QuestionnaireFiles{DB: sqlite.DB{DB: db}}.AllFiles(ctx)
	if err != nil {
		return nil, err
	}
	docs = append(docs, qfiles...)
	// And the photos and files of requests.
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'request_files'`).Scan(&n); err != nil || n == 0 {
		return docs, err
	}
	rfiles, err := sqlite.Requests{DB: sqlite.DB{DB: db}}.AllFiles(ctx)
	if err != nil {
		return nil, err
	}
	docs = append(docs, rfiles...)
	// And the one file store (#499): modules' files first.
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'files'`).Scan(&n); err != nil || n == 0 {
		return docs, err
	}
	files, err = sqlite.Files{DB: sqlite.DB{DB: db}}.AllFiles(ctx)
	return append(docs, files...), err
}

// afterRestore brings back from S3 the documents of the restored database that are missing on the volume, or
// says how to bring them back from Telegram.
func afterRestore(ctx context.Context, dbPath, identity string, getenv func(string) string, stdout io.Writer) error {
	docs, err := restoredDocuments(ctx, dbPath)
	if err != nil || len(docs) == 0 {
		return err
	}
	store, err := documentStore(ctx, dbPath, getenv)
	if err != nil {
		return err
	}
	missing := 0
	for _, d := range docs {
		if !store.Readable(d.StoredName) {
			missing++
		}
	}
	if missing == 0 {
		return nil
	}
	s3, err := s3From(getenv)
	if err != nil {
		return err
	}
	if s3 == nil || strings.TrimSpace(identity) == "" {
		_, err := fmt.Fprintf(stdout, "%d documents (ownership papers, project receipts and photos) are missing in %s; bring them back with\n"+
			"  homelander restore documents --from <folder with the files from the Telegram backup chat | s3> --identity <key file> --yes\n",
			missing, store.Path())
		return err
	}
	return runDocumentRestore(ctx, backup.DocumentRestore{Store: store, S3: s3, Identity: identity, Out: stdout}, docs, stdout)
}

func runDocumentRestore(ctx context.Context, r backup.DocumentRestore, docs []domain.Document, stdout io.Writer) error {
	rep, err := r.Run(ctx, docs)
	if err != nil {
		return fmt.Errorf("restore documents: %w", err)
	}
	if _, err := fmt.Fprintf(stdout, "documents: %d restored, %d already there, %d missing, %d failed, %d unreadable moved to quarantine\n",
		rep.Restored, rep.Present, rep.Missing, rep.Failed, rep.Quarantined); err != nil {
		return err
	}
	if rep.Problems() > 0 {
		return fmt.Errorf("restore documents: %d documents are still missing", rep.Problems())
	}
	return nil
}

func restoreDocumentsCmd(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("restore documents", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "", "a folder with the document copies (homelander-doc-… and homelander-pfile-….age, searched in sub-folders), or s3")
	identityFile := fs.String("identity", "", "age private key file; default: the BACKUP_AGE_IDENTITY variable")
	yes := fs.Bool("yes", false, "confirm: missing documents are written to DOCUMENTS_DIR (nothing there is replaced)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *from == "" {
		return errors.New("restore documents: --from is required\n" + usage)
	}
	if !*yes {
		return errors.New("restore documents writes to DOCUMENTS_DIR; add --yes")
	}
	identity, err := readIdentity(*identityFile, getenv)
	if err != nil {
		return err
	}
	if strings.TrimSpace(identity) == "" {
		return errors.New("restore documents: give the private key (--identity or BACKUP_AGE_IDENTITY)")
	}
	dbPath := config.DatabasePath(getenv)
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("database %s: %w", dbPath, err)
	}
	docs, err := restoredDocuments(ctx, dbPath)
	if err != nil {
		return err
	}
	store, err := documentStore(ctx, dbPath, getenv)
	if err != nil {
		return err
	}
	r := backup.DocumentRestore{Store: store, Identity: identity, Out: stdout}
	if *from == "s3" {
		s3, err := s3From(getenv)
		if err != nil {
			return err
		}
		if s3 == nil {
			return errors.New("--from s3 needs the BACKUP_S3_* variables")
		}
		r.S3 = s3
	} else {
		r.Folder = *from
	}
	return runDocumentRestore(ctx, r, docs, stdout)
}

// documentStore is the documents folder as the server keeps it: with DOCUMENTS_KEY (and DOCUMENTS_KEY_PREVIOUS), and
// writing new files encrypted when the database's switch says so. A restore then writes documents back the same way.
func documentStore(ctx context.Context, dbPath string, getenv func(string) string) (*docstore.Dir, error) {
	crypt, err := documentsCrypt(strings.ToLower(strings.TrimSpace(getenv("DOCUMENTS_KEY"))),
		strings.ToLower(strings.TrimSpace(getenv("DOCUMENTS_KEY_PREVIOUS"))))
	if err != nil {
		return nil, err
	}
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	set, err := sqlite.Backups{DB: sqlite.DB{DB: db}}.DocumentEncryption(ctx)
	if err != nil {
		return nil, fmt.Errorf("documents encryption setting: %w", err)
	}
	crypt.SetEncrypt(set.Enabled)
	store := docstore.New(config.DocumentsDir(getenv, dbPath))
	store.Crypt = crypt
	return store, nil
}
