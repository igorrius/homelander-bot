package domain_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const gateSource = `
export function on_event(e) {
  if (e.type === "action:open") {
    homelander.kv.set("last", e.data);
    homelander.data.set("gates.status", {text: "open"});
    return {text: "Opening", state: "open"};
  }
  if (e.type === "action:status") return "It is " + ((homelander.data.get("gates.status") || {}).value || {text: "closed"}).text;
  if (e.type === "action:broken") throw new Error("controller offline");
  if (e.type === "action:bad") return {nope: 1};
  if (e.type === "action:busy") { while (true) {} }
}`

func gateManifest() domain.ModuleManifest {
	m := manifest("gates", []string{"install"}, []string{"gates.*"}, nil)
	m.Name = map[string]string{"en": "Gates"}
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m.Permissions = []domain.ModuleRolePermission{{Key: "use", Name: label("Use the gates")}}
	m.Actions = []domain.ModuleAction{
		{Name: "open", Label: label("Open"), Permission: "use", Confirm: true, CooldownS: 10},
		{Name: "status", Label: label("Status"), Permission: "use"},
		{Name: "broken", Label: label("Broken"), Permission: "use"},
		{Name: "bad", Label: label("Bad"), Permission: "use"},
		{Name: "busy", Label: label("Busy"), Permission: "use"},
	}
	m.Status = "gates.status"
	return m
}

func TestModuleActionsManifest(t *testing.T) {
	t.Parallel()
	m := gateManifest()
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	if !m.Listens("action:open") || m.Listens("action:fly") {
		t.Error("listens to its actions only")
	}
	bad := gateManifest()
	bad.Actions[0].Permission = "nobody"
	bad.Actions[1].Name = "Open Now"
	bad.Actions[2].Name = "open"
	bad.Actions[3].CooldownS = -1
	bad.Status = "power.state"
	var v *domain.ValidationError
	if err := bad.Validate(nil); !errors.As(err, &v) || v.Fields["actions.0.permission"] != "unknown_permission" ||
		v.Fields["actions.1.name"] != "invalid" || v.Fields["actions.2.name"] != "duplicate" ||
		v.Fields["actions.3.cooldown_s"] != "invalid" || v.Fields["status"] != "not_own" {
		t.Fatalf("err = %v", err)
	}
}

func TestModuleRunAction(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Limits.Timeout = 300 * time.Millisecond
	boss := e.mkUser("+380500000051", admin)
	a := actor(boss)
	install(t, rt, gateManifest(), gateSource)
	users := e.mkRole("gate_users", domain.ModulePermission("gates", "use"))
	alice := e.mkUser("+380500000052")
	bob := e.mkUser("+380500000053")

	// Nobody holds the permission yet: nobody may, and nobody sees the actions.
	if _, err := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Fatalf("before the role is given: %v", err)
	}
	if got, _ := rt.ActionsFor(ctx, alice.ID); len(got) != 0 {
		t.Errorf("actions before the role = %+v", got)
	}
	e.must(e.roles.Assign(ctx, alice.ID, users.ID, nil, a))
	views, err := rt.ActionsFor(ctx, alice.ID)
	if err != nil || len(views) != 5 || views[0].Name != "open" || !views[0].Confirm || views[0].ModuleName["en"] != "Gates" {
		t.Fatalf("alice's actions = %+v, %v", views, err)
	}
	if got, _ := rt.ActionsFor(ctx, bob.ID); len(got) != 0 {
		t.Errorf("bob's actions = %+v", got)
	}

	res, err := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceCabinet)
	if err != nil || !res.OK || res.Text != "Opening" || res.State != "open" {
		t.Fatalf("open = %+v, %v\n%s", res, err, logs(t, rt, "gates"))
	}
	if got := kv(t, e, "gates", "last"); !strings.Contains(got, `"user":`+itoa(alice.ID)) || !strings.Contains(got, `"surface":"cabinet"`) ||
		!strings.Contains(got, `"action":"open"`) {
		t.Errorf("event data = %s", got)
	}
	// The status line comes from the module's status key.
	if views, _ := rt.ActionsFor(ctx, alice.ID); views[0].State != "open" {
		t.Errorf("state = %q", views[0].State)
	}
	if res, _ := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); res.Text != "It is open" || !res.OK {
		t.Errorf("status = %+v", res)
	}
	// The cooldown is per person and action.
	if res, err := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceBot); err != nil || res.Error != "cooldown" || res.Wait != 10 {
		t.Errorf("again at once = %+v, %v", res, err)
	}
	e.clock.Advance(11 * time.Second)
	if res, _ := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceBot); !res.OK {
		t.Errorf("after the cooldown = %+v", res)
	}

	// Failures come back as a result, never pause the module.
	for i := 0; i < 12; i++ {
		if res, err := rt.RunAction(ctx, "gates", "broken", alice.ID, domain.ActionSurfaceBot); err != nil || res.Error != "failed" {
			t.Fatalf("broken = %+v, %v", res, err)
		}
	}
	if res, _ := rt.RunAction(ctx, "gates", "bad", alice.ID, domain.ActionSurfaceBot); res.Error != "failed" {
		t.Errorf("a bad answer = %+v", res)
	}
	if res, _ := rt.RunAction(ctx, "gates", "busy", alice.ID, domain.ActionSurfaceBot); res.Error != "timeout" {
		t.Errorf("busy = %+v", res)
	}
	if res, _ := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !res.OK {
		t.Errorf("after a timeout the module loads again: %+v", res)
	}
	if m, _ := e.r.InstalledModules.Get(ctx, "gates"); m.PausedAt != nil {
		t.Error("failed actions paused the module")
	}
	if l := logs(t, rt, "gates"); !strings.Contains(l, "controller offline") || !strings.Contains(l, "action:open answered") {
		t.Errorf("log:\n%s", l)
	}

	// Without the permission: a stranger, a person whose role was taken off.
	if _, err := rt.RunAction(ctx, "gates", "status", bob.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("bob = %v", err)
	}
	e.must(e.roles.Unassign(ctx, alice.ID, users.ID, a))
	if _, err := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("role taken off = %v", err)
	}
	if _, err := rt.RunAction(ctx, "gates", "fly", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionUnavailable) {
		t.Errorf("no such action = %v", err)
	}
	if _, err := rt.RunAction(ctx, "nope", "open", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionUnavailable) {
		t.Errorf("no such module = %v", err)
	}
}

func TestModuleActionInSandbox(t *testing.T) {
	t.Parallel()
	_, rt := moduleEnv(t)
	m := gateManifest()
	if _, err := rt.SaveDraft(ctx, m, gateSource, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "gates", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{
		{Type: "action:open", Data: raw(`{"action":"open","user":7,"surface":"bot"}`)},
		{Type: "action:bad"},
		{Type: "action:fly"},
	}})
	if err == nil && res.Passed {
		t.Fatalf("an unknown action passed: %+v", res)
	}
	res, err = rt.TestDraft(ctx, "gates", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{
		{Type: "action:open", Data: raw(`{"action":"open","user":7,"surface":"bot"}`)},
		{Type: "action:bad"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Runs[0].Answer == nil || res.Runs[0].Answer.Text != "Opening" || res.Runs[1].Result == "ok" || res.Passed {
		t.Errorf("runs = %+v", res.Runs)
	}
}

// rightsManifest is the gate module declaring open and cameras.view: it listens to button, offers open (to whoever
// holds module:gate.open) and status (to whoever holds module:gate.cameras.view), and records what it gets.
func rightsManifest() domain.ModuleManifest {
	m := gatePermsManifest()
	m.Events = []string{"button"}
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m.Actions = []domain.ModuleAction{
		{Name: "open", Label: label("Open"), Permission: "open"},
		{Name: "status", Label: label("Status"), Permission: "cameras.view"},
	}
	return m
}

// rightsSource keeps each press under press.<its data> and each action's data under its event type.
const rightsSource = `
export function on_event(e) {
  if (e.type === "button") { homelander.kv.set("press." + e.data.data, e.data); return; }
  homelander.kv.set(e.type, e.data);
  return "Done";
}`

// rightsEnv installs the rights gate module; role opener {module:gate.open} is held by H (no premise), Res lives in
// apartment 1 and holds no role, A is an Administrator without a premise. Each has a messenger (801, 802, 803).
func rightsEnv(t *testing.T) (e *env, rt *domain.ModuleRuntime, h, res, a domain.User) {
	t.Helper()
	e, rt = moduleEnv(t)
	e.mkRole("opener", domain.ModulePermission("gate", "open"))
	h = e.mkUser("+380500000801", holding("opener"))
	res = e.mkResident("+380500000802", e.apt(e.house, 1))
	a = e.mkUser("+380500000803", admin)
	e.link(h, "801")
	e.link(res, "802")
	e.link(a, "803")
	install(t, rt, rightsManifest(), rightsSource)
	return e, rt, e.get(h.ID), e.get(res.ID), e.get(a.ID)
}

// eventFields reads the module's record under key as its JSON fields.
func eventFields(t *testing.T, e *env, module, key string) map[string]string {
	t.Helper()
	var f map[string]json.RawMessage
	if err := json.Unmarshal([]byte(kv(t, e, module, key)), &f); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range f {
		out[k] = string(v)
	}
	return out
}

func actionNames(views []domain.ModuleActionView) []string {
	out := []string{}
	for _, v := range views {
		out = append(out, v.Module+"/"+v.Name)
	}
	return out
}

func TestActionByPermission(t *testing.T) {
	t.Parallel()
	e, rt, h, res, a := rightsEnv(t)

	if views, err := rt.ActionsFor(ctx, h.ID); err != nil || !slices.Equal(actionNames(views), []string{"gate/open"}) {
		t.Fatalf("H's actions = %v, %v", actionNames(views), err)
	}
	out, err := rt.RunAction(ctx, "gate", "open", h.ID, domain.ActionSurfaceCabinet)
	if err != nil || !out.OK || out.Text != "Done" {
		t.Fatalf("H opens = %+v, %v\n%s", out, err, logs(t, rt, "gate"))
	}
	if f := eventFields(t, e, "gate", "action:open"); f["permissions"] != `["open"]` || f["resident"] != "false" ||
		f["user"] != itoa(h.ID) || f["surface"] != `"cabinet"` {
		t.Errorf("H's action event = %v", f)
	}

	// A resident without the permission neither sees nor runs it, and the refusal is audited.
	if views, err := rt.ActionsFor(ctx, res.ID); err != nil || len(views) != 0 {
		t.Errorf("Res's actions = %v, %v", actionNames(views), err)
	}
	if _, err := rt.RunAction(ctx, "gate", "open", res.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("Res opens: %v", err)
	}
	calls, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleAction}, Limit: 1})
	if len(calls) != 1 || calls[0].Details["result"] != domain.ActionResultForbidden || calls[0].ActorUserID == nil || *calls[0].ActorUserID != res.ID {
		t.Errorf("refusal audit = %+v", calls)
	}

	// An Administrator holds every module permission.
	if views, err := rt.ActionsFor(ctx, a.ID); err != nil || !slices.Equal(actionNames(views), []string{"gate/open", "gate/status"}) {
		t.Errorf("A's actions = %v, %v", actionNames(views), err)
	}
	if out, err := rt.RunAction(ctx, "gate", "open", a.ID, domain.ActionSurfaceBot); err != nil || !out.OK {
		t.Fatalf("A opens = %+v, %v", out, err)
	}
	if f := eventFields(t, e, "gate", "action:open"); f["permissions"] != `["open","cameras.view"]` || f["resident"] != "false" {
		t.Errorf("A's action event = %v", f)
	}

	// Switched off: nobody sees or runs it.
	if _, err := rt.SetActionsOff(ctx, "gate", []string{"open", "status"}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []domain.User{h, a} {
		if views, _ := rt.ActionsFor(ctx, u.ID); len(views) != 0 {
			t.Errorf("%d's actions while off = %v", u.ID, actionNames(views))
		}
		if _, err := rt.RunAction(ctx, "gate", "open", u.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionUnavailable) {
			t.Errorf("%d opens while off: %v", u.ID, err)
		}
	}
}

// Labels route messages and grant nothing: a resident carrying a label, even their residency status's own, gets no
// action until a role gives them the permission that guards it.
func TestLabelsGrantNoAction(t *testing.T) {
	t.Parallel()
	e, rt, h, res, a := rightsEnv(t)
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	readers, err := ls.Create(ctx, "Status readers", "", actor(a))
	e.must(err)
	e.must(ls.SetLabels(ctx, userT(res), []int64{readers.ID}, actor(a)))
	if views, err := rt.ActionsFor(ctx, res.ID); err != nil || len(views) != 0 {
		t.Errorf("Res's actions by a label = %v, %v", actionNames(views), err)
	}
	if _, err := rt.RunAction(ctx, "gate", "status", res.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("Res's status by a label: %v", err)
	}

	viewers := e.mkRole("viewers", domain.ModulePermission("gate", "cameras.view"))
	e.must(e.roles.Assign(ctx, res.ID, viewers.ID, nil, actor(a)))
	want := map[int64][]string{h.ID: {"gate/open"}, res.ID: {"gate/status"}, a.ID: {"gate/open", "gate/status"}}
	for id, names := range want {
		if views, err := rt.ActionsFor(ctx, id); err != nil || !slices.Equal(actionNames(views), names) {
			t.Errorf("%d's actions = %v, %v; want %v", id, actionNames(views), err, names)
		}
	}
	if out, err := rt.RunAction(ctx, "gate", "status", res.ID, domain.ActionSurfaceBot); err != nil || !out.OK {
		t.Errorf("Res's status = %+v, %v", out, err)
	}
	if f := eventFields(t, e, "gate", "action:status"); f["permissions"] != `["cameras.view"]` || f["resident"] != "true" {
		t.Errorf("Res's status event = %v", f)
	}
	if _, err := rt.RunAction(ctx, "gate", "status", h.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("H's status without cameras.view: %v", err)
	}
}

func TestMenusQueuedWhenActionsChange(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	p := e.mkUser("+380500000811")
	q := e.mkResident("+380500000812", e.apt(e.house, 2))
	e.mkUser("+380500000813") // no messenger: no menu
	e.link(p, "811")
	e.link(q, "812")
	everyone := map[int64]string{p.ID: "811", q.ID: "812"}

	// A module without actions changes no menu.
	install(t, rt, manifest("quiet", []string{"install"}, nil, nil), quietSource)
	if got := e.queued(); len(got) != 0 {
		t.Errorf("a module without actions queued %v", got)
	}
	install(t, rt, rightsManifest(), rightsSource)
	if got := e.queued(); !maps.Equal(got, everyone) {
		t.Errorf("installing actions queued %v, want %v", got, everyone)
	}

	e.clearQueue()
	same := rightsManifest()
	same.Version = "1.0.1"
	install(t, rt, same, rightsSource)
	if got := e.queued(); len(got) != 0 {
		t.Errorf("an upgrade with the same actions queued %v", got)
	}

	// Another guard is another menu: status now needs open.
	guarded := rightsManifest()
	guarded.Version = "1.0.2"
	guarded.Actions[1].Permission = "open"
	install(t, rt, guarded, rightsSource)
	if got := e.queued(); !maps.Equal(got, everyone) {
		t.Errorf("an upgrade changing a guard queued %v, want %v", got, everyone)
	}

	e.clearQueue()
	if _, err := rt.Rollback(ctx, "gate", "1.0.2", domain.Actor{}); err == nil {
		t.Error("rolled back to the current version")
	}
	if _, err := rt.Rollback(ctx, "gate", "1.0.1", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); !maps.Equal(got, everyone) {
		t.Errorf("a rollback changing a guard queued %v, want %v", got, everyone)
	}

	e.clearQueue()
	if _, err := rt.Remove(ctx, "quiet", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); len(got) != 0 {
		t.Errorf("removing a module without actions queued %v", got)
	}
	if _, err := rt.Remove(ctx, "gate", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if got := e.queued(); !maps.Equal(got, everyone) {
		t.Errorf("removing actions queued %v, want %v", got, everyone)
	}
}

// A sandbox test event for a button or an action that does not carry permissions and resident gets [] and false, as
// the module guide promises, so a handler that reads them runs; values the event carries pass through unchanged.
func TestModuleTestEventRights(t *testing.T) {
	t.Parallel()
	_, rt := moduleEnv(t)
	const src = `
export function on_event(e) {
  homelander.kv.set(e.type + "." + e.data.n, {can: e.data.permissions.includes("open"), resident: e.data.resident});
  return "Done";
}`
	if _, err := rt.SaveDraft(ctx, rightsManifest(), src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "gate", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{
		{Type: "button", Data: raw(`{"data":"details","user":7,"n":1}`)},
		{Type: "action:open", Data: raw(`{"action":"open","user":7,"surface":"bot","n":2}`)},
		{Type: "button", Data: raw(`{"data":"details","user":7,"n":3,"permissions":["open"],"resident":true}`)},
		{Type: "action:open", Data: raw(`{"action":"open","user":7,"n":4,"permissions":["open"]}`)},
		{Type: "button"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed {
		t.Fatalf("runs = %+v", res.Runs)
	}
	want := []string{
		`["button.1",{"can":false,"resident":false},null]`,
		`["action:open.2",{"can":false,"resident":false},null]`,
		`["button.3",{"can":true,"resident":true},null]`,
		`["action:open.4",{"can":true,"resident":false},null]`,
		`["button.undefined",{"can":false,"resident":false},null]`,
	}
	if len(res.Actions) != len(want) {
		t.Fatalf("actions = %+v", res.Actions)
	}
	for i, w := range want {
		if got := string(res.Actions[i].Args); got != w {
			t.Errorf("event %d: kv.set%s, want %s", i+1, got, w)
		}
	}
}
