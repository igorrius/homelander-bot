package domain_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/web"
)

// actionShape is what an audit action looks like: "area.what", maybe with more parts.
var actionShape = regexp.MustCompile(`^[a-z_]+(\.[a-z_]+)+$`)

// auditActionsInCode returns every audit action of the server: the values of the
// Act* string constants in internal/. Writing an action as a string in an audit
// call is reported as a problem, so a new action has to be a constant and so is
// found here.
func auditActionsInCode(t *testing.T) (map[string]string, []string) {
	t.Helper()
	actions := map[string]string{} // action -> where its constant is
	var problems []string
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		pos := func(n ast.Node) string { return fset.Position(n.Pos()).String() }
		literal := func(e ast.Expr) bool {
			switch x := e.(type) {
			case *ast.BasicLit:
				s, _ := strconv.Unquote(x.Value)
				return x.Kind == token.STRING && actionShape.MatchString(s)
			case *ast.BinaryExpr:
				if l, ok := x.X.(*ast.BasicLit); ok && x.Op == token.ADD && l.Kind == token.STRING {
					s, _ := strconv.Unquote(l.Value)
					return strings.Contains(s, ".")
				}
			}
			return false
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for i, name := range x.Names {
					if !strings.HasPrefix(name.Name, "Act") || i >= len(x.Values) {
						continue
					}
					if lit, ok := x.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, _ := strconv.Unquote(lit.Value); actionShape.MatchString(s) {
							actions[s] = pos(name)
						}
					}
				}
			case *ast.CallExpr:
				if isAuditCall(x.Fun) {
					for _, a := range x.Args {
						if literal(a) {
							problems = append(problems, pos(a)+": an audit action written as a string; make it an Act* constant")
						}
					}
				}
			case *ast.CompositeLit:
				if isAuditEntry(x.Type) {
					for _, el := range x.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok && isIdent(kv.Key, "Action") && literal(kv.Value) {
							problems = append(problems, pos(kv.Value)+": an audit action written as a string; make it an Act* constant")
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return actions, problems
}

// isAuditCall: audit(...), s.audit(...), s.auditPrivacy(...), penaltyAudit(...), s.R.Audit.Add(...).
func isAuditCall(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.Ident:
		return strings.HasPrefix(f.Name, "audit") || strings.HasSuffix(f.Name, "Audit")
	case *ast.SelectorExpr:
		if strings.HasPrefix(f.Sel.Name, "audit") {
			return true
		}
		if inner, ok := f.X.(*ast.SelectorExpr); ok && f.Sel.Name == "Add" && inner.Sel.Name == "Audit" {
			return true
		}
	}
	return false
}

func isAuditEntry(t ast.Expr) bool {
	switch x := t.(type) {
	case *ast.Ident:
		return x.Name == "AuditEntry"
	case *ast.SelectorExpr:
		return x.Sel.Name == "AuditEntry"
	}
	return false
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// auditTexts returns the site's audit.action texts of one locale, flattened to "area.what".
func auditTexts(t *testing.T, locale string) map[string]string {
	t.Helper()
	b, err := fs.ReadFile(web.Locales(), locale+".json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Audit struct {
			Action map[string]any `json:"action"`
		} `json:"audit"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			switch x := v.(type) {
			case string:
				out[prefix+k] = x
			case map[string]any:
				walk(prefix+k+".", x)
			}
		}
	}
	walk("", doc.Audit.Action)
	return out
}

// TestAuditActionsTranslated keeps the audit log readable: every action the server
// writes has a text in every shipped language (web/src/locales, audit.action), and
// every text there belongs to an action. Language packs get the same keys from those files.
func TestAuditActionsTranslated(t *testing.T) {
	actions, problems := auditActionsInCode(t)
	for _, p := range problems {
		t.Error(p)
	}
	if len(actions) < 100 {
		t.Fatalf("found only %d audit actions; is the scan of internal/ broken?", len(actions))
	}
	entries, err := fs.ReadDir(web.Locales(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var locales []string
	for _, e := range entries {
		if l, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			locales = append(locales, l)
		}
	}
	sort.Strings(locales)
	for _, loc := range locales {
		texts := auditTexts(t, loc)
		var missing []string
		for a := range actions {
			if strings.TrimSpace(texts[a]) == "" {
				missing = append(missing, a)
			}
		}
		sort.Strings(missing)
		for _, a := range missing {
			t.Errorf("%s.json: audit.action.%s has no text (constant at %s)", loc, a, actions[a])
		}
		for k := range texts {
			if _, ok := actions[k]; !ok {
				t.Errorf("%s.json: audit.action.%s has no Act* constant in internal/; remove the text or keep the constant for old entries", loc, k)
			}
		}
	}
}
