package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestModuleVersionsAndRollback: every installed version is kept; an upgrade
// keeps the settings the new version still knows, whether the module is on
// and its shadow mode; a rollback installs an old version again.
func TestModuleVersionsAndRollback(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	m := manifest("power", []string{"install"}, []string{"power.*"}, nil)
	m.Settings.Fields = []domain.ModuleSettingField{
		{Key: "token", Type: domain.SettingSecret, Label: map[string]string{"en": "Token"}},
		{Key: "min", Type: domain.SettingNumber, Label: map[string]string{"en": "Min"}},
		{Key: "old", Type: domain.SettingText, Label: map[string]string{"en": "Old"}},
		{Key: "to", Type: domain.SettingDestination, Label: map[string]string{"en": "To"}},
	}
	v1 := install(t, rt, m, `export function on_event() {}`)
	if !v1.Shadow || !v1.Enabled {
		t.Fatalf("a new module = %+v", v1)
	}
	var ve *domain.ValidationError
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"to":"chat:abc"}`), domain.Actor{}); !errors.As(err, &ve) {
		t.Errorf("a bad destination saved: %v", err)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"token":"sup3r-secret","min":7,"old":"x","to":"chat:42:7"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	// A form leaves the secret empty: the saved one stays.
	if s, err := rt.SaveSettings(ctx, "power", raw(`{"token":"","min":8,"old":"x","to":"chat:42"}`), domain.Actor{}); err != nil ||
		string(s) != `{"min":8,"old":"x","to":"chat:42","token":"sup3r-secret"}` {
		t.Fatalf("settings = %s, %v", s, err)
	}
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}

	m2 := m
	m2.Version = "1.1.0"
	m2.Settings.Fields = []domain.ModuleSettingField{m.Settings.Fields[0],
		{Key: "min", Type: domain.SettingNumber, Label: map[string]string{"en": "Min"}, Max: ptrF(5)}}
	e.clock.Advance(time.Second)
	v2 := install(t, rt, m2, `export function on_event() { /* v2 */ }`)
	if v2.Shadow || string(v2.Settings) != `{"token":"sup3r-secret"}` {
		t.Errorf("upgrade = shadow %v, settings %s", v2.Shadow, v2.Settings)
	}
	vs, err := rt.Versions(ctx, "power")
	if err != nil || len(vs) != 2 || vs[0].Version != "1.1.0" || vs[1].Version != "1.0.0" || vs[0].Hash == "" {
		t.Fatalf("versions = %+v, %v", vs, err)
	}

	if _, err := rt.Rollback(ctx, "power", "1.1.0", domain.Actor{}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("rollback to the current version: %v", err)
	}
	if _, err := rt.Rollback(ctx, "power", "0.9.0", domain.Actor{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("rollback to an unknown version: %v", err)
	}
	back, err := rt.Rollback(ctx, "power", "1.0.0", domain.Actor{})
	if err != nil || back.Version != "1.0.0" || back.Source != `export function on_event() {}` || back.Shadow {
		t.Fatalf("rollback = %+v, %v", back, err)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleRollback, domain.ActModuleShadow}})
	if len(entries) != 2 {
		t.Errorf("audit = %+v", entries)
	}
}

// TestModuleOffHidesItsData: the data of a module that is off is not served
// outside the panel.
func TestModuleOffHidesItsData(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	e.data.Modules.InstalledOff = rt.DisabledOwners
	install(t, rt, manifest("power", []string{"install"}, []string{"power.*"}, nil), `
export function on_event() { homelander.data.set("power.state", "on", {type: "text"}); }`)
	drain(t, rt)
	pub := domain.VisPublic
	if _, err := e.data.Patch(ctx, "power.state", domain.DataInput{Visibility: &pub}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	public := func() int {
		views, err := e.data.Public(ctx, "10.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, v := range views {
			if v.Item.Key == "power.state" {
				n++
			}
		}
		return n
	}
	if public() != 1 {
		t.Fatal("the module's public item is not served")
	}
	if _, err := rt.SetEnabled(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if public() != 0 {
		t.Error("the item of a module that is off is served")
	}
	if _, err := e.data.PublicOne(ctx, "power.state", "10.0.0.2"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("public one = %v", err)
	}
}

func ptrF(f float64) *float64 { return &f }
