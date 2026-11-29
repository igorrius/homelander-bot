package pagemd

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
)

// labelAttr is where an item keeps its full number for the renderer; it is
// not an HTML attribute (the list item filter drops it).
const labelAttr = "pm-label"

var headingNumber = regexp.MustCompile(`^(\d+(?:\.\d+)*)\.?(?:\s|$)`)

type headingPrefix struct {
	level  int
	number string // "" for a heading without a number
}

type outliner struct {
	source []byte
	res    *Result
	used   map[string]bool
	stack  []headingPrefix
}

// assignAnchors gives headings and ordered list items their anchors (as
// r-<anchor> ids) and items their full labels, filling the outline.
func assignAnchors(doc ast.Node, source []byte, res *Result) {
	o := &outliner{source: source, res: res, used: map[string]bool{}}
	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		o.block(c)
	}
}

// prefix is the number of the nearest numbered heading above.
func (o *outliner) prefix() string {
	for i := len(o.stack) - 1; i >= 0; i-- {
		if o.stack[i].number != "" {
			return o.stack[i].number
		}
	}
	return ""
}

func (o *outliner) block(n ast.Node) {
	switch t := n.(type) {
	case *ast.Heading:
		o.heading(t)
	case *ast.List:
		o.list(t, o.prefix())
	default:
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if c.Type() == ast.TypeBlock {
				o.block(c)
			}
		}
	}
}

func (o *outliner) heading(h *ast.Heading) {
	for len(o.stack) > 0 && o.stack[len(o.stack)-1].level >= h.Level {
		o.stack = o.stack[:len(o.stack)-1]
	}
	txt := inlineText(h, o.source)
	number := ""
	if m := headingNumber.FindStringSubmatch(txt); m != nil {
		number = m[1]
	}
	o.stack = append(o.stack, headingPrefix{level: h.Level, number: number})
	id := ""
	if v, ok := h.AttributeString("id"); ok {
		if b, ok := v.([]byte); ok {
			id = string(b)
		}
	}
	// {#id} is the only attribute an author may set: style, class and the
	// rest would let a page restyle itself or load remote resources.
	h.RemoveAttributes()
	if id == "" {
		id = number
	}
	if id == "" {
		id = slug(txt)
	}
	o.place(h, id, "heading", h.Level, txt)
}

// list numbers an ordered list's items under parent ("" at the top); an
// unordered list passes parent on to ordered lists inside its items.
func (o *outliner) list(l *ast.List, parent string) {
	if l.IsOrdered() {
		l.SetAttributeString("class", []byte("pm-ol"))
	}
	n := l.Start
	for item := l.FirstChild(); item != nil; item = item.NextSibling() {
		path := parent
		if l.IsOrdered() {
			path = strconv.Itoa(n)
			if parent != "" {
				path = parent + "." + path
			}
			n++
			item.SetAttributeString(labelAttr, []byte(path))
			o.place(item, path, "item", strings.Count(path, ".")+1, itemText(item, o.source))
		}
		for c := item.FirstChild(); c != nil; c = c.NextSibling() {
			if sub, ok := c.(*ast.List); ok {
				o.list(sub, path)
			} else if c.Type() == ast.TypeBlock {
				o.nested(c, path)
			}
		}
	}
}

// nested finds lists inside other blocks of an item (a quote in an item).
func (o *outliner) nested(n ast.Node, parent string) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if sub, ok := c.(*ast.List); ok {
			o.list(sub, parent)
		} else if c.Type() == ast.TypeBlock {
			o.nested(c, parent)
		}
	}
}

// itemText is the text of an item's first block.
func itemText(item ast.Node, source []byte) string {
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		if _, ok := c.(*ast.List); ok {
			continue
		}
		return inlineText(c, source)
	}
	return ""
}

// place records an anchor, or a warning when it is already taken.
func (o *outliner) place(n ast.Node, id, kind string, level int, txt string) {
	if id == "" {
		removeAttr(n, "id")
		return
	}
	if o.used[id] {
		removeAttr(n, "id")
		o.res.Warnings = append(o.res.Warnings, Warning{Code: "duplicate_anchor", Anchor: id})
		return
	}
	o.used[id] = true
	n.SetAttributeString("id", []byte(HTMLIDPrefix+id))
	o.res.Outline = append(o.res.Outline, Anchor{ID: id, Kind: kind, Level: level, Text: cut(txt, anchorTextRunes)})
}

func removeAttr(n ast.Node, name string) {
	attrs := n.Attributes()
	keep := attrs[:0]
	for _, a := range attrs {
		if string(a.Name) != name {
			keep = append(keep, a)
		}
	}
	n.RemoveAttributes()
	for _, a := range keep {
		n.SetAttribute(a.Name, a.Value)
	}
}

// slug makes a heading anchor: lowercase letters and digits of any script,
// other runs of characters become one "-".
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	return b.String()
}
