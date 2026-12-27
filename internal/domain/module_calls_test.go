package domain_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// gate is a module with a method: it notes each opening, publishes it, refuses "refuse" and fails on "fail".
func gate(code string, calls ...string) domain.ModuleManifest {
	m := manifest(code, nil, []string{code + ".*"}, nil, code+".opened")
	m.Methods = []domain.ModuleMethod{{Name: "open", Input: domain.ModuleSchema{"who": "string"}, Output: domain.ModuleSchema{"n": "number"}}}
	m.Calls = calls
	return m
}

func methodSource(code string) string {
	return strings.ReplaceAll(`
export function on_event(e) {
  if (e.type !== "method:open") return;
  homelander.data.set("CODE.last", e.data.input.who + " from " + e.data.from);
  const calls = homelander.kv.get("calls") || [];
  calls.push(e.data.call);
  homelander.kv.set("calls", calls);
  homelander.bus.publish("CODE.opened", {});
  if (e.data.input.who === "refuse") return {refuse: "it is locked for the night"};
  if (e.data.input.who === "fail") throw new Error("motor stuck");
  if (e.data.input.who === "bad") return {n: "one"};
  if (e.data.input.who === "loop") for (;;) {}
  return {n: calls.length};
}`, "CODE", code)
}

// caller calls gate.open with the changed value and keeps what came of it.
const callerSource = `
export function on_event(e) {
  const who = homelander.data.get("house.address").value;
  try {
    homelander.data.set("caller.result", "n=" + homelander.modules.call("gate.open", {who}).n);
  } catch (err) {
    homelander.data.set("caller.result", err.code + ": " + err.message);
  }
  if (who === "after") throw new Error("caller broke");
}`

func caller() domain.ModuleManifest {
	m := manifest("caller", []string{"data.changed:house.*"}, []string{"caller.*"}, []string{"house.*"})
	m.Calls = []string{"gate.open"}
	return m
}

func live(t *testing.T, rt *domain.ModuleRuntime, codes ...string) {
	t.Helper()
	for _, c := range codes {
		if _, err := rt.SetShadow(ctx, c, false, domain.Actor{}); err != nil {
			t.Fatal(err)
		}
	}
}

// ask sets house.address to who and runs the queue.
func ask(t *testing.T, e *env, rt *domain.ModuleRuntime, who string) {
	t.Helper()
	v, _ := json.Marshal(who)
	in := textValue("house.address")
	in.Value = v
	_, err := e.r.Data.GetByKey(ctx, in.Key)
	if errors.Is(err, domain.ErrNotFound) {
		_, err = e.data.Create(ctx, in, e.dataAdmin())
	} else if err == nil {
		_, err = e.data.Patch(ctx, in.Key, domain.DataInput{Value: v}, domain.Actor{})
	}
	if err != nil {
		t.Fatal(err)
	}
	rt.OnDataChanged(ctx, domain.DataChanged{Key: "house.address", Kind: domain.DataValue, Op: domain.DataUpdated})
	drain(t, rt)
}

func heldValue(t *testing.T, e *env, key string) string {
	t.Helper()
	it, err := e.r.Data.GetByKey(ctx, key)
	if errors.Is(err, domain.ErrNotFound) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Trim(string(it.Value), `"`)
}

func TestModuleCall(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gate("gate"), methodSource("gate"))
	install(t, rt, caller(), callerSource)
	install(t, rt, manifest("ear", []string{"bus:gate.opened"}, []string{"ear.*"}, nil), `export function on_event() { homelander.data.set("ear.heard", true); }`)
	live(t, rt, "gate", "caller")

	ask(t, e, rt, "Jane")
	if got := heldValue(t, e, "caller.result"); got != "n=1" {
		t.Errorf("result %q", got)
	}
	if got := heldValue(t, e, "gate.last"); got != "Jane from caller" {
		t.Errorf("the gate kept %q", got)
	}
	c := traces(t, rt, domain.ModuleTraceFilter{Module: "gate"})
	want := `ok
caller data.changed:house.address ok x1 [modules.call gate.open 1] [data.set caller.result 1]
  gate method:open ok x1 [data.set gate.last 1] [bus.publish gate.opened 1]
    ear bus:gate.opened ok x1 [data.set ear.heard 1]
`
	if len(c) != 1 || chainText(c[0]) != want {
		t.Fatalf("chains %d:\n%s", len(c), chainText(c[0]))
	}

	for who, want := range map[string]string{
		"refuse": "refused: it is locked for the night",
		"fail":   "failed: gate.open failed: the log of the module gate says why",
		"bad":    "failed: gate.open failed: the log of the module gate says why",
	} {
		ask(t, e, rt, who)
		if got := heldValue(t, e, "caller.result"); got != want {
			t.Errorf("%s: %q", who, got)
		}
	}
	// A refusal is an answer and keeps what was written; a failure undoes it.
	if got := heldValue(t, e, "gate.last"); got != "refuse from caller" {
		t.Errorf("after failures the gate keeps %q", got)
	}
	if l := logs(t, rt, "gate"); !strings.Contains(l, "motor stuck") || !strings.Contains(l, `"n" must be number`) {
		t.Errorf("the gate's log:\n%s", l)
	}
	if m, _ := rt.Get(ctx, "gate"); m.Failures != 0 {
		t.Errorf("a failed call counts towards pausing: %d", m.Failures)
	}

	if _, err := rt.SetEnabled(ctx, "gate", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	ask(t, e, rt, "Jane")
	if got := heldValue(t, e, "caller.result"); !strings.HasPrefix(got, "unavailable: ") {
		t.Errorf("turned off: %q", got)
	}
}

func TestModuleCallTimeoutLeavesTheCallerRunning(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gate("gate"), methodSource("gate"))
	install(t, rt, caller(), callerSource)
	live(t, rt, "gate", "caller")
	ask(t, e, rt, "loop")
	if got := heldValue(t, e, "caller.result"); !strings.HasPrefix(got, "timeout: ") {
		t.Errorf("result %q", got)
	}
	if got := heldValue(t, e, "gate.last"); got != "" {
		t.Errorf("the timed out gate kept %q", got)
	}
	ask(t, e, rt, "Jane")
	if got := heldValue(t, e, "caller.result"); got != "n=1" {
		t.Errorf("after a timeout: %q", got)
	}
}

func TestModuleCallUndoneWithItsCallerAndKeepsItsNumber(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	// The gate tells its calls' numbers to its log, which a rollback keeps.
	install(t, rt, gate("gate"), `
export function on_event(e) {
  if (e.type !== "method:open") return;
  homelander.data.set("gate.last", "x");
  homelander.log("info", "call=" + e.data.call + " attempt=" + e.attempt);
  return {n: 1};
}`)
	install(t, rt, caller(), callerSource)
	live(t, rt, "gate", "caller")
	ask(t, e, rt, "after")
	e.clock.Advance(time.Minute)
	drain(t, rt)
	if got := heldValue(t, e, "gate.last"); got != "" {
		t.Errorf("the gate kept %q though its caller failed", got)
	}
	numbers := map[string]int{}
	for _, f := range strings.Fields(logs(t, rt, "gate")) {
		if strings.HasPrefix(f, "call=") {
			numbers[f]++
		}
	}
	if len(numbers) != 1 {
		t.Errorf("a retry changed the call's number: %v", numbers)
	}
	for _, n := range numbers {
		if n < 2 {
			t.Errorf("the event was not retried: %v", numbers)
		}
	}
	c := traces(t, rt, domain.ModuleTraceFilter{Module: "gate"})
	if len(c) != 1 || len(c[0].Steps) != 2 || c[0].Steps[1].Did[0].Call != "undone" {
		t.Errorf("trace:\n%s", chainText(c[0]))
	}
	if !strings.Contains(logs(t, rt, "gate"), "was undone") {
		t.Errorf("log:\n%s", logs(t, rt, "gate"))
	}
}

func TestModuleCallFromShadowModeDoesNothing(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	t.Cleanup(srv.Close)
	rt.HTTP = srv.Client()
	install(t, rt, gate("gate"), methodSource("gate"))
	install(t, rt, caller(), callerSource)
	live(t, rt, "gate")
	ask(t, e, rt, "Jane")
	if got := heldValue(t, e, "caller.result"); got != "n=1" {
		t.Errorf("result %q", got)
	}
	if got := heldValue(t, e, "gate.last"); got != "" {
		t.Errorf("a caller on trial made the gate write %q", got)
	}
	c := traces(t, rt, domain.ModuleTraceFilter{Module: "gate"})
	if len(c) != 1 || c[0].Steps[1].Did[0].Call != "shadow" {
		t.Errorf("trace:\n%s", chainText(c[0]))
	}

	// A request that could act is not sent, and the caller learns why.
	m := gate("gate")
	m.Version, m.HTTP = "1.1.0", []string{"gate.example.org"}
	install(t, rt, m, `export function on_event(e) {
  if (e.type === "method:open") { homelander.http.fetch({url: "https://gate.example.org/open", method: "POST"}); return {n: 1}; }
}`)
	ask(t, e, rt, "Jane")
	if got := heldValue(t, e, "caller.result"); !strings.HasPrefix(got, "shadow: ") || !strings.Contains(got, "POST gate.example.org") {
		t.Errorf("result %q", got)
	}
	if hits != 0 {
		t.Error("the request was sent")
	}
}

func TestModuleCallLoop(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, gate("gate", "second.open"), `export function on_event(e) {
  if (e.type === "method:open") return homelander.modules.call("second.open", {who: "x"});
}`)
	install(t, rt, gate("second", "gate.open"), `export function on_event(e) {
  if (e.type !== "method:open") return;
  try { homelander.modules.call("gate.open", {who: "y"}); } catch (err) { homelander.data.set("second.error", err.code); }
  return {n: 7};
}`)
	install(t, rt, caller(), callerSource)
	live(t, rt, "gate", "second", "caller")
	ask(t, e, rt, "Jane")
	if got := heldValue(t, e, "caller.result"); got != "n=7" {
		t.Errorf("result %q", got)
	}
	if got := heldValue(t, e, "second.error"); got != "loop" {
		t.Errorf("the loop gave %q", got)
	}
}

func TestModuleCallManifest(t *testing.T) {
	t.Parallel()
	m := gate("gate", "gate.open", "other", "x1.do", "x1.do")
	m.Methods = append(m.Methods, domain.ModuleMethod{Name: "open"}, domain.ModuleMethod{Name: "Bad", Output: domain.ModuleSchema{"refuse": "string"}})
	var ve *domain.ValidationError
	if err := m.Validate(nil); !errors.As(err, &ve) {
		t.Fatalf("err %v", err)
	}
	for f, want := range map[string]string{"calls.0": "self", "calls.1": "invalid", "calls.3": "duplicate", "methods.1.name": "duplicate",
		"methods.2.name": "invalid", "methods.2.output.refuse": "reserved"} {
		if ve.Fields[f] != want {
			t.Errorf("%s: %q, want %q", f, ve.Fields[f], want)
		}
	}
}

func TestModuleCallInDraftTest(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	if _, err := e.data.Create(ctx, textValue("house.address"), e.dataAdmin()); err != nil {
		t.Fatal(err)
	}
	install(t, rt, gate("gate"), methodSource("gate"))
	live(t, rt, "gate")
	if _, err := rt.SaveDraft(ctx, caller(), callerSource, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	ev := domain.ModuleTestEvent{Type: "data.changed:house.address"}
	mocked := ev
	mocked.Calls = []domain.ModuleTestCall{{Method: "gate.open", Error: "refused"}}
	res, err := rt.TestDraft(ctx, "caller", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{ev, mocked}})
	if err != nil || !res.Passed {
		t.Fatalf("test: %v %+v", err, res)
	}
	var got []string
	for _, a := range res.Actions {
		if a.Call == "data.set" {
			got = append(got, string(a.Args))
		}
	}
	if len(got) != 2 || !strings.Contains(got[0], "n=1") || !strings.Contains(got[1], "refused") {
		t.Errorf("writes %v", got)
	}
	if v := heldValue(t, e, "gate.last"); v != "" {
		t.Errorf("a test made the gate write %q", v)
	}

	// The called side is tested by its own events, with the input and the output checked.
	if _, err := rt.SaveDraft(ctx, func() domain.ModuleManifest { m := gate("gate"); m.Version = "1.1.0"; return m }(), methodSource("gate"), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	run := func(who string) (domain.ModuleTestResult, error) {
		return rt.TestDraft(ctx, "gate", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{{Type: "method:open", Data: json.RawMessage(who)}}})
	}
	if res, err = run(`{"input":{"who":"Jane"}}`); err != nil || !res.Passed || mustText(res.Runs[0].Output) != `{"n":1}` {
		t.Errorf("method test: %v %+v", err, res.Runs)
	}
	if res, err = run(`{"input":{"who":"bad"}}`); err != nil || res.Passed {
		t.Errorf("a wrong output passed: %v", err)
	}
	if _, err = run(`{}`); err == nil {
		t.Error("a wrong input was taken")
	}
}

func mustText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
