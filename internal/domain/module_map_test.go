package domain_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestModuleMap(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	const src = `export function on_event() {}`
	if _, err := e.data.Create(ctx, domain.DataInput{Key: "house.address", Kind: domain.DataValue, ValueType: ptr(domain.DataText), Value: json.RawMessage(`"x"`)}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	install(t, rt, manifest("battery", nil, []string{"battery.*"}, nil, "battery.low"), src)
	camera := manifest("camera", nil, nil, nil)
	camera.Methods = []domain.ModuleMethod{{Name: "photo"}}
	install(t, rt, camera, src)
	gate := manifest("gate", []string{"bus:battery.low", "bus:gate.opened", "bus:user.deactivated"}, nil, nil, "gate.opened")
	gate.Calls = []string{"camera.photo", "camera.video"}
	gate.HTTP = []string{"example.com"}
	install(t, rt, gate, src)
	install(t, rt, manifest("journal", []string{"bus:gate.opened", "bus:gate.closed"}, nil,
		[]string{"battery.level", "house.address", "weather.now"}), src)

	get := func() []string {
		t.Helper()
		m, err := rt.Map(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Modules) != 4 {
			t.Errorf("modules %+v", m.Modules)
		}
		out := []string{}
		for _, l := range m.Links {
			out = append(out, fmt.Sprintf("%s %s>%s %s %s", l.Kind, l.From, l.To, l.On, l.Problem))
		}
		slices.Sort(out)
		return out
	}
	want := []string{
		"call gate>camera photo ",
		"call gate>camera video missing",
		"data battery>journal battery.level ",
		"data core>journal house.address ",
		"data weather>journal weather.now missing",
		"event battery>gate battery.low ",
		"event core>gate user.deactivated ",
		"event gate>journal gate.closed missing",
		"event gate>journal gate.opened ",
	}
	if got := get(); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if _, err := rt.SetEnabled(ctx, "battery", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	got := get()
	if !slices.Contains(got, "event battery>gate battery.low off") || !slices.Contains(got, "data battery>journal battery.level off") {
		t.Errorf("with the battery module off: %q", got)
	}
}
