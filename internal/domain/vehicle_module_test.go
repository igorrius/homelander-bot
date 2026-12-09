package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const vehicleModuleSource = `
export function on_event(e) {
  if (e.type === "bus:vehicle.added") {
    homelander.kv.set("ev", e.data);
    homelander.kv.set("norm", homelander.vehicles.normalize(" аа-1234 вв "));
    homelander.kv.set("look", homelander.vehicles.lookup(e.data.payload.plate));
    homelander.kv.set("none", homelander.vehicles.lookup("ZZ999"));
    homelander.kv.set("call", homelander.vehicles.call(e.data.payload.plate, "blocking", "Camera 2"));
    try { homelander.vehicles.call(e.data.payload.plate, "nope"); } catch (err) { homelander.kv.set("bad", err.code); }
    return;
  }
  if (e.type === "bus:vehicle.call") homelander.kv.set("callev", e.data.payload);
}`

func vehicleModuleEnv(t *testing.T) (*env, *domain.ModuleRuntime, *domain.VehicleService) {
	t.Helper()
	e, rt := moduleEnv(t)
	svc := &domain.VehicleService{R: e.r, Now: e.clock.Now, Modules: rt.Modules, Events: rt.OnCoreEvent}
	rt.Modules.Defs = append(rt.Modules.Defs, on(svc.Def()))
	rt.Vehicles = svc
	return e, rt, svc
}

func TestModuleManifestVehicleEventsNeedRead(t *testing.T) {
	t.Parallel()
	m := manifest("cam", []string{"bus:vehicle.added"}, []string{"cam.*"}, nil)
	var v *domain.ValidationError
	if err := m.Validate(nil); !errors.As(err, &v) || v.Fields["events.0"] != "needs_vehicles_read" {
		t.Fatalf("err = %v", err)
	}
	m.Vehicles.Read = true
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	m.Code = "vehicle"
	if err := m.Validate(nil); !errors.As(err, &v) || v.Fields["code"] != "reserved" {
		t.Fatalf("code vehicle = %v", err)
	}
}

func TestModuleUsesVehicles(t *testing.T) {
	t.Parallel()
	e, rt, svc := vehicleModuleEnv(t)
	m := manifest("cam", []string{"bus:vehicle.added", "bus:vehicle.call"}, []string{"cam.*"}, nil)
	m.Name = map[string]string{"en": "Gate camera"}
	m.Vehicles = domain.ModuleVehicles{Read: true, Call: true}
	install(t, rt, m, vehicleModuleSource)
	if _, err := rt.SetShadow(ctx, "cam", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	owner := e.mkUser("+380500000002")
	car, err := svc.Add(ctx, owner.ID, domain.VehicleInput{Name: "Skoda", Plate: "AA 1234 BB"}, actor(owner))
	if err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "cam", "ev"); !strings.Contains(got, `"plate_norm":"AA1234BB"`) || !strings.Contains(got, `"publisher":"core"`) {
		t.Errorf("event = %s", got)
	}
	if got := kv(t, e, "cam", "norm"); got != `{"plate_norm":"AA1234BB","valid":true}` {
		t.Errorf("normalize = %s", got)
	}
	if got := kv(t, e, "cam", "look"); !strings.Contains(got, `"registered":true`) || !strings.Contains(got, `"user":`+itoa(owner.ID)) ||
		strings.Contains(got, owner.Phone) {
		t.Errorf("lookup = %s", got)
	}
	if got := kv(t, e, "cam", "none"); !strings.Contains(got, `"registered":false`) {
		t.Errorf("lookup none = %s", got)
	}
	if got := kv(t, e, "cam", "call"); !strings.Contains(got, `"called":true`) {
		t.Fatalf("call = %s\nlog:\n%s", got, logs(t, rt, "cam"))
	}
	if got := kv(t, e, "cam", "bad"); got != `"invalid"` {
		t.Errorf("bad reason = %s", got)
	}
	calls, _, err := e.r.VehicleCalls.List(ctx, domain.CallQuery{TargetID: owner.ID})
	if err != nil || len(calls) != 1 || calls[0].CallerModule != "cam" || calls[0].CallerID != nil || calls[0].Note != "Camera 2" {
		t.Fatalf("calls = %+v, %v", calls, err)
	}
	if _, ins, err := svc.MyCallViews(ctx, owner.ID); err != nil || len(ins) != 1 || ins[0].Module != "Gate camera" || ins[0].Caller != nil {
		t.Errorf("owner's view = %+v, %v", ins, err)
	}
	if got := kv(t, e, "cam", "callev"); !strings.Contains(got, `"event":"created"`) || !strings.Contains(got, `"module":"cam"`) {
		t.Errorf("call event = %s", got)
	}
	if e.auditCount(domain.ActVehicleLookup) != 2 {
		t.Errorf("lookups audited = %d", e.auditCount(domain.ActVehicleLookup))
	}
	// The module's own limit: the same plate again at once is refused, softly.
	_, err = svc.Update(ctx, owner.ID, car.ID, domain.VehicleInput{Name: "Skoda", Plate: "AA 1234 BB"}, actor(owner))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CallFromModule(ctx, "cam", domain.CallInput{Plate: "AA1234BB", Reason: "lights"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Errorf("again = %v", err)
	}
}

func TestModuleVehiclesNeedTheManifest(t *testing.T) {
	t.Parallel()
	e, rt, _ := vehicleModuleEnv(t)
	m := manifest("nocam", []string{"bus:user.activated"}, []string{"nocam.*"}, nil)
	install(t, rt, m, `
export function on_event(e) {
  homelander.kv.set("norm", homelander.vehicles.normalize("ab 12"));
  try { homelander.vehicles.lookup("AB12"); } catch (err) { homelander.kv.set("look", err.code); }
  try { homelander.vehicles.call("AB12", "lights"); } catch (err) { homelander.kv.set("call", err.code); }
}`)
	rt.OnCoreEvent(ctx, domain.UserActivatedTopic, map[string]any{"user": 1, "resident": true})
	drain(t, rt)
	if got := kv(t, e, "nocam", "norm"); got != `{"plate_norm":"AB12","valid":true}` {
		t.Errorf("normalize = %s", got)
	}
	for _, k := range []string{"look", "call"} {
		if got := kv(t, e, "nocam", k); got != `"forbidden"` {
			t.Errorf("%s = %s", k, got)
		}
	}
}
