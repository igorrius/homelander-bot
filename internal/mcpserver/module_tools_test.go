package mcpserver_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func powerManifest(version string) map[string]any {
	return map[string]any{
		"code": "power", "version": version, "api": "homelander/v1", "name": map[string]any{"en": "Power"},
		"events":    []any{"install", "bus:grid.state"},
		"publishes": []any{map[string]any{"topic": "power.state_changed", "schema": map[string]any{"on": "bool"}}},
		"data":      map[string]any{"own": []any{"power.*"}, "read": []any{"house.address"}},
		"settings": map[string]any{"fields": []any{map[string]any{"key": "token", "type": "secret", "label": map[string]any{"en": "Token"}},
			map[string]any{"key": "min", "type": "number", "label": map[string]any{"en": "Min"}, "default": 5}}},
	}
}

const powerSource = `
export function on_event(e) {
  const s = homelander.settings.get();
  if (e.type === "install") {
    homelander.data.set("power.state", {on: true, since: homelander.now()}, {type: "json"});
    homelander.kv.set("seen", 1, 60);
    console.log("installed with token", s.token, "and address", homelander.data.get("house.address").value);
    return;
  }
  const was = homelander.data.get("power.state").value;
  homelander.data.set("power.state", {on: e.data.payload.on, since: homelander.now(), was: was.on});
  homelander.metric("flips_total", 1, {to: String(e.data.payload.on)});
  homelander.log("info", "kv after a minute", {seen: homelander.kv.get("seen")});
  homelander.bus.publish("power.state_changed", {on: e.data.payload.on});
}`

func TestMCPModuleBuild(t *testing.T) {
	e := newEnv(t)
	addr := "Kyiv, Main st. 1"
	if _, err := e.deps.Data.Create(ctx, domain.DataInput{Key: "house.address", Kind: domain.DataValue, ValueType: ptr(domain.DataText),
		Value: json.RawMessage(`"` + addr + `"`)}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}

	// Without the modules scope an agent reads but does not build.
	names := e.toolNames(e.access)
	if !slices.Contains(names, "module_guide") || slices.Contains(names, "module_draft_save") {
		t.Fatalf("default tools = %v", names)
	}
	s := e.session(e.tokenWith(e.admin, "read modules", nil))
	if g := text(call(t, s, "module_guide", nil)); !strings.Contains(g, "on_event") || !strings.Contains(g, "module_propose") {
		t.Errorf("guide = %.200s", g)
	}
	// The guide's limits come from the core's own constants: every one of them is there, none left as a placeholder.
	g := text(call(t, s, "module_guide", nil))
	for _, l := range domain.ModuleLimits() {
		if !strings.Contains(g, "| "+l.Area+" | ") {
			t.Errorf("the guide misses the limit %q", l.Area)
		}
	}
	if strings.Contains(g, "{{limits}}") || !strings.Contains(g, "64 KiB a value") {
		t.Errorf("guide limits = %q", g[strings.Index(g, "## Limits"):][:600])
	}

	// The draft is checked: unknown manifest fields, a missing export.
	bad := powerManifest("1.0.0")
	bad["permissions"] = []any{"all"}
	if res := call(t, s, "module_draft_save", map[string]any{"manifest": bad, "source": powerSource}); !res.IsError || !strings.Contains(text(res), "permissions") {
		t.Errorf("unknown field = %q", text(res))
	}
	if res := call(t, s, "module_draft_save", map[string]any{"manifest": powerManifest("1.0.0"), "source": `export const x = 1;`}); !res.IsError || !strings.Contains(text(res), "no_on_event") {
		t.Errorf("no on_event = %q", text(res))
	}
	d := ok(t, s, "module_draft_save", map[string]any{"manifest": powerManifest("1.0.0"), "source": powerSource})
	if d["code"] != "power" || d["hash"] == "" || d["test"] != nil {
		t.Fatalf("draft = %v", d)
	}
	list := ok(t, s, "module_list", nil)
	if drafts, _ := list["drafts"].([]any); len(drafts) != 1 {
		t.Errorf("module_list = %v", list)
	}

	// An untested draft cannot be proposed.
	if res := call(t, s, "module_propose", map[string]any{"code": "power"}); !res.IsError || !strings.Contains(text(res), "test: missing") {
		t.Errorf("untested = %q", text(res))
	}

	// A scenario the manifest does not listen to is refused.
	if res := call(t, s, "module_test", map[string]any{"code": "power", "events": []any{map[string]any{"type": "group.message"}}}); !res.IsError || !strings.Contains(text(res), "not_listened") {
		t.Errorf("not listened = %q", text(res))
	}

	grid := func(on bool, after string) map[string]any {
		return map[string]any{"type": "bus:grid.state", "after": after,
			"data": map[string]any{"topic": "grid.state", "payload": map[string]any{"on": on}, "publisher": "grid"}}
	}
	res := ok(t, s, "module_test", map[string]any{"code": "power", "start": "2026-12-04T10:00:00Z",
		"settings": map[string]any{"token": "s3cr3t-token-value"},
		"events":   []any{map[string]any{"type": "install"}, grid(false, "30s"), grid(true, "2m")}})
	if res["passed"] != true {
		t.Fatalf("test = %v", res)
	}
	runs := res["runs"].([]any)
	if len(runs) != 3 || runs[2].(map[string]any)["at"] != "2026-12-04T10:02:30Z" {
		t.Errorf("runs = %v", runs)
	}
	actions := res["actions"].([]any)
	var calls []string
	for _, a := range actions {
		calls = append(calls, a.(map[string]any)["call"].(string))
	}
	if strings.Join(calls, ",") != "data.set,kv.set,data.set,bus.publish,data.set,bus.publish" {
		t.Errorf("calls = %v", calls)
	}
	// The second event read what the first wrote: the write was replayed.
	second, _ := json.Marshal(actions[2])
	if !strings.Contains(string(second), `"was":true`) || !strings.Contains(string(second), `"since":"2026-12-04T10:00:30.000Z"`) {
		t.Errorf("second write = %s", second)
	}
	log, _ := json.Marshal(res["log"])
	// Secrets and long tokens are masked; the address was read; the kv key
	// lived 60 s on the fake clock (there at 30 s, gone at 2 min 30 s).
	if strings.Contains(string(log), "s3cr3t") || !strings.Contains(string(log), "Kyiv") ||
		!strings.Contains(string(log), `{"seen":1}`) || !strings.Contains(string(log), `{"seen":null}`) {
		t.Errorf("log = %s", log)
	}
	if m := res["metrics"].([]any); len(m) != 2 || m[0].(map[string]any)["name"] != "flips_total" {
		t.Errorf("metrics = %v", m)
	}
	// Nothing was written for real.
	if _, err := e.r.Data.GetByKey(ctx, "power.state"); err == nil {
		t.Error("a test wrote to the data space")
	}

	// A failing scenario: the run's error comes back, its writes are dropped.
	fail := ok(t, s, "module_test", map[string]any{"code": "power", "events": []any{grid(true, "")}})
	if fail["passed"] != false || !strings.Contains(fail["runs"].([]any)[0].(map[string]any)["error"].(string), "null") ||
		len(fail["actions"].([]any)) != 0 {
		t.Errorf("failing test = %v", fail)
	}
	// The last test failed: no proposal until it passes again.
	if res := call(t, s, "module_propose", map[string]any{"code": "power"}); !res.IsError || !strings.Contains(text(res), "test: failed") {
		t.Errorf("failed test = %q", text(res))
	}
	ok(t, s, "module_test", map[string]any{"code": "power", "events": []any{map[string]any{"type": "install"}}})

	p := ok(t, s, "module_propose", map[string]any{"code": "power", "note": "Outage log"})
	if p["status"] != "pending" || !strings.Contains(p["admin_url"].(string), "/admin/") {
		t.Fatalf("proposal = %v", p)
	}
	got := ok(t, s, "proposal_get", map[string]any{"id": p["id"]})
	preview := got["preview"].(map[string]any)
	if preview["version"] != "1.0.0" || !strings.Contains(preview["source"].(string), "on_event") ||
		preview["test"].(map[string]any)["passed"] != true || len(preview["own"].([]any)) != 1 {
		t.Errorf("preview = %v", preview)
	}
	e.applyProposal(int64(p["id"].(float64)))

	m, err := e.deps.Runtime.Get(ctx, "power")
	if err != nil || m.Version != "1.0.0" || !m.Enabled {
		t.Fatalf("installed = %+v, %v", m, err)
	}
	if _, err := e.deps.Runtime.Draft(ctx, "power"); err == nil {
		t.Error("the draft stayed after install")
	}
	if _, err := e.deps.Runtime.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	got = ok(t, s, "module_get", map[string]any{"code": "power"})
	inst := got["installed"].(map[string]any)
	if inst["version"] != "1.0.0" || got["draft"] != nil {
		t.Errorf("module_get = %v", got)
	}
	logs := ok(t, s, "module_logs", map[string]any{"code": "power"})
	if lines := logs["lines"].([]any); len(lines) < 2 || !strings.Contains(lines[0].(map[string]any)["message"].(string), "install handled") {
		t.Errorf("logs = %v", logs)
	}

	trace := ok(t, s, "module_trace", map[string]any{"code": "power"})
	chain := trace["chains"].([]any)[0].(map[string]any)
	if step := chain["steps"].([]any)[0].(map[string]any); chain["state"] != "ok" || step["module"] != "power" || step["event"] != "install" {
		t.Errorf("module_trace = %v", trace)
	}

	// The module's private state is not a black box: its keys, sizes and limits, then a key's value.
	if st := inst["kv"].(map[string]any); st["keys"] != float64(1) || st["largest_key"] != "seen" {
		t.Errorf("module_get kv = %v", st)
	}
	kv := ok(t, s, "module_kv", map[string]any{"code": "power"})
	keys := kv["keys"].([]any)
	if len(keys) != 1 || keys[0].(map[string]any)["key"] != "seen" || keys[0].(map[string]any)["size"] != float64(1) ||
		keys[0].(map[string]any)["expires_at"] == nil || keys[0].(map[string]any)["updated_at"] == nil ||
		kv["limits"].(map[string]any)["max_value"] != float64(64<<10) {
		t.Errorf("module_kv = %v", kv)
	}
	if v := ok(t, s, "module_kv", map[string]any{"code": "power", "key": "seen"}); v["value"] != float64(1) {
		t.Errorf("module_kv key = %v", v)
	}
	if res := call(t, s, "module_kv", map[string]any{"code": "power", "key": "nope"}); !res.IsError {
		t.Error("a missing key read")
	}
	// A module may keep residents' contacts in its state: without the personal scope they are masked, as in its log.
	contact := json.RawMessage(`{"name":"Олена","phone":"+380501234567","mail":"olena@example.com","n":3}`)
	if err := e.deps.Runtime.R.InstalledModules.KVSet(ctx, "power", "contact", contact, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if v := ok(t, s, "module_kv", map[string]any{"code": "power", "key": "contact"})["value"].(map[string]any); v["phone"] != "[phone]" ||
		v["mail"] != "[email]" || v["name"] != "Олена" || v["n"] != float64(3) {
		t.Errorf("masked kv value = %v", v)
	}
	personal := e.session(e.tokenWith(e.admin, "read modules personal", nil))
	if v := ok(t, personal, "module_kv", map[string]any{"code": "power", "key": "contact"})["value"].(map[string]any); v["phone"] != "+380501234567" {
		t.Errorf("kv value with the personal scope = %v", v)
	}

	// An update needs a higher version; the old version stays until applied.
	if res := call(t, s, "module_draft_save", map[string]any{"manifest": powerManifest("1.0.0"), "source": powerSource}); !res.IsError || !strings.Contains(text(res), "not_newer") {
		t.Errorf("same version = %q", text(res))
	}
	ok(t, s, "module_draft_save", map[string]any{"manifest": powerManifest("1.1.0"), "source": powerSource})
	ok(t, s, "module_test", map[string]any{"code": "power", "events": []any{grid(false, "")}})
	p = ok(t, s, "module_propose", map[string]any{"code": "power"})
	// Changing the draft after the proposal makes it fail.
	ok(t, s, "module_draft_save", map[string]any{"manifest": powerManifest("1.1.0"), "source": powerSource + "\n// v2"})
	if _, err := e.deps.Proposals.Apply(ctx, int64(p["id"].(float64)), "x", domain.Actor{UserID: &e.admin.ID}); err == nil {
		t.Error("a proposal of a changed draft applied")
	}
	if m, _ := e.deps.Runtime.Get(ctx, "power"); m.Version != "1.0.0" {
		t.Errorf("version = %s", m.Version)
	}

	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleDraft, domain.ActModuleInstalled}})
	if len(entries) != 4 {
		t.Errorf("audit = %v", entries)
	}

	// Removing is a proposal too: nothing changes until an admin applies it.
	if res := call(t, s, "module_remove", map[string]any{"code": "nope"}); !res.IsError {
		t.Error("removing an unknown module proposed")
	}
	p = ok(t, s, "module_remove", map[string]any{"code": "power", "note": "Not needed"})
	if _, err := e.deps.Runtime.Get(ctx, "power"); err != nil {
		t.Fatal("removed before an admin applied it")
	}
	got = ok(t, s, "proposal_get", map[string]any{"id": p["id"]})
	if preview := got["preview"].(map[string]any); preview["code"] != "power" || preview["graceDays"] != float64(30) {
		t.Errorf("remove preview = %v", preview)
	}
	e.applyProposal(int64(p["id"].(float64)))
	if _, err := e.deps.Runtime.Get(ctx, "power"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("not removed: %v", err)
	}
}

// TestMCPModuleMetrics: module_metrics shows one module's series, its own
// metrics among them, and none of another module's.
func TestMCPModuleMetrics(t *testing.T) {
	tel := newTelemetry(t)
	e := newEnvWith(t, func(e *env) {
		e.deps.Health = tel
		e.deps.Runtime.Instrument(tel.Meter("homelander/modules"))
	})
	for _, code := range []string{"power", "water"} {
		m := domain.ModuleManifest{Code: code, Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": code},
			Events: []string{"install"}, Data: domain.ModuleData{Own: []string{code + ".*"}}}
		if _, err := e.deps.Runtime.Install(ctx, m, `export function on_event() { homelander.metric("ticks_total", 1); }`, domain.Actor{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.deps.Runtime.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond) // the dashboard reads the metrics every 50 ms in this test
	s := e.session(e.tokenWith(e.admin, domain.ScopeRead, nil))
	out := ok(t, s, "module_metrics", map[string]any{"code": "power"})
	raw, _ := json.Marshal(out["summary"])
	doc := string(raw)
	for _, want := range []string{"module_power_ticks_total", "homelander_module_runs_total", `"module":"power"`} {
		if !strings.Contains(doc, want) {
			t.Errorf("summary lacks %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "water") {
		t.Errorf("summary shows another module:\n%s", doc)
	}
	if res := call(t, s, "module_metrics", map[string]any{"code": "nope"}); !res.IsError {
		t.Error("metrics of a missing module")
	}
}
