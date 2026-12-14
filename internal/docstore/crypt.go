package docstore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// A sealed file is the plain file encrypted with its own random data key (AES-256-GCM), in chunks of chunkSize so a
// part of it can be read without the rest (a resumed download). The data key is wrapped by the documents key
// (DOCUMENTS_KEY). Layout:
//
//	magic "HLSEAL" | version 1 | key id (8) | wrap nonce (12) | wrapped data key (32+16) | nonce prefix (8) | chunks
//
// Each chunk is sealed with the nonce "prefix | chunk index (uint32)" and, as additional data, the header, the file's
// name and whether it is the last chunk; so chunks cannot be reordered, cut off, or moved to another file.
const (
	sealMagic   = "HLSEAL"
	sealVersion = 1
	keyIDLen    = 8
	headerLen   = len(sealMagic) + 1 + keyIDLen + 12 + 32 + 16 + 8
	chunkSize   = 64 << 10
	tagLen      = 16
)

// ErrUnknownKey is a sealed file whose key is not among the documents keys set: the key was lost or changed.
var ErrUnknownKey = errors.New("the file is encrypted with a documents key the server does not have")

// Key is a documents key: 32 random bytes, written as 64 hex digits.
type Key struct {
	k  [32]byte
	id [keyIDLen]byte
}

// ParseKey reads a key of 64 hex digits.
func ParseKey(s string) (*Key, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil || len(raw) != 32 {
		return nil, errors.New("a documents key is 64 hex digits (openssl rand -hex 32)")
	}
	k := &Key{}
	copy(k.k[:], raw)
	m := hmac.New(sha256.New, k.k[:])
	m.Write([]byte("homelander documents key id"))
	copy(k.id[:], m.Sum(nil))
	return k, nil
}

// GenerateKey returns a new random key, as 64 hex digits.
func GenerateKey() string { return domain.NewDocumentsKey() }

// ID names the key without revealing it: 16 hex digits.
func (k *Key) ID() string { return hex.EncodeToString(k.id[:]) }

func (k *Key) aead() cipher.AEAD { return newGCM(k.k[:]) }

func newGCM(key []byte) cipher.AEAD {
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // the key is always 32 bytes
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return g
}

// Crypt is the documents' encryption shared by the documents folder and the exports folder: the current key, an
// older one still readable, and whether new files are written sealed.
type Crypt struct {
	current  *Key
	previous *Key
	on       atomic.Bool
}

// NewCrypt returns the encryption with the current key (nil: none set) and an older key files may still be sealed
// with (nil: none).
func NewCrypt(current, previous *Key) *Crypt { return &Crypt{current: current, previous: previous} }

// KeyID is the current key's id; "" without a key.
func (c *Crypt) KeyID() string {
	if c == nil || c.current == nil {
		return ""
	}
	return c.current.ID()
}

// SetEncrypt turns sealing of new files on or off. Without a key it stays off.
func (c *Crypt) SetEncrypt(on bool) {
	if c != nil {
		c.on.Store(on && c.current != nil)
	}
}

// Encrypting says whether new files are sealed.
func (c *Crypt) Encrypting() bool { return c != nil && c.on.Load() }

func (c *Crypt) key(id []byte) *Key {
	if c == nil {
		return nil
	}
	for _, k := range []*Key{c.current, c.previous} {
		if k != nil && bytes.Equal(k.id[:], id) {
			return k
		}
	}
	return nil
}

// fileState is what a file's first bytes say about it.
type fileState int

const (
	statePlain    fileState = iota
	stateCurrent            // sealed with the current key
	statePrevious           // sealed with the previous key
	stateUnknown            // sealed with a key the server does not have
)

func (c *Crypt) stateOf(head []byte) fileState {
	if len(head) < headerLen || string(head[:len(sealMagic)]) != sealMagic {
		return statePlain
	}
	id := head[len(sealMagic)+1 : len(sealMagic)+1+keyIDLen]
	switch k := c.key(id); {
	case k == nil:
		return stateUnknown
	case k == c.current:
		return stateCurrent
	default:
		return statePrevious
	}
}

// header makes a new file's header and its data cipher, sealed for name with the current key.
func (c *Crypt) header() ([]byte, cipher.AEAD) {
	k := c.current
	var dataKey [32]byte
	h := make([]byte, 0, headerLen)
	h = append(h, sealMagic...)
	h = append(h, sealVersion)
	h = append(h, k.id[:]...)
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	if _, err := rand.Read(dataKey[:]); err != nil {
		panic(err)
	}
	h = append(h, nonce...)
	h = k.aead().Seal(h, nonce, dataKey[:], h[:len(sealMagic)+1+keyIDLen])
	prefix := make([]byte, 8)
	if _, err := rand.Read(prefix); err != nil {
		panic(err)
	}
	h = append(h, prefix...)
	return h, newGCM(dataKey[:])
}

// openHeader checks a sealed file's header and returns its data cipher.
func (c *Crypt) openHeader(h []byte) (cipher.AEAD, error) {
	if len(h) < headerLen || string(h[:len(sealMagic)]) != sealMagic {
		return nil, errors.New("not a sealed file")
	}
	if h[len(sealMagic)] != sealVersion {
		return nil, fmt.Errorf("sealed file version %d is not known", h[len(sealMagic)])
	}
	idEnd := len(sealMagic) + 1 + keyIDLen
	k := c.key(h[len(sealMagic)+1 : idEnd])
	if k == nil {
		return nil, ErrUnknownKey
	}
	nonce := h[idEnd : idEnd+12]
	dataKey, err := k.aead().Open(nil, nonce, h[idEnd+12:idEnd+12+32+tagLen], h[:idEnd])
	if err != nil {
		return nil, errors.New("the file's key does not open: the file is damaged")
	}
	return newGCM(dataKey), nil
}

func chunkNonce(h []byte, i uint32) []byte {
	n := make([]byte, 12)
	copy(n, h[headerLen-8:headerLen])
	binary.BigEndian.PutUint32(n[8:], i)
	return n
}

func chunkAD(h []byte, name string, last bool) []byte {
	ad := make([]byte, 0, len(h)+len(name)+1)
	ad = append(append(ad, h...), name...)
	if last {
		return append(ad, 1)
	}
	return append(ad, 0)
}

// seal encrypts a whole file named name.
func (c *Crypt) seal(name string, plain []byte) []byte {
	var out bytes.Buffer
	w := c.newSealWriter(&out, name)
	_, _ = w.Write(plain)
	_ = w.Close()
	return out.Bytes()
}

// sealWriter seals what is written to it, a chunk at a time; Close writes the last chunk.
type sealWriter struct {
	w       io.Writer
	h       []byte
	g       cipher.AEAD
	name    string
	buf     []byte
	index   uint32
	n       int64
	started bool
	err     error
}

func (c *Crypt) newSealWriter(w io.Writer, name string) *sealWriter {
	h, g := c.header()
	return &sealWriter{w: w, h: h, g: g, name: name, buf: make([]byte, 0, chunkSize)}
}

func (s *sealWriter) Write(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	if err := s.start(); err != nil {
		return 0, err
	}
	written := 0
	for len(p) > 0 {
		// A full chunk is written only once more data follows, so the last chunk is always the one Close writes.
		if len(s.buf) == chunkSize {
			if s.err = s.flush(false); s.err != nil {
				return written, s.err
			}
		}
		n := min(chunkSize-len(s.buf), len(p))
		s.buf = append(s.buf, p[:n]...)
		p, written, s.n = p[n:], written+n, s.n+int64(n)
	}
	return written, nil
}

func (s *sealWriter) flush(last bool) error {
	out := s.g.Seal(nil, chunkNonce(s.h, s.index), s.buf, chunkAD(s.h, s.name, last))
	s.index++
	s.buf = s.buf[:0]
	_, err := s.w.Write(out)
	return err
}

func (s *sealWriter) start() error {
	if !s.started {
		s.started = true
		_, s.err = s.w.Write(s.h)
	}
	return s.err
}

var errSealClosed = errors.New("sealed file closed")

// Close writes the last chunk (possibly empty).
func (s *sealWriter) Close() error {
	if err := s.start(); err != nil {
		return err
	}
	if err := s.flush(true); err != nil {
		s.err = err
		return err
	}
	s.err = errSealClosed
	return nil
}

// sealedReader reads a sealed file's plain bytes; it can seek.
type sealedReader struct {
	r      io.ReaderAt
	h      []byte
	g      cipher.AEAD
	name   string
	size   int64 // plain size
	chunks int64
	pos    int64
	cur    int64 // index of the chunk in plain, -1: none
	plain  []byte
}

// openSealed opens a sealed file of total bytes read through r.
func (c *Crypt) openSealed(r io.ReaderAt, total int64, name string) (*sealedReader, error) {
	h := make([]byte, headerLen)
	if _, err := r.ReadAt(h, 0); err != nil {
		return nil, fmt.Errorf("read the file's header: %w", err)
	}
	g, err := c.openHeader(h)
	if err != nil {
		return nil, err
	}
	body := total - int64(headerLen)
	full := int64(chunkSize + tagLen)
	chunks := (body + full - 1) / full
	if chunks == 0 || body-(chunks-1)*full < tagLen {
		return nil, errors.New("the sealed file is cut short")
	}
	size := body - chunks*tagLen
	s := &sealedReader{r: r, h: h, g: g, name: name, size: size, chunks: chunks, cur: -1}
	// The last chunk is checked first: a file cut short at a chunk's end is caught on open, not at its end.
	if err := s.load(chunks - 1); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *sealedReader) load(i int64) error {
	if s.cur == i {
		return nil
	}
	full := int64(chunkSize + tagLen)
	off := int64(headerLen) + i*full
	n := full
	last := i == s.chunks-1
	if last {
		n = int64(headerLen) + s.size + s.chunks*tagLen - off
	}
	ct := make([]byte, n)
	if _, err := s.r.ReadAt(ct, off); err != nil && !(errors.Is(err, io.EOF) && last) {
		return err
	}
	p, err := s.g.Open(s.plain[:0], chunkNonce(s.h, uint32(i)), ct, chunkAD(s.h, s.name, last)) //nolint:gosec // at most 10 MB / 64 KB chunks for documents; exports are far below 2^32 chunks
	if err != nil {
		return fmt.Errorf("the file is damaged (chunk %d): %w", i, err)
	}
	s.plain, s.cur = p, i
	return nil
}

func (s *sealedReader) Read(p []byte) (int, error) {
	if s.pos >= s.size {
		return 0, io.EOF
	}
	i := s.pos / chunkSize
	if err := s.load(i); err != nil {
		return 0, err
	}
	n := copy(p, s.plain[s.pos-i*chunkSize:])
	s.pos += int64(n)
	return n, nil
}

func (s *sealedReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		offset += s.size
	default:
		return 0, errors.New("seek: bad whence")
	}
	if offset < 0 {
		return 0, errors.New("seek: negative position")
	}
	s.pos = offset
	return offset, nil
}

// unseal decrypts a whole sealed file named name.
func (c *Crypt) unseal(name string, data []byte) ([]byte, error) {
	r, err := c.openSealed(bytes.NewReader(data), int64(len(data)), name)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, r.size)
	buf := make([]byte, chunkSize)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
