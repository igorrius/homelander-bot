package domain_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/modrt"
)

// TestModuleDraftTestTimeout: an event that runs out of time fails alone;
// the next event gets a fresh instance, and the draft keeps a failed test.
func TestModuleDraftTestTimeout(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Limits = modrt.Limits{Timeout: 200 * time.Millisecond}
	m := manifest("loop", []string{"install", "settings.changed"}, []string{"loop.*"}, nil)
	if _, err := rt.SaveDraft(ctx, m, `
let n = 0;
export function on_event(e) {
  n++;
  if (e.type === "install") while (true) {}
  homelander.data.set("loop.n", n);
}`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "loop", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{
		{Type: "install"}, {Type: "settings.changed", After: "1m"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || res.Runs[0].Result != "timeout" || res.Runs[1].Result != "ok" {
		t.Fatalf("runs = %+v", res.Runs)
	}
	// The second event ran in a new instance: its counter started again.
	if len(res.Actions) != 1 || string(res.Actions[0].Args) != `["loop.n",1,null]` {
		t.Errorf("actions = %+v", res.Actions)
	}
	d, err := rt.Draft(ctx, "loop")
	if err != nil || d.Test == nil || d.Test.Passed || d.Test.Hash != d.Hash || d.Test.Runs[0].Result != "timeout" {
		t.Fatalf("draft test = %+v, %v", d.Test, err)
	}
	if _, err := e.r.Data.GetByKey(ctx, "loop.n"); err == nil {
		t.Error("a test wrote to the data space")
	}
	// A scenario is checked before anything runs.
	for _, sc := range []domain.ModuleTestScenario{
		{},
		{Events: []domain.ModuleTestEvent{{Type: "install", After: "-1s"}}},
		{Events: []domain.ModuleTestEvent{{Type: "install", Data: json.RawMessage(`{`)}}},
	} {
		if _, err := rt.TestDraft(ctx, "loop", sc); err == nil || !strings.Contains(err.Error(), "validation") {
			t.Errorf("%+v: %v", sc, err)
		}
	}
}

// TestModuleDraftTestKV: a test sums up the module's private state and warns
// from half a limit on; the log warns from 80% on, before kv.set refuses.
func TestModuleDraftTestKV(t *testing.T) {
	t.Parallel()
	_, rt := moduleEnv(t)
	m := manifest("big", []string{"install", "settings.changed"}, nil, nil)
	if _, err := rt.SaveDraft(ctx, m, `
export function on_event(e) {
  homelander.kv.set("small", 1);
  homelander.kv.set("all", "x".repeat(e.type === "install" ? 40000 : 56000));
}`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "big", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{{Type: "install"}}})
	if err != nil || !res.Passed {
		t.Fatalf("test = %+v, %v", res, err)
	}
	kv := res.KV
	if kv.Keys != 2 || len(kv.Largest) != 2 || kv.Largest[0].Key != "all" || kv.Largest[0].Size != 40002 ||
		kv.Limits.MaxValue != 64<<10 || len(kv.Warnings) != 1 || !strings.Contains(kv.Warnings[0], `kv "all" is 39.1 KiB of the 64 KiB`) {
		t.Errorf("kv = %+v", kv)
	}
	for _, l := range res.Log {
		if l.Level == "warn" {
			t.Errorf("warned below 80%%: %+v", l)
		}
	}
	res, err = rt.TestDraft(ctx, "big", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{{Type: "install"}, {Type: "settings.changed"}}})
	if err != nil || !res.Passed {
		t.Fatalf("test = %+v, %v", res, err)
	}
	var warned bool
	for _, l := range res.Log {
		warned = warned || (l.Event == 1 && l.Level == "warn" && strings.Contains(l.Message, `kv "all"`))
	}
	if !warned {
		t.Errorf("no warning at 56 KB: %+v", res.Log)
	}
}

// TestModuleDraftTestKVList: kv.list gives the module its own keys that have
// not expired, in key order, by prefix and page by page, without values.
func TestModuleDraftTestKVList(t *testing.T) {
	t.Parallel()
	_, rt := moduleEnv(t)
	m := manifest("lister", []string{"install", "settings.changed"}, nil, nil)
	if _, err := rt.SaveDraft(ctx, m, `
export function on_event(e) {
  const kv = homelander.kv;
  if (e.type === "install") {
    kv.set("seen.3", true, 60);
    kv.set("seen.1", true);
    kv.set("seen.2", true, 3600);
    kv.set("state", {n: 1});
    return;
  }
  const first = kv.list({prefix: "seen.", limit: 1});
  const rest = kv.list({prefix: "seen.", after: first.next});
  const bad = [];
  for (const o of [{limit: 0.5}, {limit: 501}, {limit: -1}, {prefix: "x".repeat(201)}]) {
    try { kv.list(o); } catch (err) { bad.push(err.code); }
  }
  kv.set("got", {
    first: first.keys.map((k) => k.key + ":" + (k.expires_at ? "ttl" : "none")),
    next: first.next, rest: rest.keys.map((k) => k.key), restNext: rest.next,
    all: kv.list().keys.length, size: first.keys[0].size, bad,
  });
}`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "lister", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{
		{Type: "install"}, {Type: "settings.changed", After: "5m"}}})
	if err != nil || !res.Passed {
		t.Fatalf("test = %+v, %v", res, err)
	}
	var got string
	for _, a := range res.Actions {
		var args []json.RawMessage
		if a.Call == "kv.set" && json.Unmarshal(a.Args, &args) == nil && string(args[0]) == `"got"` {
			got = string(args[1])
		}
	}
	// seen.3 expired after 60 s; seen.1 has no TTL.
	want := `{"all":3,"bad":["invalid","invalid","invalid","invalid"],"first":["seen.1:none"],"next":"seen.1","rest":["seen.2"],"restNext":null,"size":4}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
