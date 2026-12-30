// Package docstore keeps the file store's bytes (#499): in a folder on the server's volume (DOCUMENTS_DIR), next to the
// database but outside it, so the database backup stays small, or in S3 when it is connected (#441).
package docstore

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Dir is a folder of document files. Names are made by domain.StoredFileName (f<id>-…); files from before the one
// file store keep their kinds' names (<id>-…, p…, q…, r…, s…). Any other name is refused, so nothing outside the
// folder can be reached. With Crypt, files may be sealed (see crypt.go): a file's own first bytes
// say whether it is, so a folder half way through turning encryption on or off is read correctly.
//
// With a Remote (S3) in use, new files go there instead of the folder (sealed the same way) and Move takes the
// folder's files over; without it, Move brings them back. A file is read from wherever it is, so the store works
// while files move.
type Dir struct {
	path  string
	Crypt *Crypt
	// mu keeps a conversion or a move from writing back a file that was removed or replaced meanwhile.
	mu sync.Mutex

	remote    Remote
	useRemote atomic.Bool
	// heads remembers the first bytes of the files in S3 (see remoteHeads).
	headsMu sync.Mutex
	heads   map[string]remoteHead
}

var _ domain.DocumentStore = (*Dir)(nil)

// New returns the store in dir; the folder is made on the first write.
func New(dir string) *Dir { return &Dir{path: dir} }

// QuarantineDir is the sub-folder unreadable files are moved to (see Quarantine).
const QuarantineDir = "quarantine"

// Path is the folder.
func (d *Dir) Path() string { return d.path }

// Property's documents are "<id>-<sha>.<ext>", the projects' files "p<id>-<sha>.<ext>", the questionnaires' "q<id>-<sha>.<ext>", the requests' "r…" and the signatures module's "s…" (with .p7s, .xml, .asice and .asics signatures).
// The one file store (#499) names its files "f<id>-<sha>.<ext>".
var validName = regexp.MustCompile(`^[fpqrs]?[0-9]+-[0-9a-f]{16}\.(pdf|jpg|png|webp|p7s|xml|asice|asics|docx|xlsx)$`)

func (d *Dir) file(name string) (string, error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("document file name %q: %w", name, domain.ErrNotFound)
	}
	return filepath.Join(d.path, name), nil
}

// Put writes a file atomically (in the folder: a temporary file, synced, then renamed), in S3 while it is in use. It is
// sealed while encryption is on.
func (d *Dir) Put(name string, data []byte) error {
	path, err := d.file(name)
	if err != nil {
		return err
	}
	if d.Crypt.Encrypting() {
		data = d.Crypt.seal(name, data)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.inRemote() {
		return d.remotePut(name, data)
	}
	return d.write(path, data)
}

func (d *Dir) write(path string, data []byte) error {
	if err := os.MkdirAll(d.path, 0o700); err != nil {
		return fmt.Errorf("documents folder: %w", err)
	}
	tmp, err := os.CreateTemp(d.path, ".upload-*")
	if err != nil {
		return fmt.Errorf("write document: %w", err)
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write document: %w", err)
	}
	return nil
}

// Open opens a file, decrypting a sealed one; a missing one is domain.ErrNotFound, one sealed with a key the server
// does not have is ErrUnknownKey.
func (d *Dir) Open(name string) (io.ReadCloser, error) {
	data, err := d.read(name)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// raw returns a file's bytes as kept, from the folder or else from S3, and whether they came from S3.
func (d *Dir) raw(name string) ([]byte, bool, error) {
	path, err := d.file(name)
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) && d.remote != nil {
		data, err = d.remoteRead(name)
		return data, true, err
	}
	return data, false, err
}

// read returns a file's plain bytes.
func (d *Dir) read(name string) ([]byte, error) {
	raw, _, err := d.raw(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("document file %s is missing (restore the documents): %w", name, domain.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	switch d.Crypt.stateOf(raw) {
	case statePlain:
		return raw, nil
	case stateUnknown:
		return nil, fmt.Errorf("document file %s: %w", name, ErrUnknownKey)
	}
	return d.Crypt.unseal(name, raw)
}

// Remove deletes a file, wherever it is; a missing one is not an error.
func (d *Dir) Remove(name string) error {
	path, err := d.file(name)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if d.remote != nil {
		return d.remoteRemove(name)
	}
	return nil
}

// Exists reports whether the file is there, in the folder or in S3.
func (d *Dir) Exists(name string) bool {
	path, err := d.file(name)
	if err != nil {
		return false
	}
	if _, err = os.Stat(path); err == nil {
		return true
	}
	if d.remote == nil {
		return false
	}
	ok, err := d.remoteExists(name)
	return err == nil && ok
}
