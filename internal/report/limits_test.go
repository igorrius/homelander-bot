package report

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type keys struct{}

func (keys) T(_, id string, _ map[string]any, _ any) string { return id }

func TestBusy(t *testing.T) {
	r := New(keys{})
	r.Wait = 20 * time.Millisecond
	rep := domain.Report{Title: "T", Lang: "uk", Level: domain.ReportOpen}
	r.slot <- struct{}{} // another render is drawing
	start := time.Now()
	if err := r.SVG(context.Background(), io.Discard, rep); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
	if waited := time.Since(start); waited < r.Wait {
		t.Errorf("gave up after %v, before the wait", waited)
	}
	// A caller that goes away while waiting gets its own error.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Wait = time.Minute
	if err := r.SVG(ctx, io.Discard, rep); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	<-r.slot // the other render ends
	if err := r.SVG(context.Background(), io.Discard, rep); err != nil {
		t.Fatalf("free slot: %v", err)
	}
	if len(r.slot) != 0 {
		t.Error("the slot is still taken after a render")
	}
}

func TestOneAtATime(t *testing.T) {
	r := New(keys{})
	r.Wait = time.Minute
	rep := domain.Report{Title: "T", Lang: "uk", Level: domain.ReportOpen,
		KPIs: []domain.KPI{{Label: "x", Value: domain.Count(1)}}}
	errs := make(chan error, 4)
	for range 4 {
		go func() { errs <- r.SVG(context.Background(), io.Discard, rep) }()
	}
	for range 4 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestToneLightness(t *testing.T) {
	// Grey-scale print: done is darker than pending, pending than partial,
	// partial than none.
	order := []domain.Tone{domain.ToneDone, domain.TonePending, domain.TonePartial, domain.ToneNone}
	for i := 1; i < len(order); i++ {
		a, b := luminance(toneOf(order[i-1]).fill), luminance(toneOf(order[i]).fill)
		if b-a < 0.08 {
			t.Errorf("%s (%.2f) and %s (%.2f) are too close in lightness", order[i-1], a, order[i], b)
		}
	}
	// Text on every tone is readable (contrast 3:1 or better for bold small text).
	for tone, c := range tones {
		l1, l2 := luminance(c.fill), luminance(c.text)
		if l1 < l2 {
			l1, l2 = l2, l1
		}
		if ratio := (l1 + 0.05) / (l2 + 0.05); ratio < 3 {
			t.Errorf("%s: text contrast %.1f", tone, ratio)
		}
	}
}

func TestFit(t *testing.T) {
	fam, err := family()
	if err != nil {
		t.Fatal(err)
	}
	s := newSheet(fam, 100, 100)
	f := s.face(9, false, colInk)
	for _, w := range []float64{5, 20, 60} {
		got := fit(f, "Будинок 1, Під'їзд 12 — довга назва", w)
		if f.TextWidth(got) > w {
			t.Errorf("fit to %v: %q is %v wide", w, got, f.TextWidth(got))
		}
	}
	if got := fit(f, "кв. 1", 50); got != "кв. 1" {
		t.Errorf("short text changed: %q", got)
	}
	lines := wrap(f, "один два три чотири пʼять шість сім вісім девʼять десять", 25, 2)
	if len(lines) != 2 || !hasEllipsis(lines[1]) {
		t.Errorf("wrap: %q", lines)
	}
}

func hasEllipsis(s string) bool { return len(s) >= 3 && s[len(s)-3:] == "\u2026" }
