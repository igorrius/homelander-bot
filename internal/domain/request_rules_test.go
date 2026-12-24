package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (l *liftEnv) liftRule() domain.RequestRule {
	is := func(f, v string) []domain.RuleCondition {
		return []domain.RuleCondition{{Field: f, Op: domain.CondEq, Value: v}}
	}
	return domain.RequestRule{Name: "Lifts", Enabled: true, Topic: "telemetry.state_changed", Only: is("kind", "lift"),
		When: is("state", "off"), Hold: 10, Key: "lift:{{id}}", CategoryID: l.cat.ID, Title: "Lift {{ id }} has stopped",
		Place: domain.RulePlace{Scope: domain.RequestScopeHouse, From: "at.house"}, Until: is("state", "on"), UntilText: "Lift {{id}} runs again"}
}

func (l *liftEnv) rule(x domain.RequestRule) domain.RequestRule {
	l.t.Helper()
	out, err := l.svc.SaveRule(ctx, x, domain.Actor{})
	if err != nil {
		l.t.Fatal(err)
	}
	return out
}

// sensor publishes a state as the telemetry module would.
func (l *liftEnv) sensor(kind, id, state string) {
	l.t.Helper()
	b, _ := json.Marshal(map[string]any{"kind": kind, "id": id, "state": state, "at": map[string]any{"house": l.house.ID}})
	if err := l.svc.OnTopic(ctx, "telemetry.state_changed", b, 1); err != nil {
		l.t.Fatal(err)
	}
}

func (l *liftEnv) wait(d time.Duration) int {
	l.t.Helper()
	l.clock.Advance(d)
	n, err := l.svc.RunRules(ctx)
	if err != nil {
		l.t.Fatal(err)
	}
	return n
}

func TestRuleOpensARequestThatHeldLongEnough(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	l.rule(l.liftRule())
	l.sensor("lift", "3", "off")
	l.sensor("lift", "4", "off")
	if l.wait(5*time.Minute) != 0 {
		t.Fatal("opened too early")
	}
	l.sensor("pump", "4", "on") // another system with the same id
	l.sensor("lift", "4", "on") // a short stop
	l.sensor("lift", "3", "off")
	if n := l.wait(6 * time.Minute); n != 1 {
		t.Fatalf("opened %d", n)
	}
	list := l.all()
	if len(list) != 1 || list[0].Title != "Lift 3 has stopped" || list[0].HouseID == nil || *list[0].HouseID != l.house.ID ||
		!strings.HasPrefix(list[0].AuthorModule, "rule:") {
		t.Fatalf("requests = %+v", list)
	}
	if l.wait(time.Hour) != 0 {
		t.Fatal("opened twice")
	}
	l.sensor("lift", "3", "unknown") // the link dropped: not a recovery
	l.sensor("lift", "3", "on")
	v := l.view(l.dispatcher, list[0].ID)
	if last := v.Entries[len(v.Entries)-1]; last.Text != "Lift 3 runs again" || !last.Public || v.ClosedAt != nil {
		t.Fatalf("after the recovery: %+v", last)
	}
	rs, err := l.svc.Rules(ctx)
	if err != nil || rs[0].FiredAt == nil || rs[0].LastError != "" {
		t.Fatalf("rules = %+v, %v", rs, err)
	}
}

func TestRuleDoesNotReopenWhatPeopleClosed(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	x := l.liftRule()
	x.Hold = 0
	l.rule(x)
	l.sensor("lift", "3", "off")
	l.step(l.dispatcher, l.all()[0].ID, "reject", domain.TransitionInput{Texts: map[string]string{"reason": "Planned work"}})
	l.sensor("lift", "3", "off")
	if n := len(l.all()); n != 1 {
		t.Fatalf("%d requests", n)
	}
	l.sensor("lift", "3", "on")
	l.sensor("lift", "3", "off")
	if n := len(l.all()); n != 2 {
		t.Fatalf("%d requests after it stopped anew", n)
	}
}

func TestRuleClosesOnRecovery(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	x := l.liftRule()
	x.Hold, x.UntilEdge = 0, "lift-ok"
	l.rule(x)
	l.sensor("lift", "3", "off")
	l.sensor("lift", "3", "on")
	r := l.all()[0]
	if r.ClosedAt == nil || r.State != "closed" {
		t.Fatalf("request = %+v", r)
	}
	n := 0
	for _, e := range l.view(l.dispatcher, r.ID).Entries {
		if e.Text == "Lift 3 runs again" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the recovery is told %d times", n)
	}
}

func TestRuleIsOffOrBroken(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	x := l.liftRule()
	x.Hold, x.Enabled = 0, false
	x = l.rule(x)
	l.sensor("lift", "3", "off")
	if len(l.all()) != 0 {
		t.Fatal("a rule that is off opened a request")
	}
	x.Enabled = true
	l.rule(x)
	l.cat.Archived = true
	if _, err := l.svc.SaveCategory(ctx, l.cat, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	l.sensor("lift", "3", "off")
	rs, _ := l.svc.Rules(ctx)
	if len(l.all()) != 0 || rs[0].LastError != "categoryId" {
		t.Fatalf("rules = %+v", rs)
	}
}

func TestRuleHearsModules(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	l.rt.OnTopic = l.svc.OnTopic
	x := l.liftRule()
	x.Topic, x.Hold = "tele.state_changed", 0
	l.rule(x)
	m := manifest("tele", []string{"bus:lift.state"}, []string{"tele.*"}, nil, "tele.state_changed")
	install(t, l.rt, m, `export function on_event(e) { homelander.bus.publish("tele.state_changed", {kind: "lift", id: 7, state: "off"}); }`)
	l.signal("off", 0)
	list := l.all()
	if len(list) != 1 || list[0].Title != "Lift 7 has stopped" || list[0].Scope != domain.RequestScopeCommunity {
		t.Fatalf("requests = %+v", list)
	}
}

func TestRuleChecks(t *testing.T) {
	t.Parallel()
	l := newLiftEnv(t)
	bad := l.liftRule()
	bad.Topic, bad.Title, bad.UntilEdge, bad.When[0].Op = "request.created", "Lift {{a b}}", "accept", "like"
	var v *domain.ValidationError
	if _, err := l.svc.SaveRule(ctx, bad, domain.Actor{}); !errors.As(err, &v) || v.Fields["topic"] != "own" ||
		v.Fields["title"] != "invalid" || v.Fields["untilEdge"] != "not_for_modules" || v.Fields["when.0.op"] != "invalid" {
		t.Fatalf("err = %v", err)
	}
	got, err := l.svc.TryRule(ctx, l.liftRule(), json.RawMessage(`{"kind":"lift","id":"3 a","state":"off","at":{"house":999}}`))
	if err != nil || !got.Only || !got.When || got.Until || got.Key != "lift:3_a" || got.PlaceFound || got.Title != "Lift 3 a has stopped" {
		t.Fatalf("trial = %+v, %v", got, err)
	}
}
