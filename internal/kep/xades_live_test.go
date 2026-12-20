package kep

import (
	"context"
	"os"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestLiveXAdES checks a real Дія signature (an .asice: personal data, never committed) against the live trusted
// list: XADES_SAMPLE=file.asice go test ./internal/kep -run LiveXAdES -v. The document is the one in the container;
// a changed byte of it must fail.
func TestLiveXAdES(t *testing.T) {
	p := os.Getenv("XADES_SAMPLE")
	if p == "" {
		t.Skip()
	}
	upload, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	c, err := readASiC(upload)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	v, err := New(ctx, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := v.VerifySignature(ctx, upload, c.doc)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("outcome=%s reason=%s detail=%s format=%s qualified=%v time=%v", got.Outcome, got.Reason, got.Detail,
		got.Format, got.Qualified, got.SigningTime)
	if got.Outcome == domain.CheckFailed {
		t.Fatalf("a real Дія signature failed: %+v", got)
	}
	if got.TaxID == "" || got.CertName == "" {
		t.Error("no signer read")
	}
	r, err := v.ReadSigner(ctx, upload, c.doc)
	if err != nil || r.TaxID != got.TaxID {
		t.Errorf("ReadSigner = %v, %v", r.CertName != "", err)
	}
	other := append([]byte(nil), c.doc...)
	other[len(other)/2] ^= 1
	if got, err := v.VerifySignature(ctx, upload, other); err != nil || got.Reason != domain.SigReasonOtherDocument {
		t.Errorf("another document: %+v, %v", got.Reason, err)
	}
}
