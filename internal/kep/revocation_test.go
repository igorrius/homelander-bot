package kep

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// testCA is a throwaway issuer that signs revocation lists (ECDSA P-256: the engine checks those too).
type testCA struct {
	cert *x509.Certificate
	der  []byte
	key  *ecdsa.PrivateKey
}

func newTestCA(t *testing.T) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return testCA{cert: cert, der: der, key: key}
}

var revokedAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func (ca testCA) crl(t *testing.T, number int64, next time.Time, delta bool, revoked ...int64) []byte {
	t.Helper()
	tpl := &x509.RevocationList{Number: big.NewInt(number), ThisUpdate: time.Now().Add(-time.Hour), NextUpdate: next}
	for i := range 1000 { // others, so the one looked for is somewhere in the middle
		tpl.RevokedCertificateEntries = append(tpl.RevokedCertificateEntries, x509.RevocationListEntry{
			SerialNumber: big.NewInt(int64(100000 + i)), RevocationTime: revokedAt})
	}
	for _, sn := range revoked {
		tpl.RevokedCertificateEntries = append(tpl.RevokedCertificateEntries[:500], append([]x509.RevocationListEntry{{
			SerialNumber: big.NewInt(sn), RevocationTime: revokedAt, ReasonCode: 1}}, tpl.RevokedCertificateEntries[500:]...)...)
	}
	if delta {
		base, _ := asn1.Marshal(big.NewInt(number - 1))
		tpl.ExtraExtensions = []pkix.Extension{{Id: oidDeltaCRLIndic, Critical: true, Value: base}}
	}
	der, err := x509.CreateRevocationList(rand.Reader, tpl, ca.cert, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestScanCRL(t *testing.T) {
	ca := newTestCA(t)
	next := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	der := ca.crl(t, 2, next, false, 0x4242)
	parsed, err := x509.ParseRevocationList(der)
	if err != nil {
		t.Fatal(err)
	}
	got, err := scanCRL(der, []byte{0x00, 0x42, 0x42})
	if err != nil {
		t.Fatal(err)
	}
	if !got.found || !got.revokedAt.Equal(revokedAt) || got.reason != "KEY_COMPROMISE" || got.delta {
		t.Fatalf("listed: %+v", got)
	}
	if !got.next.Equal(next) || string(got.tbs) != string(parsed.RawTBSRevocationList) ||
		string(got.sig) != string(parsed.Signature) || got.sigAlg != "1.2.840.10045.4.3.2" {
		t.Fatalf("list: next %v alg %s", got.next, got.sigAlg)
	}
	if got, err := scanCRL(der, []byte{0x43}); err != nil || got.found {
		t.Fatalf("not listed: %+v %v", got, err)
	}
	if got, err := scanCRL(ca.crl(t, 3, next, true), []byte{1}); err != nil || !got.delta {
		t.Fatalf("delta: %+v %v", got, err)
	}
	if _, err := scanCRL(der[:len(der)/2], []byte{1}); err == nil {
		t.Fatal("cut list read")
	}
}

func TestCRLStatus(t *testing.T) {
	ca := newTestCA(t)
	next := time.Now().Add(time.Hour)
	lists := map[string][]byte{
		"/full.crl":   ca.crl(t, 2, next, false, 0x4242),
		"/delta.crl":  ca.crl(t, 3, next, true, 0x5151),
		"/stale.crl":  ca.crl(t, 2, time.Now().Add(-time.Minute), false),
		"/forged.crl": nil,
	}
	forged := append([]byte(nil), lists["/full.crl"]...)
	forged[len(forged)-3] ^= 0xff // the signature's last bytes
	lists["/forged.crl"] = forged
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/huge.crl" { // refused by its length, before a byte is read
			w.Header().Set("Content-Length", "100000000")
			w.WriteHeader(http.StatusOK)
			return
		}
		b, ok := lists[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	ctx := context.Background()
	v, err := New(ctx, Options{Offline: true, TrustListSigners: [][]byte{}, HTTP: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = v.Close(ctx) }()
	v.offline = false // the engine stays offline; the lists come from the test server
	issuer := addCert(t, v, ca.der)

	st, err := v.crlStatus(ctx, srv.URL+"/full.crl", issuer, "5151", false)
	if err != nil || st.Status != statusGood {
		t.Fatalf("good: %+v %v", st, err)
	}
	v.checkDelta(ctx, &st, []string{srv.URL + "/missing.crl", srv.URL + "/delta.crl"}, issuer, "5151")
	if st.Status != statusRevoked || st.Delta == "" || len(st.Tried) != 1 {
		t.Fatalf("revoked in the delta list: %+v", st)
	}
	st, err = v.crlStatus(ctx, srv.URL+"/full.crl", issuer, "4242", false)
	if err != nil || st.Status != statusRevoked || st.Reason != "KEY_COMPROMISE" || !st.RevokedAt.Equal(revokedAt) {
		t.Fatalf("revoked: %+v %v", st, err)
	}
	if _, err := v.crlStatus(ctx, srv.URL+"/huge.crl", issuer, "4242", false); err == nil || err.Error() != "list too large" {
		t.Fatalf("huge list: %v", err)
	}
	for _, name := range []string{"/forged.crl", "/stale.crl", "/missing.crl"} {
		if st, err := v.crlStatus(ctx, srv.URL+name, issuer, "4242", false); err == nil {
			t.Fatalf("%s accepted: %+v", name, st)
		}
	}
	if _, err := v.crlStatus(ctx, srv.URL+"/delta.crl", issuer, "4242", false); err == nil {
		t.Fatal("a delta list taken for a full one")
	}
	// A list once checked is remembered: even a broken engine call is not needed again.
	if len(v.crlOK) != 2 {
		t.Fatalf("remembered %d lists", len(v.crlOK))
	}
}

func TestRevokedAfterTheTimeStamp(t *testing.T) {
	stamp := "2026-12-01 09:00:00"
	si := signatureInfo{SignerCertID: "s", BestTime: stamp, ContentTS: &timeStamp{GenTime: stamp},
		Chain: []chainCert{{Entity: "SIGNER", Subject: "s", Issuer: "ca"}, {Entity: "ROOT", Subject: "ca", Trusted: true}}}
	proven := si.provenTime()
	if proven == nil || proven.Format(time.DateTime) != stamp {
		t.Fatalf("proven %v", proven)
	}
	before, after := revokedAt.Add(-2*time.Hour), revokedAt
	if spoils(certStatus{Status: statusRevoked, RevokedAt: &after}, proven) {
		t.Fatal("revoked after the time-stamp spoils the signature")
	}
	if !spoils(certStatus{Status: statusRevoked, RevokedAt: &before}, proven) {
		t.Fatal("revoked before the time-stamp passes")
	}
	if !spoils(certStatus{Status: statusRevoked, RevokedAt: &after}, nil) {
		t.Fatal("revoked, no time-stamp, passes")
	}
	if spoils(certStatus{Status: statusGood}, nil) {
		t.Fatal("good spoils")
	}
	si.ContentTS = nil
	if si.provenTime() != nil {
		t.Fatal("no time-stamp, yet proven")
	}
}

func TestNoRevocationStatusIsRetried(t *testing.T) {
	v := verifier(t) // offline
	ctx := context.Background()
	signer := addCert(t, v, read(t, "certs/diia-test-sign-7775603.cer"))
	si := signatureInfo{SignerCertID: signer,
		Chain: []chainCert{{Entity: "SIGNER", Subject: signer, Issuer: "ca"}, {Entity: "ROOT", Subject: "ca", Trusted: true}}}
	sts, o, _, detail := v.revocation(ctx, si)
	if o != domain.CheckRetry || len(sts) != 1 || len(sts[0].Tried) == 0 {
		t.Fatalf("%s %s %+v", o, detail, sts)
	}
}

// addCert puts a certificate in the engine's store and returns its certId.
func addCert(t *testing.T, v *Verifier, der []byte) string {
	t.Helper()
	var added struct {
		Added []struct {
			CertID string `json:"certId"`
		} `json:"added"`
	}
	err := v.eng.Call(context.Background(), "ADD_CERT", map[string]any{"certificates": [][]byte{der}}, &added)
	if err != nil || len(added.Added) != 1 || added.Added[0].CertID == "" {
		t.Fatalf("add a certificate: %v %+v", err, added)
	}
	return added.Added[0].CertID
}
