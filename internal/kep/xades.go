package kep

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/russellhaering/goxmldsig/etreeutils"

	uapki "github.com/igorrius/uapki-go"
	"golang.org/x/crypto/cryptobyte"
	cbasn1 "golang.org/x/crypto/cryptobyte/asn1"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// XAdES (ETSI EN 319 132) is how Дія signs by default: an XML signature, alone (detached, a .xml) or in an ASiC
// container (ETSI EN 319 162: a ZIP with the document and META-INF/signatures*.xml). The engine reads CMS only, so
// the XML is checked here, step by step, with the engine doing the cryptography (DIGEST, a raw signature check, the
// time-stamp's CMS and the certificates):
//
//  1. exactly one ds:Signature, no duplicated Id (signature wrapping), no DTD;
//  2. SignedInfo has exactly two references: the document (no transforms) and the XAdES SignedProperties of this
//     very signature (found by the Id the reference names, inside QualifyingProperties targeting the signature);
//  3. each reference's digest: the document's own bytes, the canonicalised SignedProperties;
//  4. the signature value over the canonicalised SignedInfo with the KeyInfo certificate;
//  5. that certificate is the one SigningCertificate(V2) in the signed properties names (its digest);
//  6. the SignatureTimeStamp, if any: a valid time-stamp whose imprint is the canonicalised SignatureValue;
//  7. the chain to the trusted list and the revocation status, as for CAdES.
//
// Everything decided afterwards reads the elements found and checked here, never searches the tree again.

// XML namespaces and algorithms.
const (
	nsDS    = "http://www.w3.org/2000/09/xmldsig#"
	nsXAdES = "http://uri.etsi.org/01903/v1.3.2#"

	algExcC14N = "http://www.w3.org/2001/10/xml-exc-c14n#"
	algC14N    = "http://www.w3.org/TR/2001/REC-xml-c14n-20010315"

	typeSignedProperties = "http://uri.etsi.org/01903#SignedProperties"

	mimeASiCE = "application/vnd.etsi.asic-e+zip"
	mimeASiCS = "application/vnd.etsi.asic-s+zip"
)

// digestAlgs maps XML digest algorithms to their OIDs.
var digestAlgs = map[string]string{
	"http://www.w3.org/2001/04/xmlenc#dstu7564-256": "1.2.804.2.1.1.1.1.2.2.1",
	"http://www.w3.org/2001/04/xmlenc#dstu7564-384": "1.2.804.2.1.1.1.1.2.2.2",
	"http://www.w3.org/2001/04/xmlenc#dstu7564-512": "1.2.804.2.1.1.1.1.2.2.3",
	"http://www.w3.org/2001/04/xmlenc#sha256":       "2.16.840.1.101.3.4.2.1",
	"http://www.w3.org/2001/04/xmldsig-more#sha384": "2.16.840.1.101.3.4.2.2",
	"http://www.w3.org/2001/04/xmlenc#sha512":       "2.16.840.1.101.3.4.2.3",
}

// signAlg is an XML signature algorithm: its OID and whether its value is ECDSA's r||s (DER for the engine).
type signAlg struct {
	oid   string
	ecdsa bool
}

var signAlgs = map[string]signAlg{
	"http://www.w3.org/2001/04/xmldsig-more#dstu4145-dstu7564-256": {oid: "1.2.804.2.1.1.1.1.3.6.1.1"},
	"http://www.w3.org/2001/04/xmldsig-more#dstu4145-dstu7564-384": {oid: "1.2.804.2.1.1.1.1.3.6.1.2"},
	"http://www.w3.org/2001/04/xmldsig-more#dstu4145-dstu7564-512": {oid: "1.2.804.2.1.1.1.1.3.6.1.3"},
	"http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha256":          {oid: "1.2.840.10045.4.3.2", ecdsa: true},
	"http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha384":          {oid: "1.2.840.10045.4.3.3", ecdsa: true},
	"http://www.w3.org/2001/04/xmldsig-more#ecdsa-sha512":          {oid: "1.2.840.10045.4.3.4", ecdsa: true},
}

// XAdES errors: the upload is not a signature of the document that can be read.
var (
	errXAdES        = errors.New("kep: not a readable XAdES signature")
	errSeveralXAdES = errors.New("kep: the file carries several signatures")
	errXAdESOther   = errors.New("kep: the signature is not of the document")
)

// Limits on a container: a signature file is small; the document is the size of the PDF (at most
// domain.MaxDocumentSize). What a container unpacks is bounded per part (maxASiCMeta for the mimetype and META-INF,
// maxASiCEntry for the document) and in all (maxASiCTotal), whatever the sizes it declares.
const (
	maxASiCEntries = 16
	maxASiCEntry   = domain.MaxDocumentSize
	maxASiCMeta    = 4 << 20
	maxASiCTotal   = maxASiCEntry + 2*maxASiCMeta
)

// IsASiC says whether an upload is an ASiC container (a ZIP whose first entry is "mimetype" naming ASiC).
func IsASiC(b []byte) bool {
	head := b[:min(len(b), 512)]
	return bytes.HasPrefix(head, []byte("PK\x03\x04")) && bytes.Contains(head, []byte("mimetype")) &&
		bytes.Contains(head, []byte("application/vnd.etsi.asic-"))
}

// IsXAdES says whether an upload is an XML signature (XAdES alone, a .xml).
func IsXAdES(b []byte) bool {
	head := bytes.TrimLeft(bytes.TrimPrefix(b[:min(len(b), 4096)], []byte("\xef\xbb\xbf")), " \t\r\n")
	return bytes.HasPrefix(head, []byte("<")) && bytes.Contains(b[:min(len(b), 4096)], []byte("xmldsig#"))
}

// asic is a container's content: the signature (XML, or a CAdES .p7s in an ASiC-S) and the one document in it with
// its name.
type asic struct {
	sig   []byte
	cades bool
	doc   []byte
	name  string
}

// readASiC reads an ASiC-E or ASiC-S container. Only the parts the standard names are allowed: mimetype, the
// manifests in META-INF, one signature file and one document.
func readASiC(b []byte) (asic, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return asic{}, fmt.Errorf("%w: %w", errXAdES, err)
	}
	if len(zr.File) == 0 || len(zr.File) > maxASiCEntries || zr.File[0].Name != "mimetype" {
		return asic{}, fmt.Errorf("%w: not an ASiC container", errXAdES)
	}
	var out asic
	var mime string
	sigs := 0
	budget := int64(maxASiCTotal)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		limit := int64(maxASiCMeta)
		if f.Name != "mimetype" && !strings.HasPrefix(f.Name, "META-INF/") {
			limit = maxASiCEntry
		}
		data, err := readEntry(f, min(limit, budget))
		if err != nil {
			return asic{}, err
		}
		budget -= int64(len(data))
		name := f.Name
		switch {
		case name == "mimetype":
			mime = strings.TrimSpace(string(data))
		case name == "META-INF/manifest.xml" || name == "META-INF/ASiCManifest.xml":
			// the ODF manifest lists the files; nothing in it is signed
		case strings.HasPrefix(name, "META-INF/") && strings.Contains(strings.ToLower(path.Base(name)), "signatures") &&
			strings.HasSuffix(name, ".xml"):
			sigs++
			out.sig = data
		case strings.HasPrefix(name, "META-INF/") && strings.Contains(strings.ToLower(path.Base(name)), "signature") &&
			strings.HasSuffix(name, ".p7s"):
			sigs++
			out.sig, out.cades = data, true
		case strings.HasPrefix(name, "META-INF/"):
			return asic{}, fmt.Errorf("%w: unexpected %q in the container", errXAdES, name)
		default:
			if out.doc != nil {
				return asic{}, fmt.Errorf("%w: more than one document in the container", errXAdESOther)
			}
			out.doc, out.name = data, name
		}
	}
	switch {
	case mime != mimeASiCE && mime != mimeASiCS:
		return asic{}, fmt.Errorf("%w: mimetype %q", errXAdES, mime)
	case sigs > 1:
		return asic{}, errSeveralXAdES
	case sigs == 0 || out.doc == nil:
		return asic{}, fmt.Errorf("%w: no signature or no document in the container", errXAdES)
	case out.cades && mime != mimeASiCS:
		// In an ASiC-E the CAdES signature covers a manifest, not the document: not read.
		return asic{}, fmt.Errorf("%w: a CAdES signature in an ASiC-E container", errXAdES)
	}
	return out, nil
}

// readEntry unpacks one part of a container, at most limit bytes.
func readEntry(f *zip.File, limit int64) ([]byte, error) {
	if limit < 0 || f.UncompressedSize64 > uint64(limit) { //nolint:gosec // G115: limit is not negative here
		return nil, fmt.Errorf("%w: %q is too large", errXAdES, f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errXAdES, err)
	}
	defer rc.Close() //nolint:errcheck // read only
	// The declared size can lie: read one byte more than allowed to see it.
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errXAdES, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: %q is too large", errXAdES, f.Name)
	}
	return data, nil
}

// xmlSig is a ds:Signature with the elements the checks found in it.
type xmlSig struct {
	sig        *etree.Element
	signedInfo *etree.Element
	value      *etree.Element
	props      *etree.Element // xades:SignedProperties
	unsigned   *etree.Element // xades:UnsignedSignatureProperties, nil without
	siC14N     string         // SignedInfo's CanonicalizationMethod
	alg        signAlg
	docRef     xmlRef
	propsRef   xmlRef
	cert       []byte
}

// xmlRef is a ds:Reference.
type xmlRef struct {
	uri        string
	digestAlgo string // OID
	digest     []byte
	c14n       string // the transform of the SignedProperties reference ("" for the document)
}

// is says whether el is the element local in namespace ns.
func is(el *etree.Element, ns, local string) bool {
	return el != nil && el.Tag == local && el.NamespaceURI() == ns
}

// children returns el's child elements named local in namespace ns.
func children(el *etree.Element, ns, local string) []*etree.Element {
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		if is(c, ns, local) {
			out = append(out, c)
		}
	}
	return out
}

// child returns el's one child element named local in namespace ns; nil if there is none or more than one.
func child(el *etree.Element, ns, local string) *etree.Element {
	c := children(el, ns, local)
	if len(c) != 1 {
		return nil
	}
	return c[0]
}

// descendants returns the elements below el named local in namespace ns.
func descendants(el *etree.Element, ns, local string) []*etree.Element {
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		if is(c, ns, local) {
			out = append(out, c)
		}
		out = append(out, descendants(c, ns, local)...)
	}
	return out
}

func idOf(el *etree.Element) string {
	for _, k := range []string{"Id", "ID", "id"} {
		if v := el.SelectAttrValue(k, ""); v != "" {
			return v
		}
	}
	return ""
}

// parseXAdES finds the one signature in the XML and everything the checks need, refusing what could make the
// signed part differ from what is then read (several signatures, duplicated Ids, references elsewhere).
func parseXAdES(b []byte) (*xmlSig, error) {
	if bytes.Contains(b, []byte("<!DOCTYPE")) || bytes.Contains(b, []byte("<!ENTITY")) {
		return nil, fmt.Errorf("%w: a DTD", errXAdES)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(b); err != nil {
		return nil, fmt.Errorf("%w: %w", errXAdES, err)
	}
	root := doc.Root()
	if root == nil {
		return nil, fmt.Errorf("%w: empty", errXAdES)
	}
	ids := map[string]bool{}
	all := append([]*etree.Element{root}, descendantsAll(root)...)
	for _, el := range all {
		if id := idOf(el); id != "" {
			if ids[id] {
				return nil, fmt.Errorf("%w: Id %q twice", errXAdES, id)
			}
			ids[id] = true
		}
	}
	var sigs []*etree.Element
	for _, el := range all {
		if is(el, nsDS, "Signature") {
			sigs = append(sigs, el)
		}
	}
	switch {
	case len(sigs) > 1:
		return nil, errSeveralXAdES
	case len(sigs) == 0:
		return nil, fmt.Errorf("%w: no ds:Signature", errXAdES)
	}
	s := &xmlSig{sig: sigs[0]}
	s.signedInfo = child(s.sig, nsDS, "SignedInfo")
	s.value = child(s.sig, nsDS, "SignatureValue")
	if s.signedInfo == nil || s.value == nil {
		return nil, fmt.Errorf("%w: no SignedInfo or SignatureValue", errXAdES)
	}
	cm := child(s.signedInfo, nsDS, "CanonicalizationMethod")
	sm := child(s.signedInfo, nsDS, "SignatureMethod")
	if cm == nil || sm == nil || !c14nKnown(cm.SelectAttrValue("Algorithm", "")) {
		return nil, fmt.Errorf("%w: canonicalisation", errXAdES)
	}
	s.siC14N = cm.SelectAttrValue("Algorithm", "")
	alg, ok := signAlgs[sm.SelectAttrValue("Algorithm", "")]
	if !ok {
		return nil, fmt.Errorf("%w: signature algorithm %q", errXAdES, sm.SelectAttrValue("Algorithm", ""))
	}
	s.alg = alg

	// The signed properties: inside this signature's QualifyingProperties.
	sigID := idOf(s.sig)
	var qps []*etree.Element
	for _, obj := range children(s.sig, nsDS, "Object") {
		for _, qp := range children(obj, nsXAdES, "QualifyingProperties") {
			if sigID != "" && qp.SelectAttrValue("Target", "") == "#"+sigID {
				qps = append(qps, qp)
			}
		}
	}
	if len(qps) != 1 {
		return nil, fmt.Errorf("%w: no QualifyingProperties for the signature", errXAdES)
	}
	s.props = child(qps[0], nsXAdES, "SignedProperties")
	if s.props == nil || idOf(s.props) == "" {
		return nil, fmt.Errorf("%w: no SignedProperties", errXAdES)
	}
	if up := child(qps[0], nsXAdES, "UnsignedProperties"); up != nil {
		s.unsigned = child(up, nsXAdES, "UnsignedSignatureProperties")
	}

	// Exactly two references: the document and these SignedProperties.
	refs := children(s.signedInfo, nsDS, "Reference")
	if len(refs) != 2 {
		return nil, fmt.Errorf("%w: %d references", errXAdES, len(refs))
	}
	for _, r := range refs {
		ref, err := readRef(r)
		if err != nil {
			return nil, err
		}
		switch {
		case r.SelectAttrValue("Type", "") == typeSignedProperties:
			if ref.uri != "#"+idOf(s.props) || s.propsRef.uri != "" {
				return nil, fmt.Errorf("%w: the SignedProperties reference", errXAdES)
			}
			s.propsRef = ref
		case strings.HasPrefix(ref.uri, "#") || ref.c14n != "" || s.docRef.digest != nil:
			// The document is a separate file: no same-document reference, no transforms.
			return nil, fmt.Errorf("%w: the document reference", errXAdES)
		default:
			s.docRef = ref
		}
	}
	if s.propsRef.uri == "" || s.docRef.digest == nil {
		return nil, fmt.Errorf("%w: references", errXAdES)
	}

	kis := children(s.sig, nsDS, "KeyInfo")
	if len(kis) != 1 {
		return nil, fmt.Errorf("%w: KeyInfo", errXAdES)
	}
	certs := descendants(kis[0], nsDS, "X509Certificate")
	if len(certs) == 0 {
		return nil, fmt.Errorf("%w: no certificate", errXAdES)
	}
	// KeyInfo is not signed: the certificate is bound by SigningCertificate in the signed properties (checked later).
	cert, err := b64(certs[0].Text())
	if err != nil || len(cert) == 0 {
		return nil, fmt.Errorf("%w: certificate", errXAdES)
	}
	s.cert = cert
	return s, nil
}

func descendantsAll(el *etree.Element) []*etree.Element {
	var out []*etree.Element
	for _, c := range el.ChildElements() {
		out = append(out, c)
		out = append(out, descendantsAll(c)...)
	}
	return out
}

func c14nKnown(alg string) bool { return alg == algExcC14N || alg == algC14N }

func readRef(r *etree.Element) (xmlRef, error) {
	var ref xmlRef
	ref.uri = r.SelectAttrValue("URI", "")
	if ref.uri == "" {
		return ref, fmt.Errorf("%w: a reference without URI", errXAdES)
	}
	if ts := children(r, nsDS, "Transforms"); len(ts) > 0 {
		if len(ts) > 1 {
			return ref, fmt.Errorf("%w: transforms", errXAdES)
		}
		t := children(ts[0], nsDS, "Transform")
		if len(t) != 1 || !c14nKnown(t[0].SelectAttrValue("Algorithm", "")) {
			return ref, fmt.Errorf("%w: transforms", errXAdES)
		}
		ref.c14n = t[0].SelectAttrValue("Algorithm", "")
	}
	dm := child(r, nsDS, "DigestMethod")
	dv := child(r, nsDS, "DigestValue")
	if dm == nil || dv == nil {
		return ref, fmt.Errorf("%w: digest", errXAdES)
	}
	oid, ok := digestAlgs[dm.SelectAttrValue("Algorithm", "")]
	if !ok {
		return ref, fmt.Errorf("%w: digest algorithm %q", errXAdES, dm.SelectAttrValue("Algorithm", ""))
	}
	d, err := b64(dv.Text())
	if err != nil || len(d) == 0 {
		return ref, fmt.Errorf("%w: digest value", errXAdES)
	}
	ref.digestAlgo, ref.digest = oid, d
	return ref, nil
}

func b64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
}

// canonical is el canonicalised by alg, with the namespaces its ancestors declare.
func canonical(el *etree.Element, alg string) ([]byte, error) {
	ctx, err := etreeutils.NSBuildParentContext(el)
	if err != nil {
		return nil, err
	}
	detached, err := etreeutils.NSDetatch(ctx, el)
	if err != nil {
		return nil, err
	}
	var c dsig.Canonicalizer
	switch alg {
	case algExcC14N:
		c = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	case algC14N:
		c = dsig.MakeC14N10RecCanonicalizer()
	default:
		return nil, fmt.Errorf("%w: canonicalisation %q", errXAdES, alg)
	}
	return c.Canonicalize(detached)
}

// digest hashes b with the algorithm oid in the engine.
func (v *Verifier) digest(ctx context.Context, oid string, b []byte) ([]byte, error) {
	d, err := v.eng.Digest(ctx, oid, b) // by pointer: a large document is not copied through the JSON request
	if err != nil {
		return nil, fmt.Errorf("kep: digest: %w", err)
	}
	return d, nil
}

// ecdsaDER turns an XML ECDSA value (r||s) into the DER the engine reads.
func ecdsaDER(rs []byte) ([]byte, error) {
	if len(rs) == 0 || len(rs)%2 != 0 {
		return nil, fmt.Errorf("%w: ECDSA value", errXAdES)
	}
	n := len(rs) / 2
	return asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(rs[:n]), new(big.Int).SetBytes(rs[n:])})
}

// xadesCore is what the checks that need no network found: the signature over the right things by the named
// certificate.
type xadesCore struct {
	statusSignature string // VALID, INVALID, FAILED
	statusDigest    string // VALID, INVALID
	certBound       bool   // SigningCertificate names the KeyInfo certificate
	signingTime     *time.Time
}

// checkCore checks the references, the signature value and the certificate binding of s against document.
func (v *Verifier) checkCore(ctx context.Context, s *xmlSig, document []byte) (xadesCore, error) {
	out := xadesCore{statusDigest: "VALID"}
	d, err := v.digest(ctx, s.docRef.digestAlgo, document)
	if err != nil {
		return out, err
	}
	if !bytes.Equal(d, s.docRef.digest) {
		out.statusDigest = "INVALID"
	}
	propsAlg := s.propsRef.c14n
	if propsAlg == "" {
		propsAlg = algC14N // a same-document reference without transforms is the inclusive canonical form
	}
	pc, err := canonical(s.props, propsAlg)
	if err != nil {
		return out, fmt.Errorf("%w: %w", errXAdES, err)
	}
	if d, err = v.digest(ctx, s.propsRef.digestAlgo, pc); err != nil {
		return out, err
	}
	propsOK := bytes.Equal(d, s.propsRef.digest)
	si, err := canonical(s.signedInfo, s.siC14N)
	if err != nil {
		return out, fmt.Errorf("%w: %w", errXAdES, err)
	}
	value, err := b64(s.value.Text())
	if err != nil || len(value) == 0 {
		return out, fmt.Errorf("%w: signature value", errXAdES)
	}
	if s.alg.ecdsa {
		if value, err = ecdsaDER(value); err != nil {
			return out, err
		}
	}
	out.statusSignature, err = v.eng.VerifyRaw(ctx, uapki.RawVerifyRequest{SignAlgo: s.alg.oid, Signature: value,
		Content: si, SignerCert: s.cert})
	if err != nil {
		return out, fmt.Errorf("kep: %w", err)
	}
	ssp := child(s.props, nsXAdES, "SignedSignatureProperties")
	if ssp == nil {
		return out, fmt.Errorf("%w: no SignedSignatureProperties", errXAdES)
	}
	if out.certBound, err = v.certBound(ctx, ssp, s.cert); err != nil {
		return out, err
	}
	// Changed signed properties, or a certificate other than the one they name, break the signature itself.
	if !propsOK || !out.certBound {
		out.statusSignature = "INVALID"
	}
	if st := child(ssp, nsXAdES, "SigningTime"); st != nil {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(st.Text())); err == nil {
			t = t.UTC()
			out.signingTime = &t
		}
	}
	return out, nil
}

// certBound: the signed properties name exactly one signing certificate, and it is cert (by its digest).
func (v *Verifier) certBound(ctx context.Context, ssp *etree.Element, cert []byte) (bool, error) {
	var certs []*etree.Element
	for _, name := range []string{"SigningCertificateV2", "SigningCertificate"} {
		for _, sc := range children(ssp, nsXAdES, name) {
			certs = append(certs, children(sc, nsXAdES, "Cert")...)
		}
	}
	if len(certs) != 1 {
		return false, nil
	}
	cd := child(certs[0], nsXAdES, "CertDigest")
	if cd == nil {
		return false, nil
	}
	dm, dv := child(cd, nsDS, "DigestMethod"), child(cd, nsDS, "DigestValue")
	if dm == nil || dv == nil {
		return false, nil
	}
	oid, ok := digestAlgs[dm.SelectAttrValue("Algorithm", "")]
	want, err := b64(dv.Text())
	if !ok || err != nil {
		return false, nil
	}
	got, err := v.digest(ctx, oid, cert)
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, want), nil
}

// tstInfo is RFC 3161's TSTInfo, as far as it is read here: the imprint and the time.
type tstInfo struct {
	hashAlgo string
	hash     []byte
	genTime  time.Time
}

// readTSTInfo reads version, policy, messageImprint, serialNumber and genTime; what follows is not needed.
func readTSTInfo(b []byte) (tstInfo, error) {
	var out tstInfo
	in := cryptobyte.String(b)
	var seq, imprint, alg cryptobyte.String
	var version int64
	var policy, algo asn1.ObjectIdentifier
	var serial big.Int
	var gt cryptobyte.String
	var tag cbasn1.Tag
	if !in.ReadASN1(&seq, cbasn1.SEQUENCE) || !in.Empty() ||
		!seq.ReadASN1Integer(&version) || version != 1 ||
		!seq.ReadASN1ObjectIdentifier(&policy) ||
		!seq.ReadASN1(&imprint, cbasn1.SEQUENCE) ||
		!imprint.ReadASN1(&alg, cbasn1.SEQUENCE) || !alg.ReadASN1ObjectIdentifier(&algo) ||
		!imprint.ReadASN1Bytes(&out.hash, cbasn1.OCTET_STRING) ||
		!seq.ReadASN1Integer(&serial) ||
		!seq.ReadAnyASN1(&gt, &tag) || tag != cbasn1.GeneralizedTime {
		return out, errors.New("kep: TSTInfo")
	}
	out.hashAlgo = algo.String()
	// GeneralizedTime in UTC, maybe with a fraction of a second (RFC 3161 2.4.2).
	t, err := time.Parse("20060102150405.999999999Z", string(gt))
	if err != nil {
		return out, fmt.Errorf("kep: TSTInfo time: %w", err)
	}
	out.genTime = t.UTC()
	return out, nil
}

// sigTimeStamp checks the SignatureTimeStamp: a valid time-stamp, its chain trusted, over the canonicalised
// SignatureValue. nil without one; an error when there is one that does not hold.
func (v *Verifier) sigTimeStamp(ctx context.Context, s *xmlSig) (*time.Time, string, error) {
	if s.unsigned == nil {
		return nil, "", nil
	}
	tss := children(s.unsigned, nsXAdES, "SignatureTimeStamp")
	switch {
	case len(tss) == 0:
		return nil, "", nil
	case len(tss) > 1:
		return nil, "several signature time-stamps", nil
	}
	alg := algC14N
	if cm := child(tss[0], nsDS, "CanonicalizationMethod"); cm != nil {
		alg = cm.SelectAttrValue("Algorithm", "")
	}
	ets := child(tss[0], nsXAdES, "EncapsulatedTimeStamp")
	if ets == nil || !c14nKnown(alg) {
		return nil, "unreadable signature time-stamp", nil
	}
	token, err := b64(ets.Text())
	if err != nil {
		return nil, "unreadable signature time-stamp", nil
	}
	res, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: token, Validation: uapki.Chain})
	if err != nil {
		return nil, "signature time-stamp: " + err.Error(), nil
	}
	var top struct {
		Infos []signatureInfo `json:"signatureInfos"`
	}
	if err := json.Unmarshal(res.Raw, &top); err != nil || len(top.Infos) != 1 {
		return nil, "signature time-stamp: not one signer", nil
	}
	if top.Infos[0].Status != "TOTAL-VALID" {
		return nil, "signature time-stamp: " + top.Infos[0].Status, nil
	}
	if _, trusted := top.Infos[0].path(); !trusted {
		return nil, "signature time-stamp: untrusted", nil
	}
	info, err := readTSTInfo(res.Content)
	if err != nil {
		return nil, "signature time-stamp: TSTInfo", nil
	}
	sv, err := canonical(s.value, alg)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", errXAdES, err)
	}
	d, err := v.digest(ctx, info.hashAlgo, sv)
	if err != nil {
		return nil, "", err
	}
	if !bytes.Equal(d, info.hash) {
		return nil, "signature time-stamp is of another signature", nil
	}
	return &info.genTime, "", nil
}

// certChain builds the signer's chain up to a certificate the trusted list vouches for, with the certificates the
// signature carries (CertificateValues) added to the engine's cache. at is the time the chain must have been valid
// at (a certificate expired then spoils it).
func (v *Verifier) certChain(ctx context.Context, s *xmlSig, at time.Time) (string, []chainCert, error) {
	if s.unsigned != nil {
		for _, cv := range children(s.unsigned, nsXAdES, "CertificateValues") {
			for _, e := range children(cv, nsXAdES, "EncapsulatedX509Certificate") {
				if c, err := b64(e.Text()); err == nil && len(c) > 0 {
					_ = v.eng.AddCerts(ctx, c) // a bad one is just not used
				}
			}
		}
	}
	type certResult struct {
		Subject    string `json:"subjectCertId"`
		Issuer     string `json:"issuerCertId"`
		Trusted    bool   `json:"trusted"`
		SelfSigned bool   `json:"selfSigned"`
		Status     string `json:"statusSignature"`
		Validity   struct {
			NotBefore string `json:"notBefore"`
			NotAfter  string `json:"notAfter"`
		} `json:"validity"`
	}
	// In the cache, the signer's certificate is found by its id afterwards (its name, its tax number).
	if err := v.eng.AddCerts(ctx, s.cert); err != nil {
		return "", nil, fmt.Errorf("%w: certificate: %w", errXAdES, err)
	}
	var chain []chainCert
	params := map[string]any{"bytes": s.cert}
	signerID := ""
	for range 8 {
		var r certResult
		err := v.eng.Call(ctx, "VERIFY_CERT", params, &r)
		if ue := (*uapki.Error)(nil); errors.As(err, &ue) {
			break // no issuer found: the chain ends untrusted
		} else if err != nil {
			return "", nil, fmt.Errorf("kep: %w", err)
		}
		if signerID == "" {
			signerID = r.Subject
		}
		nb, na := uapkiTime(r.Validity.NotBefore), uapkiTime(r.Validity.NotAfter)
		expired := nb == nil || na == nil || at.Before(*nb) || at.After(*na)
		entity := "INTERMEDIATE"
		if len(chain) == 0 {
			entity = "SIGNER"
		}
		c := chainCert{Entity: entity, Subject: r.Subject, Issuer: r.Issuer, Trusted: r.Trusted && r.Status == "VALID",
			Expired: expired, SelfSigned: r.SelfSigned}
		chain = append(chain, c)
		if r.Status != "VALID" || c.Trusted || r.SelfSigned || r.Issuer == "" {
			break
		}
		params = map[string]any{"certId": r.Issuer}
	}
	return signerID, chain, nil
}

// xadesFormat names the level the signature carries.
func xadesFormat(s *xmlSig, stamped bool) string {
	switch {
	case !stamped:
		return "XAdES-B-B"
	case s.unsigned != nil && len(children(s.unsigned, nsXAdES, "CertificateValues")) > 0 &&
		len(children(s.unsigned, nsXAdES, "RevocationValues")) > 0:
		return "XAdES-B-LT"
	default:
		return "XAdES-B-T"
	}
}

// verifyXAdES checks an XML signature (or an ASiC container holding one) of document.
func (v *Verifier) verifyXAdES(ctx context.Context, upload, document []byte) (domain.SignatureCheck, error) {
	if p7s, ok, err := cadesInASiC(upload, document); ok {
		if err != nil {
			return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonOtherDocument, Detail: err.Error()}, nil
		}
		return v.verifyCAdES(ctx, p7s, document)
	}
	xml, err := v.xadesOf(upload, document)
	switch {
	case errors.Is(err, errSeveralXAdES):
		return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonSeveral}, nil
	case errors.Is(err, errXAdESOther):
		return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonOtherDocument, Detail: err.Error()}, nil
	case err != nil:
		return domain.SignatureCheck{}, err
	}
	s, err := parseXAdES(xml)
	switch {
	case errors.Is(err, errSeveralXAdES):
		return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonSeveral}, nil
	case err != nil:
		return domain.SignatureCheck{}, err
	}
	core, err := v.checkCore(ctx, s, document)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	tsTime, tsProblem, err := v.sigTimeStamp(ctx, s)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	at := v.now().UTC()
	if tsTime != nil {
		at = *tsTime
	}
	signerID, chain, err := v.certChain(ctx, s, at)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	si := signatureInfo{Format: xadesFormat(s, tsTime != nil), StatusSignature: core.statusSignature,
		StatusDigest: core.statusDigest, SignerCertID: signerID, Chain: chain, Status: "TOTAL-VALID"}
	if core.signingTime != nil {
		si.SigningTime = core.signingTime.Format(time.DateTime)
	}
	if tsTime != nil {
		si.SignatureTS = &timeStamp{GenTime: tsTime.Format(time.DateTime)}
		si.BestTime = tsTime.Format(time.DateTime)
	}
	if !core.certBound {
		si.Warnings = append(si.Warnings, "SIGNING_CERTIFICATE_ATTRIBUTE_MISMATCH")
	}
	if tsProblem != "" {
		si.Status = "TOTAL-FAILED"
		si.Warnings = append(si.Warnings, tsProblem)
	}
	if signerID == "" {
		// The certificate could not even be read: nothing vouches for the signer.
		si.StatusSignature = "FAILED"
	}
	summary, _ := json.Marshal(map[string]any{"signatureInfos": []signatureInfo{si}})
	rep := report{Validation: summary}
	out := v.check(ctx, []signatureInfo{si}, nil, document, &rep)
	out.Report, err = json.Marshal(rep)
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: report: %w", err)
	}
	return out, nil
}

// cadesInASiC returns the CAdES signature of an ASiC-S container (ok); its document must be the document itself.
func cadesInASiC(upload, document []byte) (p7s []byte, ok bool, err error) {
	if !IsASiC(upload) {
		return nil, false, nil
	}
	c, err := readASiC(upload)
	if err != nil || !c.cades {
		return nil, false, nil // an XAdES container, or one the XAdES path reports on
	}
	if !bytes.Equal(c.doc, document) {
		return nil, true, fmt.Errorf("%w: the container holds another file", errXAdESOther)
	}
	return c.sig, true, nil
}

// xadesOf returns the signature XML of an upload; a container's document must be the document itself.
func (v *Verifier) xadesOf(upload, document []byte) ([]byte, error) {
	if !IsASiC(upload) {
		return upload, nil
	}
	c, err := readASiC(upload)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(c.doc, document) {
		return nil, fmt.Errorf("%w: the container holds another file", errXAdESOther)
	}
	s, err := parseXAdES(c.sig)
	if err != nil {
		return nil, err
	}
	// The signed reference must name the file the container holds.
	if name, err := url.PathUnescape(s.docRef.uri); err != nil || strings.TrimPrefix(name, "./") != c.name {
		return nil, fmt.Errorf("%w: the signature names %q, the container holds %q", errXAdESOther, s.docRef.uri, c.name)
	}
	return c.sig, nil
}

// readXAdESSigner reads whose an XML signature is, checking it covers document (no network).
func (v *Verifier) readXAdESSigner(ctx context.Context, upload, document []byte) (domain.SignatureCheck, error) {
	if p7s, ok, err := cadesInASiC(upload, document); ok {
		if err != nil {
			return domain.SignatureCheck{}, err
		}
		return v.ReadSigner(ctx, p7s, document)
	}
	xml, err := v.xadesOf(upload, document)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	s, err := parseXAdES(xml)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	core, err := v.checkCore(ctx, s, document)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	if core.statusSignature != "VALID" || core.statusDigest != "VALID" {
		return domain.SignatureCheck{}, errors.New("kep: the XML signature does not hold")
	}
	c, err := v.eng.Cert(ctx, "", s.cert)
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: %w", err)
	}
	var out domain.SignatureCheck
	fillCert(&out, c)
	return out, nil
}
