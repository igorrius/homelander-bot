package domain_test

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// liftSource opens a request when a lift stops and closes it when the lift is back.
const liftSource = `
const tryIt = (f) => { try { f(); return "ok"; } catch (err) { return err.code; } };
export function on_event(e) {
  const { requests, kv } = homelander;
  if (e.type.startsWith("bus:request.")) {
    kv.set("heard", (kv.get("heard") || []).concat([e.type.slice(12) + ":" + e.data.payload.id]));
    return;
  }
  const v = e.data.payload;
  if (v.state === "off") {
    kv.set("made", requests.create({category: v.cat, title: "Lift 3 has stopped", text: "No signal", place: {house: v.house}, key: "lift:3"}));
  } else if (v.state === "on") {
    const r = requests.get("lift:3");
    requests.comment(r.id, "It runs again", {public: true});
    requests.comment(r.id, "Down for 5 minutes");
    kv.set("moved", requests.transition(r.id, "lift-ok", {text: "Closed by the lift"}));
    kv.set("after", requests.get(r.id));
    kv.set("gone", requests.get("lift:3") === null);
  } else {
    kv.set("tried", [
      tryIt(() => requests.create({category: v.cat + 1, title: "x"})),
      tryIt(() => requests.create({category: v.cat, title: ""})),
      tryIt(() => requests.create({category: v.cat, title: "x", place: {house: v.house, premise: 1}})),
      tryIt(() => requests.create({category: v.cat, title: "x", key: "a b"})),
      tryIt(() => requests.get(v.foreign)),
      tryIt(() => requests.transition(v.foreign, "accept", {text: "x"})),
      tryIt(() => requests.transition(v.foreign, "nope")),
      tryIt(() => requests.transition(v.foreign, "lift-ok")),
      tryIt(() => requests.comment(v.foreign, " ")),
      tryIt(() => { for (let i = 0; i < 30; i++) requests.comment(v.foreign, "n" + i); }),
    ]);
  }
}`

type liftEnv struct {
	*reqEnv
	rt *domain.ModuleRuntime
	m  domain.ModuleManifest
}

func newLiftEnv(t *testing.T) *liftEnv {
	t.Helper()
	r := newReqEnv(t)
	r.data.Modules = r.mods
	rt := &domain.ModuleRuntime{R: r.r, Now: r.clock.Now, Engine: testEngine(), Data: r.data, Modules: r.mods, Requests: r.svc,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Random: func() float64 { return 0.25 }}
	r.mods.Installed = rt.Reserved
	r.svc.Events = rt.OnCoreEvent
	g := domain.BasicProcess // and modules may close what they reported
	g.Edges = append(append([]domain.ProcessEdge{}, g.Edges...), domain.ProcessEdge{ID: "lift-ok", From: "*", To: "closed",
		Label: map[string]string{"en": "Works again"}, Who: []string{domain.WhoModule}, Require: []domain.ProcessField{
			{Key: "result", Type: domain.PFieldTextarea, Required: true, Public: true, Label: map[string]string{"en": "Result"}}}})
	if _, problems, err := r.svc.SaveProcessDraft(ctx, "basic", nil, g, domain.Actor{}); err != nil || len(problems) > 0 {
		t.Fatal(err, problems)
	}
	if _, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	m := manifest("lifts", []string{"bus:lift.state"}, []string{"lifts.*"}, nil)
	m.Requests.Categories = []int64{r.cat.ID}
	return &liftEnv{reqEnv: r, rt: rt, m: m}
}

// signal sends the module a lift's state and lets it act.
func (l *liftEnv) signal(state string, foreign int64) {
	l.t.Helper()
	l.rt.OnCoreEvent(ctx, "lift.state", map[string]any{"state": state, "cat": l.cat.ID, "house": l.house.ID, "foreign": foreign})
	drain(l.t, l.rt)
}

func (l *liftEnv) live(m domain.ModuleManifest) {
	l.t.Helper()
	install(l.t, l.rt, m, liftSource)
	if _, err := l.rt.SetShadow(ctx, m.Code, false, domain.Actor{}); err != nil {
		l.t.Fatal(err)
	}
}

func (l *liftEnv) all() []domain.Request {
	l.t.Helper()
	list, _, err := l.svc.List(ctx, l.dispatcher, domain.RequestQuery{}, false)
	if err != nil {
		l.t.Fatal(err)
	}
	out := make([]domain.Request, 0, len(list))
	for _, x := range list {
		out = append(out, x.Request)
	}
	return out
}

func TestModuleManifestRequests(t *testing.T) {
	t.Parallel()
	m := manifest("lifts", []string{"bus:request.created"}, []string{"lifts.*"}, nil)
	m.Requests.Categories = []int64{3}
	var v *domain.ValidationError
	if err := m.Validate(nil); !errors.As(err, &v) || v.Fields["events.0"] != "needs_requests_read" {
		t.Fatalf("err = %v", err)
	}
	m.Requests.Read = true
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	m.Requests.Categories = []int64{3, 3}
	if err := m.Validate(nil); !errors.As(err, &v) || v.Fields["requests.categories"] != "invalid" {
		t.Fatalf("err = %v", err)
	}
	m.Requests.Categories, m.Code = nil, "request"
	if err := m.Validate(nil); !errors.As(err, &v) || v.Fields["code"] != "reserved" {
		t.Fatalf("code request = %v", err)
	}
}

func TestModuleOpensAndClosesARequest(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	l.live(l.m)
	l.signal("off", 0)
	if got := kv(t, l.env, "lifts", "made"); !strings.Contains(got, `"created":true`) {
		t.Fatalf("made = %s", got)
	}
	l.signal("off", 0) // the signal repeats
	if got := kv(t, l.env, "lifts", "made"); !strings.Contains(got, `"created":false`) {
		t.Fatalf("made again = %s", got)
	}
	list := l.all()
	if len(list) != 1 {
		t.Fatalf("%d requests", len(list))
	}
	req := list[0]
	if req.AuthorModule != "lifts" || req.AuthorUserID != nil || req.Source != domain.RequestSourceModule ||
		req.HouseID == nil || *req.HouseID != l.house.ID || req.UrgencyID != l.normal.ID {
		t.Fatalf("request = %+v", req)
	}
	l.signal("on", 0)
	if got := kv(t, l.env, "lifts", "moved"); got != `{"open":false,"state":"closed"}` {
		t.Errorf("moved = %s", got)
	}
	got := kv(t, l.env, "lifts", "after")
	if !strings.Contains(got, `"own":true`) || !strings.Contains(got, "Closed by the lift") || strings.Contains(got, "Down for 5 minutes") {
		t.Errorf("after = %s", got)
	}
	if got := kv(t, l.env, "lifts", "gone"); got != "true" {
		t.Errorf("the key still finds a closed request: %s", got)
	}
	for _, e := range l.view(l.dispatcher, req.ID).Entries {
		if e.AuthorModule != "lifts" {
			t.Errorf("entry %s has no module author: %+v", e.Kind, e)
		}
	}
	l.signal("off", 0) // stopped again: a new one
	if n := len(l.all()); n != 2 {
		t.Errorf("%d requests after the second stop", n)
	}
}

func TestModuleRequestFollowsTheMainOne(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	l.live(l.m)
	l.signal("off", 0)
	own := l.all()[0]
	main := l.file(l.a, domain.NewRequest{Title: "The lift does not go"})
	if _, err := l.svc.Merge(ctx, l.dispatcher, own.ID, main.Number, actor(l.dispatcher)); err != nil {
		t.Fatal(err)
	}
	l.signal("off", 0)
	if got := kv(t, l.env, "lifts", "made"); !strings.Contains(got, `"id":`+itoa(main.ID)) || !strings.Contains(got, `"created":false`) {
		t.Fatalf("made = %s, main %d", got, main.ID)
	}
}

func TestModuleRequestRefusals(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	l.live(l.m)
	foreign := l.file(l.a, domain.NewRequest{})
	l.signal("odd", foreign.ID)
	want := `["forbidden","invalid","invalid","invalid","forbidden","forbidden","conflict","invalid","invalid","too_many"]`
	if got := kv(t, l.env, "lifts", "tried"); got != want {
		t.Errorf("tried = %s\nwant    %s", got, want)
	}
	if n := len(l.all()); n != 1 {
		t.Errorf("%d requests", n)
	}
}

func TestModuleHearsRequests(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	topics := []string{"bus:request.created", "bus:request.transitioned", "bus:request.closed"}
	l.m.Events = append(l.m.Events, topics...)
	l.m.Requests.Read = true
	l.live(l.m)
	watch := manifest("watch", topics, []string{"watch.*"}, nil)
	watch.Requests.Read = true
	l.live(watch)
	theirs := l.file(l.a, domain.NewRequest{})
	drain(t, l.rt)
	l.signal("off", 0)
	l.signal("on", 0)
	if got, want := kv(t, l.env, "lifts", "heard"), `["created:`+itoa(theirs.ID)+`"]`; got != want {
		t.Errorf("the module heard its own steps: %s, want %s", got, want)
	}
	got := kv(t, l.env, "watch", "heard")
	for _, w := range []string{"created", "transitioned", "closed"} {
		if !strings.Contains(got, w) {
			t.Errorf("another module missed %s: %s", w, got)
		}
	}
}

func TestModuleRequestsInShadowAndTest(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	if _, err := l.rt.SaveDraft(ctx, l.m, liftSource, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	ev := func(state string) domain.ModuleTestEvent {
		return domain.ModuleTestEvent{Type: "bus:lift.state", Data: []byte(`{"topic":"lift.state","payload":{"state":"` + state + `","cat":` +
			itoa(l.cat.ID) + `,"house":` + itoa(l.house.ID) + `}}`)}
	}
	res, err := l.rt.TestDraft(ctx, "lifts", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{ev("off"), ev("off"), ev("on")}})
	if err != nil || !res.Passed {
		t.Fatalf("test: %v %+v", err, res)
	}
	calls := map[string]int{}
	for _, a := range res.Actions {
		calls[a.Call]++
	}
	if calls["requests.create"] != 2 || calls["requests.comment"] != 2 || calls["requests.transition"] != 1 {
		t.Errorf("actions = %v", calls)
	}
	if n := len(l.all()); n != 0 {
		t.Fatalf("a test left %d requests", n)
	}
	install(t, l.rt, l.m, liftSource) // a new module starts in shadow mode
	l.signal("off", 0)
	if got := kv(t, l.env, "lifts", "made"); !strings.Contains(got, `"shadow":true`) {
		t.Errorf("made = %s", got)
	}
	if n := len(l.all()); n != 0 {
		t.Errorf("shadow mode opened %d requests", n)
	}
}
