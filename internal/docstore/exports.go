package docstore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Exports is the folder of the register exports prepared in the background (design §10.5): "exports" next to the
// database on the volume, never served by the web server. A file is "export-<id>.zip", written as
// "export-<id>.zip.part" and renamed when complete.
type Exports struct{ path string }

var _ domain.ExportFiles = (*Exports)(nil)

// NewExports returns the exports folder dir; it is made on the first write.
func NewExports(dir string) *Exports { return &Exports{path: dir} }

// Path is the folder.
func (e *Exports) Path() string { return e.path }

var exportName = regexp.MustCompile(`^export-([0-9]+)\.zip(\.part)?$`)

func (e *Exports) file(id int64) string {
	return filepath.Join(e.path, "export-"+strconv.FormatInt(id, 10)+".zip")
}

type exportFile struct {
	*os.File
	final string
}

// Commit syncs the file and makes it the export's file.
func (f *exportFile) Commit() (int64, error) {
	err := f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), f.final)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return 0, fmt.Errorf("write export: %w", err)
	}
	fi, err := os.Stat(f.final)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// Abort throws the partial file away.
func (f *exportFile) Abort() {
	_ = f.Close()
	_ = os.Remove(f.Name())
}

// Create starts the export's file (readable by the server's user only).
func (e *Exports) Create(id int64) (domain.ExportFile, error) {
	if err := os.MkdirAll(e.path, 0o700); err != nil {
		return nil, fmt.Errorf("exports folder: %w", err)
	}
	final := e.file(id)
	f, err := os.OpenFile(filepath.Clean(final+".part"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("write export: %w", err)
	}
	return &exportFile{File: f, final: final}, nil
}

type exportReader struct {
	*os.File
	mod time.Time
}

func (r exportReader) ModTime() time.Time { return r.mod }

// Open opens a committed export; a missing one is domain.ErrNotFound.
func (e *Exports) Open(id int64) (domain.ExportReader, error) {
	f, err := os.Open(e.file(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("export %d: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return exportReader{File: f, mod: fi.ModTime()}, nil
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Remove deletes the export's file and any partial one.
func (e *Exports) Remove(id int64) error {
	if err := removeFile(e.file(id)); err != nil {
		return err
	}
	return removeFile(e.file(id) + ".part")
}

// Clean removes the export files whose id is not kept, partial ones too. Other files are left alone.
func (e *Exports) Clean(keep map[int64]bool) error {
	entries, err := os.ReadDir(e.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, de := range entries {
		m := exportName.FindStringSubmatch(de.Name())
		if m == nil || de.IsDir() {
			continue
		}
		id, _ := strconv.ParseInt(m[1], 10, 64)
		if keep[id] { // a ready export, or one still being written
			continue
		}
		errs = append(errs, removeFile(filepath.Join(e.path, de.Name())))
	}
	return errors.Join(errs...)
}
