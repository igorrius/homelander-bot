package kep

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func testCRL(t *testing.T, next time.Time) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCRLSign | x509.KeyUsageCertSign, IsCA: true,
		BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
		ThisUpdate: time.Now().Add(-time.Minute), NextUpdate: next}, ca, key)
	if err != nil {
		t.Fatal(err)
	}
	return crl
}

func TestCRLNextUpdate(t *testing.T) {
	next := time.Now().Add(2 * time.Hour).Truncate(time.Second).UTC()
	got, ok := crlNextUpdate(testCRL(t, next))
	if !ok || !got.Equal(next) {
		t.Fatalf("%v %v, want %v", got, ok, next)
	}
	if _, ok := crlNextUpdate([]byte("<xml/>")); ok {
		t.Fatal("not a CRL")
	}
}

func TestCRLTransportServesFromDisk(t *testing.T) {
	var hits atomic.Int32
	body := testCRL(t, time.Now().Add(time.Hour))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	now := time.Now()
	cache := &diskCache{dir: t.TempDir(), now: func() time.Time { return now }}
	c := &http.Client{Transport: &crlTransport{next: http.DefaultTransport, cache: cache}}
	get := func() []byte {
		res, err := c.Get(srv.URL + "/ca.crl")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return b
	}
	for range 3 {
		if string(get()) != string(body) {
			t.Fatal("body differs")
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("downloaded %d times, want once", hits.Load())
	}
	now = now.Add(2 * time.Hour) // past nextUpdate: downloaded again
	get()
	if hits.Load() != 2 {
		t.Fatalf("downloaded %d times after nextUpdate, want twice", hits.Load())
	}
}

func TestLazySleepsWhenIdle(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler()) // no trusted list: checks end "try again"
	defer srv.Close()
	l := NewLazy(context.Background(), Options{Offline: true, TrustListURL: srv.URL, Idle: 100 * time.Millisecond,
		CacheDir: t.TempDir(), TrustListSigners: [][]byte{}})
	if l.Running() {
		t.Fatal("running before the first check")
	}
	doc := read(t, "test-fox.txt")
	if _, err := l.VerifySignature(context.Background(), read(t, "bes-detached.p7s"), doc); err != nil {
		t.Fatal(err)
	}
	if !l.Running() {
		t.Fatal("not running after a check")
	}
	deadline := time.Now().Add(5 * time.Second)
	for l.Running() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if l.Running() {
		t.Fatal("still running while idle")
	}
	// The next check starts it again.
	if _, err := l.VerifySignature(context.Background(), read(t, "bes-detached.p7s"), doc); err != nil {
		t.Fatal(err)
	}
	if l.starts != 2 {
		t.Fatalf("started %d times", l.starts)
	}
}

func TestCachePrune(t *testing.T) {
	dir := t.TempDir()
	c := &diskCache{dir: dir, now: time.Now}
	c.write("crl", "http://old", []byte("old"))
	c.write("crl", "http://new", []byte("new"))
	sub := filepath.Join(dir, "wasm", "wazero-v0")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(sub, "code")
	if err := os.WriteFile(stale, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-cacheMaxAge - time.Hour)
	for _, p := range []string{c.path("crl", "http://old"), stale} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	c.prune()
	if _, _, ok := c.read("crl", "http://old"); ok {
		t.Fatal("old list kept")
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("old compiled code kept")
	}
	if _, _, ok := c.read("crl", "http://new"); !ok {
		t.Fatal("fresh list removed")
	}
}
