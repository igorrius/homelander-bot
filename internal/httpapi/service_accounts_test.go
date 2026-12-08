package httpapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

// hook calls a module webhook as an outside system does: a token, no
// session and no CSRF header.
func (e *apiEnv) hook(path, token, body string) resp {
	e.t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "10.1.1.1:1234"
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return resp{w, e.t}
}

// openapi reads the webhooks' description with a token.
func (e *apiEnv) openapi(token, lang string) resp {
	e.t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/hooks/openapi.json?lang="+lang, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "10.1.1.1:1234"
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return resp{w, e.t}
}

func TestServiceAccountsCallModuleWebhooks(t *testing.T) {
	e, tok := adminEnv(t)
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return e.now }
	rt := &domain.ModuleRuntime{R: e.r, Now: clock, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime, e.api.ServiceAccounts = rt, &domain.ServiceAccountService{R: e.r, Now: clock}
	e.rebuild()
	m := domain.ModuleManifest{Code: "power", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Power"},
		Events: []string{"webhook:meter"},
		Webhooks: []domain.ModuleWebhook{{Name: "meter", Schema: domain.ModuleSchema{"voltage": "number[]", "on": "bool", "at": "time?"},
			Description: map[string]string{"en": "Each phase's voltage", "uk": "Напруга фаз"}, Example: json.RawMessage(`{"voltage":[230],"on":true}`)},
			{Name: "spare"}},
		Data: domain.ModuleData{Own: []string{"power.*"}}}
	src := `export function on_event(e) { homelander.data.set("power.last", e.data, {type: "json"}); }`
	if _, err := rt.Install(ctx, m, src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/admin/service-accounts"

	// Only the webhooks the module listens to can be granted.
	got := e.do("GET", base, nil, tok, "").json()
	if hs := got["hooks"].([]any); len(hs) != 1 || hs[0].(map[string]any)["scope"] != "hook:power.meter" {
		t.Fatalf("hooks = %v", hs)
	}
	if r := e.do("POST", base, map[string]any{"name": "Meter", "scopes": []string{"hook:power.spare"}}, tok, ""); r.Code != 422 {
		t.Fatalf("unknown scope = %d %s", r.Code, r.Body)
	}
	r := e.do("POST", base, map[string]any{"name": "Meter", "note": "switch room", "scopes": []string{"hook:power.meter"}}, tok, "")
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	created := r.json()
	token, _ := created["token"].(string)
	acc := created["account"].(map[string]any)
	if !strings.HasPrefix(token, domain.ServiceTokenPrefix) || !strings.HasPrefix(token, acc["tokenPrefix"].(string)) {
		t.Fatalf("token %q, account %v", token, acc)
	}
	id := int64(acc["id"].(float64))
	if r := e.do("POST", base, map[string]any{"name": "meter", "scopes": []string{"hook:power.meter"}}, tok, ""); r.Code != 422 ||
		!strings.Contains(r.Body.String(), "taken") {
		t.Errorf("same name = %d %s", r.Code, r.Body)
	}
	list := e.do("GET", base, nil, tok, "")
	if strings.Contains(list.Body.String(), token) {
		t.Fatal("the token is shown again")
	}

	// The token reads what to send: only the webhooks it may call.
	if r := e.openapi("", ""); r.Code != http.StatusUnauthorized {
		t.Errorf("openapi without a token = %d", r.Code)
	}
	doc := e.openapi(token, "uk")
	if doc.Code != 200 {
		t.Fatalf("openapi = %d %s", doc.Code, doc.Body)
	}
	spec := doc.json()
	paths := spec["paths"].(map[string]any)
	if len(paths) != 1 || spec["openapi"] != "3.1.0" {
		t.Fatalf("paths = %v", paths)
	}
	op := paths["/api/v1/hooks/power/meter"].(map[string]any)["post"].(map[string]any)
	if op["description"] != "Напруга фаз" {
		t.Errorf("description = %v", op["description"])
	}
	media := op["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
	sch := media["schema"].(map[string]any)
	props := sch["properties"].(map[string]any)
	if sch["additionalProperties"] != false || fmt.Sprint(sch["required"]) != "[on voltage]" ||
		fmt.Sprint(props["at"]) != "map[format:date-time type:[string null]]" || fmt.Sprint(props["voltage"]) != "map[items:map[type:number] type:array]" {
		t.Errorf("schema = %v", sch)
	}
	if fmt.Sprint(media["example"]) != "map[on:true voltage:[230]]" {
		t.Errorf("example = %v", media["example"])
	}
	if srv := spec["servers"].([]any); srv[0].(map[string]any)["url"] != "https://example.com" {
		t.Errorf("servers = %v", srv)
	}

	path := "/api/v1/hooks/power/meter"
	if r := e.hook(path, "", `{}`); r.Code != http.StatusUnauthorized || r.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("no token = %d", r.Code)
	}
	if r := e.hook(path, domain.ServiceTokenPrefix+"nope", `{}`); r.Code != http.StatusUnauthorized {
		t.Errorf("wrong token = %d", r.Code)
	}
	if r := e.hook("/api/v1/hooks/power/spare", token, `{}`); r.Code != http.StatusForbidden {
		t.Errorf("a hook not granted = %d", r.Code)
	}
	if r := e.hook(path, token, `{"voltage": [228], "on": "yes"}`); r.Code != 422 || !strings.Contains(r.Body.String(), "must be bool") {
		t.Errorf("bad body = %d %s", r.Code, r.Body)
	}
	if r := e.hook(path, token, `not json`); r.Code != 400 {
		t.Errorf("not json = %d", r.Code)
	}
	if r := e.hook(path, token, `{"voltage": [228, 231, 0], "on": false}`); r.Code != http.StatusAccepted {
		t.Fatalf("call = %d %s", r.Code, r.Body)
	}
	if _, err := rt.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := e.api.Data.Get(ctx, "power.last")
	if err != nil || !strings.Contains(string(v.Item.Value), `"voltage":[228,231,0]`) || !strings.Contains(string(v.Item.Value), `"name":"Meter"`) {
		t.Fatalf("event = %+v, %v", v.Item, err)
	}

	// A module switched off takes nothing.
	if _, err := rt.SetEnabled(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if r := e.hook(path, token, `{"voltage": [], "on": true}`); r.Code != 404 || r.errCode() != "module_disabled" {
		t.Errorf("module off = %d %s", r.Code, r.Body)
	}
	if _, err := rt.SetEnabled(ctx, "power", true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}

	// A new token replaces the old one at once; name and scopes stay.
	rot := e.do("POST", base+"/"+itoa(id)+"/token", nil, tok, "")
	if rot.Code != 200 {
		t.Fatalf("rotate = %d %s", rot.Code, rot.Body)
	}
	newToken, _ := rot.json()["token"].(string)
	if newToken == "" || newToken == token || rot.json()["account"].(map[string]any)["scopes"].([]any)[0] != "hook:power.meter" {
		t.Fatalf("rotate = %s", rot.Body)
	}
	if r := e.hook(path, token, `{"voltage": [], "on": true}`); r.Code != http.StatusUnauthorized {
		t.Errorf("old token after rotate = %d", r.Code)
	}
	if r := e.hook(path, newToken, `{"voltage": [], "on": true}`); r.Code != http.StatusAccepted {
		t.Errorf("new token = %d %s", r.Code, r.Body)
	}
	token = newToken

	// Scopes are changed; an expired or revoked token stops working.
	upd := e.do("PUT", base+"/"+itoa(id), map[string]any{"name": "Meter 2", "scopes": []string{"hook:power.meter"},
		"expiresAt": e.now.Add(time.Hour)}, tok, "")
	if upd.Code != 200 || upd.json()["account"].(map[string]any)["lastUsedAt"] == nil {
		t.Fatalf("update = %d %s", upd.Code, upd.Body)
	}
	e.now = e.now.Add(2 * time.Hour)
	if r := e.hook(path, token, `{"voltage": [], "on": true}`); r.Code != http.StatusUnauthorized {
		t.Errorf("expired = %d", r.Code)
	}
	if r := e.do("DELETE", base+"/"+itoa(id), nil, tok, ""); r.Code != 204 {
		t.Fatalf("revoke = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", base+"/"+itoa(id)+"/token", nil, tok, ""); r.Code != 404 {
		t.Errorf("rotate revoked = %d", r.Code)
	}
	if r := e.do("PUT", base+"/"+itoa(id), map[string]any{"name": "x", "scopes": []string{"hook:power.meter"}}, tok, ""); r.Code != 404 {
		t.Errorf("update revoked = %d", r.Code)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ServiceTarget(id)})
	if len(entries) != 4 {
		t.Errorf("audit = %+v", entries)
	}
	// Admins only.
	if r := e.do("GET", base, nil, "", ""); r.Code != 401 && r.Code != 403 {
		t.Errorf("anonymous = %d", r.Code)
	}
}
