package mcpserver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// An agent with the personal scope loads owners from a table (a preview first) and reads the register back.
func TestMCPPropertyImportAndExport(t *testing.T) {
	re := newReportEnv(t)
	e := re.env
	scopes := []string{domain.ScopeRead, domain.ScopePersonal}
	s := e.session(e.tokenWith(e.admin, domain.ScopeString(scopes), scopes))
	_, err := e.deps.Fields.CreateDef(ctx, domain.FieldInput{Code: "record_no", Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"uk": "№ запису"}, Type: ptr(domain.FieldText), Rules: &domain.FieldRules{Unique: true},
		Export: ptr(true)}, domain.Actor{UserID: &e.admin.ID})
	e.must(err)

	csv := "Будинок;Квартира;ПІБ;Частка;Дата реєстрації;№ запису\nА;1;Іван Зразковий;1/2;15.03.1998;54009687\nА;1;Олена Нова;1/2;15.03.1998;54009688\nА;99;Хтось;1;2020-01-01;\n"
	dry := ok(t, s, "property_import", map[string]any{"csv": csv})
	if dry["dry_run"] != true || dry["created"] != float64(2) || dry["new_owners"] != float64(2) || dry["errors"] != float64(1) {
		t.Fatalf("dry run = %v", dry)
	}
	if got := ok(t, s, "property_export", map[string]any{"lang": "uk"}); strings.Contains(got["csv"].(string), "Іван") {
		t.Fatalf("a dry run added records: %v", got["csv"])
	}
	if done := ok(t, s, "property_import", map[string]any{"csv": csv, "dry_run": false}); done["created"] != float64(2) {
		t.Fatalf("import = %v", done)
	}
	reg := ok(t, s, "property_export", map[string]any{"lang": "uk"})
	text := reg["csv"].(string)
	if !strings.Contains(text, "Іван Зразковий") || !strings.Contains(text, "54009687") || reg["ownerships"] != float64(2) {
		t.Fatalf("export = %v", reg)
	}
	// The export reads back: every record is there already.
	again := ok(t, s, "property_import", map[string]any{"csv": text})
	if again["created"] != float64(0) || again["same"] != float64(2) || again["errors"] != float64(0) {
		t.Fatalf("again = %v", again)
	}

	// Owners' names need the personal scope.
	plain := e.toolNames(e.tokenWith(e.admin, domain.ScopeString(domain.MCPDefaultScopes), domain.MCPDefaultScopes))
	if slices.Contains(plain, "property_import") || slices.Contains(plain, "property_export") {
		t.Fatalf("default tools = %v", plain)
	}
}
