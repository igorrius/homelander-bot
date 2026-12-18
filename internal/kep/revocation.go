package kep

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	uapki "github.com/igorrius/uapki-go"
	"golang.org/x/crypto/cryptobyte"
	cbasn1 "golang.org/x/crypto/cryptobyte/asn1"
)

// The engine's own FULL validation reads a provider's whole revocation list into its memory: Вчасно's is 18 MB with
// about 240 thousand entries and took the process to about 800 MB. So the engine checks only the signature and the
// chain, and the signer's certificate status is asked here: first the provider's OCSP responder (the engine sends the
// request and checks the signed answer), then, when no responder answers, the revocation list, which Go walks once
// looking for one serial number without building a list of its entries, and whose signature the engine checks.

// Certificate statuses as OCSP and revocation lists give them.
const (
	statusGood    = "GOOD"
	statusRevoked = "REVOKED"
	statusUnknown = "UNKNOWN"
)

// errNoStatus: no responder or revocation list gave the certificate's status (try again later).
var errNoStatus = errors.New("kep: no revocation status")

// certStatus is one certificate's revocation status as one source gave it; it goes into the stored report.
type certStatus struct {
	CertID     string     `json:"certId"`
	Serial     string     `json:"serialNumber"`
	Source     string     `json:"source"` // "ocsp" or "crl"
	URL        string     `json:"url"`
	Status     string     `json:"status"`
	ThisUpdate *time.Time `json:"thisUpdate,omitempty"`
	NextUpdate *time.Time `json:"nextUpdate,omitempty"`
	RevokedAt  *time.Time `json:"revocationTime,omitempty"`
	Reason     string     `json:"revocationReason,omitempty"`
	Delta      string     `json:"deltaUrl,omitempty"` // the delta list also looked at
	Tried      []string   `json:"tried,omitempty"`    // sources that did not answer, and why
}

// certLinks is what the status check needs from a certificate.
type certLinks struct {
	Serial   string
	OCSP     []string
	CRL      []string
	Freshest []string
}

func (v *Verifier) certLinks(ctx context.Context, certID string) (certLinks, error) {
	raw, err := v.eng.CertInfo(ctx, certID, nil)
	if err != nil {
		return certLinks{}, err
	}
	var info struct {
		Serial     string `json:"serialNumber"`
		Extensions []struct {
			Decoded struct {
				ID    string `json:"id"`
				Value struct {
					Access []map[string]string `json:"accessDescriptions"`
					Points []string            `json:"distributionPoints"`
				} `json:"value"`
			} `json:"decoded"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return certLinks{}, fmt.Errorf("certificate info: %w", err)
	}
	out := certLinks{Serial: info.Serial}
	for _, e := range info.Extensions {
		switch e.Decoded.ID {
		case "authorityInfoAccess":
			for _, a := range e.Decoded.Value.Access {
				if u := a["ocsp"]; isHTTP(u) {
					out.OCSP = append(out.OCSP, u)
				}
			}
		case "cRLDistributionPoints":
			out.CRL = append(out.CRL, httpOnly(e.Decoded.Value.Points)...)
		case "freshestCRL":
			out.Freshest = append(out.Freshest, httpOnly(e.Decoded.Value.Points)...)
		}
	}
	return out, nil
}

func isHTTP(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

func httpOnly(urls []string) []string {
	var out []string
	for _, u := range urls {
		if isHTTP(u) {
			out = append(out, u)
		}
	}
	return out
}

// certStatus asks for the status of certificate certID, issued by issuerID (both UAPKI certIds, in the engine's
// store after a CHAIN validation).
func (v *Verifier) certStatus(ctx context.Context, certID, issuerID string) (certStatus, error) {
	links, err := v.certLinks(ctx, certID)
	if err != nil {
		return certStatus{}, err
	}
	var tried []string
	for _, u := range links.OCSP {
		st, err := v.ocspStatus(ctx, u, issuerID, links.Serial)
		if err == nil && st.Status != statusUnknown {
			st.CertID, st.Tried = certID, tried
			return st, nil
		}
		tried = append(tried, why("ocsp "+u, st.Status, err))
	}
	for _, u := range links.CRL {
		st, err := v.crlStatus(ctx, u, issuerID, links.Serial, false)
		if err != nil {
			tried = append(tried, why("crl "+u, "", err))
			continue
		}
		if st.Status == statusGood {
			v.checkDelta(ctx, &st, links.Freshest, issuerID, links.Serial)
		}
		st.CertID, st.Tried = certID, tried
		return st, nil
	}
	if v.offline {
		tried = append(tried, "offline")
	}
	return certStatus{CertID: certID, Serial: links.Serial, Status: statusUnknown, Tried: tried}, errNoStatus
}

func why(source, status string, err error) string {
	if err != nil {
		return source + ": " + err.Error()
	}
	return source + ": " + status
}

// ocspStatus asks one responder. The engine checks the answer's signature, that the responder may answer for the
// issuer, and the nonce.
func (v *Verifier) ocspStatus(ctx context.Context, url, issuerID, serial string) (certStatus, error) {
	if v.offline {
		return certStatus{}, errors.New("offline")
	}
	var res struct {
		ResponseStatus  string `json:"responseStatus"`
		Status          string `json:"status"`
		StatusSignature string `json:"statusSignature"`
		ThisUpdate      string `json:"thisUpdate"`
		NextUpdate      string `json:"nextUpdate"`
		RevocationTime  string `json:"revocationTime"`
		Reason          string `json:"revocationReason"`
	}
	err := v.eng.Call(ctx, "CERT_STATUS_BY_OCSP", map[string]any{
		"url": url, "issuerCertId": issuerID, "serialNumber": serial, "nonceLen": 20,
	}, &res)
	if err != nil {
		return certStatus{}, err
	}
	if res.ResponseStatus != "SUCCESSFUL" {
		return certStatus{}, fmt.Errorf("response %s", res.ResponseStatus)
	}
	if res.StatusSignature != "VALID" {
		return certStatus{}, fmt.Errorf("response signature %s", res.StatusSignature)
	}
	st := certStatus{Serial: serial, Source: "ocsp", URL: url, Status: res.Status, Reason: res.Reason,
		ThisUpdate: uapkiTime(res.ThisUpdate), NextUpdate: uapkiTime(res.NextUpdate), RevokedAt: uapkiTime(res.RevocationTime)}
	now := v.now()
	switch {
	case st.Status != statusGood && st.Status != statusRevoked && st.Status != statusUnknown:
		return st, fmt.Errorf("status %q", st.Status)
	case st.NextUpdate != nil && st.NextUpdate.Before(now):
		return st, errors.New("stale answer")
	case st.NextUpdate == nil && (st.ThisUpdate == nil || st.ThisUpdate.Before(now.Add(-maxOCSPAge))):
		return st, errors.New("stale answer")
	}
	return st, nil
}

// maxOCSPAge bounds how old an OCSP answer with no nextUpdate may be.
const maxOCSPAge = 24 * time.Hour

// crlStatus looks for serial in one revocation list issued by issuerID.
func (v *Verifier) crlStatus(ctx context.Context, url, issuerID, serial string, delta bool) (certStatus, error) {
	if v.offline {
		return certStatus{}, errors.New("offline")
	}
	der, err := v.fetchCRL(ctx, url)
	if err != nil {
		return certStatus{}, err
	}
	want, err := hex.DecodeString(serial)
	if err != nil {
		return certStatus{}, fmt.Errorf("serial number %q", serial)
	}
	crl, err := scanCRL(der, want)
	if err != nil {
		return certStatus{}, err
	}
	if crl.delta != delta {
		return certStatus{}, fmt.Errorf("delta list: %v", crl.delta)
	}
	if crl.next.IsZero() || crl.next.Before(v.now()) {
		return certStatus{}, errors.New("stale list")
	}
	if err := v.verifyCRL(ctx, der, crl, issuerID); err != nil {
		return certStatus{}, err
	}
	st := certStatus{Serial: serial, Source: "crl", URL: url, Status: statusGood, ThisUpdate: &crl.this, NextUpdate: &crl.next}
	if crl.found {
		st.Status, st.RevokedAt, st.Reason = statusRevoked, &crl.revokedAt, crl.reason
	}
	return st, nil
}

// checkDelta reads the delta list after a full list that did not name the certificate: it may have been revoked
// since. A delta list that cannot be had leaves the full list's answer (it is itself still valid).
func (v *Verifier) checkDelta(ctx context.Context, st *certStatus, urls []string, issuerID, serial string) {
	for _, u := range urls {
		d, err := v.crlStatus(ctx, u, issuerID, serial, true)
		if err != nil {
			st.Tried = append(st.Tried, why("delta "+u, "", err))
			continue
		}
		st.Delta = u
		if d.Status == statusRevoked && d.Reason != "REMOVE_FROM_CRL" {
			st.Status, st.RevokedAt, st.Reason = statusRevoked, d.RevokedAt, d.Reason
		}
		return
	}
}

func (v *Verifier) fetchCRL(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := v.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if res.ContentLength > maxCRL {
		return nil, errors.New("list too large")
	}
	b, err := readBody(res, maxCRL+1)
	if err != nil {
		return nil, err
	}
	if len(b) > maxCRL {
		return nil, errors.New("list too large")
	}
	return b, nil
}

// verifyCRL has the engine check the list's signature with the issuer's key. A list once checked is remembered
// (by its hash) until its nextUpdate, so the next signatures do not pass its megabytes to the engine again.
func (v *Verifier) verifyCRL(ctx context.Context, der []byte, crl scannedCRL, issuerID string) error {
	key := sha256.Sum256(append([]byte(issuerID+"\x00"), der...))
	now := v.now()
	v.crlMu.Lock()
	for k, until := range v.crlOK {
		if until.Before(now) {
			delete(v.crlOK, k)
		}
	}
	_, ok := v.crlOK[key]
	v.crlMu.Unlock()
	if ok {
		return nil
	}
	sig := crl.sig
	if isDSTU(crl.sigAlg) { // DSTU 4145 puts an OCTET STRING inside the BIT STRING
		s := cryptobyte.String(sig)
		var inner cryptobyte.String
		if !s.ReadASN1(&inner, cbasn1.OCTET_STRING) || !s.Empty() {
			return errors.New("list signature")
		}
		sig = inner
	}
	// The engine gets the list's signed part in its memory directly (not inside the JSON request), so its
	// memory grows by the list's size only.
	status, err := v.eng.VerifyRaw(ctx, uapki.RawVerifyRequest{SignAlgo: crl.sigAlg, Signature: sig,
		Content: crl.tbs, SignerCertID: issuerID})
	if err != nil {
		return fmt.Errorf("list signature: %w", err)
	}
	if status != "VALID" {
		return fmt.Errorf("list signature %s", status)
	}
	v.crlMu.Lock()
	if v.crlOK == nil {
		v.crlOK = map[[32]byte]time.Time{}
	}
	v.crlOK[key] = crl.next
	v.crlMu.Unlock()
	return nil
}

func isDSTU(oid string) bool {
	for _, p := range []string{"1.2.804.2.1.1.1.1.3.1", "1.2.804.2.1.1.1.1.3.6"} {
		if oid == p || strings.HasPrefix(oid, p+".") {
			return true
		}
	}
	return false
}

// scannedCRL is what scanCRL found in a revocation list.
type scannedCRL struct {
	tbs        []byte // the signed part, as it is in der
	sigAlg     string
	sig        []byte
	this, next time.Time
	delta      bool
	found      bool // the serial number is listed
	revokedAt  time.Time
	reason     string
}

var (
	oidReasonCode    = asn1.ObjectIdentifier{2, 5, 29, 21}
	oidDeltaCRLIndic = asn1.ObjectIdentifier{2, 5, 29, 27}
)

// reasons are RFC 5280's CRLReason names, as UAPKI's OCSP answer spells them.
var reasons = map[int]string{0: "UNSPECIFIED", 1: "KEY_COMPROMISE", 2: "CA_COMPROMISE", 3: "AFFILIATION_CHANGED",
	4: "SUPERSEDED", 5: "CESSATION_OF_OPERATION", 6: "CERTIFICATE_HOLD", 8: "REMOVE_FROM_CRL",
	9: "PRIVILEGE_WITHDRAWN", 10: "AA_COMPROMISE"}

// scanCRL walks a DER revocation list (RFC 5280 §5.1) once, looking for serial. Its entries are read in place: no
// list of them is built, so a list of hundreds of thousands takes no more memory than its own bytes.
func scanCRL(der, serial []byte) (scannedCRL, error) {
	bad := func(what string) (scannedCRL, error) { return scannedCRL{}, fmt.Errorf("revocation list: %s", what) }
	serial = bytes.TrimLeft(serial, "\x00")
	var out scannedCRL
	s := cryptobyte.String(der)
	var list, tbsRaw, tbs cryptobyte.String
	if !s.ReadASN1(&list, cbasn1.SEQUENCE) || !list.ReadASN1Element(&tbsRaw, cbasn1.SEQUENCE) {
		return bad("structure")
	}
	out.tbs = tbsRaw
	if !tbsRaw.ReadASN1(&tbs, cbasn1.SEQUENCE) {
		return bad("structure")
	}
	if tbs.PeekASN1Tag(cbasn1.INTEGER) && !tbs.SkipASN1(cbasn1.INTEGER) {
		return bad("version")
	}
	if !tbs.SkipASN1(cbasn1.SEQUENCE) { // signature
		return bad("signature")
	}
	if !tbs.SkipASN1(cbasn1.SEQUENCE) { // issuer
		return bad("issuer")
	}
	if !readTime(&tbs, &out.this) {
		return bad("thisUpdate")
	}
	if tbs.PeekASN1Tag(cbasn1.UTCTime) || tbs.PeekASN1Tag(cbasn1.GeneralizedTime) {
		if !readTime(&tbs, &out.next) {
			return bad("nextUpdate")
		}
	}
	if tbs.PeekASN1Tag(cbasn1.SEQUENCE) {
		var entries cryptobyte.String
		if !tbs.ReadASN1(&entries, cbasn1.SEQUENCE) {
			return bad("entries")
		}
		for !entries.Empty() {
			var e, sn cryptobyte.String
			if !entries.ReadASN1(&e, cbasn1.SEQUENCE) || !e.ReadASN1(&sn, cbasn1.INTEGER) {
				return bad("entry")
			}
			if !bytes.Equal(bytes.TrimLeft(sn, "\x00"), serial) {
				continue
			}
			out.found = true
			if !readTime(&e, &out.revokedAt) {
				return bad("revocationDate")
			}
			out.reason = entryReason(e)
		}
	}
	var exts cryptobyte.String
	var has bool
	if !tbs.ReadOptionalASN1(&exts, &has, cbasn1.Tag(0).Constructed().ContextSpecific()) {
		return bad("extensions")
	}
	if has {
		var seq cryptobyte.String
		if !exts.ReadASN1(&seq, cbasn1.SEQUENCE) {
			return bad("extensions")
		}
		for !seq.Empty() {
			var ext cryptobyte.String
			var oid asn1.ObjectIdentifier
			if !seq.ReadASN1(&ext, cbasn1.SEQUENCE) || !ext.ReadASN1ObjectIdentifier(&oid) {
				return bad("extension")
			}
			if oid.Equal(oidDeltaCRLIndic) {
				out.delta = true
			}
		}
	}
	var alg cryptobyte.String
	var algID asn1.ObjectIdentifier
	if !list.ReadASN1(&alg, cbasn1.SEQUENCE) || !alg.ReadASN1ObjectIdentifier(&algID) {
		return bad("signature algorithm")
	}
	out.sigAlg = algID.String()
	var sig asn1.BitString
	if !list.ReadASN1BitString(&sig) || sig.BitLength%8 != 0 {
		return bad("signature")
	}
	out.sig = sig.Bytes
	return out, nil
}

// entryReason reads an entry's reasonCode extension ("" when it has none).
func entryReason(e cryptobyte.String) string {
	var exts cryptobyte.String
	if !e.ReadASN1(&exts, cbasn1.SEQUENCE) {
		return ""
	}
	for !exts.Empty() {
		var ext, val cryptobyte.String
		var oid asn1.ObjectIdentifier
		if !exts.ReadASN1(&ext, cbasn1.SEQUENCE) || !ext.ReadASN1ObjectIdentifier(&oid) {
			return ""
		}
		if ext.PeekASN1Tag(cbasn1.BOOLEAN) && !ext.SkipASN1(cbasn1.BOOLEAN) {
			return ""
		}
		if !ext.ReadASN1(&val, cbasn1.OCTET_STRING) || !oid.Equal(oidReasonCode) {
			continue
		}
		var code int
		if !val.ReadASN1Enum(&code) {
			return ""
		}
		if r, ok := reasons[code]; ok {
			return r
		}
		return fmt.Sprint(code)
	}
	return ""
}
