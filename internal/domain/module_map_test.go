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
		"event core:people>gate user.deactivated ",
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

func TestModuleMapBuiltin(t *testing.T) {
	t.Parallel()
	_, rt := moduleEnv(t)
	rt.Modules.Defs = append(rt.Modules.Defs, domain.ModuleDef{Code: domain.RequestsCode, DefaultEnabled: true}, domain.ModuleDef{Code: domain.VehiclesCode})
	m := manifest("gate", []string{"bus:request.closed", "bus:vehicle.call"}, nil, nil)
	m.Requests.Read, m.Vehicles = true, domain.ModuleVehicles{Read: true, Call: true}
	m.Stock.Read = true
	install(t, rt, m, `export function on_event() {}`)
	got, err := rt.Map(ctx)
	if err != nil {
		t.Fatal(err)
	}
	links := []string{}
	for _, l := range got.Links {
		links = append(links, fmt.Sprintf("%s %s>%s %s %s", l.Kind, l.From, l.To, l.On, l.Problem))
	}
	slices.Sort(links)
	// The Vehicles module is off, so what the gate takes from it does not work.
	want := []string{
		"call gate>core:requests requests.get ",
		"call gate>core:stock stock.premises ",
		"call gate>core:vehicles vehicles.call off",
		"call gate>core:vehicles vehicles.lookup off",
		"event core:requests>gate request.closed ",
		"event core:vehicles>gate vehicle.call off",
	}
	if !slices.Equal(links, want) {
		t.Errorf("got  %q\nwant %q", links, want)
	}
}
