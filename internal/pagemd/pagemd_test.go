package pagemd_test

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

func ids(r pagemd.Result) []string {
	out := []string{}
	for _, a := range r.Outline {
		out = append(out, a.ID)
	}
	return out
}

func TestOutlineIDs(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"nested items", "1. a\n2. b\n   1. c", []string{"1", "2", "2.1"}},
		{"list start", "5. a\n6. b", []string{"5", "6"}},
		{"numbered heading prefix", "## 3. Parking\n1. a\n2. b\n\n## Other\n1. z", []string{"3", "3.1", "3.2", "other", "1"}},
		{"nested heading prefix", "## 3 A\n### 3.2 B\n1. x", []string{"3", "3.2", "3.2.1"}},
		{"unordered between", "1. a\n   - b\n     1. c", []string{"1", "1.1"}},
		{"cyrillic slug", "## Паркування авто", []string{"паркування-авто"}},
		{"custom id", "## Title {#rules-top}", []string{"rules-top"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := pagemd.Render(c.src)
			if got := ids(r); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("ids = %v, want %v\n%s", got, c.want, r.HTML)
			}
			for _, id := range c.want {
				if !strings.Contains(r.HTML, `id="r-`+id+`"`) {
					t.Fatalf("no id r-%s in %s", id, r.HTML)
				}
			}
			if len(r.Warnings) != 0 {
				t.Fatalf("warnings = %v", r.Warnings)
			}
		})
	}
}

func TestOutlineKindsAndLevels(t *testing.T) {
	r := pagemd.Render("## 3. Parking\n1. Cars\n   1. Bikes")
	want := []pagemd.Anchor{
		{ID: "3", Kind: "heading", Level: 2, Text: "3. Parking"},
		{ID: "3.1", Kind: "item", Level: 2, Text: "Cars"},
		{ID: "3.1.1", Kind: "item", Level: 3, Text: "Bikes"},
	}
	if !reflect.DeepEqual(r.Outline, want) {
		t.Fatalf("outline = %+v", r.Outline)
	}
}

func TestDuplicate(t *testing.T) {
	r := pagemd.Render("1. a\n\ntext\n\n1. b")
	if got := ids(r); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("ids = %v", got)
	}
	if !reflect.DeepEqual(r.Warnings, []pagemd.Warning{{Code: "duplicate_anchor", Anchor: "1"}}) {
		t.Fatalf("warnings = %v", r.Warnings)
	}
	if strings.Count(r.HTML, `id="r-1"`) != 1 {
		t.Fatalf("html = %s", r.HTML)
	}
}

func TestFullLabelRendered(t *testing.T) {
	r := pagemd.Render("## 3. Parking\n1. a")
	if !strings.Contains(r.HTML, `<span class="pm-num">3.1</span>`) || !strings.Contains(r.HTML, `class="pm-ol"`) {
		t.Fatalf("html = %s", r.HTML)
	}
}

func TestRawHTMLEscaped(t *testing.T) {
	r := pagemd.Render("hi <script>alert(1)</script>\n\n<div onclick=x>y</div>")
	if strings.Contains(r.HTML, "<script") || strings.Contains(r.HTML, "<div") {
		t.Fatalf("html = %s", r.HTML)
	}
}

func TestJavascriptLinkIsText(t *testing.T) {
	for _, src := range []string{"[x](javascript:alert(1))", "<javascript:alert(1)>", "[x](//evil.example/a)", "[x](data:text/html,hi)"} {
		r := pagemd.Render(src)
		if strings.Contains(r.HTML, "href") {
			t.Fatalf("%q: html = %s", src, r.HTML)
		}
	}
}

func TestAllowedLinks(t *testing.T) {
	for _, src := range []string{"[x](/p/rules#3.2)", "[x](#3)", "[x](mailto:a@b.c)", "[x](tel:+380)", "<https://e.example>"} {
		r := pagemd.Render(src)
		if !strings.Contains(r.HTML, "href=") {
			t.Fatalf("%q: html = %s", src, r.HTML)
		}
	}
}

func TestImageBecomesLink(t *testing.T) {
	r := pagemd.Render("![a](https://e.example/i.png)")
	if strings.Contains(r.HTML, "<img") || !strings.Contains(r.HTML, `href="https://e.example/i.png"`) || !strings.Contains(r.HTML, ">a</a>") {
		t.Fatalf("html = %s", r.HTML)
	}
}

func TestExternalLinkTarget(t *testing.T) {
	r := pagemd.Render("[x](https://e.example) [y](/p/a)")
	if !strings.Contains(r.HTML, `<a href="https://e.example" target="_blank" rel="noopener noreferrer">x</a>`) {
		t.Fatalf("external: %s", r.HTML)
	}
	if !strings.Contains(r.HTML, `<a href="/p/a">y</a>`) {
		t.Fatalf("internal: %s", r.HTML)
	}
}

func TestCRLFAndBOMSameAsLF(t *testing.T) {
	a, b := pagemd.Render("\ufeff1. a\r\n2. b\r\n"), pagemd.Render("1. a\n2. b\n")
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("crlf %+v\nlf %+v", a, b)
	}
}

func TestAnchorTextTruncated(t *testing.T) {
	r := pagemd.Render("1. " + strings.Repeat("я", 300))
	if n := utf8.RuneCountInString(r.Outline[0].Text); n != 140 {
		t.Fatalf("text runes = %d", n)
	}
}

func TestPlainText(t *testing.T) {
	got := pagemd.PlainText("## Rules\n\n1. Be **polite**\n2. [No](https://x.example) ads", 20)
	if got != "Rules Be polite No a" {
		t.Fatalf("plain = %q", got)
	}
}

func TestHeadingAttributesOnlyID(t *testing.T) {
	r := pagemd.Render("## T {style=\"position:fixed;background:url(https://x.example/p.png)\" class=\"mantine-Modal-root\" data-x=\"1\"}\n## U {#own .cls}")
	if strings.Contains(r.HTML, "style=") || strings.Contains(r.HTML, "class=") || strings.Contains(r.HTML, "data-x") {
		t.Fatalf("html = %s", r.HTML)
	}
	if !strings.Contains(r.HTML, `<h2 id="r-t">T</h2>`) || !strings.Contains(r.HTML, `<h2 id="r-own">U</h2>`) {
		t.Fatalf("html = %s", r.HTML)
	}
}
