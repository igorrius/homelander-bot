package domain_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// fakeCopyDrawer keeps what the copy would show.
type fakeCopyDrawer struct{ got domain.SignedCopy }

func (f *fakeCopyDrawer) SignedCopy(_ context.Context, w io.Writer, pdf []byte, c domain.SignedCopy) error {
	f.got = c
	_, err := w.Write(append([]byte("copy of "), pdf...))
	return err
}

func TestSignPAdESIsKeptAsPDF(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	g, err := s.svc.Sign(ctx, s.a, d.ID, domain.UploadFile{Name: "act", Data: []byte("%PDF-1.7 signed ok:1234567890")})
	if err != nil || g.Status != domain.SigConfirm {
		t.Fatalf("%+v %v", g, err)
	}
	v, err := s.svc.View(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	f := v.Files[len(v.Files)-1]
	if f.ContentType != domain.ContentTypePDF || f.FileName != "act.pdf" || f.Kind != domain.SignFileSignature {
		t.Fatalf("file %+v", f)
	}
}

func TestSignASiCIsRefusedWithAHint(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID}, nil)
	asice := append([]byte("PK\x03\x04\x0a\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x1f\x00\x00\x00\x1f\x00\x00\x00"+
		"\x08\x00\x00\x00mimetypeapplication/vnd.etsi.asic-e+zip"), make([]byte, 100)...)
	xml := []byte(`<?xml version="1.0" encoding="utf-8"?><asic:XAdESSignatures xmlns:ds="http://www.w3.org/2000/09/xmldsig#">`)
	for _, b := range [][]byte{asice, xml} {
		_, err := s.svc.Sign(ctx, s.a, d.ID, domain.UploadFile{Name: "act.pdf.asice", Data: b})
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields["file"] != domain.SigReasonASiC {
			t.Fatalf("%.20q: %v", b, err)
		}
	}
}

func TestStampedCopy(t *testing.T) {
	s := newSignEnv(t)
	d := s.create([]int64{s.a.ID, s.b.ID, s.c.ID}, nil)
	var out bytes.Buffer
	if err := s.svc.StampedCopy(ctx, d.ID, actor(s.admin), "uk", &out); !errors.Is(err, domain.ErrNoCopy) {
		t.Fatalf("no drawer: %v", err)
	}
	drawer := &fakeCopyDrawer{}
	s.svc.Copies = drawer
	ga := s.sign(s.a, d.ID, "%PDF-1.7 signed ok:1234567890")
	if _, err := s.svc.Review(ctx, ga.ID, true, actor(s.admin)); err != nil {
		t.Fatal(err)
	}
	s.sign(s.b, d.ID, "ok:2222222222")    // waits for an admin: not on the copy
	s.sign(s.c, d.ID, "another document") // rejected: not on the copy
	if err := s.svc.StampedCopy(ctx, d.ID, actor(s.admin), "uk", &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "copy of "+testPDF {
		t.Fatalf("out %q", out.String())
	}
	c := drawer.got
	if c.DocID != d.ID || c.Signers != 3 || len(c.Stamps) != 1 || c.SHA256 != d.SHA256 || c.Lang != "uk" {
		t.Fatalf("%+v", c)
	}
	st := c.Stamps[0]
	if st.TaxID != "1234567890" || !st.PAdES || st.CertName != "Іваненко Іван" || st.SigningTime == nil {
		t.Fatalf("stamp %+v", st)
	}
	// The copy shows tax numbers: who made it is journalled.
	list, _, err := s.r.Audit.List(ctx, domain.AuditFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range list {
		found = found || (e.Action == domain.ActSignCopy && e.Target == domain.SignDocTarget(d.ID))
	}
	if !found {
		t.Fatal("no audit entry")
	}
}
