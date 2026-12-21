package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// DocumentRestore brings documents back into the store from their encrypted copies: from S3, or from a folder
// (the files downloaded from the Telegram backup chat, e.g. a Telegram Desktop export; sub-folders are searched).
type DocumentRestore struct {
	Store RestoreStore
	// S3 is used when Folder is empty.
	S3     ObjectStore
	Folder string
	// Identity is the content of the age private key file.
	Identity string
	// Out gets one line per document that could not be restored; may be nil.
	Out io.Writer
}

// RestoreStore is the documents folder a restore writes to (docstore.Dir).
type RestoreStore interface {
	domain.DocumentStore
	// Readable says whether a file is there and opens with the documents keys the server has.
	Readable(name string) bool
	// Quarantine moves an unreadable file aside, keeping it.
	Quarantine(name string, now time.Time) error
}

// RestoreReport counts what a document restore did. Quarantined counts files that were there but sealed with a
// documents key the server does not have: moved aside and restored like missing ones.
type RestoreReport struct {
	Restored, Present, Missing, Failed, Quarantined int
}

// Problems is the number of documents that are still not on the volume.
func (r RestoreReport) Problems() int { return r.Missing + r.Failed }

// Run restores every document of docs whose file is not in the store. A document whose copy is not found is
// Missing; one whose copy does not decrypt or does not match its checksum is Failed. A readable file already there
// is never touched; one encrypted with a lost documents key is moved to the quarantine folder first.
func (r DocumentRestore) Run(ctx context.Context, docs []domain.Document) (RestoreReport, error) {
	var rep RestoreReport
	ids, err := age.ParseIdentities(strings.NewReader(r.Identity))
	if err != nil {
		return rep, fmt.Errorf("private key: %w", err)
	}
	var found map[string]string
	if r.Folder != "" {
		if found, err = indexFolder(r.Folder); err != nil {
			return rep, err
		}
	} else if r.S3 == nil {
		return rep, errors.New("documents: give a folder, or set up the BACKUP_S3_* variables")
	}
	say := func(format string, args ...any) {
		if r.Out != nil {
			_, _ = fmt.Fprintf(r.Out, format+"\n", args...)
		}
	}
	tmp, err := os.MkdirTemp("", "homelander-docs-")
	if err != nil {
		return rep, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for _, d := range docs {
		if d.StoredName == "" || r.Store.Readable(d.StoredName) {
			rep.Present++
			continue
		}
		if r.Store.Exists(d.StoredName) {
			if err := r.Store.Quarantine(d.StoredName, time.Now()); err != nil {
				rep.Failed++
				say("failed   %s (document %d, %s): cannot move the unreadable file aside: %v", d.StoredName, d.ID, d.FileName, err)
				continue
			}
			rep.Quarantined++
			say("moved    %s (document %d, %s) to the quarantine folder: encrypted with a documents key the server does not have",
				d.StoredName, d.ID, d.FileName)
		}
		// A file's copy has the name it was backed up under (files from before the one store keep their kind's names).
		name := d.BackupName
		if name == "" {
			name = domain.FileBackupName(d)
		}
		var src string
		if r.Folder != "" {
			if src = found[name]; src == "" {
				rep.Missing++
				say("missing  %s (document %d, %s)", name, d.ID, d.FileName)
				continue
			}
		} else {
			src = filepath.Join(tmp, name)
			if err := r.S3.GetObject(ctx, DocumentsPrefix+name, src); err != nil {
				rep.Missing++
				say("missing  %s (document %d, %s): %v", name, d.ID, d.FileName, err)
				continue
			}
		}
		data, err := decryptFile(src, ids)
		if err == nil {
			sum := sha256.Sum256(data)
			if hex.EncodeToString(sum[:]) != d.SHA256 {
				err = errors.New("the checksum does not match")
			}
		}
		if err == nil {
			err = r.Store.Put(d.StoredName, data)
		}
		if err != nil {
			rep.Failed++
			say("failed   %s (document %d, %s): %v", name, d.ID, d.FileName, err)
			continue
		}
		rep.Restored++
	}
	return rep, nil
}

// indexFolder maps the document copies' names in dir (and below) to their paths.
func indexFolder(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() && (strings.HasPrefix(e.Name(), "homelander-doc-") || strings.HasPrefix(e.Name(), "homelander-pfile-") ||
			strings.HasPrefix(e.Name(), "homelander-qfile-") || strings.HasPrefix(e.Name(), "homelander-rfile-") ||
			strings.HasPrefix(e.Name(), "homelander-sfile-") || strings.HasPrefix(e.Name(), "homelander-file-")) &&
			strings.HasSuffix(e.Name(), ".age") {
			out[e.Name()] = path
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("documents folder: %w", err)
	}
	return out, nil
}

func decryptFile(path string, ids []age.Identity) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	r, err := age.Decrypt(bytes.NewReader(raw), ids...)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return io.ReadAll(io.LimitReader(r, domain.MaxDocumentSize+1))
}
