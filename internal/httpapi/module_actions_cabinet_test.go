package httpapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

func TestCabinetModuleActions(t *testing.T) {
	e, _ := adminEnv(t)
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	rt := &domain.ModuleRuntime{R: e.r, Now: func() time.Time { return e.now }, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime = rt
	e.rebuild()
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m := domain.ModuleManifest{Code: "gates", Version: "1.0.0", API: domain.ModuleAPI, Name: label("Gates"),
		Data:     domain.ModuleData{Own: []string{"gates.*"}},
		Settings: domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{{Key: "users", Type: domain.SettingAccess, Label: label("Who")}}},
		Actions: []domain.ModuleAction{{Name: "open", Label: label("Open"), Access: "users", Confirm: true, CooldownS: 30},
			{Name: "status", Label: label("Status"), Access: "users"}}}
	if _, err := rt.Install(ctx, m, `export function on_event(e) { return {text: "Done " + e.data.surface}; }`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	users, err := e.api.Labels.Create(ctx, "Barrier", "", domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SaveSettings(ctx, "gates", json.RawMessage(fmt.Sprintf(`{"users":[%d]}`, users.ID)), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	alice := e.mkUser("+380500000081")
	tok := e.login(alice)

	// Without access: no widgets, and a call is refused at the endpoint, whatever the page shows.
	if r := e.do("GET", "/api/v1/me/actions", nil, tok, ""); r.Code != 200 || strings.TrimSpace(r.Body.String()) != "[]" {
		t.Fatalf("no access = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/actions/gates/open", nil, tok, ""); r.Code != 403 || !strings.Contains(r.Body.String(), "action_forbidden") {
		t.Fatalf("forbidden = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/actions", nil, "", ""); r.Code != 401 {
		t.Errorf("signed out = %d", r.Code)
	}

	if err := e.api.Labels.SetLabels(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: alice.ID}, []int64{users.ID}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r := e.do("GET", "/api/v1/me/actions", nil, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"module":"gates"`) || !strings.Contains(r.Body.String(), `"name":"open"`) ||
		!strings.Contains(r.Body.String(), `"confirm":true`) {
		t.Fatalf("actions = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", "/api/v1/me/actions/gates/open", nil, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"ok":true`) || !strings.Contains(r.Body.String(), `"text":"Done cabinet"`) {
		t.Fatalf("run = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/actions/gates/open", nil, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"error":"cooldown","wait":30`) {
		t.Errorf("cooldown = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/actions/gates/fly", nil, tok, ""); r.Code != 404 || !strings.Contains(r.Body.String(), "action_unavailable") {
		t.Errorf("no such action = %d %s", r.Code, r.Body)
	}
	if _, err := rt.SetActionsOff(ctx, "gates", []string{"status"}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if r := e.do("POST", "/api/v1/me/actions/gates/status", nil, tok, ""); r.Code != 404 {
		t.Errorf("switched off = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/actions", nil, tok, ""); strings.Contains(r.Body.String(), `"name":"status"`) {
		t.Errorf("a switched off action listed: %s", r.Body)
	}
}
