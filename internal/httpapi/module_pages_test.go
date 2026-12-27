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
	if err := e.r.Roles.Assign(ctx, alice.ID, readers.ID, nil, nil); err != nil {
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

// A module puts a number on its page's menu item (pages.badge); staff see the module's version, residents never do.
func TestModulePageBadgeAndVersion(t *testing.T) {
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
	m := domain.ModuleManifest{Code: "board", Version: "1.4.2", API: domain.ModuleAPI, Name: label("Board"),
		Permissions: []domain.ModuleRolePermission{{Key: "read", Name: label("Read")}},
		Pages: []domain.ModulePage{{Name: "journal", Title: label("Journal"), Permission: "read", Surfaces: []string{"admin", "cabinet"}}},
		Forms: []domain.ModuleForm{{Name: "count", Title: label("Count"), Permission: "read", Fields: []domain.ModuleSettingField{
			{Key: "n", Type: domain.SettingText, Label: label("N"), Required: true}}}}}
	src := `export function on_event(e) {
  if (e.type === "view:journal") return [{type: "heading", text: "Journal"}];
  if (e.type === "form:count") {
    if (e.data.values.n === "bad") { try { homelander.pages.badge("nope", 1); } catch (err) { return err.code; } }
    if (e.data.values.n === "frac") { try { homelander.pages.badge("journal", 1.5); } catch (err) { return err.code; } }
    const r = homelander.pages.badge("journal", e.data.values.n === "clear" ? null : Number(e.data.values.n));
    return "badge " + r.badge;
  }
}`
	if _, err := rt.Install(ctx, m, src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	staff := e.mkUser("+380500000092")
	readers := e.withRole("readers", domain.ModulePermission("board", "read"))
	if err := e.r.Roles.Assign(ctx, staff.ID, readers.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	tok := e.login(staff)
	send := func(n, want string) {
		t.Helper()
		r := e.do("POST", "/api/v1/me/forms/board/count", map[string]any{"values": map[string]any{"n": n}, "surface": "admin"}, tok, "")
		if r.Code != 200 || !strings.Contains(r.Body.String(), `"text":"`+want+`"`) {
			t.Fatalf("form %s = %d %s", n, r.Code, r.Body)
		}
	}
	pages := func() string {
		t.Helper()
		r := e.do("GET", "/api/v1/me/pages", nil, tok, "")
		if r.Code != 200 {
			t.Fatalf("pages = %d %s", r.Code, r.Body)
		}
		return r.Body.String()
	}
	if b := pages(); strings.Contains(b, `"badge"`) || !strings.Contains(b, `"moduleVersion":"1.4.2"`) {
		t.Errorf("before = %s", b)
	}
	send("bad", "not_found")
	send("frac", "invalid")
	send("7", "badge 7")
	if b := pages(); !strings.Contains(b, `"badge":7`) {
		t.Errorf("after 7 = %s", b)
	}
	send("clear", "badge 0")
	if b := pages(); strings.Contains(b, `"badge"`) {
		t.Errorf("after clear = %s", b)
	}

	// A resident who may open the page in the cabinet gets no version.
	if err := e.r.Roles.Unassign(ctx, staff.ID, readers.ID); err != nil {
		t.Fatal(err)
	}
	res, err := e.r.Roles.GetByKey(ctx, domain.RoleKeyResident)
	if err != nil {
		t.Fatal(err)
	}
	res.Permissions = append(res.Permissions, domain.ModulePermission("board", "read"))
	if err := e.r.Roles.Update(ctx, &res); err != nil {
		t.Fatal(err)
	}
	alice := e.mkResident("+380500000093", e.apt(e.house, 3))
	r := e.do("GET", "/api/v1/me/pages", nil, e.login(alice), "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"name":"journal"`) || strings.Contains(r.Body.String(), "moduleVersion") {
		t.Errorf("resident's pages = %d %s", r.Code, r.Body)
	}
}
