package domain_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestCatalogNamesInWebLocales ties the catalog to the panel texts: for every key the panel locales carry a name
// and a description under admin.perm.<key>, nested by the key's dots.
func TestCatalogNamesInWebLocales(t *testing.T) {
	for _, lang := range []string{"en", "uk"} {
		b, err := os.ReadFile("../../web/src/locales/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err := json.Unmarshal(b, &root); err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		for _, def := range domain.PermissionCatalog {
			for _, leaf := range []string{"name", "description"} {
				path := append([]string{"admin", "perm"}, strings.Split(string(def.Key), ".")...)
				path = append(path, leaf)
				var cur any = root
				for _, part := range path {
					m, ok := cur.(map[string]any)
					if !ok {
						cur = nil
						break
					}
					cur = m[part]
				}
				if s, ok := cur.(string); !ok || strings.TrimSpace(s) == "" {
					t.Errorf("%s: %s is missing or empty", lang, strings.Join(path, "."))
				}
			}
		}
	}
}
