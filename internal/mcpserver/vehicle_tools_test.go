package mcpserver_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPVehicles(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, e.deps.Vehicles.Def())
	})
	if err := e.deps.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.tokenWith(e.admin, "read settings", nil))
	if res := call(t, s, "vehicles_stats", map[string]any{}); !res.IsError || !strings.Contains(text(res), "module") {
		t.Fatalf("off = %q", text(res))
	}
	if _, err := e.deps.Modules.SetEnabled(ctx, domain.VehiclesCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	u := domain.User{Phone: "+380500000009", FirstName: "Olena", Status: domain.StatusActive, Source: domain.SourceAdmin, IsResident: true}
	if err := e.r.Users.Create(ctx, &u); err != nil {
		t.Fatal(err)
	}
	now := e.deps.Now()
	for _, p := range []string{"AA1234BB", "BC0001AA"} {
		v := domain.Vehicle{UserID: u.ID, Plate: p, PlateNorm: p, CreatedAt: now, UpdatedAt: now}
		if err := e.r.Vehicles.Create(ctx, &v); err != nil {
			t.Fatal(err)
		}
	}
	st := ok(t, s, "vehicles_stats", map[string]any{"days": 7})
	if st["cars"].(float64) != 2 || st["owners"].(float64) != 1 || st["calls"].(float64) != 0 {
		t.Fatalf("stats = %v", st)
	}
	// No plates or names in the stats.
	if b := text(call(t, s, "vehicles_stats", map[string]any{})); strings.Contains(b, "AA1234BB") || strings.Contains(b, "Olena") {
		t.Fatalf("stats leak: %s", b)
	}
	if res := call(t, s, "vehicles_stats", map[string]any{"days": 400}); !res.IsError {
		t.Fatal("400 days accepted")
	}
	got := ok(t, s, "module_settings_get", map[string]any{"code": "vehicles"})
	if got["settings"].(map[string]any)["callsPerHour"].(float64) != 5 {
		t.Fatalf("settings = %v", got)
	}
	got = ok(t, s, "module_settings_save", map[string]any{"code": "vehicles", "settings": map[string]any{"callsPerHour": 2, "escalateTo": "none"}})
	if set := got["settings"].(map[string]any); set["callsPerHour"].(float64) != 2 || set["escalateTo"] != "none" {
		t.Fatalf("saved = %v", got)
	}
}
