package httpapi_test

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

func TestModulePagesAPI(t *testing.T) {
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
	m := domain.ModuleManifest{Code: "board", Version: "1.0.0", API: domain.ModuleAPI, Name: label("Board"),
		Data:        domain.ModuleData{Own: []string{"board.*"}},
		Permissions: []domain.ModuleRolePermission{{Key: "read", Name: label("Read")}},
		Pages: []domain.ModulePage{{Name: "journal", Title: label("Journal"), Permission: "read",
			Surfaces: []string{"admin", "cabinet", "premise"}}},
		Forms: []domain.ModuleForm{{Name: "note", Title: label("Note"), Permission: "read", Fields: []domain.ModuleSettingField{
			{Key: "text", Type: domain.SettingText, Label: label("Text"), Required: true}}}}}
	src := `export function on_event(e) {
  if (e.type === "view:journal") return [{type: "heading", text: "On " + e.data.surface + (e.data.record ? " " + e.data.record.id : "")}];
  if (e.type === "call:journal") return {text: "called " + e.data.arg + (e.data.record ? " on " + e.data.record.id : "")};
  if (e.type === "form:note") return "noted " + e.data.values.text;
}`
	if _, err := rt.Install(ctx, m, src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	readers := e.withRole("readers", domain.ModulePermission("board", "read"))
	alice := e.mkUser("+380500000091")
	tok := e.login(alice)

	if r := e.do("GET", "/api/v1/me/pages", nil, tok, ""); r.Code != 200 || strings.TrimSpace(r.Body.String()) != "[]" {
		t.Fatalf("no access = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pages/board/journal?surface=cabinet", nil, tok, ""); r.Code != 403 || !strings.Contains(r.Body.String(), "page_forbidden") {
		t.Fatalf("forbidden = %d %s", r.Code, r.Body)
	}
	if err := e.r.Roles.Assign(ctx, alice.ID, readers.ID, nil); err != nil {
		t.Fatal(err)
	}
	if r := e.do("GET", "/api/v1/me/pages", nil, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"name":"journal"`) {
		t.Fatalf("pages = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pages/board/journal?surface=cabinet", nil, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"text":"On cabinet"`) {
		t.Fatalf("open = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pages/board/nope?surface=cabinet", nil, tok, ""); r.Code != 404 {
		t.Errorf("no such page = %d %s", r.Code, r.Body)
	}
	r := e.do("POST", "/api/v1/me/pages/board/journal/call", map[string]any{"call": "close", "arg": "7", "surface": "admin"}, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"text":"called 7"`) {
		t.Errorf("call = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/forms/board/note/open", map[string]any{"values": map[string]any{"text": "hi"}}, tok, ""); r.Code != 200 ||
		!strings.Contains(r.Body.String(), `"values":{"text":"hi"}`) {
		t.Errorf("open form = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/forms/board/note", map[string]any{"values": map[string]any{}, "surface": "cabinet"}, tok, ""); r.Code != 200 ||
		!strings.Contains(r.Body.String(), `"text":"required"`) {
		t.Errorf("empty form = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/me/forms/board/note", map[string]any{"values": map[string]any{"text": "hi"}, "surface": "cabinet"}, tok, ""); r.Code != 200 ||
		!strings.Contains(r.Body.String(), `"text":"noted hi"`) {
		t.Errorf("form = %d %s", r.Code, r.Body)
	}
	// A section on a premise's card: the record goes with the view and the call; a resident never draws one.
	flat := e.apt(e.house, 1)
	if r := e.do("GET", "/api/v1/me/pages/board/journal?surface=premise&record="+itoa(flat), nil, tok, ""); r.Code != 200 ||
		!strings.Contains(r.Body.String(), `"text":"On premise `+itoa(flat)+`"`) {
		t.Errorf("premise section = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pages/board/journal?surface=premise", nil, tok, ""); r.Code != 404 {
		t.Errorf("premise section without a record = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", "/api/v1/me/pages/board/journal/call", map[string]any{"call": "x", "arg": "1", "surface": "premise", "record": flat}, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"text":"called 1 on `+itoa(flat)+`"`) {
		t.Errorf("premise call = %d %s", r.Code, r.Body)
	}
	if err := e.r.Roles.Unassign(ctx, alice.ID, readers.ID); err != nil {
		t.Fatal(err)
	}
	if r := e.do("GET", "/api/v1/me/pages/board/journal?surface=premise&record="+itoa(flat), nil, tok, ""); r.Code != 403 {
		t.Errorf("premise section without a role = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/miniapp/forms/1", map[string]any{"initData": "x", "op": "open"}, "", ""); r.Code != 404 && r.Code != 401 {
		t.Errorf("mini app with bad launch data = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/miniapp/pages/1", map[string]any{"initData": "x", "op": "open"}, "", ""); r.Code != 404 && r.Code != 401 {
		t.Errorf("page mini app with bad launch data = %d %s", r.Code, r.Body)
	}
}
