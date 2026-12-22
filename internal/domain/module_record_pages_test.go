package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerSource draws a section on a premise's card: it reads the premise's ownership records (no names) and keeps
// what the event and the call said.
const registerSource = `
export function on_event(e) {
  homelander.kv.set(e.type, e.data);
  if (e.type === "bus:reg.try") {
    homelander.kv.set("err", "none");
    try { homelander.property.ownerships(e.data.payload.premise); } catch (err) { homelander.kv.set("err", err.code); }
    return;
  }
  const rec = e.data.record;
  if (e.type === "view:register") {
    const list = rec.kind === "premise" ? homelander.property.ownerships(rec.id) : [];
    homelander.kv.set("list", list);
    return {badge: {text: "Records: " + list.length, tone: "info"}, blocks: [{type: "text", text: rec.kind + " " + rec.id}]};
  }
  if (e.type === "call:register") return {text: "Saved for " + rec.kind + " " + rec.id};
}`

func TestModuleRecordSections(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	p := &propEnv{env: e, dir: t.TempDir()}
	p.mods = rt.Modules
	p.s = &domain.PropertyService{R: e.r, Now: e.clock.Now, Modules: p.mods, Location: time.UTC}
	p.mods.Defs = append(p.mods.Defs, on(p.s.Def()))
	p.must(e.r.Modules.Save(ctx, domain.ModuleState{Code: domain.PropertyCode, Enabled: true, Settings: []byte("{}"), UpdatedAt: e.clock.Now()}))
	p.adm = e.mkUser("+380500000099", admin)
	p.a = actor(p.adm)
	fe := &fieldsEnv{propEnv: p}
	fe.f = &domain.FieldService{R: e.r, Now: e.clock.Now, Region: "UA", Property: p.s, Events: rt.OnCoreEvent}
	rt.Fields = fe.f
	fe.def("property_no", domain.FieldText, domain.FieldRules{})
	fe.def("secret_no", domain.FieldText, domain.FieldRules{})
	mine := p.own(4, "Іван Зразковий", domain.Share{Num: 1, Den: 3}, "2019-03-12")
	gone := p.own(4, "Олена Приклад", domain.Share{Num: 2, Den: 3}, "2019-03-12")
	_, err := fe.set(mine.ID, map[string]string{"property_no": `"2892570380000"`, "secret_no": `"7"`})
	p.must(err)
	_, err = p.s.RejectOwnership(ctx, gone.ID, "duplicate", p.a)
	p.must(err)
	premise := p.apt(p.house, 4)

	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m := manifest("reg", []string{"bus:reg.try"}, []string{"reg.*"}, nil)
	m.Property = domain.ModuleProperty{Read: true}
	m.Fields = domain.ModuleFields{Read: []string{"property_no"}}
	m.Permissions = []domain.ModuleRolePermission{{Key: "view", Name: label("View")}}
	m.Pages = []domain.ModulePage{{Name: "register", Title: label("Register"), Icon: "file-certificate", Permission: "view",
		Surfaces: []string{"premise", "owner"}}}
	install(t, rt, m, registerSource)
	e.mkRole("registrars", domain.ModulePermission("reg", "view"))
	clerk := e.get(e.mkUser("+380500000911", holding("registrars")).ID)
	res := e.get(e.mkResident("+380500000912", e.apt(e.house, 1)).ID)

	// The page is listed for staff with the permission, on the record cards only.
	views, err := rt.PagesFor(ctx, clerk.ID)
	if err != nil || len(views) != 1 || strings.Join(views[0].Surfaces, ",") != "premise,owner" {
		t.Fatalf("clerk's pages = %+v, %v", views, err)
	}
	if views, _ := rt.PagesFor(ctx, res.ID); len(views) != 0 {
		t.Errorf("a resident sees %+v", views)
	}

	on := domain.WithPageRecord(ctx, premise)
	c, err := rt.OpenPage(on, "reg", "register", "", clerk.ID, domain.PageSurfacePremise, "en")
	if err != nil || c.Badge == nil || c.Badge.Text != "Records: 2" {
		t.Fatalf("section = %+v, %v\n%s", c, err, logs(t, rt, "reg"))
	}
	if f := eventFields(t, e, "reg", "view:register"); f["record"] != `{"id":`+itoa(premise)+`,"kind":"premise"}` {
		t.Errorf("view event = %v", f)
	}
	// Records come as facts with the owner as an id: no names; fields only as far as the manifest reads them.
	list := kv(t, e, "reg", "list")
	for _, bad := range []string{"Іван", "Олена", "secret_no", `"7"`} {
		if strings.Contains(list, bad) {
			t.Errorf("records leak %s: %s", bad, list)
		}
	}
	for _, want := range []string{`"id":` + itoa(mine.ID), `"owner":` + itoa(mine.OwnerID), `"share":"1/3"`,
		`"fields":{"property_no":"2892570380000"}`, `"state":"rejected"`, `"current":false`, `"current":true`} {
		if !strings.Contains(list, want) {
			t.Errorf("records miss %s: %s", want, list)
		}
	}

	// A call carries the same record.
	rep, err := rt.CallPage(on, "reg", "register", "save", "", clerk.ID, domain.PageSurfacePremise, "en")
	if err != nil || rep.Text != "Saved for premise "+itoa(premise) {
		t.Errorf("call = %+v, %v", rep, err)
	}
	// The owner card is another record kind.
	if _, err := rt.OpenPage(domain.WithPageRecord(ctx, mine.OwnerID), "reg", "register", "", clerk.ID, domain.PageSurfaceOwner, "en"); err != nil {
		t.Errorf("owner card: %v", err)
	}

	// No record, a missing one, a surface the page is not on, or someone without a staff role: refused.
	for name, tc := range map[string]struct {
		ctx     context.Context
		user    int64
		surface string
		want    error
	}{
		"no record":     {ctx, clerk.ID, domain.PageSurfacePremise, domain.ErrActionUnavailable},
		"missing":       {domain.WithPageRecord(ctx, 999999), clerk.ID, domain.PageSurfacePremise, domain.ErrActionUnavailable},
		"other surface": {on, clerk.ID, domain.PageSurfacePerson, domain.ErrActionUnavailable},
		"resident":      {on, res.ID, domain.PageSurfacePremise, domain.ErrActionForbidden},
	} {
		if _, err := rt.OpenPage(tc.ctx, "reg", "register", "", tc.user, tc.surface, "en"); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}

	// Without property.read the register is closed to the module.
	m2 := manifest("nosy", []string{"bus:reg.try"}, []string{"nosy.*"}, nil)
	install(t, rt, m2, registerSource)
	rt.OnCoreEvent(ctx, "reg.try", map[string]any{"premise": premise})
	drain(t, rt)
	if got := kv(t, e, "nosy", "err"); got != `"forbidden"` {
		t.Errorf("without property.read = %s", got)
	}
	if got := kv(t, e, "reg", "err"); got != `"none"` {
		t.Errorf("with property.read = %s", got)
	}
}

// TestModuleOverviewCard: a page on the Overview is listed and drawn for staff who hold its permission, with no record.
func TestModuleOverviewCard(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	label := func(s string) map[string]string { return map[string]string{"en": s} }
	m := manifest("power", nil, []string{"power.*"}, nil)
	m.Permissions = []domain.ModuleRolePermission{{Key: "view", Name: label("View")}}
	m.Pages = []domain.ModulePage{{Name: "now", Title: label("Power"), Permission: "view", Surfaces: []string{"cabinet", "overview"}}}
	install(t, rt, m, `
export function on_event(e) {
  return {blocks: [{type: "text", text: e.data.surface + " " + ("record" in e.data)}]};
}`)
	e.mkRole("viewers", domain.ModulePermission("power", "view"))
	e.mkRole("others")
	clerk := e.mkUser("+380500000911", holding("viewers"))
	other := e.mkUser("+380500000913", holding("others"))
	res := e.mkResident("+380500000912", e.apt(e.house, 1))

	views, err := rt.PagesFor(ctx, clerk.ID)
	if err != nil || len(views) != 1 || strings.Join(views[0].Surfaces, ",") != "cabinet,overview" {
		t.Fatalf("clerk's pages = %+v, %v", views, err)
	}
	c, err := rt.OpenPage(ctx, "power", "now", "", clerk.ID, domain.PageSurfaceOverview, "en")
	if err != nil || len(c.Blocks) != 1 || c.Blocks[0].Text != "overview false" {
		t.Fatalf("card = %+v, %v\n%s", c, err, logs(t, rt, "power"))
	}
	for name, id := range map[string]int64{"without the permission": other.ID, "a resident": res.ID} {
		if _, err := rt.OpenPage(ctx, "power", "now", "", id, domain.PageSurfaceOverview, "en"); !errors.Is(err, domain.ErrActionForbidden) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
