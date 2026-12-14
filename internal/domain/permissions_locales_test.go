package domain_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/web"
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

// TestLoadPermissionTexts: the panel's English texts name every catalog key (D4: the agent's permission_catalog reads
// them, with no second copy).
func TestLoadPermissionTexts(t *testing.T) {
	texts, err := domain.LoadPermissionTexts(web.Locales(), "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(texts) != len(domain.PermissionCatalog) {
		t.Errorf("texts for %d keys, catalog has %d", len(texts), len(domain.PermissionCatalog))
	}
	for _, def := range domain.PermissionCatalog {
		tx := texts[def.Key]
		if strings.TrimSpace(tx.Name) == "" || strings.TrimSpace(tx.Description) == "" {
			t.Errorf("%s: %+v", def.Key, tx)
		}
	}
	if texts[domain.PermPeopleView].Name != "See people" {
		t.Errorf("people.view = %+v", texts[domain.PermPeopleView])
	}
	if _, err := domain.LoadPermissionTexts(web.Locales(), "xx"); err == nil {
		t.Error("a missing locale loaded")
	}
}
