package pagemd

import (
	"strconv"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
)

// Run is a piece of text in one weight.
type Run struct {
	Text string
	Bold bool
}

// Block is a paragraph, a heading or a list item of a text, for what draws Markdown itself (a printed sheet).
type Block struct {
	// Level is how deep a list item is nested (1 for the outermost list); 0 is a paragraph outside lists.
	Level int
	// Marker is what stands before a list item: "–", "1." and so on; "" for a paragraph.
	Marker string
	// Lines are the block's lines: a hard or soft line break starts a new one.
	Lines [][]Run
}

// Blocks reads Markdown as paragraphs and list items with bold runs. Headings become bold paragraphs, a table's row
// a paragraph with its cells joined by " | ", a link its text; raw HTML and pictures are left out.
func Blocks(src string) []Block {
	doc, source := parse(src)
	b := &blocker{source: source}
	b.walk(doc, 0, "")
	return b.out
}

type blocker struct {
	source []byte
	out    []Block
}

func (b *blocker) walk(n ast.Node, level int, marker string) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch x := c.(type) {
		case *ast.List:
			b.list(x, level+1)
		case *ast.Heading:
			b.add(level, marker, b.lines(x, true))
			marker = ""
		case *ast.Paragraph, *ast.TextBlock:
			b.add(level, marker, b.lines(x, false))
			marker = ""
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			var ls [][]Run
			for i := range c.Lines().Len() {
				seg := c.Lines().At(i)
				ls = append(ls, []Run{{Text: string(trimEOL(seg.Value(b.source)))}})
			}
			b.add(level, marker, ls)
			marker = ""
		case *extast.Table:
			for row := x.FirstChild(); row != nil; row = row.NextSibling() {
				_, head := row.(*extast.TableHeader)
				var rs []Run
				for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
					if len(rs) > 0 {
						rs = append(rs, Run{Text: " | "})
					}
					for _, l := range b.lines(cell, head) {
						rs = append(rs, l...)
					}
				}
				b.add(level, "", [][]Run{rs})
			}
		case *ast.HTMLBlock, *ast.ThematicBreak:
		default:
			b.walk(c, level, marker)
			marker = ""
		}
	}
}

func (b *blocker) list(l *ast.List, level int) {
	n := l.Start
	for item := l.FirstChild(); item != nil; item = item.NextSibling() {
		marker := "–"
		if l.IsOrdered() {
			marker = strconv.Itoa(n) + "."
			n++
		}
		b.walk(item, level, marker)
	}
}

func (b *blocker) add(level int, marker string, lines [][]Run) {
	kept := lines[:0]
	for _, l := range lines {
		if len(l) > 0 {
			kept = append(kept, l)
		}
	}
	if len(kept) > 0 {
		b.out = append(b.out, Block{Level: level, Marker: marker, Lines: kept})
	}
}

// lines reads the inline content of n.
func (b *blocker) lines(n ast.Node, bold bool) [][]Run {
	out := [][]Run{nil}
	put := func(s string, bold bool) {
		if s == "" {
			return
		}
		cur := &out[len(out)-1]
		if k := len(*cur); k > 0 && (*cur)[k-1].Bold == bold {
			(*cur)[k-1].Text += s
			return
		}
		*cur = append(*cur, Run{Text: s, Bold: bold})
	}
	var inline func(n ast.Node, bold bool)
	inline = func(n ast.Node, bold bool) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch x := c.(type) {
			case *ast.Text:
				put(string(x.Segment.Value(b.source)), bold)
				if x.SoftLineBreak() || x.HardLineBreak() {
					out = append(out, nil)
				}
			case *ast.String:
				put(string(x.Value), bold)
			case *ast.AutoLink:
				put(string(x.Label(b.source)), bold)
			case *ast.Emphasis:
				inline(x, bold || x.Level >= 2)
			case *ast.RawHTML, *ast.Image:
			case *extast.TaskCheckBox:
			default:
				inline(c, bold)
			}
		}
	}
	inline(n, bold)
	return out
}

func trimEOL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
