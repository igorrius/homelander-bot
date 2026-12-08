package httpapi_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

func TestAdminCommunity(t *testing.T) {
	e, adm := adminEnv(t)
	_, resident := pollUser(t, e, "+380501110001", 2, e.owner)
	r := e.do("GET", "/api/v1/admin/community", nil, adm, "")
	if r.Code != 200 {
		t.Fatalf("community = %d %s", r.Code, r.Body)
	}
	v := r.json()
	cov, _ := v["coverage"].(map[string]any)
	if cov == nil || cov["premises"].(float64) < 1 || cov["covered"].(float64) < 1 {
		t.Errorf("coverage = %v", v)
	}
	if own, _ := v["ownership"].(map[string]any); own == nil || own["premises"].(float64) < 1 {
		t.Errorf("ownership = %v", v)
	}
	if r := e.do("GET", "/api/v1/admin/community", nil, resident, ""); r.Code != 403 {
		t.Errorf("resident = %d", r.Code)
	}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PropertyCode, false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if v := e.do("GET", "/api/v1/admin/community", nil, adm, "").json(); v["ownership"] != nil || v["coverage"] == nil {
		t.Errorf("with Property off = %v", v)
	}
}

func TestSummaryPausedModules(t *testing.T) {
	e, tok := adminEnv(t)
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["pausedModules"] != float64(0) {
		t.Fatalf("without the runtime = %v", v["pausedModules"])
	}
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	rt := &domain.ModuleRuntime{R: e.r, Now: func() time.Time { return e.now }, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime = rt
	e.rebuild()
	for _, code := range []string{"power", "water"} {
		m := domain.ModuleManifest{Code: code, Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": code},
			Events: []string{"install"}, Data: domain.ModuleData{Own: []string{code + ".*"}}}
		if _, err := rt.Install(ctx, m, `export function on_event() {}`, domain.Actor{}); err != nil {
			t.Fatal(err)
		}
	}
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["pausedModules"] != float64(0) {
		t.Fatalf("all running = %v", v["pausedModules"])
	}
	m, err := rt.Get(ctx, "power")
	if err != nil {
		t.Fatal(err)
	}
	now := e.now
	m.PausedAt, m.PauseReason, m.Failures = &now, "failed", 10
	if err := e.r.InstalledModules.Save(ctx, m); err != nil {
		t.Fatal(err)
	}
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["pausedModules"] != float64(1) {
		t.Errorf("one paused = %v", v["pausedModules"])
	}
}
