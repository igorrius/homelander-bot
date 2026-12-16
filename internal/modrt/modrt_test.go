package modrt

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu    sync.Mutex
	calls []string
	lines []string
}

func (r *recorder) host(_ context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	r.mu.Lock()
	r.calls = append(r.calls, name+" "+string(args))
	r.mu.Unlock()
	switch name {
	case "data.get":
		return json.RawMessage(`{"key":"house.address","value":"Kyiv"}`), nil
	case "kv.set":
		return nil, Refuse("refused", "no %s", "kv")
	case "now":
		return nil, errors.New("database is down: secret detail")
	}
	return json.RawMessage("null"), nil
}

func (r *recorder) out(level, line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, level+" "+line)
}

func newEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func load(t *testing.T, e *Engine, r *recorder, src string, l Limits) *Instance {
	t.Helper()
	i, err := e.Load(context.Background(), src, r.host, r.out, l)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(i.Close)
	return i
}

func TestCallOnEventWithHostAPI(t *testing.T) {
	e := newEngine(t)
	r := &recorder{}
	i := load(t, e, r, `
export function on_event(event) {
  const addr = homelander.data.get("house.address");
  homelander.log("info", "got " + event.type, {n: 1});
  console.log("hello", {a: 1});
  let refused = "";
  try { homelander.kv.set("k", 1); } catch (e) { refused = e.name + ":" + e.code + ":" + e.message; }
  let internal = "";
  try { homelander.now(); } catch (e) { internal = e.code + ":" + e.message; }
  return {addr: addr.value, refused, internal, type: event.type};
}`, Limits{})
	if !i.Has("on_event") || i.Has("validate_settings") {
		t.Fatal("Has is wrong")
	}
	out, err := i.Call(context.Background(), "on_event", json.RawMessage(`{"type":"install"}`))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	want := map[string]string{"addr": "Kyiv", "refused": "HomelanderError:refused:no kv", "internal": "internal:the host failed", "type": "install"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	calls := strings.Join(r.calls, "\n")
	for _, c := range []string{`data.get ["house.address"]`, `log ["info","got install",{"n":1}]`, `log ["info","hello {\"a\":1}",null]`, `kv.set ["k",1,null]`} {
		if !strings.Contains(calls, c) {
			t.Errorf("host calls miss %s:\n%s", c, calls)
		}
	}
}

func TestAsyncHandlerAndUndefinedResult(t *testing.T) {
	e := newEngine(t)
	r := &recorder{}
	i := load(t, e, r, `
export async function on_event(e) { const v = await Promise.resolve(e.n * 2); return {v}; }
export function nothing() {}`, Limits{})
	out, err := i.Call(context.Background(), "on_event", json.RawMessage(`{"n":21}`))
	if err != nil || string(out) != `{"v":42}` {
		t.Fatalf("got %s, %v", out, err)
	}
	if out, err := i.Call(context.Background(), "nothing", nil); err != nil || string(out) != "null" {
		t.Fatalf("undefined result: %s, %v", out, err)
	}
	if _, err := i.Call(context.Background(), "missing", nil); !errors.Is(err, ErrNoExport) {
		t.Fatalf("missing export: %v", err)
	}
}

func TestThrownErrorKeepsInstance(t *testing.T) {
	e := newEngine(t)
	i := load(t, e, &recorder{}, `
let n = 0;
export function on_event() { n++; if (n === 1) throw new Error("boom"); return n; }`, Limits{})
	_, err := i.Call(context.Background(), "on_event", nil)
	var js *JSError
	if !errors.As(err, &js) || !strings.Contains(js.Message, "boom") {
		t.Fatalf("want a JSError with boom, got %v", err)
	}
	if out, err := i.Call(context.Background(), "on_event", nil); err != nil || string(out) != "2" {
		t.Fatalf("after a throw: %s, %v", out, err)
	}
}

func TestTimeLimitKillsInstance(t *testing.T) {
	e := newEngine(t)
	i := load(t, e, &recorder{}, `export function on_event() { while (true) {} }`, Limits{Timeout: 200 * time.Millisecond})
	start := time.Now()
	_, err := i.Call(context.Background(), "on_event", nil)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("stopped after %v", d)
	}
	if !i.Dead() {
		t.Fatal("the instance should be dead")
	}
	if _, err := i.Call(context.Background(), "on_event", nil); !errors.Is(err, ErrDead) {
		t.Fatalf("want ErrDead, got %v", err)
	}
}

func TestEndlessTopLevelCodeTimesOut(t *testing.T) {
	e := newEngine(t)
	_, err := e.Load(context.Background(), `while (true) {}`, (&recorder{}).host, nil, Limits{Timeout: 200 * time.Millisecond})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
}

func TestMemoryLimit(t *testing.T) {
	e := newEngine(t)
	i := load(t, e, &recorder{}, `
export function on_event() { return new ArrayBuffer(64 << 20).byteLength; }
export function ok() { return 1; }`, Limits{Memory: 8 << 20})
	_, err := i.Call(context.Background(), "on_event", nil)
	var js *JSError
	if !errors.As(err, &js) || !strings.Contains(js.Message, "out of memory") {
		t.Fatalf("want out of memory, got %v", err)
	}
	if out, err := i.Call(context.Background(), "ok", nil); err != nil || string(out) != "1" {
		t.Fatalf("after out of memory: %s, %v", out, err)
	}
	if i.MemoryBytes() <= 0 {
		t.Fatal("MemoryBytes should be positive")
	}
}

func TestGrownInstanceIsDropped(t *testing.T) {
	e := newEngine(t)
	i := load(t, e, &recorder{}, `
const keep = [];
export function on_event() { while (keep.length < 300) keep.push(new Array(10000).fill(keep.length)); return keep.length > 0; }`,
		Limits{Memory: 4 << 20, Timeout: 5 * time.Second})
	if b := i.MemoryBytes(); b > 16<<20 {
		t.Fatalf("a fresh instance has %d bytes", b)
	}
	// QuickJS-NG counts arrays against the limit (0.10 let them slip
	// through): the module is stopped with out of memory before its heap
	// grows far; and should it still grow past four times the limit, the
	// instance is dropped after the call.
	_, err := i.Call(context.Background(), "on_event", nil)
	var js *JSError
	switch {
	case errors.As(err, &js) && strings.Contains(js.Message, "out of memory"):
		if b := i.MemoryBytes(); b > 4*(4<<20) && !i.Dead() {
			t.Fatalf("an instance that grew to %d bytes should be dropped", b)
		}
	case err == nil:
		if !i.Dead() {
			t.Fatalf("an instance that grew to %d bytes should be dropped", i.memory.Load())
		}
	default:
		t.Fatalf("want out of memory or a dropped instance, got %v", err)
	}
}

func TestSyntaxError(t *testing.T) {
	e := newEngine(t)
	_, err := e.Load(context.Background(), `export function on_event( {`, (&recorder{}).host, nil, Limits{})
	var js *JSError
	if !errors.As(err, &js) {
		t.Fatalf("want a JSError, got %v", err)
	}
}

func TestNoFilesOrHostGlobals(t *testing.T) {
	// A file next to the process must stay out of reach.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wd, "secret.txt"), []byte("s3cret"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(wd, "secret.txt")) })
	e := newEngine(t)
	r := &recorder{}
	i := load(t, e, r, `
export async function on_event() {
  const out = {};
  out.bridge = typeof globalThis.__homelander_v1;
  out.fetch = typeof globalThis.fetch;
  try { const std = await import("qjs:std"); out.file = String(std.loadFile("/secret.txt")); out.wd = String(std.loadFile("secret.txt")); } catch (e) { out.file = "error"; }
  try { await import("./secret.js"); out.imp = "loaded"; } catch (e) { out.imp = "error"; }
  try { homelander.data = null; } catch (e) {}
  out.frozen = typeof homelander.data.get;
  return out;
}`, Limits{})
	out, err := i.Call(context.Background(), "on_event", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "s3cret") {
		t.Fatalf("the module read a host file: %s", out)
	}
	var got map[string]string
	_ = json.Unmarshal(out, &got)
	if got["bridge"] != "undefined" || got["fetch"] != "undefined" || got["imp"] != "error" || got["frozen"] != "function" {
		t.Fatalf("got %s", out)
	}
}

func TestPrintGoesToOutput(t *testing.T) {
	e := newEngine(t)
	r := &recorder{}
	i := load(t, e, r, `export function on_event() { print("printed line"); }`, Limits{})
	if _, err := i.Call(context.Background(), "on_event", nil); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.lines) != 1 || r.lines[0] != "info printed line" {
		t.Fatalf("lines: %q", r.lines)
	}
}

func TestCancelledContextStopsCall(t *testing.T) {
	e := newEngine(t)
	i := load(t, e, &recorder{}, `export function on_event() { while (true) {} }`, Limits{Timeout: 10 * time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := i.Call(ctx, "on_event", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want the context's error, got %v", err)
	}
	if !i.Dead() {
		t.Fatal("the instance should be dead")
	}
}

func TestResultOfEveryLengthComesBackWhole(t *testing.T) {
	// qjs's JSONStringify freed its C string before Go read it: results of
	// some lengths came back as a stray byte instead of the JSON.
	e := newEngine(t)
	i := load(t, e, &recorder{}, `export function on_event(n) { return {s: "x".repeat(n)}; }`, Limits{})
	for n := 0; n < 600; n++ {
		out, err := i.Call(context.Background(), "on_event", json.RawMessage(strconv.Itoa(n)))
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if want := `{"s":"` + strings.Repeat("x", n) + `"}`; string(out) != want {
			t.Fatalf("n=%d: got %q", n, out)
		}
	}
}

func TestResultWithoutJSON(t *testing.T) {
	e := newEngine(t)
	i := load(t, e, &recorder{}, `export function on_event() { return () => 1; }`, Limits{})
	out, err := i.Call(context.Background(), "on_event", nil)
	if err != nil || string(out) != "null" {
		t.Fatalf("got %s, %v", out, err)
	}
}

func TestModulesHaveNoFilesystem(t *testing.T) {
	// std and os are always there; the mounted directory never exists, so
	// a module neither writes to the disk nor leaves files for another.
	e := newEngine(t)
	write := load(t, e, &recorder{}, `
export function on_event() {
  let f = null;
  try { f = std.open("/left.txt", "w"); } catch (e) {}
  if (f) { f.puts("left by a module"); f.close(); return "written"; }
  return "refused";
}`, Limits{})
	out, err := write.Call(context.Background(), "on_event", nil)
	if err != nil || string(out) != `"refused"` {
		t.Fatalf("write: %s, %v", out, err)
	}
	read := load(t, e, &recorder{}, `
export function on_event() {
  let text = null, list = null;
  try { text = std.loadFile("/left.txt"); } catch (e) {}
  try { const [names] = os.readdir("/"); list = names.length; } catch (e) {}
  return { text, list };
}`, Limits{})
	out, err = read.Call(context.Background(), "on_event", nil)
	if err != nil || string(out) != `{"text":null,"list":0}` {
		t.Fatalf("read: %s, %v", out, err)
	}
	entries, err := os.ReadDir(e.root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the engine's directory holds %v (%v)", entries, err)
	}
}

// Every event, host call and result passes strings through the WASM heap;
// none of them may stay there. Before the fix each call leaked its JSON and
// K7's telemetry module grew by a page every few minutes.
func TestCallsDoNotGrowMemory(t *testing.T) {
	e := newEngine(t)
	big := strings.Repeat("Ввід 1 power/1 ", 2000) // ~32 KiB, ASCII and Cyrillic
	host := func(_ context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		b, _ := json.Marshal(map[string]string{"name": name, "text": big})
		return b, nil
	}
	i, err := e.Load(context.Background(), `
export function on_event(e) {
  const r = homelander.data.get("x");
  homelander.log("info", e.text.slice(0, 10), {n: r.text.length});
  return {echo: e.text, got: r.text};
}`, host, nil, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.Close)
	arg, _ := json.Marshal(map[string]string{"text": big})
	call := func(n int) {
		for range n {
			if _, err := i.Call(context.Background(), "on_event", arg); err != nil {
				t.Fatal(err)
			}
		}
	}
	call(20) // the heap settles
	before := i.MemoryBytes()
	call(200) // a leak of the strings alone would be over 25 MiB
	if grown := i.MemoryBytes() - before; grown > 1<<20 {
		t.Fatalf("memory grew by %d bytes over 200 calls (from %d)", grown, before)
	}
}

// A closed instance gives its memory back: modules are loaded again after
// every change, time-out and crash. Before kill closed the runtime ahead of
// cancelling its context, each one left about 2.7 MiB.
func TestClosedInstancesFreeTheirMemory(t *testing.T) {
	e := newEngine(t)
	run := func(n int) int64 {
		for range n {
			i, err := e.Load(context.Background(), `export function on_event() { return 1; }`, nil, nil, Limits{})
			if err != nil {
				t.Fatal(err)
			}
			i.Close()
		}
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := run(5)
	if grown := run(50) - before; grown > 2<<20 {
		t.Fatalf("50 closed instances left %d KiB", grown>>10)
	}
}

// So must one stopped by its time limit (qjs v0.1.2).
func TestStoppedInstancesFreeTheirMemory(t *testing.T) {
	e := newEngine(t)
	run := func(n int) int64 {
		for range n {
			i, err := e.Load(context.Background(), `export function on_event() { for (;;) {} }`, nil, nil, Limits{Timeout: 50 * time.Millisecond})
			if errors.Is(err, ErrTimeout) {
				continue // a busy machine: stopped while loading
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := i.Call(context.Background(), "on_event", nil); !errors.Is(err, ErrTimeout) {
				t.Fatal(err)
			}
		}
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := run(3)
	grown := run(40) - before
	t.Logf("grown by %d KiB", grown>>10)
	if grown > 2<<20 {
		t.Fatalf("40 stopped instances left %d KiB", grown>>10)
	}
}
