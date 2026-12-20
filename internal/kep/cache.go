package kep

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/crypto/cryptobyte"
	cbasn1 "golang.org/x/crypto/cryptobyte/asn1"
)

// diskCache keeps the revocation lists and the trusted list in files, so an engine that went to sleep starts again
// without downloading them: a provider's full CRL can be tens of megabytes and is issued about once a week.
type diskCache struct {
	dir string
	now func() time.Time
}

// maxCRL bounds one cached revocation list.
const maxCRL = 64 << 20

func (c *diskCache) path(kind, key string) string {
	h := sha256.Sum256([]byte(key))
	return filepath.Join(c.dir, kind+"-"+hex.EncodeToString(h[:12]))
}

func (c *diskCache) read(kind, key string) ([]byte, time.Time, bool) {
	p := c.path(kind, key)
	st, err := os.Stat(p)
	if err != nil || st.Size() > maxCRL {
		return nil, time.Time{}, false
	}
	b, err := os.ReadFile(p) //nolint:gosec // G304: the name is a hash in our own cache folder
	if err != nil {
		return nil, time.Time{}, false
	}
	return b, st.ModTime(), true
}

// write stores a file atomically (a crash never leaves half a list).
func (c *diskCache) write(kind, key string, b []byte) {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), c.path(kind, key)) != nil {
		_ = os.Remove(tmp.Name())
	}
}

// cacheMaxAge: a cached file older than this is removed when the engine starts. A revocation list in use is
// rewritten every few days at most and the trusted list twice a day; what is left behind is a list no certificate
// points to any more, or the compiled engine of an older version (a few megabytes each). The current engine's code,
// if removed, is compiled and written again at the next start.
const cacheMaxAge = 30 * 24 * time.Hour

// prune removes the cached files older than cacheMaxAge, the compiled engine's included.
func (c *diskCache) prune() {
	root, err := os.OpenRoot(c.dir) // nothing outside the cache folder is touched, even through a link
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	cutoff := c.now().Add(-cacheMaxAge)
	_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // a file that cannot be read is skipped
		}
		if info, err := d.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = root.Remove(p)
		}
		return nil
	})
}

// crlTransport answers a revocation list's download from the disk while the cached list is not past its next
// update, and keeps every list it downloads. Everything else (OCSP, time-stamps) goes to the network.
type crlTransport struct {
	next  http.RoundTripper
	cache *diskCache
}

func (t *crlTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return t.next.RoundTrip(req)
	}
	key := req.URL.String()
	if b, _, ok := t.cache.read("crl", key); ok {
		if next, ok := crlNextUpdate(b); ok && t.cache.now().Before(next) {
			return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
				Header:        http.Header{"Content-Type": {"application/pkix-crl"}, "Content-Length": {strconv.Itoa(len(b))}},
				Body:          io.NopCloser(bytes.NewReader(b)),
				ContentLength: int64(len(b)), Request: req}, nil
		}
	}
	res, err := t.next.RoundTrip(req)
	if err != nil || res.StatusCode != http.StatusOK || res.ContentLength > maxCRL {
		return res, err // a list too large is refused by its reader, unread
	}
	b, err := readBody(res, maxCRL+1)
	_ = res.Body.Close()
	if err != nil {
		return nil, err
	}
	if len(b) <= maxCRL {
		if _, ok := crlNextUpdate(b); ok { // only a revocation list is kept
			t.cache.write("crl", key, b)
		}
	}
	res.Body = io.NopCloser(bytes.NewReader(b))
	res.ContentLength = int64(len(b))
	return res, nil
}

// crlNextUpdate reads a DER revocation list's nextUpdate (RFC 5280 §5.1) without parsing its entries.
func crlNextUpdate(der []byte) (time.Time, bool) {
	s := cryptobyte.String(der)
	var list, tbs cryptobyte.String
	if !s.ReadASN1(&list, cbasn1.SEQUENCE) || !list.ReadASN1(&tbs, cbasn1.SEQUENCE) {
		return time.Time{}, false
	}
	if tbs.PeekASN1Tag(cbasn1.INTEGER) && !tbs.SkipASN1(cbasn1.INTEGER) { // version
		return time.Time{}, false
	}
	if !tbs.SkipASN1(cbasn1.SEQUENCE) { // signature
		return time.Time{}, false
	}
	if !tbs.SkipASN1(cbasn1.SEQUENCE) { // issuer
		return time.Time{}, false
	}
	var this time.Time
	if !readTime(&tbs, &this) {
		return time.Time{}, false
	}
	var next time.Time
	if !readTime(&tbs, &next) {
		return time.Time{}, false // no nextUpdate: never served from the cache
	}
	return next, true
}

func readTime(s *cryptobyte.String, t *time.Time) bool {
	switch {
	case s.PeekASN1Tag(cbasn1.UTCTime):
		return s.ReadASN1UTCTime(t)
	case s.PeekASN1Tag(cbasn1.GeneralizedTime):
		return s.ReadASN1GeneralizedTime(t)
	}
	return false
}

// readBody reads at most limit bytes of a response. With a known length it reads into a buffer of exactly that
// size: a list of tens of megabytes read into a growing buffer would take up to twice its size meanwhile.
func readBody(res *http.Response, limit int64) ([]byte, error) {
	if res.ContentLength < 0 || res.ContentLength > limit {
		return io.ReadAll(io.LimitReader(res.Body, limit))
	}
	b := make([]byte, res.ContentLength)
	if _, err := io.ReadFull(res.Body, b); err != nil {
		return nil, err
	}
	return b, nil
}
