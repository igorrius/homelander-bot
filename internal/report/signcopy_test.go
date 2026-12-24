package report_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/report/samples"
)

func TestSignedCopy(t *testing.T) {
	r := renderer(t)
	ctx := context.Background()
	// The document: a two-page report PDF stands in for any PDF.
	var doc bytes.Buffer
	if err := r.PDF(ctx, &doc, samples.All("uk", at)[0].Report); err != nil {
		t.Fatal(err)
	}
	pages, err := api.PageCount(ctx, bytes.NewReader(doc.Bytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	signed := at.Add(time.Hour)
	stamps := make([]domain.SignStamp, 0, 9)
	for i := range 9 { // more stamps than fit on one sheet
		stamps = append(stamps, domain.SignStamp{Signer: "Олена Коваленко", CertName: "Коваленко Олена Петрівна",
			TaxID: "3012345678", CertIssuer: "КНЕДП ДП «ДІЯ»", CertSerial: "5E984D526F82F38F0400000041A2B30091C2D400",
			Format: "CAdES-T", Qualified: true, QSCD: i > 0, PAdES: true, SigningTime: &signed, CheckedAt: &signed})
	}
	for _, lang := range []string{"uk", "en"} {
		c := domain.SignedCopy{Lang: lang, Community: "K7", Made: at, DocID: 7, Title: "Протокол №1",
			SHA256: "9f2c4e1ab07d3355c9e0b1f6d2a84c7e55a1f0e3b6c9d8a7f0e1d2c3b4a59687", State: domain.SignDocSigned,
			CreatedAt: at, Signers: 9, Stamps: stamps}
		var out bytes.Buffer
		if err := r.SignedCopy(ctx, &out, doc.Bytes(), c); err != nil {
			t.Fatal(lang, err)
		}
		n, err := api.PageCount(ctx, bytes.NewReader(out.Bytes()), nil)
		if err != nil {
			t.Fatal(lang, err)
		}
		if n != pages+2 { // the document's pages and two sheets (8 stamps a sheet)
			t.Fatalf("%s: %d pages, the document has %d", lang, n, pages)
		}
	}
	// Not a PDF: an error, not a copy.
	if err := r.SignedCopy(ctx, &bytes.Buffer{}, []byte("not a pdf"), domain.SignedCopy{Lang: "uk"}); err == nil {
		t.Fatal("drew a copy of garbage")
	}
}
