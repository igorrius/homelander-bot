package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPPets(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		def := e.deps.Pets.Def()
		def.DefaultEnabled = true
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, def)
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	u := domain.User{Phone: "+380500000009", FirstName: "Olena", Status: domain.StatusActive, Source: domain.SourceAdmin}
	if err := e.r.Users.Create(ctx, &u); err != nil {
		t.Fatal(err)
	}
	p := domain.Pet{UserID: u.ID, Kind: "dog", About: "Lara", Tag: "A40417", CreatedAt: e.deps.Now(), UpdatedAt: e.deps.Now()}
	if err := e.r.Pets.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	st := ok(t, s, "pets_stats", map[string]any{"days": 7})
	if st["pets"].(float64) != 1 || st["kinds"].(map[string]any)["dog"].(float64) != 1 || st["tags"].(float64) != 1 {
		t.Fatalf("stats = %v", st)
	}
	if b := text(call(t, s, "pets_stats", map[string]any{})); strings.Contains(b, "Lara") || strings.Contains(b, "Olena") || strings.Contains(b, "A40417") {
		t.Fatalf("stats leak: %s", b)
	}
	if res := call(t, s, "pets_stats", map[string]any{"days": 400}); !res.IsError {
		t.Fatal("400 days accepted")
	}
	set := ok(t, s, "module_settings_get", map[string]any{"code": "pets"})["settings"].(map[string]any)
	if set["waitMinutes"].(float64) != 15 || set["qrCalls"] != true {
		t.Fatalf("settings = %v", set)
	}
	set["waitMinutes"] = 30
	if got := ok(t, s, "module_settings_save", map[string]any{"code": "pets", "settings": set}); got["settings"].(map[string]any)["waitMinutes"].(float64) != 30 {
		t.Fatalf("saved = %v", got)
	}
}
