package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"filippo.io/age"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// DocumentsPrefix is where document copies go in S3, below the backup prefix. The database backups' listing
// only looks at objects directly under the prefix, so it never sees them.
const DocumentsPrefix = "documents/"

// Document backup retry limits and batch size.
const (
	docRetryFirst = time.Minute
	docRetryMax   = 6 * time.Hour
	docWaitRetry  = time.Hour
	docBatch      = 20
)

// Why a document waits for its backup (shown on the Backups page).
const (
	DocWaitNoKey   = "waiting: set an encryption key on the Backups page"
	DocWaitNoPlace = "waiting: set up S3 storage or a Telegram label for backups"
)

// ObjectStore is storage for single objects below the backup prefix (S3).
type ObjectStore interface {
	PutObject(ctx context.Context, key string, data []byte) error
	GetObject(ctx context.Context, key, dst string) error
	RemoveObject(ctx context.Context, key string) error
}

var _ ObjectStore = (*S3)(nil)

// DocumentBackupName is the name of a document's encrypted copy: "homelander-doc-<id>-<sha256[:16]>.<ext>.age".
func DocumentBackupName(d domain.Document) string {
	return "homelander-doc-" + strconv.FormatInt(d.ID, 10) + "-" + d.SHA256[:16] + "." + d.Ext() + ".age"
}

// FileQueue is one kind of file the document backup copies: its queue and how its copies are named.
type FileQueue struct {
	Queue domain.FileBackupQueue
	Name  func(domain.Document) string
}

// FileQueues are the kinds of files backed up like documents: Property's documents and the projects' files.
func FileQueues(r domain.Repos) []FileQueue {
	out := []FileQueue{}
	if r.Property != nil {
		out = append(out, FileQueue{Queue: r.Property, Name: DocumentBackupName})
	}
	if r.Expenses != nil {
		out = append(out, FileQueue{Queue: r.Expenses, Name: domain.ProjectFileBackupName})
	}
	if r.QuestionnaireFiles != nil {
		out = append(out, FileQueue{Queue: r.QuestionnaireFiles, Name: domain.QuestionnaireFileBackupName})
	}
	if r.Requests != nil {
		out = append(out, FileQueue{Queue: r.Requests, Name: domain.RequestFileBackupName})
	}
	if r.Signatures != nil {
		out = append(out, FileQueue{Queue: r.Signatures, Name: domain.SignFileBackupName})
	}
	if r.Files != nil {
		out = append(out, FileQueue{Queue: r.Files, Name: domain.FileBackupName})
	}
	return out
}

// DocumentBackup copies each new document (and each project file), once, encrypted with the backup public key: to
// S3 when it is set up and on, otherwise as its own file to the Telegram backup label (design §17.1). Files wait
// (and say why) while there is no key or no place.
type DocumentBackup struct {
	R     domain.Repos
	Store domain.DocumentStore
	// S3 is nil when S3 storage is not set up.
	S3 ObjectStore
	// Files sends a file to a label's places; nil when not available.
	Files LabelSender
	Now   func() time.Time
	Log   *slog.Logger

	once sync.Once
	wake chan struct{}
	mu   sync.Mutex
}

func (b *DocumentBackup) init() { b.once.Do(func() { b.wake = make(chan struct{}, 1) }) }

// Wake asks for a pass now (after an upload).
func (b *DocumentBackup) Wake() {
	b.init()
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// Run backs up documents until ctx is done: every minute and when woken.
func (b *DocumentBackup) Run(ctx context.Context) {
	b.init()
	t := time.NewTicker(checkEvery)
	defer t.Stop()
	for {
		if _, err := b.RunOnce(ctx); err != nil && ctx.Err() == nil {
			b.Log.Warn("document backup pass failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-b.wake:
		}
	}
}

// RunOnce backs up the files that are due (at most docBatch of each kind) and returns how many it copied.
func (b *DocumentBackup) RunOnce(ctx context.Context) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	done := 0
	for _, q := range FileQueues(b.R) {
		n, err := b.runQueue(ctx, q)
		done += n
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

func (b *DocumentBackup) runQueue(ctx context.Context, q FileQueue) (int, error) {
	now := b.Now()
	docs, err := q.Queue.PendingBackups(ctx, now, docBatch)
	if err != nil || len(docs) == 0 {
		return 0, err
	}
	s, err := b.R.Backups.Settings(ctx)
	if err != nil {
		return 0, err
	}
	wait := ""
	switch {
	case s.PublicKey == "":
		wait = DocWaitNoKey
	case (b.S3 == nil || !s.S3Enabled) && (b.Files == nil || s.TelegramLabelID == 0):
		wait = DocWaitNoPlace
	}
	if wait != "" {
		for _, d := range docs {
			if err := q.Queue.BackupFailed(ctx, d.ID, wait, now.Add(docWaitRetry), false); err != nil {
				return 0, err
			}
		}
		return 0, nil
	}
	recipient, err := age.ParseX25519Recipient(s.PublicKey) //nolint:staticcheck // SA1019: admins hold X25519 keys; post-quantum keys are a separate change
	if err != nil {
		return 0, fmt.Errorf("public key: %w", err)
	}
	done := 0
	for _, d := range docs {
		name := q.Name(d)
		dest, err := b.one(ctx, d, name, recipient, s)
		if err != nil {
			next := now.Add(min(docRetryFirst<<min(d.BackupAttempts, 20), docRetryMax))
			b.Log.Warn("file not backed up", "file", name, "to", dest, "err", err, "retry", next)
			if ferr := q.Queue.BackupFailed(ctx, d.ID, dest+": "+err.Error(), next, true); ferr != nil {
				return done, ferr
			}
			continue
		}
		if err := q.Queue.BackupDone(ctx, d.ID, dest, name, b.Now()); err != nil {
			return done, err
		}
		done++
		b.Log.Info("file backed up", "file", name, "to", dest)
	}
	return done, nil
}

// one encrypts a document and sends it to its place; it returns the place's name.
func (b *DocumentBackup) one(ctx context.Context, d domain.Document, name string, r age.Recipient, s domain.BackupSettings) (string, error) {
	dest := telegramDest
	if b.S3 != nil && s.S3Enabled {
		dest = "s3"
	}
	f, err := b.Store.Open(d.StoredName)
	if err != nil {
		return dest, err
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, r)
	if err == nil {
		_, err = io.Copy(w, f)
	}
	_ = f.Close()
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		return dest, fmt.Errorf("encrypt: %w", err)
	}
	if dest == "s3" {
		return dest, b.S3.PutObject(ctx, DocumentsPrefix+name, buf.Bytes())
	}
	data := buf.Bytes()
	_, err = b.Files.Send(ctx, s.TelegramLabelID, name, int64(len(data)), func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	})
	return dest, err
}

// Remove deletes a deleted document's S3 copy. A copy in Telegram cannot be removed by the bot; the
// admin deletes it there by hand (the audit names the file).
func (b *DocumentBackup) Remove(ctx context.Context, d domain.Document) error {
	if d.BackupDest != "s3" {
		return nil
	}
	if b.S3 == nil {
		return errors.New("S3 storage is not set up any more")
	}
	return b.S3.RemoveObject(ctx, DocumentsPrefix+d.BackupName)
}
