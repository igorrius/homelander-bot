package domain

import (
	"bytes"
	"regexp"
	"slices"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// cssURL finds url(...) and @import "..." in CSS.
var cssURL = regexp.MustCompile(`(?i)url\(\s*['"]?([^'")\s]+)|@import\s+['"]([^'"]+)`)

// isExternal reports whether a resource address points at another site.
func isExternal(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(u, "http:") || strings.HasPrefix(u, "https:") || strings.HasPrefix(u, "//")
}

// externalInCSS returns the first address in css that points at another site.
func externalInCSS(css string) string {
	for _, m := range cssURL.FindAllStringSubmatch(css, -1) {
		for _, u := range m[1:] {
			if u != "" && isExternal(u) {
				return u
			}
		}
	}
	return ""
}

// loads are the attributes that make a browser load something, by tag
// ("" = any tag). Links (<a href>) only navigate, so they are allowed.
var loads = map[string][]string{
	"": {"src", "srcset", "poster", "background"}, "link": {"href"}, "object": {"data"}, "use": {"href", "xlink:href"},
	"image": {"href", "xlink:href"},
}

// externalInHTML returns the first resource of page loaded from another site:
// scripts, styles, fonts, images, frames, media. Such a resource would bypass the
// community's "no third-party cookies" promise; the page sandbox blocks it anyway.
func externalInHTML(page []byte) string {
	z := html.NewTokenizer(bytes.NewReader(page))
	inStyle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			tag := string(name)
			inStyle = tag == "style"
			rel := ""
			var href string
			for more {
				var k, v []byte
				k, v, more = z.TagAttr()
				key, val := string(k), string(v)
				switch {
				case key == "style":
					if u := externalInCSS(val); u != "" {
						return u
					}
				case tag == "link" && key == "rel":
					rel = strings.ToLower(val)
				case tag == "link" && key == "href":
					href = val
				case slices.Contains(loads[""], key) || slices.Contains(loads[tag], key):
					for _, part := range strings.Split(val, ",") {
						if f := strings.Fields(part); len(f) > 0 && isExternal(f[0]) {
							return f[0]
						}
					}
				}
			}
			// A <link> to another site loads it unless it is only a reference.
			if tag == "link" && isExternal(href) && !strings.Contains(rel, "canonical") && !strings.Contains(rel, "alternate") {
				return href
			}
		case html.EndTagToken:
			inStyle = false
		case html.TextToken:
			if inStyle {
				if u := externalInCSS(string(z.Text())); u != "" {
					return u
				}
			}
		}
	}
}

// checkExternal refuses files that load resources from other sites.
func checkExternal(files map[string][]byte) error {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		var u string
		switch {
		case strings.HasSuffix(p, ".html"):
			u = externalInHTML(files[p])
		case strings.HasSuffix(p, ".css"):
			u = externalInCSS(string(files[p]))
		}
		if u != "" {
			return &ValidationError{Fields: map[string]string{"files": "external_resource"}, Details: map[string]string{"path": p, "url": u}}
		}
	}
	return nil
}

// checkAgentPages runs the checks pages written by an agent must pass: the
// credit, the account widget in the full layout and no resources from other
// sites.
func checkAgentPages(files map[string][]byte) error {
	if err := checkCredit(files); err != nil {
		return err
	}
	if err := checkAccountWidget(files); err != nil {
		return err
	}
	return checkExternal(files)
}
