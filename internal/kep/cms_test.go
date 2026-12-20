package kep

import (
	"bytes"
	"context"
	"testing"

	uapki "github.com/igorrius/uapki-go"
)

// An attached signature is checked detached, with the document given apart: the same answer, the same signer.
func TestDetach(t *testing.T) {
	v := verifier(t)
	ctx := context.Background()
	fox := read(t, "test-fox.txt")
	if _, _, ok := detach(read(t, "bes-detached.p7s")); ok {
		t.Fatal("a detached signature was detached again")
	}
	if _, _, ok := detach([]byte("not a signature")); ok {
		t.Fatal("garbage")
	}
	for _, name := range []string{"bes-attached.p7s", "t-attached.p7s"} {
		p7s := read(t, name)
		d, content, ok := detach(p7s)
		if !ok || !bytes.Equal(content, fox) || len(d) >= len(p7s) {
			t.Fatalf("%s: ok=%v content %q", name, ok, content)
		}
		whole, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: p7s})
		if err != nil {
			t.Fatal(err)
		}
		apart, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: d, Content: fox})
		if err != nil {
			t.Fatal(err)
		}
		w, a := whole.Signatures[0], apart.Signatures[0]
		if a.Status != w.Status || a.StatusSignature != "VALID" || a.StatusDigest != "VALID" || a.Format != w.Format ||
			a.SignerCertID != w.SignerCertID {
			t.Fatalf("%s: whole %+v, apart %+v", name, w, a)
		}
		// A changed byte in the signer's part still breaks it.
		bad := bytes.Clone(d)
		bad[len(bad)-5] ^= 1
		if r, err := v.eng.Verify(ctx, uapki.VerifyRequest{Signature: bad, Content: fox}); err == nil &&
			r.Signatures[0].StatusSignature == "VALID" {
			t.Fatalf("%s: a changed signature passed", name)
		}
	}
}
