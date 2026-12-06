package report_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/report/samples"
)

// The community's own icon replaces the default logo in the card and the PDF.
func TestCommunityLogo(t *testing.T) {
	r := renderer(t)
	red := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			red.Set(x, y, color.NRGBA{R: 250, A: 255})
		}
	}
	rep := samples.All("uk", at)[0].Report
	centre := func() color.Color {
		var b bytes.Buffer
		if err := r.PNG(context.Background(), &b, rep); err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(&b)
		if err != nil {
			t.Fatal(err)
		}
		// The card's logo: 12 mm at (9, 9) mm, 8 px per mm.
		return img.At(120, 120)
	}
	isRed := func(c color.Color) bool {
		cr, cg, cb, _ := c.RGBA()
		return cr>>8 > 200 && cg>>8 < 60 && cb>>8 < 60
	}
	if c := centre(); isRed(c) {
		t.Fatalf("default logo is red: %v", c)
	}
	r.Logo = func(context.Context) image.Image { return red }
	if c := centre(); !isRed(c) {
		t.Fatalf("community logo not drawn: %v", c)
	}
	var pdf bytes.Buffer
	if err := r.PDF(context.Background(), &pdf, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdf.String(), "/Image") {
		t.Error("the PDF has no image for the logo")
	}
	// No icon (nil) keeps the default logo.
	r.Logo = func(context.Context) image.Image { return nil }
	if c := centre(); isRed(c) {
		t.Fatalf("nil logo drew red: %v", c)
	}
}
