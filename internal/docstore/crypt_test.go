package docstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mustKey(t *testing.T) *Key {
	t.Helper()
	k, err := ParseKey(GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func TestParseKey(t *testing.T) {
	for _, bad := range []string{"", "abc", GenerateKey()[:62], GenerateKey() + "00", "zz" + GenerateKey()[2:]} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) accepted", bad)
		}
	}
	s := GenerateKey()
	a, _ := ParseKey(s)
	b, _ := ParseKey(" " + s + "\n")
	if a.ID() != b.ID() || len(a.ID()) != 16 {
		t.Errorf("ids %q %q", a.ID(), b.ID())
	}
}

func TestSealRoundTrip(t *testing.T) {
	c := NewCrypt(mustKey(t), nil)
	for _, n := range []int{0, 1, chunkSize - 1, chunkSize, chunkSize + 1, 3*chunkSize + 17} {
		plain := randBytes(n)
		sealed := c.seal("7-0123456789abcdef.pdf", plain)
		if c.stateOf(sealed) != stateCurrent {
			t.Fatalf("%d: not sealed", n)
		}
		got, err := c.unseal("7-0123456789abcdef.pdf", sealed)
		if err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%d: %v, equal %v", n, err, bytes.Equal(got, plain))
		}
		// Another name, a flipped byte or a cut-off file does not open.
		if _, err := c.unseal("8-0123456789abcdef.pdf", sealed); err == nil {
			t.Errorf("%d: opened under another name", n)
		}
		bad := append([]byte{}, sealed...)
		bad[len(bad)-1] ^= 1
		if _, err := c.unseal("7-0123456789abcdef.pdf", bad); err == nil {
			t.Errorf("%d: tampered file opened", n)
		}
		if n > chunkSize {
			if _, err := c.unseal("7-0123456789abcdef.pdf", sealed[:headerLen+chunkSize+tagLen]); err == nil {
				t.Errorf("%d: cut-off file opened", n)
			}
		}
	}
}

func TestSealedSeek(t *testing.T) {
	c := NewCrypt(mustKey(t), nil)
	plain := randBytes(2*chunkSize + 100)
	sealed := c.seal("x", plain)
	r, err := c.openSealed(bytes.NewReader(sealed), int64(len(sealed)), "x")
	if err != nil {
		t.Fatal(err)
	}
	if end, _ := r.Seek(0, io.SeekEnd); end != int64(len(plain)) {
		t.Fatalf("size %d", end)
	}
	for _, off := range []int64{0, chunkSize - 3, chunkSize, 2*chunkSize + 50} {
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(io.LimitReader(r, 10))
		if err != nil || !bytes.Equal(got, plain[off:min(off+10, int64(len(plain)))]) {
			t.Errorf("at %d: %v", off, err)
		}
	}
}

func TestKeys(t *testing.T) {
	old, cur := mustKey(t), mustKey(t)
	sealedOld := NewCrypt(old, nil).seal("n", []byte("data"))
	both := NewCrypt(cur, old)
	if both.stateOf(sealedOld) != statePrevious {
		t.Fatal("previous key not recognised")
	}
	if got, err := both.unseal("n", sealedOld); err != nil || string(got) != "data" {
		t.Fatalf("previous key: %q %v", got, err)
	}
	only := NewCrypt(cur, nil)
	if only.stateOf(sealedOld) != stateUnknown {
		t.Fatal("unknown key not detected")
	}
	if _, err := only.unseal("n", sealedOld); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unknown key: %v", err)
	}
	var none *Crypt
	if none.stateOf(sealedOld) != stateUnknown || none.Encrypting() || none.KeyID() != "" {
		t.Fatal("nil crypt")
	}
	none.SetEncrypt(true) // no panic
	NewCrypt(nil, nil).SetEncrypt(true)
}

func TestDirEncryption(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	old, cur := mustKey(t), mustKey(t)
	d := New(dir)
	d.Crypt = NewCrypt(old, nil)
	plainName, oldName := "1-0123456789abcdef.pdf", "2-0123456789abcdef.png"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.Put(plainName, []byte("%PDF plain")))
	d.SetEncrypt(true)
	must(d.Put(oldName, []byte("png sealed with the old key")))
	raw, _ := os.ReadFile(filepath.Join(dir, oldName))
	if bytes.Contains(raw, []byte("png sealed")) {
		t.Fatal("stored in the clear")
	}

	// The key changes: the old one stays readable as the previous key.
	d.Crypt = NewCrypt(cur, old)
	d.SetEncrypt(true)
	st, err := d.EncryptionStats(ctx)
	must(err)
	if st.Plain != 1 || st.OldKey != 1 || st.Sealed != 0 || st.UnknownKey != 0 {
		t.Fatalf("stats = %+v", st)
	}
	changed := 0
	must(d.Convert(ctx, true, func() { changed++ }))
	st, _ = d.EncryptionStats(ctx)
	if changed != 2 || st.Sealed != 2 {
		t.Fatalf("after encrypt: %d changed, %+v", changed, st)
	}
	for name, want := range map[string]string{plainName: "%PDF plain", oldName: "png sealed with the old key"} {
		f, err := d.Open(name)
		must(err)
		got, _ := io.ReadAll(f)
		if string(got) != want {
			t.Errorf("%s = %q", name, got)
		}
	}

	// Without the key the files are unreadable, never rewritten, and can be moved aside.
	lost := New(dir)
	lost.Crypt = NewCrypt(mustKey(t), nil)
	if _, err := lost.Open(plainName); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("open with a lost key: %v", err)
	}
	must(lost.Convert(ctx, false, nil))
	if st, _ := lost.EncryptionStats(ctx); st.UnknownKey != 2 {
		t.Fatalf("lost stats = %+v", st)
	}
	if lost.Readable(plainName) || !d.Readable(plainName) {
		t.Fatal("Readable")
	}
	must(lost.Quarantine(plainName, time.Unix(100, 0)))
	if lost.Exists(plainName) {
		t.Fatal("still there after quarantine")
	}
	if _, err := os.Stat(filepath.Join(dir, QuarantineDir, plainName+".100")); err != nil {
		t.Fatal(err)
	}

	// Turning encryption off makes the files plain again.
	d.SetEncrypt(false)
	must(d.Convert(ctx, false, nil))
	raw, _ = os.ReadFile(filepath.Join(dir, oldName))
	if string(raw) != "png sealed with the old key" {
		t.Fatalf("not plain: %q", raw)
	}
	if err := New(dir).Convert(ctx, true, nil); err == nil {
		t.Fatal("encrypt without a key")
	}
}

func TestSealedExport(t *testing.T) {
	e := NewExports(t.TempDir())
	e.Crypt = NewCrypt(mustKey(t), nil)
	e.Crypt.SetEncrypt(true)
	f, err := e.Create(5)
	if err != nil {
		t.Fatal(err)
	}
	plain := randBytes(3*chunkSize + 5)
	if _, err := f.Write(plain[:1000]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(plain[1000:]); err != nil {
		t.Fatal(err)
	}
	size, err := f.Commit()
	if err != nil || size != int64(len(plain)) {
		t.Fatalf("commit %d %v", size, err)
	}
	r, err := e.Open(5)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := r.Seek(chunkSize+1, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(rest, plain[chunkSize+1:]) {
		t.Fatalf("read: %v", err)
	}
	// An export written before encryption was on still opens.
	e.Crypt.SetEncrypt(false)
	g, _ := e.Create(6)
	_, _ = g.Write([]byte("PK plain"))
	if _, err := g.Commit(); err != nil {
		t.Fatal(err)
	}
	r2, err := e.Open(6)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r2)
	_ = r2.Close()
	if string(b) != "PK plain" {
		t.Fatalf("plain export = %q", b)
	}
}
