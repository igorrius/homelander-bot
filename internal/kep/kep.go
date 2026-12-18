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
	"slices"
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

	mu     sync.RWMutex
	loaded *uapki.TrustList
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
	eng, err := uapki.New(ctx, uapki.Options{Offline: opt.Offline, HTTP: opt.HTTP, Init: init})
	if err != nil {
		return nil, fmt.Errorf("kep: start the engine: %w", err)
	}
	return &Verifier{eng: eng, http: opt.HTTP, url: opt.TrustListURL, log: opt.Log, cache: cache}, nil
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

type reportData struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type validationStatus struct {
	MainIndication string   `json:"mainIndication"`
	SubIndications []string `json:"subIndications"`
	Associated     []struct {
		Additional struct {
			ReportData []reportData `json:"reportData"`
		} `json:"additionalValidationReportData"`
	} `json:"associatedValidationReportData"`
}

type etsiReport struct {
	Reports []struct {
		Format string           `json:"signatureFormat"`
		Status validationStatus `json:"signatureValidationStatus"`
		Signer struct {
			CertID string `json:"signerCertificate"`
		} `json:"signerInformation"`
		SigningTime string   `json:"signingTime"`
		TimeStamps  []string `json:"timeStamps"`
	} `json:"signatureValidationReports"`
	Objects []struct {
		ID      string `json:"id"`
		Type    string `json:"objectType"`
		GenTime string `json:"genTime"`
		TSType  string `json:"timeStampType"`
	} `json:"signatureValidationObjects"`
}

// uapkiTime reads UAPKI's "2006-01-02 15:04:05" (UTC).
func uapkiTime(s string) *time.Time {
	t, err := time.ParseInLocation(time.DateTime, s, time.UTC)
	if err != nil {
		return nil
	}
	return &t
}

// VerifySignature checks a signature of document: a CAdES file (.p7s) or a PDF with the signature inside (PAdES, as
// Вчасно and others give it). FULL-ETSI validation (ETSI EN 319 102-1) with revocation and the trusted list. It does
// not decide whose the signature is: the caller matches the tax number.
func (v *Verifier) VerifySignature(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	if IsPDF(signature) {
		return v.verifyPAdES(ctx, signature, document)
	}
	return v.verifyCAdES(ctx, signature, document)
}

func (v *Verifier) verifyCAdES(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	res, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: signature, Content: document, Validation: uapki.FullETSI})
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: %w", err)
	}
	var rep etsiReport
	if err := json.Unmarshal(res.Raw, &rep); err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: report: %w", err)
	}
	out := domain.SignatureCheck{Report: withoutContent(res.Raw)}
	switch {
	case len(rep.Reports) == 0:
		return domain.SignatureCheck{}, errors.New("kep: no signature in the file")
	case len(rep.Reports) > 1:
		out.Outcome, out.Reason = domain.CheckFailed, domain.SigReasonSeveral
		return out, nil
	}
	r := rep.Reports[0]
	out.Format = r.Format
	out.SigningTime = uapkiTime(r.SigningTime)
	for _, o := range rep.Objects {
		if o.Type == "timestamp" && o.TSType == "CONTENT" && slices.Contains(r.TimeStamps, o.ID) {
			if t := uapkiTime(o.GenTime); t != nil {
				out.SigningTime = t // a time-stamp proves the time; the claimed signing time does not
			}
		}
	}
	if r.Signer.CertID != "" {
		if c, err := v.eng.Cert(ctx, r.Signer.CertID, nil); err == nil {
			fillCert(&out, c)
		}
	}
	// A signature with the document inside must hold exactly this document.
	if res.Content != nil && !bytes.Equal(res.Content, document) {
		out.Outcome, out.Reason = domain.CheckFailed, domain.SigReasonOtherDocument
		return out, nil
	}
	out.Detail = strings.Join(append([]string{r.Status.MainIndication}, r.Status.SubIndications...), " ")
	out.Outcome, out.Reason = v.outcome(r.Status)
	return out, nil
}

// outcome reads ETSI EN 319 102-1's indication: TOTAL-PASSED passes, a revocation or time-stamp server that did not
// answer is tried again, anything else fails with the closest reason.
func (v *Verifier) outcome(st validationStatus) (string, string) {
	sub := func(s ...string) bool {
		return slices.ContainsFunc(st.SubIndications, func(x string) bool { return slices.Contains(s, x) })
	}
	switch st.MainIndication {
	case "TOTAL-PASSED":
		return domain.CheckPassed, ""
	case "TOTAL-FAILED":
		switch {
		case sub("HASH_FAILURE"):
			return domain.CheckFailed, domain.SigReasonOtherDocument
		case sub("SIG_CRYPTO_FAILURE", "FORMAT_FAILURE", "SIG_CONSTRAINTS_FAILURE"):
			return domain.CheckFailed, domain.SigReasonInvalid
		case sub("REVOKED"):
			return domain.CheckFailed, domain.SigReasonRevoked
		}
		return domain.CheckFailed, domain.SigReasonFailed
	}
	switch {
	case sub("NO_CERTIFICATE_CHAIN_FOUND", "NO_CERTIFICATE_CHAIN_FOUND_NO_POE"):
		if v.TrustList() == nil {
			return domain.CheckRetry, "" // nothing is trusted until the list loads
		}
		return domain.CheckFailed, domain.SigReasonUntrusted
	case sub("REVOKED_NO_POE", "REVOKED_CA_NO_POE"):
		return domain.CheckFailed, domain.SigReasonRevoked
	case sub("OUT_OF_BOUNDS_NO_POE", "OUT_OF_BOUNDS_NOT_REVOKED", "EXPIRED", "NOT_YET_VALID"):
		return domain.CheckFailed, domain.SigReasonExpired
	case sub("SIGNED_DATA_NOT_FOUND"):
		return domain.CheckFailed, domain.SigReasonOtherDocument
	case sub("TRY_LATER"):
		return domain.CheckRetry, ""
	}
	return domain.CheckFailed, domain.SigReasonFailed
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
