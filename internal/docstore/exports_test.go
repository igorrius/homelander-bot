package docstore_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestExportsLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "exports")
	s := docstore.NewExports(dir)
	if err := s.Clean(nil); err != nil {
		t.Fatalf("clean of a missing folder: %v", err)
	}
	f, err := s.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(7); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open before commit: %v", err)
	}
	_, _ = io.WriteString(f, "zip bytes")
	size, err := f.Commit()
	if err != nil || size != 9 {
		t.Fatalf("commit = %d, %v", size, err)
	}
	if di, _ := os.Stat(dir); di.Mode().Perm() != 0o700 {
		t.Errorf("folder mode = %v", di.Mode())
	}
	r, err := s.Open(7)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	_ = r.Close()
	if string(b) != "zip bytes" || r.ModTime().IsZero() {
		t.Errorf("read %q", b)
	}
	g, _ := s.Create(8)
	g.Abort()
	h, _ := s.Create(9) // left half written
	_, _ = io.WriteString(h, "half")
	if err := s.Clean(map[int64]bool{7: true}); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "export-7.zip" {
		t.Errorf("after clean: %v", entries)
	}
	if err := s.Remove(7); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(7); err != nil {
		t.Errorf("second remove: %v", err)
	}
}
