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

const name = "7-0123456789abcdef.pdf"

func TestPutOpenRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "documents")
	s := docstore.New(dir)
	if s.Exists(name) {
		t.Fatal("exists before Put")
	}
	if err := s.Put(name, []byte("%PDF-1.4 sample")); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, name))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file = %v, %v", fi, err)
	}
	if di, _ := os.Stat(dir); di.Mode().Perm() != 0o700 {
		t.Errorf("folder mode = %v", di.Mode())
	}
	f, err := s.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(f)
	_ = f.Close()
	if string(body) != "%PDF-1.4 sample" {
		t.Errorf("body = %q", body)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("leftovers: %v", entries)
	}
	if err := s.Remove(name); err != nil || s.Exists(name) {
		t.Fatalf("Remove = %v", err)
	}
	if err := s.Remove(name); err != nil {
		t.Errorf("second Remove = %v", err)
	}
	if _, err := s.Open(name); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Open missing = %v", err)
	}
}

func TestRejectsBadNames(t *testing.T) {
	s := docstore.New(t.TempDir())
	for _, bad := range []string{"../x.pdf", "a.exe", "7-0123456789abcdef.pdf/../../etc", "", "7-XYZ.pdf"} {
		if err := s.Put(bad, []byte("x")); err == nil {
			t.Errorf("Put(%q) accepted", bad)
		}
		if _, err := s.Open(bad); err == nil {
			t.Errorf("Open(%q) accepted", bad)
		}
	}
}
