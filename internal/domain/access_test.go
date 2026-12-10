package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestAccessByLabelsOnPeople(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	boss := e.mkUser("+380500000041", admin)
	a := actor(boss)
	gate, err := ls.Create(ctx, "Barrier users", "", a)
	e.must(err)
	other, err := ls.Create(ctx, "Neighbours", "", a)
	e.must(err)

	m := manifest("gates", []string{"install"}, []string{"gates.*"}, nil)
	m.Name = map[string]string{"en": "Gates"}
	m.Settings = domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
		{Key: "users", Type: domain.SettingAccess, Label: map[string]string{"en": "Who may open"}},
		{Key: "note", Type: domain.SettingText, Label: map[string]string{"en": "Note"}},
	}}
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
	install(t, rt, m, `export function on_event() {}`)

	// Nobody chosen: the field grants nobody.
	grants, err := domain.AccessGrants(ctx, e.r)
	if err != nil || len(grants) != 1 || grants[0].Module != "gates" || grants[0].Field != "users" || len(grants[0].Labels) != 0 {
		t.Fatalf("grants = %+v, %v", grants, err)
	}
	if _, err := rt.SaveSettings(ctx, "gates", raw(`{"users":[0]}`), a); err == nil {
		t.Error("a bad label id is saved")
	}
	if _, err := rt.SaveSettings(ctx, "gates", raw(`{"users":[`+itoa(gate.ID)+`,`+itoa(gate.ID)+`]}`), a); err != nil {
		t.Fatal(err)
	}
	mod, err := e.r.InstalledModules.Get(ctx, "gates")
	e.must(err)
	labels := mod.AccessLabels("users")
	if len(labels) != 1 || labels[0] != gate.ID || len(mod.AccessLabels("note")) != 0 {
		t.Fatalf("access labels = %v", labels)
	}

	alice := e.mkUser("+380500000042")
	bob := e.mkUser("+380500000043")
	off := e.mkUser("+380500000044", withStatus(domain.StatusDisabled))
	e.must(ls.SetLabels(ctx, userT(alice), []int64{gate.ID}, a))
	e.must(ls.SetLabels(ctx, userT(bob), []int64{other.ID}, a))
	e.must(ls.SetLabels(ctx, userT(off), []int64{gate.ID}, a))
	// A chat carrying the label grants nothing to anyone.
	ch := domain.Chat{Messenger: "telegram", ExternalID: "-200", Kind: "supergroup", Title: "Yard", State: domain.ChatAccepted, BotStatus: "member"}
	e.must(e.r.Chats.Create(ctx, &ch))
	e.must(ls.SetLabels(ctx, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, []int64{gate.ID}, a))

	may := func(u domain.User) bool {
		t.Helper()
		ok, err := domain.HasAccess(ctx, e.r, u.ID, labels)
		e.must(err)
		return ok
	}
	if !may(alice) || may(bob) || may(off) || may(boss) {
		t.Errorf("access: alice %v, bob %v, disabled %v, admin without the label %v", may(alice), may(bob), may(off), may(boss))
	}
	if ok, _ := domain.HasAccess(ctx, e.r, alice.ID, nil); ok {
		t.Error("no labels grant access")
	}
	if gs, err := domain.UserGrants(ctx, e.r, alice.ID); err != nil || len(gs) != 1 || gs[0].Field != "users" {
		t.Errorf("alice's grants = %+v, %v", gs, err)
	}
	if gs, _ := domain.UserGrants(ctx, e.r, off.ID); len(gs) != 0 {
		t.Errorf("a disabled person's grants = %+v", gs)
	}

	// Taking the label off takes the right away at once, and the audit log names what it granted.
	e.must(ls.SetLabels(ctx, userT(alice), nil, a))
	if may(alice) {
		t.Error("access kept after the label was taken off")
	}
	entries, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.UserTarget(alice.ID)})
	e.must(err)
	found := 0
	for _, en := range entries {
		b, _ := json.Marshal(en.Details)
		if (en.Action == domain.ActLabelBound || en.Action == domain.ActLabelUnbound) && strings.Contains(string(b), `"grants":["gates.users"]`) {
			found++
		}
	}
	if found != 2 {
		t.Errorf("audited access changes = %d: %+v", found, entries)
	}

	// The Labels page sees where a label grants access.
	views, err := ls.List(ctx)
	e.must(err)
	for _, v := range views {
		want := 0
		if v.ID == gate.ID {
			want = 1
		}
		if len(v.Grants) != want {
			t.Errorf("label %s grants %+v", v.Name, v.Grants)
		}
	}
}
