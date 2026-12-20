// Package kep checks Ukrainian qualified electronic signatures (КЕП) for the signatures module: CAdES files checked by
// UAPKI (github.com/igorrius/uapki-go, UAPKI compiled to WASM and run by wazero, no cgo) against the national trusted
// list of qualified providers, with OCSP and CRLs fetched as the certificates name them.
package kep

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	uapki "github.com/igorrius/uapki-go"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// DefaultTrustListURL is the national trusted list (ETSI TS 119 612) of qualified providers using DSTU algorithms,
// published by the Central Certification Authority (ЦЗО).
const DefaultTrustListURL = "https://czo.gov.ua/download/tl/TL-UA-DSTU.xml"

// trustListSigner is the certificate the Central Certification Authority signs the trusted list with: a list signed
// by anyone else is refused.
//
//go:embed czo-tl-signer.cer
var trustListSigner []byte

// maxTrustList bounds the trusted list's download.
const maxTrustList = 32 << 20

// Options configure a Verifier.
type Options struct {
	// TrustListURL is where the trusted list is fetched; "" is DefaultTrustListURL.
	TrustListURL string
	// TrustListSigners replace the embedded signer of the trusted list (tests).
	TrustListSigners [][]byte
	// HTTP fetches the trusted list and does UAPKI's OCSP and CRL requests; nil is uapki.NewHTTPClient, which refuses
	// private addresses (a certificate names the URLs).
	HTTP *http.Client
	// Offline: no OCSP or CRL requests (tests).
	Offline bool
	Log     *slog.Logger
	// CacheDir keeps downloaded revocation lists and the trusted list on disk ("": none), so a sleeping engine
	// starts again without downloading them.
	CacheDir string
	// Idle is how long the engine of a Lazy stays up with no checks before it stops and gives its memory back
	// (0: 10 minutes; negative: never).
	Idle time.Duration
}

// Verifier is a domain.SignatureVerifier backed by one UAPKI engine.
type Verifier struct {
	eng   *uapki.Engine
	http  *http.Client
	url   string
	log   *slog.Logger
	cache *diskCache

	offline bool
	now     func() time.Time

	mu     sync.RWMutex
	loaded *uapki.TrustList

	crlMu sync.Mutex
	crlOK map[[32]byte]time.Time // revocation lists whose signature was checked, until their nextUpdate
}

var _ domain.SignatureVerifier = (*Verifier)(nil)

// New starts the engine. The trusted list is loaded by Refresh; until it is, a chain is never trusted and checks end
// "try again later".
func New(ctx context.Context, opt Options) (*Verifier, error) {
	if opt.HTTP == nil {
		// A provider's full CRL can be tens of megabytes: give a slow link time to fetch it.
		opt.HTTP = uapki.NewHTTPClient(uapki.HTTPOptions{Timeout: 2 * time.Minute})
	}
	if opt.TrustListURL == "" {
		opt.TrustListURL = DefaultTrustListURL
	}
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	var cache *diskCache
	if opt.CacheDir != "" {
		cache = &diskCache{dir: opt.CacheDir, now: time.Now}
		cache.prune()
		c := *opt.HTTP
		next := c.Transport
		if next == nil {
			next = http.DefaultTransport
		}
		c.Transport = &crlTransport{next: next, cache: cache}
		opt.HTTP = &c
	}
	signers := opt.TrustListSigners
	if signers == nil && len(trustListSigner) > 0 {
		signers = [][]byte{trustListSigner}
	}
	b64 := make([]string, 0, len(signers))
	for _, c := range signers {
		b64 = append(b64, base64.StdEncoding.EncodeToString(c))
	}
	init := map[string]any{
		"trustListCache": map[string]any{"trustListSignerCerts": b64},
		// The signer's own certificate and its status are kept a while, so one signature's check does not ask the
		// provider again and again.
		"ocsp": map[string]any{"cacheTime": 30},
	}
	uo := uapki.Options{Offline: opt.Offline, HTTP: opt.HTTP, Init: init}
	if opt.CacheDir != "" {
		// The engine's compiled code: a restart after sleeping loads it instead of compiling (about a second of CPU).
		uo.CompilationCacheDir = filepath.Join(opt.CacheDir, "wasm")
	}
	eng, err := uapki.New(ctx, uo)
	if err != nil {
		return nil, fmt.Errorf("kep: start the engine: %w", err)
	}
	return &Verifier{eng: eng, http: opt.HTTP, url: opt.TrustListURL, log: opt.Log, cache: cache, offline: opt.Offline,
		now: time.Now}, nil
}

// Close stops the engine.
func (v *Verifier) Close(ctx context.Context) error { return v.eng.Close(ctx) }

// AddCerts adds certificates (intermediate CAs; tests add a whole chain).
func (v *Verifier) AddCerts(ctx context.Context, certs ...[]byte) error {
	return v.eng.AddCerts(ctx, certs...)
}

// TrustList is the trusted list in use, nil before the first one loads.
func (v *Verifier) TrustList() *uapki.TrustList {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.loaded
}

// Refresh downloads the trusted list and applies it (UAPKI checks it is signed by the list's signer and is not older
// than the one in use).
func (v *Verifier) Refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return err
	}
	res, err := v.http.Do(req)
	if err != nil {
		return fmt.Errorf("kep: trusted list: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("kep: trusted list: HTTP %d", res.StatusCode)
	}
	xml, err := io.ReadAll(io.LimitReader(res.Body, maxTrustList+1))
	if err != nil {
		return fmt.Errorf("kep: trusted list: %w", err)
	}
	if len(xml) > maxTrustList {
		return errors.New("kep: trusted list: too large")
	}
	if err := v.AddTrustList(ctx, xml); err != nil {
		return err
	}
	if v.cache != nil {
		v.cache.write("tl", v.url, xml)
	}
	return nil
}

// trustListFresh is how old a trusted list on the disk may be to be used instead of a download.
const trustListFresh = 12 * time.Hour

// loadTrustList applies the trusted list kept on the disk if it is fresh enough, else downloads it.
func (v *Verifier) loadTrustList(ctx context.Context) error {
	if v.cache != nil {
		if xml, at, ok := v.cache.read("tl", v.url); ok && time.Since(at) < trustListFresh {
			if err := v.AddTrustList(ctx, xml); err == nil {
				return nil
			}
		}
	}
	return v.Refresh(ctx)
}

// AddTrustList applies a trusted list's XML.
func (v *Verifier) AddTrustList(ctx context.Context, xml []byte) error {
	tl, err := v.eng.AddTrustList(ctx, xml)
	if err != nil {
		return fmt.Errorf("kep: trusted list: %w", err)
	}
	v.mu.Lock()
	v.loaded = tl
	v.mu.Unlock()
	v.log.Info("kep: trusted list loaded", "list", tl.ListID, "sequence", tl.SequenceNumber, "issued", tl.ListIssueDateTime,
		"nextUpdate", tl.NextUpdate, "providers", tl.CountProviders, "trustedCerts", tl.CountTrustedCerts)
	return nil
}

// ---- checking a signature ----

// chainCert is one certificate of the chain UAPKI built for a signature.
type chainCert struct {
	Entity     string `json:"entity"` // SIGNER, INTERMEDIATE, ROOT, TSP, OCSP, CRL
	Subject    string `json:"subjectCertId"`
	Issuer     string `json:"issuerCertId"`
	Trusted    bool   `json:"trusted"`
	Expired    bool   `json:"expired"` // at the signature's best proven time
	SelfSigned bool   `json:"selfSigned"`
}

type timeStamp struct {
	GenTime string `json:"genTime"`
}

// signatureInfo is UAPKI's answer for one signature checked with CHAIN validation.
type signatureInfo struct {
	Format          string      `json:"signatureFormat"`
	Status          string      `json:"status"` // TOTAL-VALID, TOTAL-FAILED, INDETERMINATE
	StatusSignature string      `json:"statusSignature"`
	StatusDigest    string      `json:"statusMessageDigest"`
	SignerCertID    string      `json:"signerCertId"`
	SigningTime     string      `json:"signingTime"`
	BestTime        string      `json:"bestSignatureTime"`
	ContentTS       *timeStamp  `json:"contentTS"`
	SignatureTS     *timeStamp  `json:"signatureTS"`
	Chain           []chainCert `json:"certificateChain"`
	Warnings        []string    `json:"warnings"`
}

// provenTime is when the signature is proven to have existed: its time-stamps' time (nil without one; the signing
// time the signer's own computer wrote proves nothing).
func (s signatureInfo) provenTime() *time.Time {
	if s.ContentTS == nil && s.SignatureTS == nil {
		return nil
	}
	return uapkiTime(s.BestTime)
}

// path is the chain from the signer up to the first trusted certificate; ok is false when it reaches none.
func (s signatureInfo) path() (path []chainCert, ok bool) {
	byID := make(map[string]chainCert, len(s.Chain))
	for _, c := range s.Chain {
		byID[c.Subject] = c
	}
	c, found := byID[s.SignerCertID]
	for found && len(path) <= len(s.Chain) {
		path = append(path, c)
		if c.Trusted {
			return path, true
		}
		if c.SelfSigned {
			break
		}
		c, found = byID[c.Issuer]
	}
	return path, false
}

// report is what is stored with a check: the engine's answer and the revocation statuses asked.
type report struct {
	Validation json.RawMessage `json:"validation"`
	Revocation []certStatus    `json:"revocation,omitempty"`
}

// uapkiTime reads UAPKI's "2006-01-02 15:04:05" (UTC).
func uapkiTime(s string) *time.Time {
	t, err := time.ParseInLocation(time.DateTime, s, time.UTC)
	if err != nil {
		return nil
	}
	return &t
}

// VerifySignature checks a signature of document: a CAdES file (.p7s), a PDF with the signature inside (PAdES, as
// Вчасно and others give it), or an XML signature alone or in an ASiC container (XAdES, as Дія gives it by
// default; see xades.go). The engine checks the signature, the document and the chain to the trusted list (CHAIN
// validation); the certificates' revocation status is asked here (see revocation.go). It does not decide whose the
// signature is: the caller matches the tax number.
func (v *Verifier) VerifySignature(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	switch { // a container first: it may hold the PDF uncompressed near its start
	case IsASiC(signature) || IsXAdES(signature):
		return v.verifyXAdES(ctx, signature, document)
	case IsPDF(signature):
		return v.verifyPAdES(ctx, signature, document)
	}
	return v.verifyCAdES(ctx, signature, document)
}

func (v *Verifier) verifyCAdES(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	if d, content, ok := detach(signature); ok {
		// The document inside must be this document; the engine then gets it once, by pointer.
		if !bytes.Equal(content, document) {
			return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonOtherDocument}, nil
		}
		signature = d
	}
	res, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: signature, Content: document, Validation: uapki.Chain})
	if ue := (*uapki.Error)(nil); errors.As(err, &ue) && ue.Name == "CERT_ISSUER_NOT_FOUND" {
		// No chain can be built (an issuer the trusted list does not hold): read the signature alone, so the
		// document and the signature are still checked, and the chain then counts as untrusted.
		res, err = v.eng.Verify(ctx, uapki.VerifyRequest{Signature: signature, Content: document, Validation: uapki.Struct})
	}
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: %w", err)
	}
	var top struct {
		Infos []signatureInfo `json:"signatureInfos"`
	}
	if err := json.Unmarshal(res.Raw, &top); err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: report: %w", err)
	}
	if len(top.Infos) == 0 {
		return domain.SignatureCheck{}, errors.New("kep: no signature in the file")
	}
	rep := report{Validation: withoutContent(res.Raw)}
	out := v.check(ctx, top.Infos, res.Content, document, &rep)
	out.Report, err = json.Marshal(rep)
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: report: %w", err)
	}
	return out, nil
}

// check reads the engine's answer and asks the revocation status; rep gets the statuses asked.
func (v *Verifier) check(ctx context.Context, infos []signatureInfo, content, document []byte, rep *report) domain.SignatureCheck {
	var out domain.SignatureCheck
	if len(infos) > 1 {
		out.Outcome, out.Reason = domain.CheckFailed, domain.SigReasonSeveral
		return out
	}
	si := infos[0]
	out.Format = si.Format
	out.SigningTime = uapkiTime(si.SigningTime)
	if t := si.provenTime(); t != nil {
		// A time-stamp proves the time; the claimed signing time does not (and PAdES leaves it out: Дія's signature
		// has only a time-stamp on the signature).
		out.SigningTime = t
	}
	if si.SignerCertID != "" {
		if c, err := v.eng.Cert(ctx, si.SignerCertID, nil); err == nil {
			fillCert(&out, c)
		}
	}
	// A signature with the document inside must hold exactly this document.
	if content != nil && !bytes.Equal(content, document) {
		out.Outcome, out.Reason = domain.CheckFailed, domain.SigReasonOtherDocument
		return out
	}
	out.Detail = strings.Join(append([]string{si.Status}, si.Warnings...), "; ")
	out.Outcome, out.Reason = v.outcome(si)
	if out.Outcome != domain.CheckPassed {
		return out
	}
	rep.Revocation, out.Outcome, out.Reason, out.Detail = v.revocation(ctx, si)
	return out
}

// outcome reads the engine's CHAIN validation: passed here still needs the revocation status.
func (v *Verifier) outcome(si signatureInfo) (string, string) {
	switch {
	case si.StatusDigest == "INVALID" || si.StatusDigest == "FAILED":
		return domain.CheckFailed, domain.SigReasonOtherDocument
	case si.StatusSignature == "INVALID" || si.StatusSignature == "FAILED":
		return domain.CheckFailed, domain.SigReasonInvalid
	}
	path, trusted := si.path()
	if !trusted {
		if v.TrustList() == nil {
			return domain.CheckRetry, "" // nothing is trusted until the list loads
		}
		return domain.CheckFailed, domain.SigReasonUntrusted
	}
	for _, c := range path {
		if c.Expired {
			return domain.CheckFailed, domain.SigReasonExpired
		}
	}
	if si.Status != "TOTAL-VALID" {
		return domain.CheckFailed, domain.SigReasonFailed
	}
	return domain.CheckPassed, ""
}

// revocation asks the status of every certificate of the chain below the trusted one (the trusted list itself
// vouches for that one). A certificate revoked after a time-stamp proved the signature does not spoil it.
func (v *Verifier) revocation(ctx context.Context, si signatureInfo) ([]certStatus, string, string, string) {
	path, _ := si.path()
	proven := si.provenTime()
	var out []certStatus
	for _, c := range path {
		if c.Trusted {
			break
		}
		st, err := v.certStatus(ctx, c.Subject, c.Issuer)
		out = append(out, st)
		switch {
		case errors.Is(err, errNoStatus):
			return out, domain.CheckRetry, "", "revocation status unavailable"
		case err != nil:
			v.log.Warn("kep: revocation status", "err", err)
			return out, domain.CheckRetry, "", "revocation status unavailable"
		case spoils(st, proven):
			return out, domain.CheckFailed, domain.SigReasonRevoked, "revoked " + st.Reason
		}
	}
	return out, domain.CheckPassed, "", ""
}

// spoils: the status makes the signature fail. A certificate revoked only after a time-stamp proved the signature
// existed does not; without a time-stamp nothing proves the signature was made before.
func spoils(st certStatus, proven *time.Time) bool {
	if st.Status != statusRevoked {
		return false
	}
	return proven == nil || st.RevokedAt == nil || !st.RevokedAt.After(*proven)
}

func fillCert(out *domain.SignatureCheck, c *uapki.Cert) {
	out.Qualified, out.QSCD, out.TaxID = c.Qualified, c.QSCD, c.TaxID()
	out.CertName = c.Subject["CN"]
	if n := strings.TrimSpace(c.Subject["SN"] + " " + c.Subject["GN"]); n != "" && out.CertName == "" {
		out.CertName = n
	}
	var raw struct {
		Serial string            `json:"serialNumber"`
		Issuer map[string]string `json:"issuer"`
	}
	if json.Unmarshal(c.Raw, &raw) == nil {
		out.CertSerial = raw.Serial
		out.CertIssuer = raw.Issuer["CN"]
		if out.CertIssuer == "" {
			out.CertIssuer = raw.Issuer["O"]
		}
	}
}

// withoutContent drops the signed document from a report: it is stored once, as the document's PDF.
func withoutContent(raw json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	delete(m, "content")
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// Lazy is a Verifier started on its first check and stopped when it has had nothing to do for a while: the engine
// takes memory (WebAssembly memory never shrinks while it runs, and a large revocation list grows it by tens of
// megabytes) and signatures are checked rarely, so most of the time it is not running at all. With a CacheDir, a
// restart reads the trusted list and the revocation lists from the disk instead of downloading them.
type Lazy struct {
	opt Options
	// ctx bounds the engine's background work.
	ctx context.Context

	mu     sync.Mutex
	v      *Verifier
	stop   context.CancelFunc
	busy   int
	last   time.Time
	starts int
}

var _ domain.SignatureVerifier = (*Lazy)(nil)

// NewLazy returns a Verifier that starts on its first use; ctx bounds what it then runs in the background.
func NewLazy(ctx context.Context, opt Options) *Lazy {
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	if opt.Idle == 0 {
		opt.Idle = 10 * time.Minute
	}
	return &Lazy{opt: opt, ctx: ctx}
}

// acquire returns the running engine, starting it if needed; release must be called when the check is done.
func (l *Lazy) acquire(ctx context.Context) (*Verifier, func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.v == nil {
		v, err := New(ctx, l.opt)
		if err != nil {
			return nil, nil, err
		}
		if err := v.loadTrustList(ctx); err != nil {
			l.opt.Log.Warn("kep: trusted list not loaded", "err", err)
		}
		// The engine's background work outlives the check that started it: it is bound to the server's context.
		bg, stop := context.WithCancel(l.ctx) //nolint:gosec // G118: deliberately not the request's context
		l.v, l.stop = v, stop
		l.starts++
		go v.keepFresh(bg) //nolint:gosec // G118: bound to the server, not the request
		if l.opt.Idle > 0 {
			go l.sleepWhenIdle(bg, v) //nolint:gosec // G118: bound to the server, not the request
		}
	}
	l.busy++
	l.last = time.Now()
	v := l.v
	return v, func() {
		l.mu.Lock()
		l.busy--
		l.last = time.Now()
		l.mu.Unlock()
	}, nil
}

// sleepWhenIdle stops the engine once it has had no check for opt.Idle.
func (l *Lazy) sleepWhenIdle(ctx context.Context, v *Verifier) {
	every := min(time.Minute, l.opt.Idle/2)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		l.mu.Lock()
		if l.v != v {
			l.mu.Unlock()
			return
		}
		if l.busy == 0 && time.Since(l.last) >= l.opt.Idle {
			l.stop()
			_ = v.Close(context.Background())
			l.v, l.stop = nil, nil
			l.mu.Unlock()
			// The engine's tens of megabytes go back to the system now, not over the next minutes.
			debug.FreeOSMemory()
			l.opt.Log.Info("kep: the signature engine stopped while idle")
			return
		}
		l.mu.Unlock()
	}
}

// Running says whether the engine is up (tests and metrics).
func (l *Lazy) Running() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.v != nil
}

// VerifySignature starts the engine if needed and checks the signature.
func (l *Lazy) VerifySignature(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	v, done, err := l.acquire(ctx)
	if err != nil {
		l.opt.Log.Error("kep: the signature engine did not start", "err", err)
		return domain.SignatureCheck{Outcome: domain.CheckRetry, Detail: "engine"}, nil
	}
	defer done()
	return v.VerifySignature(ctx, signature, document)
}

// keepFresh refreshes the trusted list twice a day, every 15 minutes while none is loaded or a refresh fails, and
// drops replaced revocation lists every hour.
//
// UAPKI keeps every CRL it downloads in memory and fetches a newer one only when the one it has is past its next
// update, so a provider's full CRL (Вчасно's is about 18 MB, issued weekly) is fetched once a week and its delta
// (under 1 MB, every two hours) as it is issued. A replaced list stays in memory until it is removed, so without
// the hourly prune the deltas alone would add several megabytes a day.
func (v *Verifier) keepFresh(ctx context.Context) {
	next := time.Now().Add(12 * time.Hour)
	if v.TrustList() == nil {
		next = time.Now().Add(15 * time.Minute)
	}
	tick := time.NewTicker(15 * time.Minute)
	defer tick.Stop()
	prunes := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if prunes++; prunes%4 == 0 {
			if err := v.PruneCRLs(ctx); err != nil {
				v.log.Warn("kep: old revocation lists not dropped", "err", err)
			}
		}
		if time.Now().Before(next) {
			continue
		}
		next = time.Now().Add(12 * time.Hour)
		if err := v.Refresh(ctx); err != nil {
			v.log.Warn("kep: trusted list not refreshed", "err", err)
			next = time.Now().Add(15 * time.Minute)
		} else if v.TrustList() == nil {
			next = time.Now().Add(15 * time.Minute)
		}
	}
}

// PruneCRLs drops the revocation lists a newer one replaced.
func (v *Verifier) PruneCRLs(ctx context.Context) error {
	return v.eng.Call(ctx, "REMOVE_CRL", map[string]any{}, nil)
}

// AddCRL adds a revocation list (DER) to the engine's cache, as if it had downloaded it.
func (v *Verifier) AddCRL(ctx context.Context, crl []byte) error { return v.eng.AddCRL(ctx, crl) }
