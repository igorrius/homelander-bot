package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

// ext reads the external API with a token and no session.
func (e *apiEnv) ext(path, token, etag string) resp {
	e.t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	req.RemoteAddr = "10.2.2.2:1234"
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return resp{w, e.t}
}

func (e *apiEnv) value(key string, vis domain.Visibility, v string) {
	e.t.Helper()
	text := domain.DataText
	if _, err := e.api.Data.Create(ctx, domain.DataInput{Key: key, Kind: domain.DataValue, Visibility: &vis, ValueType: &text,
		Value: json.RawMessage(`"` + v + `"`)}, domain.Actor{}); err != nil {
		e.t.Fatal(err)
	}
}

func TestExternalReadAPI(t *testing.T) {
	e, admTok := adminEnv(t)
	clock := func() time.Time { return e.now }
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	rt := &domain.ModuleRuntime{R: e.r, Now: clock, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime = rt
	e.api.ServiceAccounts = &domain.ServiceAccountService{R: e.r, Now: clock, Data: e.api.Data}
	e.rebuild()
	e.value("house.address", domain.VisPublic, "Kyiv")
	e.value("house.wifi", domain.VisResidents, "secret-wifi")
	e.value("board", domain.VisAdmins, "minutes")

	// A resident makes a personal token; it reads what they see on the site.
	resident := e.mkResident("+380500000011", e.apt(e.house, 1))
	rTok := e.login(resident)
	r := e.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Home Assistant"}, rTok, "")
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	token := r.json()["token"].(string)
	if !strings.HasPrefix(token, domain.PersonalTokenPrefix) {
		t.Fatalf("token = %q", token)
	}
	got := e.ext("/api/v1/ext/data/house.wifi", token, "")
	if got.Code != 200 || !strings.Contains(got.Body.String(), "secret-wifi") || got.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("residents item = %d %s %v", got.Code, got.Body, got.Header())
	}
	if again := e.ext("/api/v1/ext/data/house.wifi", token, got.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Errorf("same ETag = %d", again.Code)
	}
	if r := e.ext("/api/v1/ext/data/board", token, ""); r.Code != 404 {
		t.Errorf("admins item = %d", r.Code)
	}
	all := e.ext("/api/v1/ext/data", token, "").json()
	if _, ok := all["board"]; ok || all["house.address"] == nil || all["house.wifi"] == nil {
		t.Errorf("all = %v", all)
	}
	if r := e.ext("/api/v1/ext/data", "", ""); r.Code != 401 {
		t.Errorf("no token = %d", r.Code)
	}
	if list := e.do("GET", "/api/v1/me/tokens", nil, rTok, "").json(); len(list["items"].([]any)) != 1 || list["canCreate"] != true ||
		strings.Contains(list["items"].([]any)[0].(map[string]any)["tokenPrefix"].(string), token) {
		t.Errorf("my tokens = %v", list)
	}

	// Someone who is not a resident gets none.
	guest := e.mkUser("+380500000012")
	if r := e.do("POST", "/api/v1/me/tokens", map[string]any{"name": "x"}, e.login(guest), ""); r.Code != 403 {
		t.Errorf("guest = %d %s", r.Code, r.Body)
	}

	// A service account reads only the items it was given, whatever their visibility.
	r = e.do("POST", "/api/v1/admin/service-accounts", map[string]any{"name": "Display", "scopes": []string{"read:board"}}, admTok, "")
	if r.Code != 201 {
		t.Fatalf("service account = %d %s", r.Code, r.Body)
	}
	svc := r.json()["token"].(string)
	if r := e.ext("/api/v1/ext/data/board", svc, ""); r.Code != 200 || !strings.Contains(r.Body.String(), "minutes") {
		t.Errorf("granted = %d %s", r.Code, r.Body)
	}
	if r := e.ext("/api/v1/ext/data/house.address", svc, ""); r.Code != 404 {
		t.Errorf("not granted = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/admin/service-accounts", nil, admTok, "").json(); len(r["accounts"].([]any)) != 1 || len(r["keys"].([]any)) < 3 {
		t.Errorf("admin list = %v", r)
	}

	// A resident who is turned off loses the token; a revoked token stops.
	if err := e.api.Users.Disable(ctx, resident.ID, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if r := e.ext("/api/v1/ext/data/house.wifi", token, ""); r.Code != 401 {
		t.Errorf("disabled resident = %d", r.Code)
	}
	second := e.mkResident("+380500000013", e.apt(e.house, 2))
	sTok := e.login(second)
	r = e.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Phone"}, sTok, "")
	if r.Code != 201 {
		t.Fatalf("second create = %d %s", r.Code, r.Body)
	}
	tok2, id2 := r.json()["token"].(string), int64(r.json()["item"].(map[string]any)["id"].(float64))
	if r := e.do("DELETE", "/api/v1/me/tokens/"+itoa(id2), nil, rTok, ""); r.Code != 404 && r.Code != 401 {
		t.Errorf("someone else's token = %d", r.Code)
	}
	if r := e.do("DELETE", "/api/v1/me/tokens/"+itoa(id2), nil, sTok, ""); r.Code != 204 {
		t.Fatalf("revoke = %d %s", r.Code, r.Body)
	}
	if r := e.ext("/api/v1/ext/data", tok2, ""); r.Code != 401 {
		t.Errorf("revoked = %d", r.Code)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.UserTarget(second.ID),
		Actions: []string{domain.ActUserTokenCreated, domain.ActUserTokenRevoked}})
	if len(entries) != 2 {
		t.Errorf("audit = %+v", entries)
	}
}

func TestExternalEventsStream(t *testing.T) {
	e, _ := adminEnv(t)
	defer httpapi.SetExtPing(50 * time.Millisecond)()
	clock := func() time.Time { return e.now }
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	b := bus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer b.Close(context.Background())
	hub := &domain.EventHub{}
	bus.Subscribe(b, "ext-events", hub.Publish)
	rt := &domain.ModuleRuntime{R: e.r, Now: clock, Engine: eng, Data: e.api.Data, Modules: e.api.Modules, Bus: b,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime, e.api.Events = rt, hub
	e.api.ServiceAccounts = &domain.ServiceAccountService{R: e.r, Now: clock, Data: e.api.Data}
	e.rebuild()
	m := domain.ModuleManifest{Code: "power", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Power"},
		Events: []string{"install", "settings.changed"},
		Publishes: []domain.ModuleTopic{{Topic: "power.state", Schema: domain.ModuleSchema{"on": "bool"}, Visibility: domain.TopicResidents},
			{Topic: "power.debug"}}}
	src := `export function on_event(e) {
	  if (e.type !== "settings.changed") return;
	  homelander.bus.publish("power.debug", {});
	  homelander.bus.publish("power.state", {on: false});
	}`
	if _, err := rt.Install(ctx, m, src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	rTok := e.login(e.mkResident("+380500000021", e.apt(e.house, 1)))
	created := e.do("POST", "/api/v1/me/tokens", map[string]any{"name": "HA"}, rTok, "")
	token, ok := created.json()["token"].(string)
	if created.Code != 201 || !ok {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}
	if r := e.ext("/api/v1/ext/events?topics=power.debug", token, ""); r.Code != 404 {
		t.Errorf("a topic between modules = %d", r.Code)
	}

	srv := httptest.NewServer(e.h)
	defer srv.Close()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(c, "GET", srv.URL+"/api/v1/ext/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream = %d %v", res.StatusCode, res.Header)
	}
	lines := bufio.NewScanner(res.Body)
	next := func() (string, string) {
		t.Helper()
		var ev, data string
		for lines.Scan() {
			l := lines.Text()
			switch {
			case strings.HasPrefix(l, "event: "):
				ev = strings.TrimPrefix(l, "event: ")
			case strings.HasPrefix(l, "data: "):
				data = strings.TrimPrefix(l, "data: ")
			case l == "" && ev != "":
				return ev, data
			}
		}
		t.Fatalf("stream ended: %v", lines.Err())
		return "", ""
	}
	if ev, data := next(); ev != "ready" || !strings.Contains(data, "power.state") {
		t.Fatalf("first = %s %s", ev, data)
	}
	if _, err := rt.SaveSettings(ctx, "power", json.RawMessage(`{}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	ev, data := next()
	if ev != "power.state" || !strings.Contains(data, `"payload":{"on":false}`) || !strings.Contains(data, `"module":"power"`) {
		t.Fatalf("event = %s %s", ev, data)
	}

	// A revoked token's open stream ends at the next ping: it does not keep receiving residents' events.
	if id, ok := created.json()["item"].(map[string]any)["id"].(float64); !ok {
		t.Fatalf("create = %s", created.Body)
	} else if r := e.do("DELETE", "/api/v1/me/tokens/"+strconv.FormatInt(int64(id), 10), nil, rTok, ""); r.Code != 204 {
		t.Fatalf("revoke = %d %s", r.Code, r.Body)
	}
	for lines.Scan() {
	}
	if c.Err() != nil {
		t.Fatal("the stream of a revoked token stayed open")
	}
}
