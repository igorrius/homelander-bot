package domain_test

import (
	"context"
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/locales"
)

type vehEnv struct {
	*env
	mods *domain.ModuleService
	svc  *domain.VehicleService
	a, b domain.User
}

func newVehEnv(t *testing.T) *vehEnv {
	t.Helper()
	e := newEnv(t)
	v := &vehEnv{env: e}
	v.mods = &domain.ModuleService{R: e.r, Now: e.clock.Now}
	v.svc = &domain.VehicleService{R: e.r, Now: e.clock.Now, Modules: v.mods}
	v.mods.Defs = []domain.ModuleDef{on(v.svc.Def())}
	v.a = e.mkUser("+380500000001", func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Koval" })
	v.b = e.mkUser("+380500000002", func(u *domain.User) { u.FirstName, u.LastName = "Petro", "Marchuk" })
	return v
}

func (v *vehEnv) add(u domain.User, name, plate string) domain.Vehicle {
	v.t.Helper()
	out, err := v.svc.Add(ctx, u.ID, domain.VehicleInput{Name: name, Plate: plate}, actor(u))
	if err != nil {
		v.t.Fatalf("add %q: %v", plate, err)
	}
	return out
}

func TestVehicleModuleOffByDefault(t *testing.T) {
	v := newVehEnv(t)
	v.mods.Defs = []domain.ModuleDef{v.svc.Def()}
	if _, err := v.svc.Add(ctx, v.a.ID, domain.VehicleInput{Plate: "AA1234BB"}, actor(v.a)); !errors.Is(err, domain.ErrModuleOff) {
		t.Fatalf("add while off = %v", err)
	}
	if _, err := v.svc.Mine(ctx, v.a.ID); !errors.Is(err, domain.ErrModuleOff) {
		t.Fatalf("mine while off = %v", err)
	}
	if _, _, err := v.svc.List(ctx, domain.VehicleQuery{}); !errors.Is(err, domain.ErrModuleOff) {
		t.Fatalf("list while off = %v", err)
	}
}

func TestVehicleRegistry(t *testing.T) {
	v := newVehEnv(t)
	car := v.add(v.a, "  Blue   Skoda ", "аа 1234 вв")
	if car.Name != "Blue Skoda" || car.Plate != "АА 1234 ВВ" || car.PlateNorm != "AA1234BB" {
		t.Fatalf("car = %+v", car)
	}
	// The same plate typed another way is the same plate for its owner...
	if _, err := v.svc.Add(ctx, v.a.ID, domain.VehicleInput{Plate: "AA-1234-BB"}, actor(v.a)); !field(err, "plate", "taken") {
		t.Fatalf("duplicate = %v", err)
	}
	// ...but another person may register it too: both are the car's owners.
	v.add(v.b, "", "AA1234BB")
	both, err := v.svc.ByPlate(ctx, "aa 1234 bb")
	if err != nil || len(both) != 2 {
		t.Fatalf("by plate = %v, %v", both, err)
	}

	for in, want := range map[string]string{"": "required", " - ": "invalid", "A": "invalid", "12345678901234567": "invalid"} {
		if _, err := v.svc.Add(ctx, v.a.ID, domain.VehicleInput{Plate: in}, actor(v.a)); !field(err, "plate", want) {
			t.Errorf("plate %q = %v, want %s", in, err, want)
		}
	}
	long := "12345678901234567890123456789012345678901"
	if _, err := v.svc.Add(ctx, v.a.ID, domain.VehicleInput{Name: long, Plate: "XY1"}, actor(v.a)); !field(err, "name", "too_long") {
		t.Errorf("long name = %v", err)
	}

	// Only the owner changes or removes a car through the cabinet.
	if _, err := v.svc.Update(ctx, v.b.ID, car.ID, domain.VehicleInput{Plate: "BB0000BB"}, actor(v.b)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("someone else's update = %v", err)
	}
	if err := v.svc.Remove(ctx, v.b.ID, car.ID, actor(v.b)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("someone else's remove = %v", err)
	}
	car, err = v.svc.Update(ctx, v.a.ID, car.ID, domain.VehicleInput{Name: "Skoda", Plate: "КА 0001 ХО"}, actor(v.a))
	if err != nil || car.PlateNorm != "KA0001XO" {
		t.Fatalf("update = %+v, %v", car, err)
	}
	if got, _ := v.svc.ByPlate(ctx, "AA1234BB"); len(got) != 1 || got[0].UserID != v.b.ID {
		t.Fatalf("old plate after update = %+v", got)
	}

	// Admins search by any part of the plate or by the owner's name.
	rows, total, err := v.svc.List(ctx, domain.VehicleQuery{Q: "ка0001"})
	if err != nil || total != 1 || rows[0].ID != car.ID || rows[0].FirstName != "Olena" {
		t.Fatalf("search by plate = %+v, %d, %v", rows, total, err)
	}
	if rows, total, _ = v.svc.List(ctx, domain.VehicleQuery{Q: "marchuk"}); total != 1 || rows[0].UserID != v.b.ID {
		t.Fatalf("search by name = %+v", rows)
	}
	if _, total, _ = v.svc.List(ctx, domain.VehicleQuery{UserID: v.a.ID}); total != 1 {
		t.Fatalf("by user = %d", total)
	}
	admin := v.mkUser("+380500000099", func(u *domain.User) { u.IsAdmin = true })
	if _, err := v.svc.AdminUpdate(ctx, car.ID, domain.VehicleInput{Name: "Fixed", Plate: "KA0001XO"}, actor(admin)); err != nil {
		t.Fatal(err)
	}
	if err := v.svc.AdminRemove(ctx, car.ID, actor(admin)); err != nil {
		t.Fatal(err)
	}
	if mine, _ := v.svc.Mine(ctx, v.a.ID); len(mine) != 0 {
		t.Fatalf("after admin removal = %+v", mine)
	}
	es, _, err := v.r.Audit.List(ctx, domain.AuditFilter{Target: domain.VehicleTarget(car.ID)})
	if err != nil || len(es) != 4 {
		t.Fatalf("audit = %d entries, %v", len(es), err)
	}
}

func TestVehicleLimitPerPerson(t *testing.T) {
	v := newVehEnv(t)
	for i := range domain.MaxVehiclesPerUser {
		v.add(v.a, "", "AB"+string(rune('0'+i))+"00")
	}
	if _, err := v.svc.Add(ctx, v.a.ID, domain.VehicleInput{Plate: "ZZ999"}, actor(v.a)); !field(err, "plate", "too_many_vehicles") {
		t.Fatalf("over the limit = %v", err)
	}
}

func TestVehicleNeedsConsentAndWithdrawalDeletes(t *testing.T) {
	v := newVehEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	v.must(err)
	packs, err := privacy.Builtin()
	v.must(err)
	p := &domain.PrivacyService{R: v.r, Now: v.clock.Now, Modules: v.mods, I18n: tr, Packs: packs, DefaultPack: "ua",
		Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://example.com",
		DefaultLocale: func(context.Context) string { return "uk" }}
	v.must(p.Ensure(ctx))
	v.svc.Privacy = p

	_, err = v.svc.Add(ctx, v.a.ID, domain.VehicleInput{Plate: "AA1234BB"}, actor(v.a))
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) {
		// The pack may ask no consent for this category; then the car is simply added.
		if err != nil {
			t.Fatalf("add without consent = %v", err)
		}
		t.Skip("the pack asks no consent for the registry")
	}
	if cr.Purpose != domain.PurposeVehicles {
		t.Fatalf("purpose = %s", cr.Purpose)
	}
	_, err = p.Give(ctx, domain.GiveInput{Purpose: domain.PurposeVehicles, UserID: &v.a.ID, DocumentID: cr.Document.ID, Via: domain.ViaWeb}, actor(v.a))
	v.must(err)
	v.add(v.a, "", "AA1234BB")
	if ex, err := p.Export(ctx, v.a.ID, actor(v.a)); err != nil || len(ex.Vehicles) != 1 || ex.Vehicles[0].Plate != "AA1234BB" {
		t.Fatalf("export = %+v, %v", ex.Vehicles, err)
	}

	// Withdrawing consent removes the person's cars once the rule's retention passes.
	_, err = p.Withdraw(ctx, v.a.ID, domain.PurposeVehicles, domain.ViaWeb, actor(v.a))
	v.must(err)
	v.clock.Advance(400 * 24 * 3600 * 1e9)
	_, err = p.Sweep(ctx)
	v.must(err)
	if left, _ := v.r.Vehicles.ByUser(ctx, v.a.ID); len(left) != 0 {
		t.Fatalf("cars after withdrawal = %+v", left)
	}
}

func TestVehiclePlateShownInCapitals(t *testing.T) {
	v := newVehEnv(t)
	car := v.add(v.a, "", "ка 1609тв")
	if car.Plate != "КА 1609ТВ" {
		t.Fatalf("saved plate = %q", car.Plate)
	}
	// A car saved before plates were kept in capitals shows in capitals too.
	old := domain.Vehicle{UserID: v.b.ID, Plate: "вс 917 та", PlateNorm: "BC917TA", CreatedAt: v.clock.Now(), UpdatedAt: v.clock.Now()}
	if err := v.r.Vehicles.Create(ctx, &old); err != nil {
		t.Fatal(err)
	}
	mine, err := v.svc.Mine(ctx, v.b.ID)
	if err != nil || len(mine) != 1 || mine[0].Plate != "ВС 917 ТА" {
		t.Fatalf("mine = %+v, %v", mine, err)
	}
}
