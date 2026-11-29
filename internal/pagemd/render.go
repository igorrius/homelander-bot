package pagemd

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// safeRenderer replaces goldmark's renderers of list items (full numbers),
// links and autolinks (allowed schemes only) and images (rendered as links).
type safeRenderer struct{}

func (safeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindListItem, renderListItem)
	reg.Register(ast.KindLink, renderLink)
	reg.Register(ast.KindImage, renderImage)
	reg.Register(ast.KindAutoLink, renderAutoLink)
}

func renderListItem(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</li>\n")
		return ast.WalkContinue, nil
	}
	_, _ = w.WriteString("<li")
	html.RenderAttributes(w, n, html.ListItemAttributeFilter)
	_ = w.WriteByte('>')
	if v, ok := n.AttributeString(labelAttr); ok {
		if label, ok := v.([]byte); ok {
			_, _ = w.WriteString(`<span class="pm-num">`)
			_, _ = w.Write(util.EscapeHTML(label))
			_, _ = w.WriteString(`</span> `)
		}
	}
	if fc := n.FirstChild(); fc != nil {
		if _, ok := fc.(*ast.TextBlock); !ok {
			_ = w.WriteByte('\n')
		}
	}
	return ast.WalkContinue, nil
}

// allowed reports whether a link may be followed, and whether it leaves the site.
func allowed(dest string) (ok, external bool) {
	d := strings.ToLower(strings.TrimSpace(dest))
	switch {
	case strings.HasPrefix(d, "//"):
		return false, false
	case strings.HasPrefix(d, "/"), strings.HasPrefix(d, "#"):
		return true, false
	case strings.HasPrefix(d, "http://"), strings.HasPrefix(d, "https://"):
		return true, true
	case strings.HasPrefix(d, "mailto:"), strings.HasPrefix(d, "tel:"):
		return true, false
	}
	return false, false
}

func openLink(w util.BufWriter, dest []byte, title []byte) bool {
	ok, external := allowed(string(dest))
	if !ok {
		return false
	}
	_, _ = w.WriteString(`<a href="`)
	_, _ = w.Write(util.EscapeHTML(util.URLEscape(dest, true)))
	_ = w.WriteByte('"')
	if len(title) > 0 {
		_, _ = w.WriteString(` title="`)
		_, _ = w.Write(util.EscapeHTML(title))
		_ = w.WriteByte('"')
	}
	if external {
		_, _ = w.WriteString(` target="_blank" rel="noopener noreferrer"`)
	}
	_ = w.WriteByte('>')
	return true
}

// linked remembers which link nodes opened an <a>, so the exit closes it.
const openedAttr = "pm-open"

func renderLink(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	l := n.(*ast.Link)
	return renderAnchor(w, n, l.Destination, l.Title, entering)
}

func renderImage(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	img := n.(*ast.Image)
	return renderAnchor(w, n, img.Destination, img.Title, entering)
}

func renderAnchor(w util.BufWriter, n ast.Node, dest, title []byte, entering bool) (ast.WalkStatus, error) {
	if entering {
		if openLink(w, dest, title) {
			n.SetAttributeString(openedAttr, []byte{1})
		}
		return ast.WalkContinue, nil
	}
	if _, ok := n.AttributeString(openedAttr); ok {
		_, _ = w.WriteString("</a>")
	}
	return ast.WalkContinue, nil
}

func renderAutoLink(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	a := n.(*ast.AutoLink)
	url, label := a.URL(source), a.Label(source)
	if a.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(string(url)), "mailto:") {
		url = append([]byte("mailto:"), url...)
	}
	if openLink(w, url, nil) {
		_, _ = w.Write(util.EscapeHTML(label))
		_, _ = w.WriteString("</a>")
		return ast.WalkContinue, nil
	}
	_, _ = w.Write(util.EscapeHTML(label))
	return ast.WalkContinue, nil
}
