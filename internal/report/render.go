// Package report draws reports: it turns a domain.Report into a multi-page A4
// PDF, a square PNG card for chats and an SVG of the card for pages. It reads
// only the report and the server texts, never module data; what a level may
// show is decided where the report is built.
//
// One Renderer serves the whole server and draws one report at a time, so a
// burst of downloads cannot run a small (0.5 GB) server out of memory.
package report

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"time"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/pdf"
	"github.com/tdewolff/canvas/renderers/rasterizer"
	"github.com/tdewolff/canvas/renderers/svg"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Repo is the address in every footer.
const Repo = "github.com/igorrius/homelander-bot"

// ErrBusy means another report is being drawn and did not finish within the
// wait: the person should try again in a minute (text "report.busy").
// It wraps domain.ErrReportBusy, so the domain can tell it apart.
var ErrBusy = fmt.Errorf("report: another report is being drawn: %w", domain.ErrReportBusy)

// ErrTimeout means the drawing took longer than the limit (text "report.timeout").
// It wraps domain.ErrReportBusy too: for the person both mean "try again in a minute".
var ErrTimeout = fmt.Errorf("report: drawing took too long: %w", domain.ErrReportBusy)

// Translator renders the renderer's own words (internal/i18n.Bundle).
type Translator interface {
	T(locale, id string, data map[string]any, count any) string
}

// Renderer draws reports, one at a time.
type Renderer struct {
	tr   Translator
	slot chan struct{}
	// Wait is how long a render waits for the running one before ErrBusy.
	Wait time.Duration
	// Limit is the longest a render may take before ErrTimeout.
	Limit time.Duration
	// Logo, when set, gives the community's own icon for the header (nil:
	// the community uses the default icon, drawn as vector shapes).
	Logo func(ctx context.Context) image.Image
}

// New makes the server's renderer.
func New(tr Translator) *Renderer {
	return &Renderer{tr: tr, slot: make(chan struct{}, 1), Wait: 3 * time.Second, Limit: 20 * time.Second}
}

// PDF writes the report as an A4 PDF: the summary, then bars, grids and the
// per-flat table.
func (r *Renderer) PDF(ctx context.Context, w io.Writer, rep domain.Report) error {
	return r.run(ctx, w, rep, func(d *doc, buf *bytes.Buffer) error {
		pages, err := d.pages()
		if err != nil {
			return err
		}
		return writePDF(buf, pages, rep)
	})
}

// PNG writes the report's card as a 1280 × 1280 PNG.
func (r *Renderer) PNG(ctx context.Context, w io.Writer, rep domain.Report) error {
	return r.run(ctx, w, rep, func(d *doc, buf *bytes.Buffer) error {
		s, err := d.card()
		if err != nil {
			return err
		}
		if err := d.check(); err != nil {
			return err
		}
		img := rasterizer.Draw(s.c, canvas.DPMM(CardPixels/cardSize), canvas.DefaultColorSpace)
		return encodePNG(buf, img)
	})
}

// SVG writes the report's card as an SVG, with the text as outlines so it
// looks the same in every browser and needs no font.
func (r *Renderer) SVG(ctx context.Context, w io.Writer, rep domain.Report) error {
	return r.run(ctx, w, rep, func(d *doc, buf *bytes.Buffer) error {
		s, err := d.card()
		if err != nil {
			return err
		}
		opts := svg.DefaultOptions
		opts.EmbedFonts = false
		out := svg.New(buf, s.w, s.h, &opts)
		s.c.RenderTo(outlines{out})
		return out.Close()
	})
}

// outlines draws text as paths.
type outlines struct{ canvas.Renderer }

func (o outlines) RenderText(t *canvas.Text, m canvas.Matrix) {
	t.RenderTo(o.Renderer, m, canvas.DefaultResolution)
}

// Pages is how many pages the PDF of rep has, and the texts on each (for
// tests and the demo's summary).
func (r *Renderer) Pages(ctx context.Context, rep domain.Report) ([][]string, error) {
	var out [][]string
	err := r.run(ctx, io.Discard, rep, func(d *doc, _ *bytes.Buffer) error {
		pages, err := d.pages()
		for _, p := range pages {
			out = append(out, p.texts)
		}
		return err
	})
	return out, err
}

// CardTexts is the texts on rep's card (for tests).
func (r *Renderer) CardTexts(ctx context.Context, rep domain.Report) ([]string, error) {
	var out []string
	err := r.run(ctx, io.Discard, rep, func(d *doc, _ *bytes.Buffer) error {
		s, err := d.card()
		if s != nil {
			out = s.texts
		}
		return err
	})
	return out, err
}

// run takes the slot, draws within the limit and writes the result only when
// it is complete. The slot is freed when the drawing has really stopped, so a
// timed-out drawing still counts as the one running.
func (r *Renderer) run(ctx context.Context, w io.Writer, rep domain.Report, draw func(*doc, *bytes.Buffer) error) error {
	wait := time.NewTimer(r.Wait)
	defer wait.Stop()
	select {
	case r.slot <- struct{}{}:
	case <-wait.C:
		return ErrBusy
	case <-ctx.Done():
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, r.Limit)
	defer cancel()
	fam, err := family()
	if err != nil {
		<-r.slot
		return err
	}
	type result struct {
		buf *bytes.Buffer
		err error
	}
	done := make(chan result, 1)
	go func() {
		buf := &bytes.Buffer{}
		d := &doc{ctx: ctx, fam: fam, tr: r.tr, rep: rep}
		if r.Logo != nil {
			d.logo = r.Logo(ctx)
		}
		err := func() (err error) {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("report: drawing failed: %v", p)
				}
			}()
			return draw(d, buf)
		}()
		// Free the slot before answering, so the next render can start as
		// soon as this one returns.
		<-r.slot
		done <- result{buf, err}
	}()
	select {
	case res := <-done:
		if res.err != nil {
			if errors.Is(res.err, context.DeadlineExceeded) {
				return ErrTimeout
			}
			return res.err
		}
		_, err := w.Write(res.buf.Bytes())
		return err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ErrTimeout
		}
		return ctx.Err()
	}
}

// doc is one drawing in progress.
type doc struct {
	ctx context.Context
	fam *canvas.FontFamily
	tr  Translator
	rep domain.Report
	// logo is the community's own icon; nil draws the default one.
	logo image.Image
	// noLevel leaves the open/closed badge out (a document's copy is not a report).
	noLevel bool
	// pageOffset counts the pages before the drawing's own in the footer's "page n of N" (pageTotal: N).
	pageOffset, pageTotal int
}

// check stops a drawing past its limit.
func (d *doc) check() error { return d.ctx.Err() }

// t is one of the renderer's own texts in the report's language.
func (d *doc) t(id string, data map[string]any) string { return d.tr.T(d.rep.Lang, id, data, nil) }

// amount writes a number for people, with m² for areas.
func (d *doc) amount(a domain.Amount) string {
	s := domain.FormatAmount(d.rep.Lang, d.rep.Currency, a)
	if a.Unit == domain.UnitArea {
		s += " " + d.t("report.sqm", nil)
	}
	return s
}

// pct writes a share as a whole percent; a small share that is not zero is "<1%".
func pct(done, of float64) string { return domain.SharePercent(done, of) }

// when writes the generation time in the report's language and zone.
func (d *doc) when() string {
	loc := d.rep.Location
	if loc == nil {
		loc = time.UTC
	}
	t := d.rep.Generated.In(loc)
	if d.rep.Lang == "en" {
		return t.Format("2 Jan 2006, 15:04")
	}
	return t.Format("02.01.2006, 15:04")
}

func writePDF(w io.Writer, pages []*sheet, rep domain.Report) error {
	if len(pages) == 0 {
		return errors.New("report: no pages")
	}
	opts := pdf.DefaultOptions
	out := pdf.New(w, pages[0].w, pages[0].h, &opts)
	out.SetInfo(rep.Title, rep.Subtitle, "", rep.Community, "Homelander")
	out.SetLang(rep.Lang)
	for i, p := range pages {
		if i > 0 {
			out.NewPage(p.w, p.h)
		}
		p.c.RenderTo(out)
	}
	return out.Close()
}
