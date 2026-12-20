package kep

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	uapki "github.com/igorrius/uapki-go"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// pdfcpu keeps no configuration directory on a server.
func init() { model.ConfigPath = "disable" }

// PAdES errors: the upload is a PDF but not a signed copy of the document.
var (
	errNoPAdES      = errors.New("kep: the PDF carries no signature")
	errSeveralPAdES = errors.New("kep: the PDF carries several signatures")
	errPAdESChanged = errors.New("kep: the signed PDF is not the document")
)

var byteRangeRe = regexp.MustCompile(`/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s*\]`)

// pades is a PAdES signature found in a PDF.
type pades struct {
	// signed is what the signature covers (the ByteRange: the signed revision without the signature itself).
	signed []byte
	// revision is the signed revision of the PDF, up to the end of the ByteRange.
	revision []byte
	// cms is the CAdES signature (DER).
	cms []byte
}

// IsPDF says whether an upload is a PDF (a PAdES signed document) rather than a .p7s.
func IsPDF(b []byte) bool {
	i := bytes.Index(b[:min(len(b), 1024)], []byte("%PDF-"))
	return i >= 0
}

// extractPAdES finds the one document signature of a PDF. Document time-stamps (ETSI.RFC3161) are not signatures of
// a person and are skipped.
func extractPAdES(pdf []byte) (pades, error) {
	var found []pades
	for _, m := range byteRangeRe.FindAllSubmatchIndex(pdf, -1) {
		n := make([]int, 4)
		for i := range n {
			v, err := strconv.Atoi(string(pdf[m[2+2*i]:m[3+2*i]]))
			if err != nil {
				return pades{}, errNoPAdES
			}
			n[i] = v
		}
		a, b, c, d := n[0], n[1], n[2], n[3]
		// c and d are checked against the file one at a time: their sum can overflow.
		if a != 0 || b <= 0 || c <= b || c > len(pdf) || d < 0 || d > len(pdf)-c || pdf[b] != '<' || pdf[c-1] != '>' {
			return pades{}, errNoPAdES
		}
		// The signature dictionary around the ByteRange says what it is.
		lo, hi := max(0, m[0]-4096), min(len(pdf), m[1]+512)
		if lo > b || hi < c { // the dictionary is around the /Contents gap
			lo, hi = max(0, min(lo, b-4096)), min(len(pdf), max(hi, c+4096))
		}
		dict := pdf[lo:hi]
		if bytes.Contains(dict, []byte("/ETSI.RFC3161")) && !bytes.Contains(dict, []byte("/ETSI.CAdES.detached")) &&
			!bytes.Contains(dict, []byte("/adbe.pkcs7.detached")) {
			continue
		}
		raw, err := hex.DecodeString(string(bytes.TrimSpace(pdf[b+1 : c-1])))
		if err != nil {
			return pades{}, errNoPAdES
		}
		cms, err := derPrefix(raw)
		if err != nil {
			return pades{}, errNoPAdES
		}
		signed := make([]byte, 0, b+d)
		signed = append(append(signed, pdf[:b]...), pdf[c:c+d]...)
		found = append(found, pades{signed: signed, revision: pdf[:c+d], cms: cms})
	}
	switch len(found) {
	case 0:
		return pades{}, errNoPAdES
	case 1:
		return found[0], nil
	}
	return pades{}, errSeveralPAdES
}

// derPrefix trims the zero padding after a DER value.
func derPrefix(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != 0x30 {
		return nil, errors.New("not a DER sequence")
	}
	l, hdr := int(b[1]), 2
	if l&0x80 != 0 {
		k := l & 0x7f
		if k == 0 || k > 4 || len(b) < 2+k {
			return nil, errors.New("bad DER length")
		}
		l = 0
		for _, x := range b[2 : 2+k] {
			l = l<<8 | int(x)
		}
		hdr += k
	}
	if hdr+l > len(b) {
		return nil, errors.New("DER value is cut")
	}
	return b[:hdr+l], nil
}

// samePDF checks that the signed revision is the document with only a signature added: the document's bytes come
// first, unchanged (an incremental update), and the update changes no page's content, resources or size and adds
// no annotation but signature fields. A signer cannot sign a changed copy and pass it off as the document.
func samePDF(ctx context.Context, doc, revision []byte) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: %v", errPAdESChanged, r)
		}
	}()
	if !bytes.HasPrefix(revision, doc) {
		return fmt.Errorf("%w: not an update of the document", errPAdESChanged)
	}
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	before, err := api.ReadContext(ctx, bytes.NewReader(doc), conf)
	if err != nil {
		return fmt.Errorf("%w: %w", errPAdESChanged, err)
	}
	after, err := api.ReadContext(ctx, bytes.NewReader(revision), conf)
	if err != nil {
		return fmt.Errorf("%w: %w", errPAdESChanged, err)
	}
	return compareRevisions(before.XRefTable, after.XRefTable)
}

func compareRevisions(before, after *model.XRefTable) error {
	changed := func(why string, nr int) error { return fmt.Errorf("%w: object %d %s", errPAdESChanged, nr, why) }
	catalogNr, infoNr := -1, -1
	if before.Root != nil {
		catalogNr = before.Root.ObjectNumber.Value()
	}
	if before.Info != nil {
		infoNr = before.Info.ObjectNumber.Value()
	}
	if after.Root == nil || after.Root.ObjectNumber.Value() != catalogNr {
		return changed("is a new catalog", catalogNr)
	}
	nrs := make([]int, 0, len(after.Table))
	for nr := range after.Table {
		nrs = append(nrs, nr)
	}
	slices.Sort(nrs)
	for _, nr := range nrs {
		if nr == 0 {
			continue
		}
		ea := after.Table[nr]
		eb, existed := before.Table[nr]
		if !existed || eb.Free {
			continue // a new object matters only where a changed one points at it
		}
		if ea.Free {
			return changed("was deleted", nr)
		}
		ob, err := object(before, nr)
		if err != nil {
			return changed("is unreadable", nr)
		}
		oa, err := object(after, nr)
		if err != nil {
			return changed("is unreadable", nr)
		}
		if same(ob, oa) {
			continue
		}
		if nr == infoNr {
			continue // the document information (title, dates) is not shown on a page
		}
		db, okb := ob.(types.Dict)
		da, oka := oa.(types.Dict)
		if !okb || !oka {
			if ab, ok := ob.(types.Array); ok {
				if aa, ok := oa.(types.Array); ok && appendsWidgets(after, ab, aa) {
					continue // an indirect /Annots array that gained signature fields
				}
			}
			return changed("was changed", nr)
		}
		var allowed []string
		switch {
		case nr == catalogNr:
			allowed = []string{"AcroForm", "DSS", "Perms", "Version", "Extensions", "Metadata"}
			if !same(db["Pages"], da["Pages"]) {
				// Some signers (Дія) write the page tree again as a new object: allowed only when it holds the very
				// same page objects, in the same order, with the same inherited attributes.
				if err := samePages(before, after, db["Pages"], da["Pages"]); err != nil {
					return changed("changed /Pages: "+err.Error(), nr)
				}
				allowed = append(allowed, "Pages")
			}
		case typeOf(db) == "Page":
			allowed = []string{"Annots"}
			if !appendsWidgets(after, arrayOf(before, db["Annots"]), arrayOf(after, da["Annots"])) {
				return changed("got annotations other than signature fields", nr)
			}
		case db["Fields"] != nil || da["Fields"] != nil:
			allowed = []string{"Fields", "SigFlags", "DR", "DA"} // the form
		default:
			return changed("was changed", nr)
		}
		for _, k := range diffKeys(db, da) {
			if !slices.Contains(allowed, k) {
				return changed("changed /"+k, nr)
			}
		}
	}
	return nil
}

// inheritable are the page attributes a page takes from the page tree above it when it does not set them.
var inheritable = []string{"Resources", "MediaBox", "CropBox", "Rotate"}

// pageLeaf is a page as the tree gives it: its object and the attributes it inherits.
type pageLeaf struct {
	nr        int
	inherited types.Dict
}

// pageLeaves walks a page tree, in order.
func pageLeaves(t *model.XRefTable, root types.Object) ([]pageLeaf, error) {
	var out []pageLeaf
	seen := map[int]bool{}
	var walk func(o types.Object, inherited types.Dict, depth int) error
	walk = func(o types.Object, inherited types.Dict, depth int) error {
		ref, ok := o.(types.IndirectRef)
		if !ok {
			return errors.New("a page tree node is not a reference")
		}
		nr := ref.ObjectNumber.Value()
		if seen[nr] || depth > 64 || len(out) > 100000 {
			return errors.New("a loop in the page tree")
		}
		seen[nr] = true
		d, err := t.DereferenceDict(ref)
		if err != nil || d == nil {
			return errors.New("an unreadable page tree node")
		}
		here := types.Dict{}
		for k, v := range inherited {
			here[k] = v
		}
		for _, k := range inheritable {
			if v, ok := d[k]; ok {
				here[k] = v
			}
		}
		if typeOf(d) != "Pages" {
			out = append(out, pageLeaf{nr: nr, inherited: inherited})
			return nil
		}
		for _, kid := range arrayOf(t, d["Kids"]) {
			if err := walk(kid, here, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, types.Dict{}, 0); err != nil {
		return nil, err
	}
	return out, nil
}

// samePages: two page trees give the same pages, in the same order, inheriting the same attributes.
func samePages(before, after *model.XRefTable, b, a types.Object) error {
	lb, err := pageLeaves(before, b)
	if err != nil {
		return err
	}
	la, err := pageLeaves(after, a)
	if err != nil {
		return err
	}
	if len(lb) != len(la) {
		return errors.New("other pages")
	}
	for i := range lb {
		if lb[i].nr != la[i].nr {
			return errors.New("other pages")
		}
		for _, k := range inheritable {
			vb, vok := lb[i].inherited[k]
			va, aok := la[i].inherited[k]
			if vok != aok || (vok && !sameResolved(before, after, vb, va)) {
				return fmt.Errorf("page %d inherits another /%s", i+1, k)
			}
		}
	}
	return nil
}

// sameResolved compares two values after following a reference on each side.
func sameResolved(before, after *model.XRefTable, b, a types.Object) bool {
	if same(b, a) {
		return true
	}
	ob, err := before.Dereference(b)
	if err != nil {
		return false
	}
	oa, err := after.Dereference(a)
	if err != nil {
		return false
	}
	return same(ob, oa)
}

func object(t *model.XRefTable, nr int) (types.Object, error) {
	e, ok := t.Find(nr)
	if !ok {
		return nil, errors.New("missing")
	}
	if e.Object != nil {
		return e.Object, nil
	}
	return t.Dereference(*types.NewIndirectRef(nr, 0))
}

func typeOf(d types.Dict) string {
	if n := d.NameEntry("Type"); n != nil {
		return *n
	}
	return ""
}

func arrayOf(t *model.XRefTable, o types.Object) types.Array {
	o, err := t.Dereference(o)
	if err != nil {
		return nil
	}
	a, _ := o.(types.Array)
	return a
}

// appendsWidgets: after is before with signature field widgets added at the end.
func appendsWidgets(t *model.XRefTable, before, after types.Array) bool {
	if len(after) < len(before) {
		return false
	}
	for i := range before {
		if !same(before[i], after[i]) {
			return false
		}
	}
	for _, o := range after[len(before):] {
		if !isSigWidget(t, o) {
			return false
		}
	}
	return true
}

// isSigWidget: a widget annotation of a signature field (/FT /Sig on it or on its parent field).
func isSigWidget(t *model.XRefTable, o types.Object) bool {
	o, err := t.Dereference(o)
	if err != nil {
		return false
	}
	d, ok := o.(types.Dict)
	if !ok || d.NameEntry("Subtype") == nil || *d.NameEntry("Subtype") != "Widget" {
		return false
	}
	for range 4 {
		if ft := d.NameEntry("FT"); ft != nil {
			return *ft == "Sig"
		}
		p, err := t.Dereference(d["Parent"])
		if err != nil || p == nil {
			return false
		}
		if d, ok = p.(types.Dict); !ok {
			return false
		}
	}
	return false
}

func diffKeys(a, b types.Dict) []string {
	var out []string
	for k, v := range a {
		if w, ok := b[k]; !ok || !same(v, w) {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}

// same compares two objects as written (references by number: an unchanged object keeps its number and bytes).
func same(a, b types.Object) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if sa, ok := a.(types.StreamDict); ok {
		sb, ok := b.(types.StreamDict)
		return ok && sa.PDFString() == sb.PDFString() && bytes.Equal(sa.Raw, sb.Raw)
	}
	return a.PDFString() == b.PDFString()
}

// verifyPAdES checks a PDF with an embedded signature against the document: the signature must be a valid CAdES of
// the signed revision and that revision must be the document with only a signature added.
func (v *Verifier) verifyPAdES(ctx context.Context, signedPDF, document []byte) (domain.SignatureCheck, error) {
	p, err := extractPAdES(signedPDF)
	switch {
	case errors.Is(err, errSeveralPAdES):
		return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonSeveral}, nil
	case err != nil:
		return domain.SignatureCheck{}, err
	}
	if err := samePDF(ctx, document, p.revision); err != nil {
		v.log.Info("kep: a signed PDF is not the document", "err", err)
		return domain.SignatureCheck{Outcome: domain.CheckFailed, Reason: domain.SigReasonOtherDocument, Detail: "PAdES"}, nil
	}
	out, err := v.verifyCAdES(ctx, p.cms, p.signed)
	if err != nil {
		return out, err
	}
	out.PAdES = true
	return out, nil
}

// ReadSigner reads whose a signature is from the file alone: the structure is checked, nothing is fetched. A copy
// with stamps uses it for the tax number, which is never stored.
func (v *Verifier) ReadSigner(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	if IsASiC(signature) || IsXAdES(signature) {
		return v.readXAdESSigner(ctx, signature, document)
	}
	if IsPDF(signature) {
		p, err := extractPAdES(signature)
		if err != nil {
			return domain.SignatureCheck{}, err
		}
		signature, document = p.cms, p.signed
	}
	if d, content, ok := detach(signature); ok {
		if !bytes.Equal(content, document) {
			return domain.SignatureCheck{}, errors.New("kep: the signature holds another document")
		}
		signature = d
	}
	res, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: signature, Content: document, Validation: uapki.Struct})
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: %w", err)
	}
	if len(res.Signatures) != 1 || res.Signatures[0].SignerCertID == "" {
		return domain.SignatureCheck{}, errors.New("kep: not one signer")
	}
	c, err := v.eng.Cert(ctx, res.Signatures[0].SignerCertID, nil)
	if err != nil {
		return domain.SignatureCheck{}, fmt.Errorf("kep: %w", err)
	}
	var out domain.SignatureCheck
	fillCert(&out, c)
	return out, nil
}

// ReadSigner starts the engine if needed and reads the signer.
func (l *Lazy) ReadSigner(ctx context.Context, signature, document []byte) (domain.SignatureCheck, error) {
	v, done, err := l.acquire(ctx)
	if err != nil {
		return domain.SignatureCheck{}, err
	}
	defer done()
	return v.ReadSigner(ctx, signature, document)
}
