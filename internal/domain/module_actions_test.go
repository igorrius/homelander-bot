package domain_test

import (
	"errors"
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
	m.Settings = domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
		{Key: "users", Type: domain.SettingAccess, Label: map[string]string{"en": "Who may open"}},
	}}
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m.Actions = []domain.ModuleAction{
		{Name: "open", Label: label("Open"), Access: "users", Confirm: true, CooldownS: 10},
		{Name: "status", Label: label("Status"), Access: "users"},
		{Name: "broken", Label: label("Broken"), Access: "users"},
		{Name: "bad", Label: label("Bad"), Access: "users"},
		{Name: "busy", Label: label("Busy"), Access: "users"},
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
	bad.Actions[0].Access = "nobody"
	bad.Actions[1].Name = "Open Now"
	bad.Actions[2].Name = "open"
	bad.Actions[3].CooldownS = -1
	bad.Status = "power.state"
	var v *domain.ValidationError
	if err := bad.Validate(nil); !errors.As(err, &v) || v.Fields["actions.0.access"] != "no_access_setting" ||
		v.Fields["actions.1.name"] != "invalid" || v.Fields["actions.2.name"] != "duplicate" ||
		v.Fields["actions.3.cooldown_s"] != "invalid" || v.Fields["status"] != "not_own" {
		t.Fatalf("err = %v", err)
	}
}

func TestModuleRunAction(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Limits.Timeout = 300 * time.Millisecond
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	boss := e.mkUser("+380500000051", admin)
	a := actor(boss)
	gate, err := ls.Create(ctx, "Barrier users", "", a)
	e.must(err)
	install(t, rt, gateManifest(), gateSource)
	alice := e.mkUser("+380500000052")
	bob := e.mkUser("+380500000053")
	e.must(ls.SetLabels(ctx, userT(alice), []int64{gate.ID}, a))

	// Nobody chosen yet: nobody may, and nobody sees the actions.
	if _, err := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Fatalf("before access is chosen: %v", err)
	}
	if got, _ := rt.ActionsFor(ctx, alice.ID); len(got) != 0 {
		t.Errorf("actions before access = %+v", got)
	}
	if _, err := rt.SaveSettings(ctx, "gates", raw(`{"users":[`+itoa(gate.ID)+`]}`), a); err != nil {
		t.Fatal(err)
	}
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

	// Without access by any route: a stranger, a person whose label was taken off, a disabled person.
	if _, err := rt.RunAction(ctx, "gates", "status", bob.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("bob = %v", err)
	}
	e.must(ls.SetLabels(ctx, userT(alice), nil, a))
	if _, err := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("label taken off = %v", err)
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
