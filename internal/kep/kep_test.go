package kep

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	uapki "github.com/igorrius/uapki-go"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The samples are the Diia test provider's (expired) signatures of "The quick brown fox…" from UAPKI's tests. With
// no trusted list and no network the chain is never trusted: the checks below are the ones that end before trust.

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func verifier(t *testing.T) *Verifier {
	t.Helper()
	ctx := context.Background()
	v, err := New(ctx, Options{Offline: true, TrustListSigners: [][]byte{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = v.Close(ctx) })
	files, _ := filepath.Glob("testdata/certs/*.cer")
	var certs [][]byte
	for _, f := range files {
		certs = append(certs, read(t, "certs/"+filepath.Base(f)))
	}
	if err := v.AddCerts(ctx, certs...); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerifyMatchesTheDocument(t *testing.T) {
	v := verifier(t)
	ctx := context.Background()
	fox := read(t, "test-fox.txt")
	for _, name := range []string{"bes-attached.p7s", "bes-detached.p7s", "t-attached.p7s"} {
		c, err := v.VerifySignature(ctx, read(t, name), fox)
		if err != nil {
			t.Fatal(name, err)
		}
		// Untrusted chain and no revocation data: with no trusted list loaded yet that is "try again".
		if c.Outcome != domain.CheckRetry {
			t.Fatalf("%s: %+v", name, c)
		}
		if c.CertName != "ДП ДІЯ (Тестування)" || !c.Qualified || c.CertIssuer == "" || c.CertSerial == "" {
			t.Fatalf("%s: certificate %+v", name, c)
		}
		if c.TaxID != "" { // an organisation's certificate: no person's tax number
			t.Fatalf("%s: tax id %q", name, c.TaxID)
		}
		if c.SigningTime == nil || c.SigningTime.Year() != 2023 {
			t.Fatalf("%s: signing time %v", name, c.SigningTime)
		}
		if len(c.Report) == 0 {
			t.Fatalf("%s: no report", name)
		}
	}
}

func TestVerifyOtherDocument(t *testing.T) {
	v := verifier(t)
	ctx := context.Background()
	for _, name := range []string{"bes-attached.p7s", "bes-detached.p7s"} {
		c, err := v.VerifySignature(ctx, read(t, name), []byte("another document"))
		if err != nil {
			t.Fatal(name, err)
		}
		if c.Outcome != domain.CheckFailed || c.Reason != domain.SigReasonOtherDocument {
			t.Fatalf("%s: %+v", name, c)
		}
	}
}

func TestVerifyNotASignature(t *testing.T) {
	v := verifier(t)
	if _, err := v.VerifySignature(context.Background(), []byte("%PDF-1.7 not a signature"), []byte("x")); err == nil {
		t.Fatal("want an error")
	}
}

func TestOutcomeAfterTheListLoaded(t *testing.T) {
	v := &Verifier{}
	st := validationStatus{MainIndication: "INDETERMINATE", SubIndications: []string{"NO_CERTIFICATE_CHAIN_FOUND", "TRY_LATER"}}
	if o, _ := v.outcome(st); o != domain.CheckRetry {
		t.Fatalf("before the list: %s", o)
	}
	v.loaded = &uapki.TrustList{ListID: "test"}
	if o, r := v.outcome(st); o != domain.CheckFailed || r != domain.SigReasonUntrusted {
		t.Fatalf("after the list: %s %s", o, r)
	}
	for _, tc := range []struct {
		st     validationStatus
		o, why string
	}{
		{validationStatus{MainIndication: "TOTAL-PASSED"}, domain.CheckPassed, ""},
		{validationStatus{MainIndication: "TOTAL-FAILED", SubIndications: []string{"HASH_FAILURE"}}, domain.CheckFailed, domain.SigReasonOtherDocument},
		{validationStatus{MainIndication: "TOTAL-FAILED", SubIndications: []string{"REVOKED"}}, domain.CheckFailed, domain.SigReasonRevoked},
		{validationStatus{MainIndication: "INDETERMINATE", SubIndications: []string{"OUT_OF_BOUNDS_NO_POE"}}, domain.CheckFailed, domain.SigReasonExpired},
		{validationStatus{MainIndication: "INDETERMINATE", SubIndications: []string{"TRY_LATER"}}, domain.CheckRetry, ""},
	} {
		if o, why := v.outcome(tc.st); o != tc.o || why != tc.why {
			t.Fatalf("%+v: %s %s", tc.st, o, why)
		}
	}
}
