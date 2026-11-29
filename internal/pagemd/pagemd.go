// Package pagemd renders the Markdown of simple pages to safe HTML and
// finds their anchors: numbered items and headings that links and other
// modules (penalties) can point at. One pass gives both, so the page, its
// links and citations always agree.
package pagemd

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Anchor is a place on a page that can be linked: a numbered item ("3.2")
// or a heading. Text is its first 140 runes as plain text.
type Anchor struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // "item" or "heading"
	Level int    `json:"level"`
	Text  string `json:"text"`
}

// Warning is something the author should fix; it never blocks publishing.
type Warning struct {
	Code   string `json:"code"` // "duplicate_anchor"
	Anchor string `json:"anchor"`
}

// Result is a rendered page.
type Result struct {
	HTML     string
	Outline  []Anchor
	Warnings []Warning
}

// HTMLIDPrefix is put before an anchor in HTML ids: ids starting with a digit
// are awkward in CSS. URL fragments carry the bare anchor.
const HTMLIDPrefix = "r-"

const anchorTextRunes = 140

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAttribute()),
	// No html.WithUnsafe: raw HTML is never rendered.
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(safeRenderer{}, 100))),
)

// normalize makes CRLF, CR and a BOM read like plain LF text.
func normalize(src string) []byte {
	src = strings.TrimPrefix(src, "\ufeff")
	src = strings.ReplaceAll(src, "\r\n", "\n")
	return []byte(strings.ReplaceAll(src, "\r", "\n"))
}

func parse(src string) (ast.Node, []byte) {
	b := normalize(src)
	return md.Parser().Parse(text.NewReader(b)), b
}

// Render returns the page's HTML, its anchors in document order and warnings.
func Render(src string) Result {
	doc, source := parse(src)
	res := Result{Outline: []Anchor{}, Warnings: []Warning{}}
	assignAnchors(doc, source, &res)
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, source, doc); err != nil {
		// Rendering into a buffer does not fail; keep the page empty if it ever does.
		return Result{Outline: []Anchor{}, Warnings: []Warning{}}
	}
	res.HTML = buf.String()
	return res
}

// PlainText returns the first limit runes of the page as plain text, blocks
// separated by single spaces (a link preview's description).
func PlainText(src string, limit int) string {
	doc, source := parse(src)
	var parts []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindParagraph, ast.KindTextBlock, ast.KindHeading, ast.KindFencedCodeBlock, ast.KindCodeBlock:
			if s := inlineText(n, source); s != "" {
				parts = append(parts, s)
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return cut(strings.Join(strings.Fields(strings.Join(parts, " ")), " "), limit)
}

func cut(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}

// inlineText is the plain text of a block's inline content, nested lists left out.
func inlineText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.List:
			if c != n {
				return ast.WalkSkipChildren, nil
			}
		case *ast.Text:
			b.Write(t.Segment.Value(source))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		case *ast.AutoLink:
			b.Write(t.Label(source))
		case *ast.RawHTML, *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		}
		if c.Kind() == ast.KindFencedCodeBlock || c.Kind() == ast.KindCodeBlock {
			lines := c.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				b.Write(seg.Value(source))
				b.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}
