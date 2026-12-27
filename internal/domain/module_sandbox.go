package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Test scenario guards.
const (
	moduleTestEvents   = 30
	moduleTestMaxAfter = 400 * 24 * time.Hour
	moduleTestActions  = 500
)

// ModuleTestEvent is one event of a test scenario.
type ModuleTestEvent struct {
	// Type is an event the manifest listens to: "install", "bus:power.state", …
	Type string `json:"type"`
	// Data is the event's data; install, upgrade and settings.changed get
	// theirs when it is left out.
	Data json.RawMessage `json:"data,omitempty"`
	// After is how long after the previous event (or the start) it comes, as
	// a Go duration ("90s", "5m", "36h"); "" is at once.
	After string `json:"after,omitempty"`
	// HTTP answers this event's http.fetch requests, before the scenario's
	// own answers: a site that answers differently later in the scenario.
	HTTP []ModuleTestHTTP `json:"http,omitempty"`
	// Calls answers this event's modules.call, before the scenario's own answers.
	Calls []ModuleTestCall `json:"calls,omitempty"`
}

// ModuleTestScenario is what module_test runs a draft on.
type ModuleTestScenario struct {
	// Start is the fake clock's time at the first event (default: now).
	Start *time.Time `json:"start,omitempty"`
	// Settings are the module's settings for the test, checked by its schema.
	Settings json.RawMessage   `json:"settings,omitempty"`
	Events   []ModuleTestEvent `json:"events"`
	// HTTP answers the module's http.fetch requests by URL prefix. A GET
	// without one goes out for real; other methods need one.
	HTTP []ModuleTestHTTP `json:"http,omitempty"`
	// Calls answers the module's modules.call. A method without an answer runs for real when its module is installed,
	// and everything it did is undone.
	Calls []ModuleTestCall `json:"calls,omitempty"`
	// Files are files the module keeps for the test (#499): what files.get, files.list and messages with files see.
	Files []ModuleTestFile `json:"files,omitempty"`
}

// ModuleTestResult is what a draft would have done: its runs, the writes and
// publications it asked for (none of them done), its log, metrics and memory.
type ModuleTestResult struct {
	Passed      bool               `json:"passed"`
	Runs        []ModuleTestRun    `json:"runs"`
	Actions     []ModuleTestAction `json:"actions"`
	Log         []ModuleTestLine   `json:"log"`
	Metrics     []ModuleTestMetric `json:"metrics"`
	MemoryBytes int64              `json:"memory_bytes"`
	// KV is what the module kept in its private state by the end of the test, with warnings for what comes
	// near a limit as the community's data grows.
	KV   ModuleTestKV `json:"kv"`
	Hash string       `json:"hash"`
}

// ModuleTestKV sums up a test's private state: its keys, their bytes, the
// largest values and the warnings.
type ModuleTestKV struct {
	Keys     int             `json:"keys"`
	Bytes    int             `json:"bytes"`
	Largest  []ModuleKVEntry `json:"largest,omitempty"` // at most 5, largest first
	Warnings []string        `json:"warnings,omitempty"`
	Limits   ModuleKVLimits  `json:"limits"`
}

// ModuleTestRun is how one event went.
type ModuleTestRun struct {
	Event      int       `json:"event"`
	Type       string    `json:"type"`
	At         time.Time `json:"at"`
	Result     string    `json:"result"` // ok, or an error code: js_error, timeout, load_error, too_large, internal
	Error      string    `json:"error,omitempty"`
	DurationMS float64   `json:"duration_ms"`
	HostCalls  int       `json:"host_calls"`
	// Answer is what an action:<name> or message:<name> event answered: what the resident would see.
	Answer *ModuleActionResult `json:"answer,omitempty"`
	// Page is what a view:, call: or form: event answered, as the core checked it: a page's blocks, or a reply.
	Page any `json:"page,omitempty"`
	// Output is what a method:<name> event returned to the calling module.
	Output any `json:"output,omitempty"`
}

// ModuleTestAction is a host call that would have changed something.
type ModuleTestAction struct {
	Event  int             `json:"event"`
	Call   string          `json:"call"`
	Args   json.RawMessage `json:"args"`
	Result json.RawMessage `json:"result,omitempty"`
}

// ModuleTestLine is a line of the module's log during a test.
type ModuleTestLine struct {
	Event int `json:"event"`
	// Module is the module a call ran, "" for the tested one.
	Module  string          `json:"module,omitempty"`
	Level   string          `json:"level"`
	Message string          `json:"message"`
	Attrs   json.RawMessage `json:"attrs,omitempty"`
}

// ModuleTestMetric is a metric the module reported during a test.
type ModuleTestMetric struct {
	Event  int               `json:"event"`
	Name   string            `json:"name"`
	Kind   string            `json:"kind"` // counter or gauge
	Value  float64           `json:"value"`
	Labels map[string]string `json:"labels,omitempty"`
}

// moduleTest is the state of a test across its events: what the module
// asked to change, its private key-value state and its metrics.
type moduleTest struct {
	event   int
	actions []ModuleTestAction
	kv      map[string]moduleTestKV
	metrics []ModuleTestMetric
	kinds   map[string]bool            // metric name → counter
	series  map[string]map[string]bool // metric name → label sets
	http    []ModuleTestHTTP
	evHTTP  []ModuleTestHTTP     // the current event's own answers, tried first
	calls   []ModuleTestCall     // answers to modules.call
	evCalls []ModuleTestCall     // the current event's own, tried first
	refs    int                  // refs msg.send gave so far
	files   map[int64]StoredFile // the files the scenario says the module keeps
}

type moduleTestKV struct {
	value   json.RawMessage
	expires *time.Time
}

// moduleTestWrites are the host calls a test records; data writes are also
// replayed before the next event, so the module reads what it wrote.
var moduleTestWrites = map[string]bool{"data.set": true, "table.upsert": true, "table.delete": true, "kv.set": true, "bus.publish": true,
	"msg.send": true, "msg.send_premise": true, "msg.dm": true, "msg.reply": true, "msg.delete": true, "msg.edit": true, "msg.pin": true, "msg.unpin": true, "msg.delete_group": true,
	"chat.approve": true, "chat.decline": true, "chat.invite": true, "chat.remove": true, "msg.tag_members": true, "msg.tag_user": true, "vehicles.call": true, "requests.create": true, "requests.comment": true, "requests.transition": true, "http.fetch": true, "http.send": true, "modules.call": true,
	"pages.badge": true, "files.delete": true}

func moduleTestReplayed(call string) bool {
	return call == "data.set" || call == "table.upsert" || call == "table.delete" || strings.HasPrefix(call, "requests.")
}

// errSandbox rolls a test event's transaction back.
var errSandbox = errors.New("module test: roll back")

// record keeps a successful write call of the current event.
func (t *moduleTest) record(call string, args []json.RawMessage, result json.RawMessage) error {
	if !moduleTestWrites[call] {
		return nil
	}
	if len(t.actions) >= moduleTestActions {
		return modrt.Refuse("too_many", "a test records at most %d changes", moduleTestActions)
	}
	b, err := json.Marshal(args)
	if err != nil {
		return err
	}
	if call == "http.fetch" {
		result = fetchSummary(result)
	}
	t.actions = append(t.actions, ModuleTestAction{Event: t.event, Call: call, Args: b, Result: result})
	return nil
}

func (s ModuleTestScenario) check(m ModuleManifest) ([]time.Duration, error) {
	switch {
	case len(s.Events) == 0:
		return nil, &ValidationError{Fields: map[string]string{"events": "required"}}
	case len(s.Events) > moduleTestEvents:
		return nil, &ValidationError{Fields: map[string]string{"events": "too_many"}, Details: map[string]string{"max": strconv.Itoa(moduleTestEvents)}}
	case len(s.Calls) > moduleTestEvents:
		return nil, &ValidationError{Fields: map[string]string{"calls": "too_many"}, Details: map[string]string{"max": strconv.Itoa(moduleTestEvents)}}
	case len(s.HTTP) > moduleTestEvents:
		return nil, &ValidationError{Fields: map[string]string{"http": "too_many"}, Details: map[string]string{"max": strconv.Itoa(moduleTestEvents)}}
	}
	offsets := make([]time.Duration, len(s.Events))
	var at time.Duration
	for i, ev := range s.Events {
		f := "events." + strconv.Itoa(i)
		if !m.Listens(ev.Type) {
			return nil, &ValidationError{Fields: map[string]string{f + ".type": "not_listened"},
				Details: map[string]string{"type": ev.Type}}
		}
		if ev.After != "" {
			d, err := time.ParseDuration(ev.After)
			if err != nil || d < 0 || d > moduleTestMaxAfter {
				return nil, &ValidationError{Fields: map[string]string{f + ".after": "invalid"}}
			}
			at += d
		}
		if len(ev.Data) > 0 && string(ev.Data) != "null" && !json.Valid(ev.Data) {
			return nil, &ValidationError{Fields: map[string]string{f + ".data": "invalid"}}
		}
		if name, ok := strings.CutPrefix(ev.Type, ModuleEventMethod); ok {
			// The core checks a call's input before the module sees it.
			var in struct {
				Input json.RawMessage `json:"input"`
			}
			_ = json.Unmarshal(ev.Data, &in)
			if len(in.Input) == 0 {
				in.Input = json.RawMessage("{}")
			}
			method, _ := m.Method(name)
			if problem := method.Input.CheckPayload(in.Input); problem != "" {
				return nil, &ValidationError{Fields: map[string]string{f + ".data.input": "invalid"}, Details: map[string]string{"problem": problem}}
			}
		}
		offsets[i] = at
	}
	return offsets, nil
}

// eventData is an event's data in a test, filled in for the core's own events. A button or action event always has
// permissions and resident live, so a test event without them gets [] and false (as the module guide says); values
// the event carries pass through unchanged.
func (d ModuleDraft) eventData(ev ModuleTestEvent) json.RawMessage {
	data := json.RawMessage("{}")
	if len(ev.Data) > 0 && string(ev.Data) != "null" {
		data = ev.Data
	} else {
		switch ev.Type {
		case ModuleEventInstall:
			return mustJSON(map[string]any{"version": d.Version})
		case ModuleEventUpgrade:
			return mustJSON(map[string]any{"version": d.Version, "previous": "0.0.0"})
		}
	}
	if strings.HasPrefix(ev.Type, ModuleEventMethod) {
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) != nil || fields == nil {
			return data
		}
		for k, v := range map[string]string{"call": `"test"`, "from": `"test"`, "input": "{}"} {
			if _, given := fields[k]; !given {
				fields[k] = json.RawMessage(v)
			}
		}
		return mustJSON(fields)
	}
	message := strings.HasPrefix(ev.Type, ModuleEventMessage)
	if _, _, page := pageEvent(ev.Type); ev.Type != ModuleEventButton && !strings.HasPrefix(ev.Type, ModuleEventAction) && !page && !message {
		return data
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return data // not an object: the module gets what the test gave
	}
	if message {
		for k, v := range map[string]string{"via": `"forward"`, "text": `""`, "args": `""`, "files": "[]", "messages": "1",
			"author": "null", "at": "null", "place": "null", "message": "null"} {
			if _, given := fields[k]; !given {
				fields[k] = json.RawMessage(v)
			}
		}
		data = mustJSON(fields)
	}
	_, hasPerms := fields["permissions"]
	_, hasResident := fields["resident"]
	if hasPerms && hasResident {
		return data
	}
	if !hasPerms {
		fields["permissions"] = json.RawMessage("[]")
	}
	if !hasResident {
		fields["resident"] = json.RawMessage("false")
	}
	return mustJSON(fields)
}

// TestDraft runs a draft on a scenario of events with a fake clock. Reads see
// the real data space within the manifest; writes, key-value state and
// publications are recorded and never kept: each event runs in a transaction
// that is rolled back, after replaying the data writes of the events before
// it. The summary is kept on the draft for the install proposal.
func (r *ModuleRuntime) TestDraft(ctx context.Context, code string, sc ModuleTestScenario) (ModuleTestResult, error) {
	d, err := r.R.InstalledModules.DraftGet(ctx, code)
	if err != nil {
		return ModuleTestResult{}, err
	}
	offsets, err := sc.check(d.Manifest)
	if err != nil {
		return ModuleTestResult{}, err
	}
	raw := sc.Settings
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	settings, err := d.Manifest.Settings.Normalize(raw)
	if err != nil {
		return ModuleTestResult{}, err
	}
	files, err := testFiles(sc.Files)
	if err != nil {
		return ModuleTestResult{}, &ValidationError{Fields: map[string]string{"files": err.Error()}}
	}
	start := r.Now().UTC().Truncate(time.Second)
	if sc.Start != nil {
		start = sc.Start.UTC()
	}
	var clock atomic.Int64
	clock.Store(start.UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	rng := rand.New(rand.NewPCG(uint64(start.Unix()), 186)) //nolint:gosec // a module's random(), not a secret
	sb := &ModuleRuntime{R: r.R, Now: now, Engine: r.Engine, Data: r.Data, Modules: r.Modules, Log: r.Log,
		Random: rng.Float64, Limits: r.Limits, Notifier: r.Notifier, HTTP: r.httpClient(), Vehicles: r.Vehicles}
	if r.Requests != nil { // its writes roll back with the event, and nobody is told
		q := r.Requests
		sb.Requests = &RequestService{R: q.R, Now: now, Modules: q.Modules, Region: q.Region, Location: q.Location}
	}
	// A new module starts in shadow mode; an update keeps the installed one's.
	shadow, shadowLabels := true, []int64(nil)
	if cur, err := r.R.InstalledModules.Get(ctx, code); err == nil {
		shadow, shadowLabels = cur.Shadow, cur.ShadowLabels
	}
	mod := InstalledModule{Code: d.Code, Version: d.Version, Manifest: d.Manifest, Source: d.Source, Enabled: true,
		Settings: settings, InstalledAt: start, UpdatedAt: start, Shadow: shadow, ShadowLabels: shadowLabels}
	test := &moduleTest{kv: map[string]moduleTestKV{}, kinds: map[string]bool{}, series: map[string]map[string]bool{}, http: sc.HTTP,
		calls: sc.Calls, files: files}
	defer sb.closeAll() // the modules it called
	secrets := d.Manifest.Settings.Secrets(settings)

	var cur atomic.Pointer[moduleRun]
	out := func(level, line string) {
		if run := cur.Load(); run != nil {
			run.log(level, line, nil)
		}
	}
	var inst *modrt.Instance
	defer func() {
		if inst != nil {
			inst.Close()
		}
	}()
	res := ModuleTestResult{Passed: true, Hash: d.Hash, Runs: []ModuleTestRun{}, Actions: []ModuleTestAction{},
		Log: []ModuleTestLine{}, Metrics: []ModuleTestMetric{}}
	for i, ev := range sc.Events {
		at := start.Add(offsets[i])
		clock.Store(at.UnixNano())
		test.event = i
		test.evHTTP, test.evCalls = ev.HTTP, ev.Calls
		run := &moduleRun{rt: sb, mod: mod, id: newRunID(), test: test,
			ev: QueuedModuleEvent{ID: int64(i + 1), Module: code, Kind: ev.Type, Payload: d.eventData(ev), CreatedAt: at}}
		event, err := json.Marshal(map[string]any{"type": ev.Type, "id": run.ev.ID, "at": at.Format(time.RFC3339Nano),
			"attempt": 1, "hops": 0, "data": run.ev.Payload})
		if err != nil {
			return ModuleTestResult{}, err
		}
		kvBefore := maps.Clone(test.kv)
		var answer *ModuleActionResult
		var page, output json.RawMessage
		began := time.Now()
		runErr := r.R.Tx.InTx(context.WithValue(ctx, runKey{}, run), func(ctx context.Context) error {
			if err := sb.replay(ctx, mod, test, start, offsets, &clock); err != nil {
				return err
			}
			clock.Store(at.UnixNano())
			cur.Store(run)
			defer cur.Store(nil)
			if inst == nil || inst.Dead() {
				if inst != nil {
					inst.Close()
				}
				if inst, err = r.Engine.Load(ctx, d.Source, sb.host, out, r.Limits); err != nil {
					inst = nil
					return fmt.Errorf("load: %w", err)
				}
			}
			out, err := inst.Call(ctx, "on_event", event)
			if err != nil {
				return err
			}
			if err := run.broke(); err != nil {
				return err
			}
			if name, ok := strings.CutPrefix(ev.Type, ModuleEventMethod); ok {
				method, _ := d.Manifest.Method(name)
				if output, err = parseMethodAnswer(method, out); err != nil {
					return err
				}
			}
			if strings.HasPrefix(ev.Type, ModuleEventAction) || strings.HasPrefix(ev.Type, ModuleEventMessage) {
				res, ok := parseActionResult(out, d.Manifest)
				if !ok {
					return fmt.Errorf("%s returned %s: an action answers {ok?, text, state?, buttons?}", ev.Type, clip(string(out), 200))
				}
				answer = &res
			} else if kind, name, ok := pageEvent(ev.Type); ok {
				if page, err = parsePageAnswer(kind, name, out, d.Manifest); err != nil {
					return fmt.Errorf("%s: %w", ev.Type, err)
				}
			}
			return errSandbox
		})
		if errors.Is(runErr, errSandbox) {
			runErr = nil
		}
		took := time.Since(began)
		code := errorCode(runErr)
		if (code == "timeout" || code == "internal") && inst != nil {
			inst.Close()
			inst = nil
		}
		rr := ModuleTestRun{Event: i, Type: ev.Type, At: at, Result: "ok", DurationMS: float64(took.Microseconds()) / 1000,
			HostCalls: run.calls, Answer: answer, Page: rawValue(page), Output: rawValue(output)}
		if runErr != nil {
			res.Passed = false
			rr.Result = code
			rr.Error = maskText(runErr.Error(), secrets)
			if code == "timeout" {
				rr.Error = fmt.Sprintf("ran out of time (%s)", r.limits().Timeout)
			}
			// What a failed event asked for never happened: drop it.
			test.kv = kvBefore
			kept := test.actions[:0]
			for _, a := range test.actions {
				if a.Event != i {
					kept = append(kept, a)
				}
			}
			test.actions = kept
		}
		if run.dropped > 0 {
			run.add("warn", fmt.Sprintf("%d more log lines were dropped (at most %d per event)", run.dropped, moduleLogLines), nil)
		}
		res.Runs = append(res.Runs, rr)
		for _, l := range run.logs {
			res.Log = append(res.Log, ModuleTestLine{Event: i, Level: l.Level, Message: l.Message, Attrs: l.Attrs})
		}
		res.Log = append(res.Log, run.callLines(i)...)
	}
	if inst != nil {
		res.MemoryBytes = inst.MemoryBytes()
	}
	for _, a := range test.actions {
		var v any
		_ = json.Unmarshal(a.Args, &v)
		a.Args = mustJSON(maskValue(v, secrets))
		res.Actions = append(res.Actions, a)
	}
	res.Metrics = append(res.Metrics, test.metrics...)
	res.KV = test.kvSummary()
	return res, r.keepTest(ctx, d, res)
}

// callLines are the log lines of the installed modules a test's run called.
func (run *moduleRun) callLines(event int) []ModuleTestLine {
	var out []ModuleTestLine
	for _, c := range run.children {
		if c.err != nil {
			c.run.add("error", c.run.ev.Kind+" failed: "+c.err.Error(), nil)
		}
		for _, l := range c.run.logs {
			out = append(out, ModuleTestLine{Event: event, Module: c.run.mod.Code, Level: l.Level, Message: l.Message, Attrs: l.Attrs})
		}
		out = append(out, c.run.callLines(event)...)
	}
	return out
}

// replay redoes the data writes of the events before the current one in this
// transaction, each at its event's time.
func (r *ModuleRuntime) replay(ctx context.Context, mod InstalledModule, test *moduleTest, start time.Time, offsets []time.Duration, clock *atomic.Int64) error {
	run := &moduleRun{rt: r, mod: mod, ev: QueuedModuleEvent{Module: mod.Code}, replay: true}
	for _, a := range test.actions {
		if !moduleTestReplayed(a.Call) {
			continue
		}
		var args []json.RawMessage
		if err := json.Unmarshal(a.Args, &args); err != nil {
			return err
		}
		clock.Store(start.Add(offsets[a.Event]).UnixNano())
		run.noted = 0 // the limit is per event, and the event kept to it
		if _, err := run.call(ctx, a.Call, args); err != nil {
			return fmt.Errorf("replaying %s of event %d: %w", a.Call, a.Event, err)
		}
	}
	return nil
}

// keepTest stores a test's summary on its draft, unless the draft changed
// while the test ran.
func (r *ModuleRuntime) keepTest(ctx context.Context, d ModuleDraft, res ModuleTestResult) error {
	sum := &ModuleTestSummary{Hash: res.Hash, At: r.Now(), Passed: res.Passed, Runs: make([]ModuleTestRunSummary, 0, len(res.Runs))}
	for _, run := range res.Runs {
		sum.Runs = append(sum.Runs, ModuleTestRunSummary{Type: run.Type, Result: run.Result, Error: run.Error})
	}
	for _, a := range res.Actions {
		if sum.Actions == nil {
			sum.Actions = map[string]int{}
		}
		sum.Actions[a.Call]++
	}
	return r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cur, err := r.R.InstalledModules.DraftGet(ctx, d.Code)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil || cur.Hash != d.Hash {
			return err
		}
		cur.Test = sum
		return r.R.InstalledModules.DraftSave(ctx, cur)
	})
}

// testKV serves kv.get and kv.set of a test from memory.
func (t *moduleTest) kvGet(key string, now time.Time) json.RawMessage {
	v, ok := t.kv[key]
	if !ok || (v.expires != nil && !v.expires.After(now)) {
		return nil
	}
	return v.value
}

// kvList serves kv.list of a test: the keys that have not expired, in key
// order, from prefix and after after, at most limit.
func (t *moduleTest) kvList(prefix, after string, limit int, now time.Time) []ModuleKVEntry {
	keys := make([]string, 0, len(t.kv))
	for k := range t.kv {
		if strings.HasPrefix(k, prefix) && k > after && t.kvGet(k, now) != nil {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) > limit {
		keys = keys[:limit]
	}
	out := make([]ModuleKVEntry, 0, len(keys))
	for _, k := range keys {
		v := t.kv[k]
		out = append(out, ModuleKVEntry{Key: k, Size: len(v.value), ExpiresAt: v.expires})
	}
	return out
}

func (t *moduleTest) kvCount(now time.Time) int {
	n := 0
	for k := range t.kv {
		if t.kvGet(k, now) != nil {
			n++
		}
	}
	return n
}

// kvSummary sums up the test's private state. It warns from half a limit on:
// a test runs on today's data, and a value that holds the whole community
// grows with it.
func (t *moduleTest) kvSummary() ModuleTestKV {
	out := ModuleTestKV{Keys: len(t.kv), Limits: ModuleKVLimitsNow()}
	all := make([]ModuleKVEntry, 0, len(t.kv))
	for k, v := range t.kv {
		out.Bytes += len(v.value)
		all = append(all, ModuleKVEntry{Key: k, Size: len(v.value), ExpiresAt: v.expires})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Size != all[j].Size {
			return all[i].Size > all[j].Size
		}
		return all[i].Key < all[j].Key
	})
	for _, e := range all {
		if msg := kvNearLimit(e.Key, e.Size, 0, moduleTestWarnShare); msg != "" {
			out.Warnings = append(out.Warnings, msg)
		}
	}
	if msg := kvNearLimit("", 0, out.Keys, moduleTestWarnShare); msg != "" {
		out.Warnings = append(out.Warnings, msg)
	}
	if len(all) > 5 {
		all = all[:5]
	}
	out.Largest = all
	return out
}

// metric checks and keeps a metric the module reported in a test, under the
// same caps as a running module.
func (t *moduleTest) metric(name string, counter bool, series string, value float64, labels map[string]string) error {
	was, seen := t.kinds[name]
	switch {
	case !seen && len(t.kinds) >= moduleMetricNames:
		return modrt.Refuse("too_many", "a module has at most %d metrics", moduleMetricNames)
	case seen && was != counter:
		return modrt.Refuse("invalid", "%s was a %s", name, map[bool]string{true: "counter", false: "gauge"}[was])
	}
	t.kinds[name] = counter
	if t.series[name] == nil {
		t.series[name] = map[string]bool{}
	}
	if !t.series[name][series] {
		if len(t.series[name]) >= moduleMetricSeries {
			return modrt.Refuse("too_many", "%s has at most %d label sets", name, moduleMetricSeries)
		}
		t.series[name][series] = true
	}
	kind := "gauge"
	if counter {
		kind = "counter"
	}
	t.metrics = append(t.metrics, ModuleTestMetric{Event: t.event, Name: name, Kind: kind, Value: value, Labels: labels})
	return nil
}

// rawValue decodes a JSON answer for a report whose schema needs an object, not bytes; nothing stays nil.
func rawValue(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil
	}
	return v
}
