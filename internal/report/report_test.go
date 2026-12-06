package report_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/report"
	"github.com/igorrius/homelander-bot/internal/report/samples"
	"github.com/igorrius/homelander-bot/locales"
)

var update = flag.Bool("update", false, "rewrite the golden SVGs in testdata")

// at is the samples' fixed generation time, so the drawings never change.
var at = time.Date(2026, 12, 3, 17, 30, 0, 0, time.UTC)

func renderer(t testing.TB) *report.Renderer {
	t.Helper()
	tr, err := i18n.New(locales.FS, "uk", config.SupportedLocales)
	if err != nil {
		t.Fatal(err)
	}
	r := report.New(tr)
	// The server's 20 s limit is for people waiting on a report; under -race on a busy CI runner,
	// where every package's tests run at once, one 1280 px card can take longer than that. The
	// tests check what is drawn, not how fast (TestTimeout sets its own limit), so they wait longer.
	r.Limit = testLimit
	return r
}

const testLimit = 3 * time.Minute

// The SVG card of every sample in both languages is compared with a golden
// file (gzipped: glyphs are drawn as outlines). Run with -update after an
// intended change and look at the PNGs of `homelander report demo`.
func TestGoldenSVG(t *testing.T) {
	r := renderer(t)
	for _, lang := range []string{"uk", "en"} {
		for _, s := range samples.All(lang, at) {
			t.Run(s.Name+"."+lang, func(t *testing.T) {
				var b bytes.Buffer
				if err := r.SVG(context.Background(), &b, s.Report); err != nil {
					t.Fatal(err)
				}
				var again bytes.Buffer
				if err := r.SVG(context.Background(), &again, s.Report); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(b.Bytes(), again.Bytes()) {
					t.Fatal("two renders of the same report differ")
				}
				name := filepath.Join("testdata", s.Name+"."+lang+".svg.gz")
				if *update {
					writeGz(t, name, b.Bytes())
					return
				}
				want := readGz(t, name)
				if !bytes.Equal(b.Bytes(), want) {
					_ = os.WriteFile(filepath.Join(t.TempDir(), "got.svg"), b.Bytes(), 0o600)
					t.Errorf("%s differs from the golden file (%d bytes, want %d); run go test ./internal/report -update after an intended change",
						s.Name, b.Len(), len(want))
				}
			})
		}
	}
}

func writeGz(t *testing.T, name string, b []byte) {
	t.Helper()
	var out bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readGz(t *testing.T, name string) []byte {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPDFPagesAndTexts(t *testing.T) {
	r := renderer(t)
	cases := []struct {
		name, lang string
		pages      int
		texts      map[int][]string // page (1-based) → texts on it
	}{
		{"poll", "uk", 5, map[int][]string{
			1: {"Липовий квартал", "Чи встановлювати шлагбаум на в'їзді у", "Відкритий звіт", "Явка", "Результати", "Сторінка 1 з 5", "Працює на Homelander"},
			2: {"Будинок 1", "Під'їзд 4", "108", "Сторінка 2 з 5"},
			3: {"По приміщеннях", "Приміщення", "кв. 1"},
			5: {"По приміщеннях (продовження)", "кв. 108", "Сторінка 5 з 5"},
		}},
		{"poll", "en", 5, map[int][]string{
			1: {"Linden Quarter", "Open report", "Turnout by entrance", "Page 1 of 5", "Powered by Homelander"},
		}},
		{"collection", "uk", 5, map[int][]string{
			1: {"Закритий звіт: не для чатів", "Етапи", "—"},
			2: {"Будинок 1", "Будинок 2", "Спільні приміщення", "Без поверху", "К-1"},
		}},
		{"large-house", "en", 17, map[int][]string{
			2:  {"House 3 · Entrance 1 – Entrance 3", "Ground", "U-1"},
			3:  {"House 3 · Entrance 4 – Entrance 5", "No floor", "S-10", "480"},
			17: {"Page 17 of 17"},
		}},
		{"person-poll", "uk", 1, map[int][]string{
			1: {"Явка за будинками", "Субота", "лідирує", "Сторінка 1 з 1"},
		}},
	}
	all := map[string]domain.Report{}
	for _, lang := range []string{"uk", "en"} {
		for _, s := range samples.All(lang, at) {
			all[s.Name+"."+lang] = s.Report
		}
	}
	for _, c := range cases {
		t.Run(c.name+"."+c.lang, func(t *testing.T) {
			rep := all[c.name+"."+c.lang]
			pages, err := r.Pages(context.Background(), rep)
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) != c.pages {
				t.Fatalf("%d pages, want %d", len(pages), c.pages)
			}
			for n, want := range c.texts {
				for _, w := range want {
					if !contains(pages[n-1], w) {
						t.Errorf("page %d has no %q: %q", n, w, pages[n-1])
					}
				}
			}
			for i, p := range pages {
				for _, s := range p {
					if strings.HasPrefix(s, "report.") {
						t.Errorf("page %d shows a missing text key %q", i+1, s)
					}
				}
			}
			var b bytes.Buffer
			if err := r.PDF(context.Background(), &b, rep); err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(b.Bytes(), []byte("%PDF-")) {
				t.Fatal("not a PDF")
			}
			if got := pageCount(b.Bytes()); got != c.pages {
				t.Errorf("the PDF has %d pages, the layout %d", got, c.pages)
			}
		})
	}
}

func contains(texts []string, want string) bool {
	for _, s := range texts {
		if s == want || strings.Contains(s, want) {
			return true
		}
	}
	return false
}

// pageCount reads the page tree's /Count.
func pageCount(pdf []byte) int {
	m := regexp.MustCompile(`/Count\s*(\d+)`).FindSubmatch(pdf)
	if m == nil {
		return -1
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

func TestPNGCard(t *testing.T) {
	r := renderer(t)
	all := samples.All("uk", at)
	if raceOn {
		all = all[:1] // rasterizing is slow under -race
	}
	for _, s := range all {
		var b bytes.Buffer
		if err := r.PNG(context.Background(), &b, s.Report); err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != report.CardPixels || cfg.Height != report.CardPixels {
			t.Errorf("%s: %d × %d", s.Name, cfg.Width, cfg.Height)
		}
		// Telegram takes photos up to 10 MB; a card stays far below.
		if b.Len() > 1<<20 {
			t.Errorf("%s: %d bytes", s.Name, b.Len())
		}
	}
}

func TestEmptyReport(t *testing.T) {
	r := renderer(t)
	rep := domain.Report{Title: "Порожньо", Community: "Липовий квартал", Lang: "uk", Level: domain.ReportOpen, Generated: at}
	pages, err := r.Pages(context.Background(), rep)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || !contains(pages[0], "Поки що нічого показати.") {
		t.Errorf("pages %q", pages)
	}
	var b bytes.Buffer
	if err := r.SVG(context.Background(), &b, rep); err != nil {
		t.Fatal(err)
	}
}

func TestLongTextsAreCut(t *testing.T) {
	r := renderer(t)
	long := strings.Repeat("Дуже довга назва секції ", 12)
	rep := domain.Report{Title: long, Subtitle: long, Community: long, Lang: "uk", Level: domain.ReportClosed, Generated: at,
		KPIs:    []domain.KPI{{Label: long, Value: domain.Money(123456789012)}},
		Ranking: &domain.Ranking{Title: long, Rows: []domain.RankRow{{Section: long, Done: 1, Of: 3, Note: long}}},
		Bars:    []domain.Bars{{Title: long, Rows: []domain.Bar{{Label: long, Value: 5, Note: "x", Tone: domain.ToneDone}}}},
		Table:   &domain.Table{Columns: []domain.Column{{Title: long}}, Rows: [][]domain.TableCell{{domain.TextCell(long)}}},
		Notes:   []string{long},
	}
	pages, err := r.Pages(context.Background(), rep)
	if err != nil {
		t.Fatal(err)
	}
	// A line of the page is at most ~130 characters of 8–9 pt text; every
	// long text is cut to its box with "…" or wrapped.
	for _, p := range pages {
		for _, s := range p {
			if n := len([]rune(s)); n > 160 || s == strings.TrimSpace(long) {
				t.Errorf("a text is not cut (%d characters): %q", n, s)
			}
		}
	}
}

func TestTimeout(t *testing.T) {
	r := renderer(t)
	r.Limit = time.Nanosecond
	rep := samples.LargeHouse("uk", at)
	err := r.PDF(context.Background(), io.Discard, rep)
	if !errors.Is(err, report.ErrTimeout) {
		t.Fatalf("got %v, want ErrTimeout", err)
	}
	// The slot is freed once the drawing stops, so the next render runs.
	r.Limit = testLimit
	r.Wait = 10 * time.Second
	if err := r.SVG(context.Background(), io.Discard, samples.All("uk", at)[3].Report); err != nil {
		t.Errorf("after a timeout: %v", err)
	}
}

// TestMemory500 checks the design's limit: a 500-premise PDF renders within
// 64 MB of extra heap. The heap is sampled while the PDF is drawn.
func TestMemory500(t *testing.T) {
	if testing.Short() || raceOn {
		t.Skip("memory is measured without -race and -short")
	}
	r := renderer(t)
	rep := samples.LargeHouse("uk", at)
	if n := rep.Grids[0].Premises(); n != 500 {
		t.Fatalf("the house has %d premises", n)
	}
	// Warm up: the font is parsed once per process and stays.
	if err := r.PNG(context.Background(), io.Discard, samples.All("uk", at)[3].Report); err != nil {
		t.Fatal(err)
	}
	peak, err := peakHeap(func() error { return r.PDF(context.Background(), io.Discard, rep) })
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("500-premise PDF: peak extra heap %.1f MB", float64(peak)/(1<<20))
	if peak > 64<<20 {
		t.Errorf("peak extra heap %d MB, over 64 MB", peak>>20)
	}
}

// peakHeap runs f and returns the most heap in use above what was in use
// before it, sampled every millisecond.
func peakHeap(f func() error) (uint64, error) {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	base := ms.HeapAlloc
	var peak uint64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		var m runtime.MemStats
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > base && m.HeapAlloc-base > peak {
				peak = m.HeapAlloc - base
			}
			select {
			case <-stop:
				return
			case <-tick.C:
			}
		}
	}()
	err := f()
	close(stop)
	<-done
	return peak, err
}

// A poll over several houses: the card draws each house's grid with its name
// (floorless storage rooms under the houses) instead of the ranking, which
// stays in the PDF; with a grid that leaves room, the results stay too.
func TestCardGridOfSeveralHouses(t *testing.T) {
	r := renderer(t)
	var rep domain.Report
	for _, s := range samples.All("uk", at) {
		if s.Name == "poll-houses" {
			rep = s.Report
		}
	}
	texts, err := r.CardTexts(context.Background(), rep)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Будинок 1", "Будинок 2", "Спільні приміщення", "Під'їзд 1", "Під'їзд 2", "К-1", "21", "38", "Не голосували"} {
		if !slices.Contains(texts, want) {
			t.Errorf("card has no %q: %v", want, texts)
		}
	}
	if slices.Contains(texts, "Явка за будинками й під'їздами") {
		t.Errorf("the ranking is on the card with the grid: %v", texts)
	}
	// One house with room to spare: the grid and the results.
	one := rep
	one.Grids = rep.Grids[:1]
	if texts, err = r.CardTexts(context.Background(), one); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(texts, "Під'їзд 2") || !slices.Contains(texts, "Результати") {
		t.Errorf("one house: %v", texts)
	}
	// Without grids the same report shows the ranking instead.
	none := rep
	none.Grids = nil
	if texts, err = r.CardTexts(context.Background(), none); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(texts, "Явка за будинками й під'їздами") || slices.Contains(texts, "Під'їзд 1") {
		t.Errorf("no grids: %v", texts)
	}
}
