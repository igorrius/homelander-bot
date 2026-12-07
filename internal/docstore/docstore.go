// Package docstore keeps the property module's document files and the projects module's files in a folder on the server's volume
// (DOCUMENTS_DIR), next to the database but outside it, so the database backup stays small.
package docstore

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Dir is a folder of document files. Names are made by domain.StoredDocumentName and domain.StoredProjectFileName;
// any other is refused, so
// nothing outside the folder can be reached.
type Dir struct{ path string }

var _ domain.DocumentStore = (*Dir)(nil)

// New returns the store in dir; the folder is made on the first write.
func New(dir string) *Dir { return &Dir{path: dir} }

// Path is the folder.
func (d *Dir) Path() string { return d.path }

// Property's documents are "<id>-<sha>.<ext>", the projects' files "p<id>-<sha>.<ext>", the questionnaires' "q<id>-<sha>.<ext>".
var validName = regexp.MustCompile(`^[pq]?[0-9]+-[0-9a-f]{16}\.(pdf|jpg|png|webp)$`)

func (d *Dir) file(name string) (string, error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("document file name %q: %w", name, domain.ErrNotFound)
	}
	return filepath.Join(d.path, name), nil
}

// Put writes a file atomically: a temporary file in the folder, synced, then renamed.
func (d *Dir) Put(name string, data []byte) error {
	path, err := d.file(name)
	if err != nil {
		return err
	}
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

// Open opens a file; a missing one is domain.ErrNotFound.
func (d *Dir) Open(name string) (io.ReadCloser, error) {
	path, err := d.file(name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("document file %s is missing (restore the documents): %w", name, domain.ErrNotFound)
	}
	return f, err
}

// Remove deletes a file; a missing one is not an error.
func (d *Dir) Remove(name string) error {
	path, err := d.file(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Exists reports whether the file is there.
func (d *Dir) Exists(name string) bool {
	path, err := d.file(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}
