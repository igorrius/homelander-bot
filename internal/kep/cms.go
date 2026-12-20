package kep

import (
	"golang.org/x/crypto/cryptobyte"
	cbasn1 "golang.org/x/crypto/cryptobyte/asn1"
)

// detach turns a CMS signature that carries its document (an attached .p7s) into a detached one and returns the
// document apart. The engine takes a signature as base64 inside its JSON request and gives an attached document back
// the same way, so a signature with a 10 MB document inside would grow its memory, which never shrinks while it
// runs, by many times that; detached, the document goes into the engine's memory once, as is (by pointer).
//
// Only the encapsulated content is taken out: the signer infos, certificates and revocation data are copied byte
// for byte, and the signature covers none of what changes (the signed attributes hold the document's digest, or
// without them the signature is over the document itself). ok is false for anything else: a detached signature,
// BER with indefinite lengths, a document split into several OCTET STRINGs. The caller then passes the signature as
// it is.
func detach(p7s []byte) (detached, content []byte, ok bool) {
	in := cryptobyte.String(p7s)
	var ci, ctype cryptobyte.String
	if !in.ReadASN1(&ci, cbasn1.SEQUENCE) || !in.Empty() || !ci.ReadASN1Element(&ctype, cbasn1.OBJECT_IDENTIFIER) {
		return nil, nil, false
	}
	var explicit, sd cryptobyte.String
	if !ci.ReadASN1(&explicit, cbasn1.Tag(0).Constructed().ContextSpecific()) || !ci.Empty() ||
		!explicit.ReadASN1(&sd, cbasn1.SEQUENCE) || !explicit.Empty() {
		return nil, nil, false
	}
	var version, digestAlgs, encap cryptobyte.String
	if !sd.ReadASN1Element(&version, cbasn1.INTEGER) || !sd.ReadASN1Element(&digestAlgs, cbasn1.SET) ||
		!sd.ReadASN1(&encap, cbasn1.SEQUENCE) {
		return nil, nil, false
	}
	var eType, eExplicit, eContent cryptobyte.String
	if !encap.ReadASN1Element(&eType, cbasn1.OBJECT_IDENTIFIER) ||
		!encap.ReadASN1(&eExplicit, cbasn1.Tag(0).Constructed().ContextSpecific()) || !encap.Empty() ||
		!eExplicit.ReadASN1(&eContent, cbasn1.OCTET_STRING) || !eExplicit.Empty() {
		return nil, nil, false // detached already, or a form not handled here
	}
	rest := []byte(sd) // certificates, CRLs and the signer infos, untouched
	var b cryptobyte.Builder
	b.AddASN1(cbasn1.SEQUENCE, func(b *cryptobyte.Builder) {
		b.AddBytes(ctype)
		b.AddASN1(cbasn1.Tag(0).Constructed().ContextSpecific(), func(b *cryptobyte.Builder) {
			b.AddASN1(cbasn1.SEQUENCE, func(b *cryptobyte.Builder) {
				b.AddBytes(version)
				b.AddBytes(digestAlgs)
				b.AddASN1(cbasn1.SEQUENCE, func(b *cryptobyte.Builder) { b.AddBytes(eType) })
				b.AddBytes(rest)
			})
		})
	})
	out, err := b.Bytes()
	if err != nil {
		return nil, nil, false
	}
	return out, []byte(eContent), true
}
