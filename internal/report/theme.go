package report

import (
	"embed"
	"fmt"
	"image/color"
	"sync"

	"github.com/tdewolff/canvas"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Noto Sans 2.015 (regular and bold) by the Noto Project Authors, under the
// SIL Open Font License 1.1 (fonts/OFL.txt): Latin, Cyrillic and ₴ in one
// family, embedded so a report looks the same on every server.
//
//go:embed fonts/NotoSans-Regular.ttf fonts/NotoSans-Bold.ttf
var fontFiles embed.FS

// Five significant digits are plenty for millimetres on a page (0.01 mm on a
// 160 mm card is a tenth of a PNG pixel) and keep the SVG small.
func init() { canvas.Precision = 5 }

var (
	fontOnce   sync.Once
	fontFamily *canvas.FontFamily
	fontErr    error
)

// family loads the embedded font once per process.
func family() (*canvas.FontFamily, error) {
	fontOnce.Do(func() {
		f := canvas.NewFontFamily("Noto Sans")
		for _, x := range []struct {
			file  string
			style canvas.FontStyle
		}{{"fonts/NotoSans-Regular.ttf", canvas.FontRegular}, {"fonts/NotoSans-Bold.ttf", canvas.FontBold}} {
			b, err := fontFiles.ReadFile(x.file)
			if err != nil {
				fontErr = err
				return
			}
			if err := f.LoadFont(b, 0, x.style); err != nil {
				fontErr = fmt.Errorf("load %s: %w", x.file, err)
				return
			}
		}
		fontFamily = f
	})
	return fontFamily, fontErr
}

// Rubik Bold by the Rubik Project Authors, under the SIL Open Font License 1.1 (fonts/Rubik-OFL.txt), for what is
// printed and read from a distance.
//
//go:embed fonts/Rubik-Bold.ttf
var rubikBold []byte

// signFont loads Rubik once per process; nil when it can't be read.
var signFont = sync.OnceValue(func() *canvas.FontFamily {
	f := canvas.NewFontFamily("Rubik")
	if err := f.LoadFont(rubikBold, 0, canvas.FontBold); err != nil {
		return nil
	}
	return f
})

// colorRGBA is a colour (image/color's).
type colorRGBA = color.RGBA

func hex(s string) color.RGBA {
	var r, g, b uint8
	_, _ = fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	return color.RGBA{R: r, G: g, B: b, A: 255}
}

// The palette: the brand teal and the logo blue, greys for text and lines.
var (
	colInk     = hex("#212529") // main text
	colMuted   = hex("#5c636a") // secondary text
	colFaint   = hex("#868e96") // footer, captions
	colLine    = hex("#dee2e6") // rules, table lines
	colTrack   = hex("#e9ecef") // empty part of a bar
	colZebra   = hex("#f8f9fa") // every other table row
	colAccent  = hex("#228be6") // logo blue
	colWhite   = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	colClosed  = hex("#c92a2a") // the closed level's badge
	colClosedB = hex("#fff5f5")
	colOpenB   = hex("#e6fcf5")
)

// toneColor is a tone's fill and the colour of text written on it.
type toneColor struct{ fill, text color.RGBA }

// The tones differ in lightness as well as hue, so a grey-scale print still
// tells them apart: done (dark teal) < pending (amber) < partial (light teal)
// < none (light grey). Options use the Okabe–Ito set, which colour-blind
// readers tell apart, ordered so neighbours differ in lightness.
var tones = map[domain.Tone]toneColor{
	domain.ToneDone:    {hex("#0ca678"), colWhite},
	domain.TonePending: {hex("#f59f00"), colInk},
	domain.TonePartial: {hex("#96f2d7"), hex("#087f5b")},
	domain.ToneNone:    {hex("#e9ecef"), hex("#495057")},
	domain.ToneAccent:  {hex("#228be6"), colWhite},
	"option-1":         {hex("#0072b2"), colWhite},
	"option-2":         {hex("#e69f00"), colInk},
	"option-3":         {hex("#56b4e9"), colInk},
	"option-4":         {hex("#d55e00"), colWhite},
	"option-5":         {hex("#f0e442"), colInk},
	"option-6":         {hex("#009e73"), colWhite},
	"option-7":         {hex("#cc79a7"), colInk},
	"option-8":         {hex("#6c757d"), colWhite},
}

// toneOf is a tone's colours; an unknown tone draws as none.
func toneOf(t domain.Tone) toneColor {
	if c, ok := tones[t]; ok {
		return c
	}
	return tones[domain.ToneNone]
}

// luminance is a colour's relative luminance (WCAG), 0 black … 1 white.
func luminance(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}
