package httpapi_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

func TestGuestPassesAPI(t *testing.T) {
	e, admin := adminEnv(t)
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	rt := &domain.ModuleRuntime{R: e.r, Now: func() time.Time { return e.now }, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime = rt
	if _, err := e.api.Modules.SetEnabled(ctx, domain.GuestPassesCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.rebuild()
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m := domain.ModuleManifest{Code: "gates", Version: "1.0.0", API: domain.ModuleAPI, Name: label("Gates"),
		Permissions: []domain.ModuleRolePermission{{Key: "use", Name: label("Use the gates")}},
		Actions:     []domain.ModuleAction{{Name: "open", Label: label("Open"), Permission: "use"}}}
	if _, err := rt.Install(ctx, m, `export function on_event(e) { return {text: "Done"}; }`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	users := e.withRole("gate_users", domain.ModulePermission("gates", "use"))
	alice := e.mkUser("+380500000081")
	if err := e.r.Roles.Assign(ctx, alice.ID, users.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	tok := e.login(alice)
	do := func(method, path string, body any, token string, want int, out any) {
		t.Helper()
		r := e.do(method, path, body, token, "")
		if r.Code != want {
			t.Fatalf("%s %s = %d %s, want %d", method, path, r.Code, r.Body, want)
		}
		if out != nil {
			if err := json.Unmarshal(r.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	typ := map[string]any{"name": "Visitor", "description": "", "enabled": true, "permissions": []string{"module:gates.use"},
		"issuers": map[string]any{"residents": false, "statusIds": []int64{}, "roleIds": []int64{users.ID}}, "maxActive": 1, "maxHours": 24}
	do("POST", "/api/v1/admin/guest-pass-types", typ, tok, 403, nil)
	var saved struct{ ID int64 }
	do("POST", "/api/v1/admin/guest-pass-types", typ, admin, 201, &saved)

	type pass struct {
		ID                  int64
		Status, Phone, Type string
		EndsAt, LongestEnd  time.Time
		EndReason           string
		Issuer              struct{ ID int64 }
	}
	var made struct {
		Pass pass
		Link string
	}
	do("POST", "/api/v1/me/guest-passes", map[string]any{"typeId": saved.ID, "hours": 2, "phone": "+380500000099", "note": "Courier"}, tok, 201, &made)
	if !strings.HasPrefix(made.Link, "https://t.me/test_bot?start=pass_") || made.Pass.Phone != "+380500000099" || made.Pass.Issuer.ID != alice.ID ||
		!made.Pass.LongestEnd.Equal(e.now.Add(24*time.Hour)) {
		t.Fatalf("made = %+v", made)
	}
	var mine struct {
		Types []struct {
			ID   int64
			Left *int
		}
		Passes []pass
	}
	do("GET", "/api/v1/me/guest-passes", nil, tok, 200, &mine)
	if len(mine.Types) != 1 || mine.Types[0].Left == nil || *mine.Types[0].Left != 0 || len(mine.Passes) != 1 {
		t.Errorf("mine = %+v", mine)
	}
	if r := e.do("GET", "/api/v1/me/guest-passes", nil, tok, ""); strings.Contains(r.Body.String(), "pass_") {
		t.Error("the list carries the link")
	}
	path := "/api/v1/me/guest-passes/" + itoa(made.Pass.ID)
	do("PATCH", path, map[string]any{"endsAt": e.now.Add(5 * time.Hour)}, tok, 200, nil)
	do("PATCH", path, map[string]any{"endsAt": e.now.Add(25 * time.Hour)}, tok, 422, nil)
	stranger := e.login(e.mkUser("+380500000082"))
	do("DELETE", path, nil, stranger, 404, nil)

	var all struct {
		Items []pass
		Total int
	}
	do("GET", "/api/v1/admin/guest-passes", nil, tok, 403, nil)
	do("GET", "/api/v1/admin/guest-passes", nil, admin, 200, &all)
	if all.Total != 1 || !all.Items[0].EndsAt.Equal(e.now.Add(5*time.Hour)) {
		t.Errorf("all = %+v", all)
	}
	do("DELETE", "/api/v1/admin/guest-passes/"+itoa(made.Pass.ID), nil, admin, 204, nil)
	do("GET", "/api/v1/admin/guest-passes?ended=true", nil, admin, 200, &all)
	if all.Total != 1 || all.Items[0].EndReason != "revoked" {
		t.Errorf("ended = %+v", all)
	}
	do("DELETE", "/api/v1/admin/guest-pass-types/"+itoa(saved.ID), nil, admin, 204, nil)
	do("GET", "/api/v1/me/guest-passes", nil, tok, 200, &mine)
	if len(mine.Types) != 0 || len(mine.Passes) != 1 || mine.Passes[0].Type != "Visitor" {
		t.Errorf("after the type went: %+v", mine)
	}
}
