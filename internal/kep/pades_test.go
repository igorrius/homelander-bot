package kep

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestExtractPAdES(t *testing.T) {
	p, err := extractPAdES(read(t, "pades/signed.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	doc := read(t, "pades/document.pdf")
	if !bytes.HasPrefix(p.signed, doc) || len(p.cms) == 0 || p.cms[0] != 0x30 {
		t.Fatalf("signed %d bytes, cms %d bytes", len(p.signed), len(p.cms))
	}
	if _, err := extractPAdES(doc); !errors.Is(err, errNoPAdES) {
		t.Fatalf("a PDF without a signature: %v", err)
	}
}

func TestSamePDF(t *testing.T) {
	ctx := context.Background()
	doc := read(t, "pades/document.pdf")
	for name, ok := range map[string]bool{
		"pades/signed.pdf":              true,
		"pades/signed-changed-text.pdf": false,
		"pades/signed-extra-note.pdf":   false,
		"pades/signed-other.pdf":        false,
	} {
		p, err := extractPAdES(read(t, name))
		if err != nil {
			t.Fatal(name, err)
		}
		err = samePDF(ctx, doc, p.revision)
		if (err == nil) != ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestVerifyPAdES(t *testing.T) {
	v := verifier(t)
	ctx := context.Background()
	doc := read(t, "pades/document.pdf")

	// The signature reaches the engine: a self-signed certificate is never trusted.
	c, err := v.VerifySignature(ctx, read(t, "pades/signed.pdf"), doc)
	if err != nil {
		t.Fatal(err)
	}
	if !c.PAdES || c.Reason == domain.SigReasonOtherDocument || c.CertName != "Test Signer" {
		t.Fatalf("signed: %+v", c)
	}
	// Another document, or one changed in the signed update, is refused before the engine.
	for _, name := range []string{"pades/signed-other.pdf", "pades/signed-changed-text.pdf", "pades/signed-extra-note.pdf"} {
		c, err := v.VerifySignature(ctx, read(t, name), doc)
		if err != nil || c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonOtherDocument {
			t.Fatalf("%s: %+v %v", name, c, err)
		}
	}
	// A byte changed in the signed update after signing: the signature no longer matches.
	broken := bytes.Replace(read(t, "pades/signed.pdf"), []byte("D:20261218120000Z"), []byte("D:20261218120001Z"), 1)
	c, err = v.VerifySignature(ctx, broken, doc)
	if err != nil || c.Outcome != domain.CheckFailed {
		t.Fatalf("broken: %+v %v", c, err)
	}
	// A PDF without a signature is not a signature file.
	if _, err := v.VerifySignature(ctx, doc, doc); err == nil {
		t.Fatal("an unsigned PDF was taken")
	}
	// The signer is read from the file alone, for the copy with stamps.
	r, err := v.ReadSigner(ctx, read(t, "pades/signed.pdf"), doc)
	if err != nil || r.CertName != "Test Signer" {
		t.Fatalf("read signer: %+v %v", r, err)
	}
}

func TestPruneCRLs(t *testing.T) {
	if err := verifier(t).PruneCRLs(context.Background()); err != nil {
		t.Fatal(err)
	}
}
