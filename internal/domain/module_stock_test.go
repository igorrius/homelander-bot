package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const stockSource = `
export function on_event(e) {
  if (e.type === "button") { homelander.kv.set("pressed", e.data); return; }
  const s = homelander.stock;
  homelander.kv.set("err", "none");
  try {
    homelander.kv.set("houses", s.houses());
    const page = s.premises({type: "apartment"}, 3);
    homelander.kv.set("page", page);
    homelander.kv.set("one", s.premise(page.premises[0].id));
    homelander.kv.set("none", {v: s.premise(999999)});
    homelander.kv.set("num", s.premises({number: " 12A "}));
    homelander.kv.set("ent", s.premises({entrance: e.data.payload.entrance}).total);
    homelander.kv.set("park", s.premises({type: "parking"}).total);
    try { s.premises({type: "castle"}); } catch (err) { homelander.kv.set("badtype", err.code); }
    try { s.premises({}, 5000); } catch (err) { homelander.kv.set("badlimit", err.code); }
    homelander.msg.send(homelander.settings.get().to, "Who?", {buttons: [[{text: "Me", data: "me"}]]});
  } catch (err) { homelander.kv.set("err", err.code); }
}`

func TestModuleReadsStock(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	ent := domain.Entrance{HouseID: e.house.ID, Number: 2, Name: "Section B"}
	e.must(e.r.Entrances.Create(ctx, &ent))
	flat := domain.Premise{HouseID: e.house.ID, EntranceID: &ent.ID, Number: "12a", Type: domain.PremiseApartment, Floor: ptr(3),
		SortKey: domain.PremiseSortKey("12a"), AreaTotal: ptr(int64(4550)), Rooms: ptr(2), Origin: domain.OriginMigrated}
	e.must(e.r.Premises.Create(ctx, &flat))
	e.mkPremise(e.house.ID, "P-1", domain.PremiseParking, ptr(-1))

	sts, err := e.r.Statuses.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]domain.ResidencyStatus{}
	for _, s := range sts {
		byCode[s.Code] = s
	}
	presser := e.mkUser("+380500000021")
	e.link(presser, "621")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: presser.ID, PremiseID: flat.ID, StatusID: byCode["owner"].ID}))
	neighbour := e.mkUser("+380500000022")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: neighbour.ID, PremiseID: e.apt(e.house, 3), StatusID: byCode["owner"].ID}))
	pending := e.mkUser("+380500000023", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(pending, "623")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: pending.ID, PremiseID: e.apt(e.house, 4), StatusID: byCode["owner"].ID}))

	run := func(m domain.ModuleManifest) {
		t.Helper()
		m.Settings = domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{{Key: "to", Type: domain.SettingDestination,
			Label: map[string]string{"en": "To"}}}}
		m.Messages.Send = true
		install(t, rt, m, stockSource)
		if _, err := rt.SaveSettings(ctx, m.Code, raw(`{"to":"chat:`+itoa(ch.ID)+`"}`), domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		rt.OnCoreEvent(ctx, "stock.test", map[string]any{"entrance": ent.ID})
		drain(t, rt)
	}

	// Without the permission every stock call is refused, and a press carries no premises.
	m := manifest("santa", []string{"bus:stock.test", "button"}, []string{"santa.*"}, nil)
	run(m)
	if got := kv(t, e, "santa", "err"); got != `"forbidden"` {
		t.Fatalf("without stock.read = %s", got)
	}
	if _, err := rt.OnButton(ctx, "telegram", "621", "1", "mod:santa:me"); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "santa", "pressed"); strings.Contains(got, "premises") {
		t.Errorf("a press without stock.read = %s", got)
	}

	m.Version = "1.0.1"
	m.Stock.Read = true
	run(m)
	if got := kv(t, e, "santa", "err"); got != `"none"` {
		t.Fatalf("err = %s\n%s", got, logs(t, rt, "santa"))
	}
	var houses []domain.ModuleHouse
	if err := json.Unmarshal([]byte(kv(t, e, "santa", "houses")), &houses); err != nil || len(houses) != 1 ||
		houses[0].Name != "1" || len(houses[0].Entrances) != 1 || houses[0].Entrances[0].Name != "Section B" {
		t.Errorf("houses = %+v, %v", houses, err)
	}
	var page struct {
		Premises []domain.ModulePremise `json:"premises"`
		Total    int                    `json:"total"`
	}
	if err := json.Unmarshal([]byte(kv(t, e, "santa", "page")), &page); err != nil || page.Total != 11 || len(page.Premises) != 3 {
		t.Errorf("page = %+v, %v", page, err)
	}
	if got := kv(t, e, "santa", "none"); got != `{"v":null}` {
		t.Errorf("missing premise = %s", got)
	}
	var num struct {
		Premises []domain.ModulePremise `json:"premises"`
		Total    int                    `json:"total"`
	}
	if err := json.Unmarshal([]byte(kv(t, e, "santa", "num")), &num); err != nil || num.Total != 1 {
		t.Fatalf("by number = %+v, %v", num, err)
	}
	p := num.Premises[0]
	if p.ID != flat.ID || p.HouseName != "1" || p.Entrance == nil || *p.Entrance != ent.ID || p.EntranceNumber != 2 ||
		p.EntranceName != "Section B" || p.Floor == nil || *p.Floor != 3 || p.Type != "apartment" || p.AreaTotal == nil ||
		*p.AreaTotal != 45.5 || p.AreaLiving != nil || p.Rooms == nil || *p.Rooms != 2 || p.Label == "" {
		t.Errorf("premise = %+v", p)
	}
	for _, k := range []string{"one", "num", "page"} {
		if got := kv(t, e, "santa", k); strings.Contains(got, "resident") || strings.Contains(got, "user") {
			t.Errorf("%s says who lives there: %s", k, got)
		}
	}
	if got := kv(t, e, "santa", "ent"); got != "1" {
		t.Errorf("by entrance = %s", got)
	}
	if got := kv(t, e, "santa", "park"); got != "1" {
		t.Errorf("parking = %s", got)
	}
	for _, k := range []string{"badtype", "badlimit"} {
		if got := kv(t, e, "santa", k); got != `"invalid"` {
			t.Errorf("%s = %s", k, got)
		}
	}

	// A press carries where the presser lives, and nobody else's premises.
	press := func(from string) string {
		t.Helper()
		if _, err := rt.OnButton(ctx, "telegram", from, "1", "mod:santa:me"); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
		return kv(t, e, "santa", "pressed")
	}
	if got := press("621"); !strings.Contains(got, `"premises":[{"id":`+itoa(flat.ID)+`,"status":"owner"}]`) {
		t.Errorf("owner's press = %s", got)
	}
	if got := press("623"); !strings.Contains(got, `"premises":[]`) {
		t.Errorf("a pending user's press = %s", got)
	}
	if got := press("999"); !strings.Contains(got, `"premises":[]`) || !strings.Contains(got, `"user":null`) {
		t.Errorf("a stranger's press = %s", got)
	}

}

