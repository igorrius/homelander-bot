package report_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestCarQR(t *testing.T) {
	r := renderer(t)
	for _, layout := range []string{domain.CarQRCard, domain.CarQRSticker, domain.CarQRSheet} {
		for _, lang := range []string{"uk", "en"} {
			var b bytes.Buffer
			p := domain.CarQRPrint{Layout: layout, Lang: lang, Plate: "KA4805TB", Link: "https://homes.example.org/c/4m5zyieyavdw"}
			if err := r.CarQR(context.Background(), &b, p); err != nil {
				t.Fatalf("%s %s: %v", layout, lang, err)
			}
			if n, err := api.PageCount(context.Background(), bytes.NewReader(b.Bytes()), nil); err != nil || n != 1 {
				t.Fatalf("%s %s: %d pages, %v", layout, lang, n, err)
			}
		}
	}
	if err := r.CarQR(context.Background(), &bytes.Buffer{}, domain.CarQRPrint{Layout: "poster", Link: "x"}); err == nil {
		t.Fatal("an unknown layout was drawn")
	}
}
