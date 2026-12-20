package kep

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The XAdES tests build signatures the way Дія lays them out (a detached document reference by file name and the
// signed properties by Id, exclusive canonical form), but with an ECDSA P-256 key and SHA-256: no DSTU key can be
// made here. The real Дія sample is checked by TestLiveXAdES.

type xkey struct {
	key  *ecdsa.PrivateKey
	cert []byte
}

func newXKey(t *testing.T, name string) xkey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return xkey{key: k, cert: der}
}

// xspec says how to build a signature: who signs, which certificate KeyInfo carries and SigningCertificateV2 names.
type xspec struct {
	name           string
	doc            []byte
	signer         xkey
	keyInfo, bound []byte // default: the signer's certificate
}

const (
	xSHA256 = "http://www.w3.org/2001/04/xmlenc#sha256"
	xECDSA  = "http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha256"
)

func b64s(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func sha(b []byte) []byte { s := sha256.Sum256(b); return s[:] }

func buildXAdES(t *testing.T, sp xspec) []byte {
	t.Helper()
	if sp.keyInfo == nil {
		sp.keyInfo = sp.signer.cert
	}
	if sp.bound == nil {
		sp.bound = sp.signer.cert
	}
	doc := etree.NewDocument()
	doc.CreateProcInst("xml", `version="1.0" encoding="UTF-8"`)
	root := doc.CreateElement("asic:XAdESSignatures")
	root.CreateAttr("xmlns:asic", "http://uri.etsi.org/02918/v1.2.1#")
	root.CreateAttr("xmlns:ds", nsDS)
	root.CreateAttr("xmlns:xades", nsXAdES)
	sig := root.CreateElement("ds:Signature")
	sig.CreateAttr("Id", "S-1")
	si := sig.CreateElement("ds:SignedInfo")
	si.CreateElement("ds:CanonicalizationMethod").CreateAttr("Algorithm", algExcC14N)
	si.CreateElement("ds:SignatureMethod").CreateAttr("Algorithm", xECDSA)
	ref := si.CreateElement("ds:Reference")
	ref.CreateAttr("URI", strings.ReplaceAll(sp.name, " ", "%20"))
	ref.CreateElement("ds:DigestMethod").CreateAttr("Algorithm", xSHA256)
	ref.CreateElement("ds:DigestValue").SetText(b64s(sha(sp.doc)))
	pref := si.CreateElement("ds:Reference")
	pref.CreateAttr("Type", typeSignedProperties)
	pref.CreateAttr("URI", "#SP-1")
	pref.CreateElement("ds:Transforms").CreateElement("ds:Transform").CreateAttr("Algorithm", algExcC14N)
	pref.CreateElement("ds:DigestMethod").CreateAttr("Algorithm", xSHA256)
	pdv := pref.CreateElement("ds:DigestValue")
	sv := sig.CreateElement("ds:SignatureValue")
	sv.CreateAttr("Id", "SV-1")
	sig.CreateElement("ds:KeyInfo").CreateElement("ds:X509Data").CreateElement("ds:X509Certificate").SetText(b64s(sp.keyInfo))
	qp := sig.CreateElement("ds:Object").CreateElement("xades:QualifyingProperties")
	qp.CreateAttr("Target", "#S-1")
	props := qp.CreateElement("xades:SignedProperties")
	props.CreateAttr("Id", "SP-1")
	ssp := props.CreateElement("xades:SignedSignatureProperties")
	ssp.CreateElement("xades:SigningTime").SetText("2026-12-18T14:32:01Z")
	cd := ssp.CreateElement("xades:SigningCertificateV2").CreateElement("xades:Cert").CreateElement("xades:CertDigest")
	cd.CreateElement("ds:DigestMethod").CreateAttr("Algorithm", xSHA256)
	cd.CreateElement("ds:DigestValue").SetText(b64s(sha(sp.bound)))

	pc, err := canonical(props, algExcC14N)
	if err != nil {
		t.Fatal(err)
	}
	pdv.SetText(b64s(sha(pc)))
	sic, err := canonical(si, algExcC14N)
	if err != nil {
		t.Fatal(err)
	}
	r, s, err := ecdsa.Sign(rand.Reader, sp.signer.key, sha(sic))
	if err != nil {
		t.Fatal(err)
	}
	rs := make([]byte, 64)
	r.FillBytes(rs[:32])
	s.FillBytes(rs[32:])
	sv.SetText(b64s(rs))
	out, err := doc.WriteToBytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type zent struct {
	name string
	data []byte
}

func buildZip(t *testing.T, entries ...zent) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildASiCE(t *testing.T, name string, doc, sig []byte, extra ...zent) []byte {
	t.Helper()
	es := []zent{{"mimetype", []byte(mimeASiCE)}, {name, doc}, {"META-INF/signatures0.xml", sig}}
	return buildZip(t, append(es, extra...)...)
}

var xdoc = []byte("%PDF-1.7\n1 0 obj << >> endobj\n%%EOF\n")

func xverify(t *testing.T, v *Verifier, upload, doc []byte) domain.SignatureCheck {
	t.Helper()
	c, err := v.VerifySignature(context.Background(), upload, doc)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestXAdESDetached(t *testing.T) {
	v := verifier(t)
	me := newXKey(t, "Signer")
	good := buildXAdES(t, xspec{name: "act.pdf", doc: xdoc, signer: me})
	if !IsXAdES(good) || IsASiC(good) {
		t.Fatal("detection")
	}
	// A valid signature with a certificate the (empty) trusted list does not know: checked again later.
	if c := xverify(t, v, good, xdoc); c.Outcome != domain.CheckRetry || !strings.HasPrefix(c.Format, "XAdES-B") {
		t.Fatalf("valid: %+v", c)
	}
	if c := xverify(t, v, good, append(bytes.Clone(xdoc), ' ')); c.Outcome != domain.CheckFailed ||
		c.Reason != domain.SigReasonOtherDocument {
		t.Fatalf("other document: %+v", c)
	}
	// The signing time is signed: changing it breaks the signature.
	moved := bytes.Replace(good, []byte("2026-12-18T14:32:01Z"), []byte("2026-12-01T14:32:01Z"), 1)
	if c := xverify(t, v, moved, xdoc); c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonInvalid {
		t.Fatalf("changed properties: %+v", c)
	}
	// Another key's signature value.
	other := buildXAdES(t, xspec{name: "act.pdf", doc: xdoc, signer: newXKey(t, "Other")})
	val := func(b []byte) string {
		s := string(b)
		i := strings.Index(s, `Id="SV-1">`) + len(`Id="SV-1">`)
		return s[i : i+strings.Index(s[i:], "<")]
	}
	swapped := bytes.Replace(good, []byte(val(good)), []byte(val(other)), 1)
	if c := xverify(t, v, swapped, xdoc); c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonInvalid {
		t.Fatalf("another signature value: %+v", c)
	}
	// Signed with another key whose certificate is in KeyInfo, while the signed properties name mine.
	thief := newXKey(t, "Thief")
	unbound := buildXAdES(t, xspec{name: "act.pdf", doc: xdoc, signer: thief, bound: me.cert})
	if c := xverify(t, v, unbound, xdoc); c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonInvalid {
		t.Fatalf("certificate not bound: %+v", c)
	}
	if _, err := v.ReadSigner(context.Background(), unbound, xdoc); err == nil {
		t.Fatal("ReadSigner took an unbound certificate")
	}
	if c, err := v.ReadSigner(context.Background(), good, xdoc); err != nil || c.CertName != "Signer" {
		t.Fatalf("ReadSigner: %+v %v", c, err)
	}
}

func TestXAdESMalformed(t *testing.T) {
	v := verifier(t)
	me := newXKey(t, "Signer")
	good := string(buildXAdES(t, xspec{name: "act.pdf", doc: xdoc, signer: me}))
	sigEl := good[strings.Index(good, "<ds:Signature ") : strings.Index(good, "</ds:Signature>")+len("</ds:Signature>")]
	two := strings.Replace(good, "</asic:XAdESSignatures>",
		strings.NewReplacer(`"S-1"`, `"S-2"`, `"SP-1"`, `"SP-2"`, `"#SP-1"`, `"#SP-2"`, `"SV-1"`, `"SV-2"`, `"#S-1"`, `"#S-2"`).
			Replace(sigEl)+"</asic:XAdESSignatures>", 1)
	if c := xverify(t, v, []byte(two), xdoc); c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonSeveral {
		t.Fatalf("two signatures: %+v", c)
	}
	for name, b := range map[string]string{
		"duplicate Id": strings.Replace(good, `Id="SV-1"`, `Id="SP-1"`, 1),
		"DTD":          strings.Replace(good, "?>", `?><!DOCTYPE x [<!ENTITY e "x">]>`, 1),
		"no props ref": strings.Replace(good, `URI="#SP-1"`, `URI="#elsewhere"`, 1),
		"wrong target": strings.Replace(good, `Target="#S-1"`, `Target="#S-9"`, 1),
		"unknown alg":  strings.Replace(good, xECDSA, "http://www.w3.org/2000/09/xmldsig#rsa-sha1", 1),
	} {
		if _, err := v.VerifySignature(context.Background(), []byte(b), xdoc); !errors.Is(err, errXAdES) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestASiC(t *testing.T) {
	v := verifier(t)
	me := newXKey(t, "Signer")
	const name = "Акт приймання.pdf"
	sig := buildXAdES(t, xspec{name: name, doc: xdoc, signer: me})
	good := buildASiCE(t, name, xdoc, sig, zent{"META-INF/manifest.xml", []byte("<manifest/>")})
	if !IsASiC(good) {
		t.Fatal("detection")
	}
	if c := xverify(t, v, good, xdoc); c.Outcome != domain.CheckRetry {
		t.Fatalf("valid: %+v", c)
	}
	other := []byte("%PDF-1.7 another")
	for what, b := range map[string][]byte{
		"another document":   buildASiCE(t, name, other, buildXAdES(t, xspec{name: name, doc: other, signer: me})),
		"another file name":  buildASiCE(t, "renamed.pdf", xdoc, sig),
		"two documents":      buildASiCE(t, name, xdoc, sig, zent{"extra.pdf", xdoc}),
		"document not given": good,
	} {
		doc := xdoc
		if what == "document not given" {
			doc = other
		}
		if c := xverify(t, v, b, doc); c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonOtherDocument {
			t.Errorf("%s: %+v", what, c)
		}
	}
	for what, b := range map[string][]byte{
		"unexpected entry":   buildASiCE(t, name, xdoc, sig, zent{"META-INF/evil.xml", []byte("<x/>")}),
		"mimetype not first": buildZip(t, zent{name, xdoc}, zent{"mimetype", []byte(mimeASiCE)}, zent{"META-INF/signatures0.xml", sig}),
		"CAdES in ASiC-E":    buildZip(t, zent{"mimetype", []byte(mimeASiCE)}, zent{name, xdoc}, zent{"META-INF/signature.p7s", []byte("x")}),
	} {
		if _, err := readASiC(b); !errors.Is(err, errXAdES) {
			t.Errorf("%s: %v", what, err)
		}
	}
	twoSigs := buildASiCE(t, name, xdoc, sig, zent{"META-INF/signatures1.xml", sig})
	if c := xverify(t, v, twoSigs, xdoc); c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonSeveral {
		t.Fatalf("two signature files: %+v", c)
	}
}

// An ASiC-S may carry a CAdES signature of its one document: it is checked as the .p7s it is.
func TestASiCSWithCAdES(t *testing.T) {
	v := verifier(t)
	doc, p7s := read(t, "test-fox.txt"), read(t, "bes-detached.p7s")
	asics := buildZip(t, zent{"mimetype", []byte(mimeASiCS)}, zent{"test-fox.txt", doc}, zent{"META-INF/signature.p7s", p7s})
	want := xverify(t, v, p7s, doc)
	if got := xverify(t, v, asics, doc); got.Outcome != want.Outcome || got.Reason != want.Reason || got.Format != want.Format {
		t.Fatalf("ASiC-S %+v, .p7s %+v", got, want)
	}
	if c := xverify(t, v, asics, append(bytes.Clone(doc), 'x')); c.Reason != domain.SigReasonOtherDocument {
		t.Fatalf("other document: %+v", c)
	}
}
