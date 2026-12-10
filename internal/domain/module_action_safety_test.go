package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func TestModuleActionSafety(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	en := func(_ ctxT) string { return "en" }
	rt.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en}
	rt.I18n, rt.DefaultLocale = tr, en
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	boss := e.mkUser("+380500000061", admin)
	e.link(boss, "661")
	a := actor(boss)
	gate, err := ls.Create(ctx, "Barrier users", "", a)
	e.must(err)
	install(t, rt, gateManifest(), gateSource)
	alice := e.mkUser("+380500000062")
	bob := e.mkUser("+380500000063")
	e.must(ls.SetLabels(ctx, userT(alice), []int64{gate.ID}, a))
	e.must(ls.SetLabels(ctx, userT(bob), []int64{gate.ID}, a))
	if _, err := rt.SaveSettings(ctx, "gates", raw(`{"users":[`+itoa(gate.ID)+`]}`), a); err != nil {
		t.Fatal(err)
	}
	names := func(userID int64) string {
		t.Helper()
		views, err := rt.ActionsFor(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, v := range views {
			out = append(out, v.Name)
		}
		return strings.Join(out, ",")
	}

	// Switching one action off hides it and refuses it; the others keep working.
	var v *domain.ValidationError
	if _, err := rt.SetActionsOff(ctx, "gates", []string{"fly"}, a); !errors.As(err, &v) || v.Fields["off"] != "unknown_action" {
		t.Fatalf("unknown action = %v", err)
	}
	m, err := rt.SetActionsOff(ctx, "gates", []string{"status", "status"}, a)
	if err != nil || len(m.ActionsOff) != 1 || !m.ActionOff("status") || m.ActionOff("open") {
		t.Fatalf("off = %+v, %v", m.ActionsOff, err)
	}
	if got, _ := e.r.InstalledModules.Get(ctx, "gates"); !got.ActionOff("status") {
		t.Errorf("stored = %+v", got.ActionsOff)
	}
	if got := names(alice.ID); got != "open,broken,bad,busy" {
		t.Errorf("actions with status off = %s", got)
	}
	if _, err := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionUnavailable) {
		t.Errorf("a switched off action = %v", err)
	}
	if res, _ := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceCabinet); !res.OK {
		t.Errorf("open with status off = %+v", res)
	}
	// All of them at once, then all back on.
	if m, err := rt.SetActionsOff(ctx, "gates", []string{"open", "*"}, a); err != nil || strings.Join(m.ActionsOff, ",") != "*" {
		t.Fatalf("all off = %+v, %v", m.ActionsOff, err)
	}
	if got := names(alice.ID); got != "" {
		t.Errorf("actions with all off = %s", got)
	}
	if _, err := rt.RunAction(ctx, "gates", "bad", alice.ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionUnavailable) {
		t.Errorf("all off = %v", err)
	}
	if m, err := rt.SetActionsOff(ctx, "gates", nil, a); err != nil || len(m.ActionsOff) != 0 {
		t.Fatalf("all on = %+v, %v", m.ActionsOff, err)
	}
	if got := names(alice.ID); got != "open,status,broken,bad,busy" {
		t.Errorf("actions back on = %s", got)
	}
	switches, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleActionsOff}})
	if len(switches) != 3 || switches[0].ActorUserID == nil || *switches[0].ActorUserID != boss.ID {
		t.Errorf("switch audit = %+v", switches)
	}

	// Too soon by the action's cooldown, then the core's limit per person.
	if res, _ := rt.RunAction(ctx, "gates", "open", alice.ID, domain.ActionSurfaceBot); res.Error != "cooldown" {
		t.Errorf("cooldown = %+v", res)
	}
	for i := 0; i < 19; i++ { // one call so far counts: the open above
		if res, _ := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !res.OK {
			t.Fatalf("call %d = %+v", i, res)
		}
	}
	if res, err := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); err != nil || res.Error != "limited" {
		t.Fatalf("over the person's limit = %+v, %v", res, err)
	}
	if res, _ := rt.RunAction(ctx, "gates", "status", bob.ID, domain.ActionSurfaceBot); !res.OK {
		t.Errorf("another person is not limited = %+v", res)
	}
	e.clock.Advance(61 * time.Second)
	if res, _ := rt.RunAction(ctx, "gates", "status", alice.ID, domain.ActionSurfaceBot); !res.OK {
		t.Errorf("a minute later = %+v", res)
	}

	// An action failing again and again: the admins hear once, at the fifth failure in a row.
	origin := domain.ModulesOrigin(boss.ID)
	for i := 0; i < 4; i++ {
		_, _ = rt.RunAction(ctx, "gates", "broken", bob.ID, domain.ActionSurfaceBot)
	}
	if got := outbox(t, e, origin); len(got) != 0 {
		t.Fatalf("told after 4 failures: %+v", got)
	}
	for i := 0; i < 6; i++ {
		_, _ = rt.RunAction(ctx, "gates", "broken", bob.ID, domain.ActionSurfaceBot)
	}
	got := outbox(t, e, origin)
	if len(got) != 1 || !strings.Contains(got[0].Msg.Text, "Broken") || !strings.Contains(got[0].Msg.Text, "Gates") || !strings.Contains(got[0].Msg.Text, "5 times") {
		t.Fatalf("failure alert = %+v", got)
	}

	// Every call is in the audit log, as the person, with its surface and result; refusals too.
	if _, err := rt.RunAction(ctx, "gates", "status", e.mkUser("+380500000064").ID, domain.ActionSurfaceBot); !errors.Is(err, domain.ErrActionForbidden) {
		t.Fatalf("stranger = %v", err)
	}
	calls, total, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ModuleTarget("gates"), Actions: []string{domain.ActModuleAction}, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if total != 37 {
		t.Errorf("calls in the audit log = %d", total)
	}
	results := map[string]int{}
	for _, c := range calls {
		results[c.Details["result"].(string)]++
		if c.ActorUserID == nil || c.Details["action"] == "" || c.Details["surface"] == "" {
			t.Errorf("call entry = %+v", c)
		}
	}
	want := map[string]int{"ok": 22, "off": 2, "cooldown": 1, "limited": 1, "failed": 10, "forbidden": 1}
	for k, n := range want {
		if results[k] != n {
			t.Errorf("results = %v, want %v", results, want)
			break
		}
	}
}
