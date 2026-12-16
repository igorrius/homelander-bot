package kep

import (
	"context"
	"os"
	"testing"
)

// TestEmbeddedSigner: the CZO certificate that signs the trusted list is built in.
func TestEmbeddedSigner(t *testing.T) {
	if len(trustListSigner) < 500 {
		t.Fatalf("embedded trusted-list signer is %d bytes", len(trustListSigner))
	}
}

// TestLiveCZOList loads a downloaded trusted list with the embedded signer:
// CZO_TL=TL-UA-DSTU.xml go test ./internal/kep -run LiveCZO. A changed byte must make it fail.
func TestLiveCZOList(t *testing.T) {
	p := os.Getenv("CZO_TL")
	if p == "" {
		t.Skip()
	}
	xml, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	v, err := New(context.Background(), Options{Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := v.AddTrustList(context.Background(), xml); err != nil {
		t.Fatal(err)
	}
}
