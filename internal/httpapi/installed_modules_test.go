package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

// fakeSummary is a metrics summary with one series of two modules.
type fakeSummary struct{}

func (fakeSummary) Summary(_ context.Context, w io.Writer, _ telemetry.RenderOptions) error {
	_, err := io.Copy(w, bytes.NewBufferString(`{"schema":"promtop.summary/v1","metrics":[
		{"name":"homelander_module_runs_total","series":[{"labels":{"module":"power"}},{"labels":{"module":"water"}}]},
		{"name":"module_power_flips_total","series":[{"labels":{}}]}]}`))
	return err
}

func TestAdminInstalledModules(t *testing.T) {
	e, tok := adminEnv(t)
	eng, err := modrt.New()
	if err != nil {
		t.Fatal(err)
	}
	rt := &domain.ModuleRuntime{R: e.r, Now: func() time.Time { return e.now }, Engine: eng, Data: e.api.Data, Modules: e.api.Modules,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.api.Runtime, e.api.Health = rt, fakeSummary{}
	e.rebuild()
	m := domain.ModuleManifest{Code: "power", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Power"},
		Events: []string{"install"}, Data: domain.ModuleData{Own: []string{"power.*"}},
		Settings: domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
			{Key: "token", Type: domain.SettingSecret, Label: map[string]string{"en": "Token"}},
			{Key: "min", Type: domain.SettingNumber, Label: map[string]string{"en": "Min"}}}}}
	src := `export function on_event() { homelander.data.set("power.state", "on", {type: "text"}); homelander.log("info", "hi"); }`
	if _, err := rt.Install(ctx, m, src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	m.Version = "1.1.0"
	if _, err := rt.Install(ctx, m, src+"\n// v2", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}

	// The local network modules may reach: none until an admin lists some.
	if r := e.do("GET", "/api/v1/admin/module-network", nil, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"hosts":[]`) {
		t.Errorf("local network = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/module-network", map[string]any{"hosts": []string{"169.254.169.254"}}, tok, ""); r.Code != 422 {
		t.Errorf("link-local = %d %s", r.Code, r.Body)
	}
	r0 := e.do("PUT", "/api/v1/admin/module-network", map[string]any{"hosts": []string{"192.168.1.20:8123", " HA.local "}}, tok, "")
	if r0.Code != 200 || !strings.Contains(r0.Body.String(), `"hosts":["192.168.1.20:8123","ha.local"]`) {
		t.Errorf("save local network = %d %s", r0.Code, r0.Body)
	}

	list, _ := items(t, e.do("GET", "/api/v1/admin/installed-modules", nil, tok, ""))
	if len(list) != 1 || list[0].(map[string]any)["shadow"] != true || list[0].(map[string]any)["version"] != "1.1.0" {
		t.Fatalf("list = %v", list)
	}
	base := "/api/v1/admin/installed-modules/power"
	r := e.do("PUT", base+"/settings", map[string]any{"settings": map[string]any{"token": "sup3r-secret", "min": 3}}, tok, "")
	if r.Code != 200 {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	got := r.json()
	if strings.Contains(r.Body.String(), "sup3r") || got["settings"].(map[string]any)["min"] != float64(3) ||
		len(got["secretsSet"].([]any)) != 1 {
		t.Errorf("module = %s", r.Body)
	}
	if vs := got["versions"].([]any); len(vs) != 2 || vs[0].(map[string]any)["current"] != true {
		t.Errorf("versions = %v", vs)
	}
	if d := got["data"].([]any); len(d) != 1 || d[0].(map[string]any)["key"] != "power.state" {
		t.Errorf("data = %v", d)
	}
	// The data page sees an installed module in shadow mode as on, by its name.
	if it := e.do("GET", "/api/v1/admin/data/power.state", nil, tok, "").json()["item"].(map[string]any); it["owner"] != "power" || it["ownerEnabled"] != true ||
		it["ownerName"].(map[string]any)["en"] != "Power" {
		t.Errorf("owned item = %v", it)
	}
	if _, err := rt.SetEnabled(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if it := e.do("GET", "/api/v1/admin/data/power.state", nil, tok, "").json()["item"].(map[string]any); it["ownerEnabled"] != false {
		t.Errorf("owned item of a module that is off = %v", it)
	}
	if _, err := rt.SetEnabled(ctx, "power", true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	// An empty secret keeps the saved one.
	e.do("PUT", base+"/settings", map[string]any{"settings": map[string]any{"token": "", "min": 4}}, tok, "")
	if im, _ := rt.Get(ctx, "power"); !strings.Contains(string(im.Settings), "sup3r-secret") {
		t.Errorf("settings = %s", im.Settings)
	}
	if r := e.do("PUT", base+"/settings", map[string]any{"settings": map[string]any{"min": "x"}}, tok, ""); r.Code != 422 && r.Code != 400 {
		t.Errorf("bad settings = %d", r.Code)
	}

	r = e.do("PUT", base, map[string]any{"shadow": false, "enabled": false}, tok, "")
	if mod := r.json()["module"].(map[string]any); r.Code != 200 || mod["shadow"] != false || mod["enabled"] != false {
		t.Errorf("switch = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", base, map[string]any{}, tok, ""); r.Code != 400 {
		t.Errorf("empty switch = %d", r.Code)
	}
	// Who gets its shadow-mode messages: the label's chats and people.
	dev, err := e.api.Labels.Create(ctx, "dev", "", domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	r = e.do("PUT", base, map[string]any{"shadowLabels": []int64{dev.ID}}, tok, "")
	if mod := r.json()["module"].(map[string]any); r.Code != 200 || fmt.Sprint(mod["shadowLabels"]) != fmt.Sprintf("[%d]", dev.ID) {
		t.Errorf("shadow labels = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", base, map[string]any{"shadowLabels": []int64{dev.ID + 100}}, tok, ""); r.Code != 422 {
		t.Errorf("unknown shadow label = %d", r.Code)
	}
	r = e.do("PUT", base, map[string]any{"shadowLabels": []int64{}}, tok, "")
	if mod := r.json()["module"].(map[string]any); r.Code != 200 || fmt.Sprint(mod["shadowLabels"]) != "[]" {
		t.Errorf("cleared shadow labels = %d %s", r.Code, r.Body)
	}

	if chains, _ := items(t, e.do("GET", "/api/v1/admin/module-traces?failed=1", nil, tok, "")); len(chains) != 0 {
		t.Errorf("failed chains = %v", chains)
	}
	r = e.do("GET", "/api/v1/admin/module-map", nil, tok, "")
	if mods, _ := r.json()["modules"].([]any); r.Code != 200 || len(mods) != 1 || mods[0].(map[string]any)["code"] != "power" || r.json()["links"] == nil {
		t.Errorf("map = %d %s", r.Code, r.Body)
	}
	logs, _ := items(t, e.do("GET", base+"/logs?limit=10", nil, tok, ""))
	if len(logs) == 0 {
		t.Error("no log lines")
	}
	// The module's private state, read only: keys with sizes, totals, limits; then a key's value.
	if err := e.r.InstalledModules.KVSet(ctx, "power", "svc:a", json.RawMessage(`{"n":1}`), nil, e.now); err != nil {
		t.Fatal(err)
	}
	kv := e.do("GET", base+"/kv?prefix=svc:", nil, tok, "").json()
	if ks := kv["items"].([]any); len(ks) != 1 || ks[0].(map[string]any)["key"] != "svc:a" || ks[0].(map[string]any)["size"] != float64(7) ||
		kv["stats"].(map[string]any)["keys"] != float64(1) || kv["limits"].(map[string]any)["maxValue"] != float64(64<<10) {
		t.Errorf("kv = %v", kv)
	}
	if v := e.do("GET", base+"/kv/value?key=svc:a", nil, tok, "").json(); v["value"].(map[string]any)["n"] != float64(1) {
		t.Errorf("kv value = %v", v)
	}
	if r := e.do("GET", base+"/kv/value?key=nope", nil, tok, ""); r.Code != 404 {
		t.Errorf("missing kv key = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/admin/installed-modules/nope/kv", nil, tok, ""); r.Code != 404 {
		t.Errorf("kv of an unknown module = %d", r.Code)
	}
	met := e.do("GET", base+"/metrics", nil, tok, "")
	if met.Code != 200 || !strings.Contains(met.Body.String(), "module_power_flips_total") || strings.Contains(met.Body.String(), "water") {
		t.Errorf("metrics = %d %s", met.Code, met.Body)
	}
	v := e.do("GET", base+"/versions/1.0.0", nil, tok, "").json()
	if v["source"] != src {
		t.Errorf("version = %v", v)
	}
	if r := e.do("GET", base+"/versions/9.9.9", nil, tok, ""); r.Code != 404 {
		t.Errorf("missing version = %d", r.Code)
	}
	r = e.do("POST", base+"/rollback", map[string]any{"version": "1.0.0"}, tok, "")
	if r.Code != 200 || r.json()["module"].(map[string]any)["version"] != "1.0.0" {
		t.Errorf("rollback = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", base+"/rollback", map[string]any{"version": "1.0.0"}, tok, ""); r.Code != 409 {
		t.Errorf("rollback to current = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/admin/installed-modules/nope", nil, tok, ""); r.Code != 404 {
		t.Errorf("missing = %d", r.Code)
	}
	resident := e.login(e.mkUser("+380500000011"))
	if r := e.do("GET", "/api/v1/admin/installed-modules", nil, resident, ""); r.Code != 403 {
		t.Errorf("resident = %d", r.Code)
	}
	if r := e.do("DELETE", base, nil, resident, ""); r.Code != 403 {
		t.Errorf("resident removes = %d", r.Code)
	}

	// Removed, its data waits; kept, it becomes the admin's own.
	r = e.do("DELETE", base, nil, tok, "")
	if r.Code != 200 || r.json()["removal"] == nil {
		t.Fatalf("remove = %d %s", r.Code, r.Body)
	}
	r = e.do("GET", "/api/v1/admin/installed-modules", nil, tok, "")
	body := r.json()
	removed := body["removed"].([]any)
	if len(body["items"].([]any)) != 0 || len(removed) != 1 || removed[0].(map[string]any)["data"].([]any)[0] != "power.state" {
		t.Fatalf("after remove = %s", r.Body)
	}
	if r := e.do("POST", base+"/keep-data", nil, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), "power.state") {
		t.Errorf("keep = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", base+"/data", nil, tok, ""); r.Code != 404 {
		t.Errorf("delete kept data = %d", r.Code)
	}
	if r := e.do("DELETE", base, nil, tok, ""); r.Code != 404 {
		t.Errorf("remove twice = %d", r.Code)
	}
}

func TestAdminModuleActions(t *testing.T) {
	e, tok := adminEnv(t)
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
		Data:        domain.ModuleData{Own: []string{"gates.*"}},
		Permissions: []domain.ModuleRolePermission{{Key: "use", Name: label("Use the gates")}},
		Actions: []domain.ModuleAction{{Name: "open", Label: label("Open"), Permission: "use"},
			{Name: "status", Label: label("Status"), Permission: "use"}}}
	if _, err := rt.Install(ctx, m, `export function on_event() { return "ok"; }`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/admin/installed-modules/gates"
	r := e.do("GET", base, nil, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"actionsOff":[]`) || !strings.Contains(r.Body.String(), `"activity":[]`) {
		t.Fatalf("module = %d %s", r.Code, r.Body)
	}
	// A refused call is in the activity too.
	if _, err := rt.RunAction(ctx, "gates", "open", 0, domain.ActionSurfaceCabinet); !errors.Is(err, domain.ErrActionForbidden) {
		t.Fatal(err)
	}
	r = e.do("PUT", base, map[string]any{"actionsOff": []string{"open"}}, tok, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"actionsOff":["open"]`) ||
		!strings.Contains(r.Body.String(), `"action":"open","surface":"cabinet","result":"forbidden"`) {
		t.Fatalf("switch off = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", base, map[string]any{"actionsOff": []string{"fly"}}, tok, ""); r.Code != 422 {
		t.Errorf("unknown action = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", base, map[string]any{"actionsOff": []string{}}, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"actionsOff":[]`) {
		t.Errorf("back on = %d %s", r.Code, r.Body)
	}
}
