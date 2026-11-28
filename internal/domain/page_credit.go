package domain

import (
	"bytes"
	"sort"
	"strings"

	"golang.org/x/net/html"

	"github.com/igorrius/homelander-bot/internal/buildinfo"
)

// poweredByName is the name every page an agent writes must show, linked to the
// repository.
const poweredByName = "homelander-bot"

// hasCredit reports whether an HTML page has an <a> to repo whose visible
// text contains poweredByName (case-insensitive). A trailing "/" on the href is
// allowed.
func hasCredit(page []byte, repo string) bool {
	repo = strings.TrimSuffix(repo, "/")
	z := html.NewTokenizer(bytes.NewReader(page))
	depth := 0 // > 0 while inside a matching <a>
	var text strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken:
			name, attr := z.TagName()
			if string(name) != "a" {
				continue
			}
			if depth > 0 {
				depth++
				continue
			}
			for attr {
				var k, v []byte
				k, v, attr = z.TagAttr()
				if string(k) == "href" && strings.TrimSuffix(strings.TrimSpace(string(v)), "/") == repo {
					depth = 1
					text.Reset()
				}
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "a" && depth > 0 {
				depth--
				if depth == 0 && strings.Contains(strings.ToLower(text.String()), poweredByName) {
					return true
				}
			}
		case html.TextToken:
			if depth > 0 {
				text.Write(z.Text())
			}
		}
	}
}

// checkCredit returns the root *.html pages among files that lack the credit.
func checkCredit(files map[string][]byte) error {
	var missing []string
	for p, data := range files {
		if strings.Contains(p, "/") || !strings.HasSuffix(p, ".html") {
			continue
		}
		if !hasCredit(data, buildinfo.RepoURL) {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return &ValidationError{Fields: map[string]string{"files": "missing_credit"}, Details: map[string]string{"path": strings.Join(missing, ",")}}
}
