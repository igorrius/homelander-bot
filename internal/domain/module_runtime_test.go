package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

// The QuickJS engine is compiled once per test binary.
var testEngine = sync.OnceValue(func() *modrt.Engine {
	e, err := modrt.New()
	if err != nil {
		panic(err)
	}
	return e
})

func moduleEnv(t *testing.T) (*env, *domain.ModuleRuntime) {
	t.Helper()
	e := newEnv(t)
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now, Defs: []domain.ModuleDef{{Code: "feed", DefaultEnabled: true}}}
	e.data.Modules = mods
	rt := &domain.ModuleRuntime{R: e.r, Now: e.clock.Now, Engine: testEngine(), Data: e.data, Modules: mods,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Random: func() float64 { return 0.25 }}
	mods.Installed = rt.Reserved
	return e, rt
}

// install installs a module made of the manifest's essentials and source.
func install(t *testing.T, rt *domain.ModuleRuntime, m domain.ModuleManifest, source string) domain.InstalledModule {
	t.Helper()
	im, err := rt.Install(ctx, m, source, domain.Actor{})
	if err != nil {
		t.Fatalf("install %s: %v", m.Code, err)
	}
	return im
}

func manifest(code string, events []string, own, read []string, publishes ...string) domain.ModuleManifest {
	m := domain.ModuleManifest{Code: code, Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": code},
		Events: events, Data: domain.ModuleData{Own: own, Read: read}}
	for _, p := range publishes {
		m.Publishes = append(m.Publishes, domain.ModuleTopic{Topic: p})
	}
	return m
}

// drain runs the queue until nothing is due.
func drain(t *testing.T, rt *domain.ModuleRuntime) {
	t.Helper()
	for range 50 {
		n, err := rt.RunOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
	t.Fatal("the queue never drained")
}

func logs(t *testing.T, rt *domain.ModuleRuntime, code string) string {
	t.Helper()
	entries, err := rt.Logs(ctx, code, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		b.WriteString(e.Level + " " + e.Message + " " + string(e.Attrs) + "\n")
	}
	return b.String()
}

func kv(t *testing.T, e *env, module, key string) string {
	t.Helper()
	v, err := e.r.InstalledModules.KVGet(ctx, module, key, e.clock.Now())
	if err != nil {
		t.Fatalf("kv %s: %v", key, err)
	}
	return string(v)
}

const powerSource = `
export function on_event(event) {
  const { data, table, kv, settings, log, metric, now, random } = homelander;
  data.set("power.state", {on: false, since: now()});
  data.set("power.note", "first install", {description: "A note"});
  const ids = table.upsert("power.outages", [{cells: {minutes: 42, note: "evening"}}],
    {columns: [{name: "minutes", type: "number"}, {name: "note", type: "text"}]});
  table.upsert("power.outages", [{id: ids[0], cells: {note: "late evening"}}]);
  kv.set("count", {n: 1});
  kv.set("short", "x", 60);
  const addr = data.get("house.address");
  let refused = "";
  try { data.get("site.secret"); } catch (e) { refused = e.code; }
  let notOwn = "";
  try { data.set("house.address", "Lviv"); } catch (e) { notOwn = e.code; }
  log("info", "call +380 50 123 45 67 or mail jane@example.com", {token: "hl_svc_abcdefgh12345678"});
  console.warn("from console", {n: 2});
  metric("outages_total", 1, {kind: "planned"});
  metric("voltage", 228);
  kv.set("seen", {type: event.type, version: event.data.version, addr: addr && addr.value, refused, notOwn,
    rows: table.rows("power.outages", {note: "late evening"}).length, settings: settings.get(), random: random(),
    keys: kv.list().keys.map((k) => k.key + ":" + (k.expires_at ? "ttl" : "none")), next: kv.list({limit: 1}).next});
}`

func TestModuleInstallRunsWithHostAPI(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	reader := sdkmetric.NewManualReader()
	rt.Instrument(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"))
	admin := e.dataAdmin()
	if _, err := e.data.Create(ctx, domain.DataInput{Key: "house.address", Kind: domain.DataValue, ValueType: ptr(domain.DataText),
		Value: raw(`"Kyiv, Khreshchatyk 1"`)}, admin); err != nil {
		t.Fatal(err)
	}
	m := manifest("power", []string{"install"}, []string{"power.*"}, []string{"house.address"})
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "min", Type: domain.SettingNumber, Label: map[string]string{"en": "Min"}, Default: raw(`5`)}}
	install(t, rt, m, powerSource)
	drain(t, rt)

	l := logs(t, rt, "power")
	if !strings.Contains(l, "install handled") {
		t.Fatalf("no run line:\n%s", l)
	}
	for _, leak := range []string{"123 45 67", "jane@example.com", "abcdefgh12345678"} {
		if strings.Contains(l, leak) {
			t.Errorf("the log keeps %q:\n%s", leak, l)
		}
	}
	for _, want := range []string{"[phone]", "[email]", "[token]", `warn from console {"n":2}`} {
		if !strings.Contains(l, want) {
			t.Errorf("the log misses %q:\n%s", want, l)
		}
	}
	var seen map[string]any
	if err := json.Unmarshal([]byte(kv(t, e, "power", "seen")), &seen); err != nil {
		t.Fatal(err)
	}
	if seen["type"] != "install" || seen["version"] != "1.0.0" || seen["addr"] != "Kyiv, Khreshchatyk 1" || seen["refused"] != "forbidden" ||
		seen["notOwn"] != "forbidden" || seen["rows"] != 1.0 || seen["random"] != 0.25 {
		t.Errorf("seen = %v", seen)
	}
	if keys, _ := json.Marshal(seen["keys"]); string(keys) != `["count:none","short:ttl"]` || seen["next"] != "count" {
		t.Errorf("kv.list = %s, next %v", keys, seen["next"])
	}
	if s, _ := seen["settings"].(map[string]any); s["min"] != 5.0 {
		t.Errorf("settings = %v", seen["settings"])
	}
	st, err := e.data.Get(ctx, "power.state")
	if err != nil || st.Item.Owner != "module:power" || st.Item.ValueType != domain.DataJSON || st.Item.Visibility != domain.VisAdmins {
		t.Fatalf("power.state = %+v, %v", st.Item, err)
	}
	note, _ := e.data.Get(ctx, "power.note")
	if note.Item.Description != "A note" || string(note.Item.Value) != `"first install"` {
		t.Errorf("power.note = %+v", note.Item)
	}
	tab, err := e.data.Get(ctx, "power.outages")
	if err != nil || len(tab.Rows) != 1 || string(tab.Rows[0].Cells["minutes"]) != "42" || string(tab.Rows[0].Cells["note"]) != `"late evening"` {
		t.Fatalf("power.outages = %+v, %v", tab, err)
	}
	// A module's items are audited as the module.
	entries, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActDataCreated}})
	if err != nil || len(entries) < 3 {
		t.Fatalf("audit = %v, %v", entries, err)
	}
	for _, a := range entries {
		if strings.HasPrefix(a.Target, "data:power.") && a.ActorService != "power" {
			t.Errorf("%s audited as %q", a.Target, a.ActorService)
		}
	}
	if e.auditCount(domain.ActModuleInstalled) != 1 {
		t.Error("the install is not audited")
	}
	// kv expires.
	e.clock.Advance(2 * time.Minute)
	if _, err := e.r.InstalledModules.KVGet(ctx, "power", "short", e.clock.Now()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("short-lived key: %v", err)
	}
	// Admins cannot take the module's keys.
	var ve *domain.ValidationError
	if _, err := e.data.Create(ctx, textValue("power.fake"), admin); !errors.As(err, &ve) || ve.Fields["key"] != "key_reserved" {
		t.Errorf("admin create under power.: %v", err)
	}
	// Metrics: runs, host calls and the module's own.
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			names[m.Name] = true
		}
	}
	for _, n := range []string{"homelander.module.runs", "homelander.module.run.duration", "homelander.module.host.calls",
		"homelander.module.events.pending", "module.power.outages", "module.power.voltage"} {
		if !names[n] {
			t.Errorf("no metric %s in %v", n, names)
		}
	}
}

func TestModuleCheck(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	m := manifest("power", []string{"install"}, []string{"power.*"}, nil)
	var ve *domain.ValidationError
	if err := rt.Check(ctx, m, `export function on_event( {`); !errors.As(err, &ve) || ve.Fields["source"] != "error" {
		t.Errorf("syntax error: %v", err)
	}
	if err := rt.Check(ctx, m, `export function handle() {}`); !errors.As(err, &ve) || ve.Fields["source"] != "no_on_event" {
		t.Errorf("no on_event: %v", err)
	}
	if err := rt.Check(ctx, m, `homelander.data.set("power.x", 1); export function on_event() {}`); !errors.As(err, &ve) || ve.Fields["source"] != "error" {
		t.Errorf("host call at load: %v", err)
	}
	if err := rt.Check(ctx, m, `while (true) {} export function on_event() {}`); !errors.As(err, &ve) || ve.Fields["source"] != "timeout" {
		t.Errorf("endless top level: %v", err)
	}
	if _, err := e.data.Create(ctx, textValue("power.mine"), e.dataAdmin()); err != nil {
		t.Fatal(err)
	}
	if err := rt.Check(ctx, m, `export function on_event() {}`); !errors.As(err, &ve) || ve.Fields["code"] != "prefix_taken" {
		t.Errorf("taken prefix: %v", err)
	}
}

func TestModuleRunIsAtomicAndRetried(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.MaxFailures = 3
	install(t, rt, manifest("power", []string{"install"}, []string{"power.*"}, nil), `
export function on_event() {
  homelander.data.set("power.half", 1);
  throw new Error("boom after a write");
}`)
	for i := range 3 {
		if n, err := rt.RunOnce(ctx); err != nil || n != 1 {
			t.Fatalf("attempt %d: %d, %v", i+1, n, err)
		}
		if _, err := e.data.Get(ctx, "power.half"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("attempt %d left its write: %v", i+1, err)
		}
		if n, _ := rt.RunOnce(ctx); n != 0 {
			t.Fatalf("attempt %d: retried at once", i+1)
		}
		e.clock.Advance(3 * time.Minute)
	}
	l := logs(t, rt, "power")
	if strings.Count(l, "boom after a write") != 3 {
		t.Errorf("want three failed runs before the pause, log:\n%s", l)
	}
	m, err := rt.Get(ctx, "power")
	if err != nil || m.PausedAt == nil || m.PauseReason != "js_error" || m.Running() {
		t.Fatalf("module = %+v, %v", m, err)
	}
	if e.auditCount(domain.ActModulePaused) != 1 {
		t.Error("the pause is not audited")
	}
	// A paused module's events are dropped; resuming starts afresh.
	if n, _, _ := e.r.InstalledModules.Backlog(ctx); n != 1 {
		t.Fatalf("backlog = %d", n)
	}
	drain(t, rt)
	if n, _, _ := e.r.InstalledModules.Backlog(ctx); n != 0 {
		t.Fatalf("a paused module's event stayed: %d", n)
	}
	if m, err := rt.Resume(ctx, "power", domain.Actor{}); err != nil || !m.Running() || m.Failures != 0 {
		t.Fatalf("resume = %+v, %v", m, err)
	}
}

func TestModuleFailedEventAfterRetries(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, manifest("power", []string{"install"}, []string{"power.*"}, nil), `export function on_event() { throw new Error("no"); }`)
	for range 4 {
		drain(t, rt)
		e.clock.Advance(3 * time.Minute)
	}
	m, _ := rt.Get(ctx, "power")
	if m.Failures != 4 || m.PausedAt != nil {
		t.Fatalf("module = %+v", m)
	}
	var state string
	if err := e.db.QueryRowContext(ctx, `SELECT state || ':' || attempts FROM module_events`).Scan(&state); err != nil || state != "failed:4" {
		t.Fatalf("event = %q, %v", state, err)
	}
}

func TestModuleTimeLimit(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Limits = modrt.Limits{Timeout: 100 * time.Millisecond}
	install(t, rt, manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil), `
export function on_event(e) {
  if (e.type === "install") while (true) {}
  homelander.kv.set("ok", true);
}`)
	drain(t, rt)
	if l := logs(t, rt, "power"); !strings.Contains(l, "ran out of time") {
		t.Fatalf("log:\n%s", l)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(`{}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if kv(t, e, "power", "ok") != "true" {
		t.Error("the module did not come back after a timeout")
	}
}

func TestModuleBusAndLoopGuard(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, manifest("ping", []string{"install", "bus:pong.ball"}, []string{"ping.*"}, nil, "ping.ball"), `
export function on_event(e) {
  const n = homelander.kv.get("n") || 0;
  homelander.kv.set("n", n + 1);
  try { homelander.bus.publish("ping.ball", {hits: n}); } catch (err) { homelander.kv.set("stopped", err.code + "@" + e.hops); }
}`)
	install(t, rt, manifest("pong", []string{"bus:ping.ball"}, []string{"pong.*"}, nil, "pong.ball"), `
export function on_event(e) {
  homelander.kv.set("last", e.data);
  homelander.bus.publish("pong.ball", {});
}`)
	drain(t, rt)
	if got := kv(t, e, "ping", "stopped"); got != `"loop@8"` {
		t.Errorf("stopped = %s", got)
	}
	if got := kv(t, e, "ping", "n"); got != "5" {
		t.Errorf("ping ran %s times", got)
	}
	var last map[string]any
	_ = json.Unmarshal([]byte(kv(t, e, "pong", "last")), &last)
	if last["topic"] != "ping.ball" || last["publisher"] != "ping" {
		t.Errorf("last = %v", last)
	}
	// Only published topics, only by their schema.
	m := manifest("rogue", []string{"install"}, []string{"rogue.*"}, nil)
	m.Publishes = []domain.ModuleTopic{{Topic: "rogue.x", Schema: domain.ModuleSchema{"n": "number"}}}
	install(t, rt, m, `
export function on_event() {
  const codes = [];
  for (const [t, p] of [["ping.ball", {}], ["rogue.x", {n: "one"}]]) {
    try { homelander.bus.publish(t, p); } catch (e) { codes.push(e.code); }
  }
  homelander.kv.set("codes", codes);
}`)
	drain(t, rt)
	if got := kv(t, e, "rogue", "codes"); got != `["forbidden","invalid"]` {
		t.Errorf("codes = %s", got)
	}
}

func TestModuleDataChangedAndGroupMessage(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	b := bus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { b.Close(context.Background()) })
	changes := make(chan domain.DataChanged, 16)
	bus.Subscribe(b, "test", func(_ context.Context, c domain.DataChanged) { changes <- c })
	e.data.Bus = b
	next := func() domain.DataChanged {
		t.Helper()
		select {
		case c := <-changes:
			return c
		case <-time.After(5 * time.Second):
			t.Fatal("no data.changed")
			return domain.DataChanged{}
		}
	}

	install(t, rt, manifest("watch", []string{"data.changed:house.*", "data.changed:echo.*", "group.message"}, []string{"watch.*"}, []string{"house.*", "echo.*"}), `
export function on_event(e) {
  const seen = homelander.kv.get("seen") || [];
  seen.push(e.type + "|" + (e.data.key || e.data.text) + "|" + e.hops);
  homelander.kv.set("seen", seen);
}`)
	install(t, rt, manifest("echo", []string{"data.changed:house.*", "data.changed:echo.*"}, []string{"echo.*"}, []string{"house.*"}), `
export function on_event(e) { homelander.data.set("echo.last", e.data.key); }`)

	if _, err := e.data.Create(ctx, textValue("house.address"), e.dataAdmin()); err != nil {
		t.Fatal(err)
	}
	c := next()
	if c.Hops != 0 {
		t.Fatalf("a person's change has hops %d", c.Hops)
	}
	rt.OnDataChanged(ctx, c)
	drain(t, rt)
	// echo wrote echo.last at hop 1: watch hears it, echo (its owner) does not.
	c = next()
	if c.Key != "echo.last" || c.Hops != 1 {
		t.Fatalf("echo's change = %+v", c)
	}
	rt.OnDataChanged(ctx, c)
	drain(t, rt)
	c.Hops = domain.ModuleMaxHops + 1
	rt.OnDataChanged(ctx, c)

	accepted := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: "supergroup", Title: "House", State: domain.ChatAccepted, BotStatus: "member"}
	other := domain.Chat{Messenger: "telegram", ExternalID: "-200", Kind: "supergroup", Title: "Stranger", State: domain.ChatNew, BotStatus: "member"}
	for _, ch := range []*domain.Chat{&accepted, &other} {
		if err := e.r.Chats.Create(ctx, ch); err != nil {
			t.Fatal(err)
		}
	}
	rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-100", Text: "lights out", Kind: "text", FromName: "Jane"})
	rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-200", Text: "not ours", Kind: "text"})
	drain(t, rt)

	want := `["data.changed:house.address|house.address|0","data.changed:echo.last|echo.last|1","group.message|lights out|0"]`
	if got := kv(t, e, "watch", "seen"); got != want {
		t.Errorf("seen = %s\nwant %s", got, want)
	}
	if strings.Contains(logs(t, rt, "watch"), "Jane") {
		t.Error("a group message carried its author")
	}
}

func TestModuleSettingsAndSwitches(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	m := manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil)
	m.Settings.Fields = []domain.ModuleSettingField{
		{Key: "token", Type: domain.SettingSecret, Label: map[string]string{"en": "Token"}, Required: true},
		{Key: "min", Type: domain.SettingNumber, Label: map[string]string{"en": "Min"}, Default: raw(`5`)},
	}
	install(t, rt, m, `
export function on_event(e) {
  let s;
  try { s = homelander.settings.get(); } catch (err) { s = err.code; }
  homelander.kv.set(e.type, s);
  homelander.log("info", "token is " + (s.token || "missing"));
}`)
	drain(t, rt)
	if got := kv(t, e, "power", "install"); got != `"invalid"` {
		t.Errorf("settings without the required token: %s", got)
	}
	var ve *domain.ValidationError
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"min":"five"}`), domain.Actor{}); !errors.As(err, &ve) {
		t.Fatalf("bad settings saved: %v", err)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"token":"sup3r-secret-value"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "power", "settings.changed"); got != `{"min":5,"token":"sup3r-secret-value"}` {
		t.Errorf("settings = %s", got)
	}
	if l := logs(t, rt, "power"); strings.Contains(l, "sup3r") || !strings.Contains(l, "token is [secret]") {
		t.Errorf("the secret is not masked:\n%s", l)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleSettingsSaved}})
	if len(entries) != 1 || entries[0].Details["token"] != "••••" {
		t.Errorf("settings audit = %+v", entries)
	}
	// Off drops what is queued and stops delivery; on starts again.
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"token":"sup3r-secret-value"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SetEnabled(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := e.r.InstalledModules.Backlog(ctx); n != 0 {
		t.Errorf("turning off kept %d events", n)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"token":"sup3r-secret-value"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := e.r.InstalledModules.Backlog(ctx); n != 0 {
		t.Errorf("a module that is off got %d events", n)
	}
	// An upgrade keeps settings and says which version it replaced.
	m.Version, m.Events = "1.1.0", []string{"upgrade"}
	if _, err := rt.SetEnabled(ctx, "power", true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	install(t, rt, m, `export function on_event(e) { homelander.kv.set("upgrade", [e.data.previous, homelander.settings.get().token.length]); }`)
	drain(t, rt)
	if got := kv(t, e, "power", "upgrade"); got != `["1.0.0",18]` {
		t.Errorf("upgrade = %s", got)
	}
}

func TestModuleLogMasking(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, manifest("power", []string{"install"}, []string{"power.*"}, nil), `
export function on_event() {
  homelander.log("info", "on 2026-12-04 12:30 for 45 minutes, outage 1234567");
  homelander.log("info", "phone 0501234567, Bearer abc.def-ghi, key 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08");
  for (let i = 0; i < 300; i++) homelander.log("debug", "line " + i);
}`)
	drain(t, rt)
	_ = e
	l := logs(t, rt, "power")
	for _, want := range []string{"on 2026-12-04 12:30 for 45 minutes, outage 1234567", "phone [phone], Bearer [token], key [token]", `"log_lines_dropped":102`} {
		if !strings.Contains(l, want) {
			t.Errorf("log misses %q:\n%s", want, l[:min(len(l), 2000)])
		}
	}
}
