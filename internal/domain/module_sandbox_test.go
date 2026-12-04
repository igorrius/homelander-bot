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
