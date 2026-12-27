package domain_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/domain"

	"context"
	"io"
	"log/slog"
)

// chainText shows a chain as an indented tree: module, event, state and what it did.
func chainText(c domain.ModuleTrace) string {
	depth := map[string]int{}
	var b strings.Builder
	b.WriteString(c.State + "\n")
	for _, s := range c.Steps {
		d := 0
		if s.Parent != "" {
			d = depth[s.Parent] + 1
		}
		depth[s.Step] = d
		fmt.Fprintf(&b, "%s%s %s %s x%d", strings.Repeat("  ", d), s.Module, s.Kind, s.State, s.Attempts)
		for _, x := range s.Did {
			fmt.Fprintf(&b, " [%s %s %d]", x.Call, x.On, x.Times)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func traces(t *testing.T, rt *domain.ModuleRuntime, f domain.ModuleTraceFilter) []domain.ModuleTrace {
	t.Helper()
	out, _, err := rt.Traces(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestModuleTraceFollowsAnEventAcrossModules(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	b := bus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { b.Close(context.Background()) })
	changes := make(chan domain.DataChanged, 16)
	bus.Subscribe(b, "test", func(_ context.Context, c domain.DataChanged) { changes <- c })
	e.data.Bus = b

	install(t, rt, manifest("source", []string{"data.changed:house.*"}, []string{"source.*"}, []string{"house.*"}, "source.low"), `
export function on_event() {
  homelander.data.set("source.level", 5);
  homelander.bus.publish("source.low", {});
}`)
	install(t, rt, manifest("good", []string{"bus:source.low"}, []string{"good.*"}, nil), `
export function on_event() {
  homelander.table.upsert("good.rows", [{cells: {n: 1}}], {columns: [{name: "n", type: "number"}]});
  homelander.table.upsert("good.rows", [{cells: {n: 2}}]);
}`)
	install(t, rt, manifest("bad", []string{"bus:source.low"}, []string{"bad.*"}, nil), `
export function on_event() {
  homelander.data.set("bad.x", 1);
  throw new Error("no answer for jane@example.com");
}`)
	install(t, rt, manifest("reader", []string{"data.changed:source.*"}, []string{"reader.*"}, []string{"source.*"}), `
export function on_event() {}`)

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
	if _, err := e.data.Create(ctx, textValue("house.address"), e.dataAdmin()); err != nil {
		t.Fatal(err)
	}
	rt.OnDataChanged(ctx, next())
	drain(t, rt)
	rt.OnDataChanged(ctx, next()) // source.level, or good.rows first: either stays in the chain
	drain(t, rt)

	got := traces(t, rt, domain.ModuleTraceFilter{})
	if len(got) != 1 {
		t.Fatalf("%d chains, want 1", len(got))
	}
	want := `retrying
source data.changed:house.address ok x1 [data.set source.level 1] [bus.publish source.low 1]
  bad bus:source.low retrying x1
  good bus:source.low ok x1 [table.upsert good.rows 2]
  reader data.changed:source.level ok x1
`
	if s := chainText(got[0]); s != want {
		t.Errorf("chain:\n%swant:\n%s", s, want)
	}
	for range 3 {
		e.clock.t = e.clock.t.Add(3 * time.Minute)
		drain(t, rt)
	}
	got = traces(t, rt, domain.ModuleTraceFilter{Module: "good", Failed: true})
	if len(got) != 1 || got[0].State != domain.TraceFailed || len(got[0].Steps) != 4 {
		t.Fatalf("after the retries: %+v", got)
	}
	if s := got[0].Steps[1]; s.Attempts != 4 || !strings.Contains(s.Error, "no answer") || strings.Contains(s.Error, "jane") {
		t.Errorf("the failed step = %+v", s)
	}
	if one := traces(t, rt, domain.ModuleTraceFilter{Trace: got[0].Trace}); len(one) != 1 {
		t.Errorf("%d chains by trace", len(one))
	}
	if older := traces(t, rt, domain.ModuleTraceFilter{Before: got[0].ID}); len(older) != 0 {
		t.Errorf("%d older chains", len(older))
	}

	e.clock.t = e.clock.t.Add(8 * 24 * time.Hour)
	if err := rt.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if left := traces(t, rt, domain.ModuleTraceFilter{}); len(left) != 0 {
		t.Errorf("%d chains after a week", len(left))
	}
}

func TestModuleTraceRetriedAndStopped(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	install(t, rt, manifest("flaky", []string{"install"}, []string{"flaky.*"}, nil), `
export function on_event(e) { if (e.attempt < 2) throw new Error("later"); }`)
	install(t, rt, manifest("broken", []string{"install"}, []string{"broken.*"}, nil), `
export function on_event() { throw new Error("always"); }`)
	drain(t, rt)
	e.clock.t = e.clock.t.Add(6 * time.Second)
	drain(t, rt)
	if _, err := rt.SetEnabled(ctx, "broken", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	state := map[string]string{}
	for _, c := range traces(t, rt, domain.ModuleTraceFilter{}) {
		state[c.Steps[0].Module] = c.State
	}
	if state["flaky"] != domain.TraceRetried || state["broken"] != domain.TraceFailed {
		t.Errorf("states = %v", state)
	}
}
