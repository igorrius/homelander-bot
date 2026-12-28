package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const lockSource = `
export function on_event(e) {
  if (e.type === "action:open") { const p = e.data.point || {}; return "Opened " + p.title + ", " + p.kind; }
  if (e.type === "action:status") return "Closed";
  if (e.type === "action:broken") return {ok: false, text: "The lock does not answer"};
}`

// atDoor adds the doorbell to a guest environment: the gates module opens a named gate.
type atDoor struct {
	*guestEnv
	doors *domain.DoorService
	gate  domain.QRPoint
}

func gateAction(name string, opens bool) domain.PointAction {
	return domain.PointAction{Module: "locks", Action: name, Opens: opens}
}

var useLocks = domain.ModulePermission("locks", "use")

func newAtDoor(t *testing.T, use domain.PointUse) *atDoor {
	t.Helper()
	g := newGuestEnv(t)
	d := &atDoor{guestEnv: g}
	d.doors = &domain.DoorService{R: g.r, Now: g.clock.Now, I18n: g.s.I18n, DefaultLocale: g.s.DefaultLocale, Notifier: g.s.Notifier,
		Messengers: g.s.Messengers, Limits: g.s.Limits, PublicURL: "https://example.org", Secret: invitationSecret, Runtime: g.rt, Guests: g.s}
	mods := &domain.ModuleService{R: g.r, Now: g.clock.Now}
	mods.Defs = []domain.ModuleDef{on(d.doors.Def())}
	d.doors.Modules, g.auth.Doors = mods, d.doors
	m := gateManifest()
	m.Code, m.Status, m.Data = "locks", "", domain.ModuleData{}
	m.Name = map[string]string{"en": "Locks"}
	m.Actions = m.Actions[:3]
	m.Actions[0].Confirm, m.Actions[0].CooldownS = false, 0
	m.Actions[1].Confirm = true
	install(t, g.rt, m, lockSource)
	helpers := g.mkRole("lockers", useLocks)
	g.must(g.roles.Assign(ctx, g.alice.ID, helpers.ID, nil, actor(g.boss)))
	g.typ = g.saveType(domain.GuestPassType{Name: "Gate", Enabled: true, Permissions: []domain.Permission{useLocks},
		Issuers: domain.GuestPassIssuers{RoleIDs: []int64{helpers.ID}}, MaxActive: 5, MaxHours: 24})
	var err error
	d.gate, err = d.doors.CreatePoint(ctx, domain.PointInput{Name: "Gate", Use: &use}, actor(g.boss))
	g.must(err)
	return d
}

func (d *atDoor) scan(ext, code string) domain.OutMessage {
	d.t.Helper()
	done, err := d.doors.OnStart(ctx, "telegram", ext, ext, domain.DoorStartPrefix+code)
	if err != nil || !done {
		d.t.Fatalf("scan = %v, %v", done, err)
	}
	d.msgr.mu.Lock()
	defer d.msgr.mu.Unlock()
	return d.msgr.sends[len(d.msgr.sends)-1].Msg
}

func (d *atDoor) press(ext, data string) domain.ButtonReply {
	d.t.Helper()
	r, err := d.doors.OnButton(ctx, "telegram", ext, "1", data)
	d.must(err)
	return r
}

func buttonAt(t *testing.T, kb [][]domain.LinkButton, text string) string {
	t.Helper()
	for _, row := range kb {
		for _, b := range row {
			if strings.Contains(b.Text, text) {
				if len(b.Data) > 64 {
					t.Fatalf("the button's data is too long: %q", b.Data)
				}
				return b.Data
			}
		}
	}
	t.Fatalf("no button %q in %+v", text, kb)
	return ""
}

func TestPointActionsForResidentAndGuest(t *testing.T) {
	t.Parallel()
	d := newAtDoor(t, domain.PointUse{Actions: []domain.PointAction{gateAction("open", true), gateAction("status", false), gateAction("broken", false)}})
	d.link(d.alice, "1")

	// A resident who may: the menu, a run that names the place, "are you sure?", and a module that says no.
	m := d.scan("1", d.gate.Code)
	r := d.press("1", buttonAt(t, m.Keyboard, "Open"))
	if !strings.Contains(r.Text, "Opened Gate, community") || len(r.Keyboard) != 3 {
		t.Fatalf("open = %+v", r)
	}
	sure := d.press("1", buttonAt(t, r.Keyboard, "Status"))
	if strings.Contains(sure.Text, "Closed") {
		t.Fatalf("ran without asking: %q", sure.Text)
	}
	if r = d.press("1", buttonAt(t, sure.Keyboard, "Yes")); !strings.Contains(r.Text, "Closed") {
		t.Fatalf("status = %q", r.Text)
	}
	if r = d.press("1", buttonAt(t, r.Keyboard, "Broken")); !strings.Contains(r.Text, "does not answer") {
		t.Fatalf("broken = %q", r.Text)
	}

	// Someone nobody expects shares the phone and gets nothing; nothing is kept.
	if m = d.scan("50", d.gate.Code); m.AskPhone == "" {
		t.Fatalf("a stranger = %+v", m)
	}
	act := d.share("50", "+380671110050")
	if act.Result != domain.DoorPhoneTaken || len(act.Then.Keyboard) != 0 || !strings.Contains(act.Then.Text, "nothing here") {
		t.Fatalf("stranger = %+v %+v", act, act.Then)
	}
	if _, err := d.r.Outsiders.ByAccount(ctx, "telegram", "50"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a stranger was stored: %v", err)
	}

	// An expected guest only scans and shares the phone.
	p, _ := d.issue(domain.NewGuestPass{Phone: "+380671110060"})
	d.scan("60", d.gate.Code)
	act = d.share("60", "+380671110060")
	if act.Result != domain.GuestPassGranted || !strings.Contains(act.Then.Text, "Gate") {
		t.Fatalf("guest = %+v", act)
	}
	if got := d.pass(p.ID); got.Status != domain.GuestPassAccepted || *got.GuestID != act.User.ID {
		t.Fatalf("pass = %+v", got)
	}
	open := buttonAt(t, act.Then.Keyboard, "Open")
	if r = d.press("60", open); !strings.Contains(r.Text, "Opened") {
		t.Fatalf("guest opens = %q", r.Text)
	}
	// Later only the scan; the next pass for the same phone needs no link either.
	if m = d.scan("60", d.gate.Code); m.AskPhone != "" {
		t.Fatal("a known guest is asked for the phone again")
	}
	buttonAt(t, m.Keyboard, "Open")
	d.must(d.s.Revoke(ctx, p.ID, actor(d.alice)))
	if r = d.press("60", open); strings.Contains(r.Text, "Opened") || len(r.Keyboard) != 0 {
		t.Fatalf("after the pass = %+v", r)
	}
	d.issue(domain.NewGuestPass{Phone: "+380671110060"})
	buttonAt(t, d.scan("60", d.gate.Code).Keyboard, "Open")

	// A pass without a phone still needs its link.
	d.issue(domain.NewGuestPass{})
	d.scan("70", d.gate.Code)
	if act = d.share("70", "+380671110070"); act.Result != domain.DoorPhoneTaken {
		t.Fatalf("a pass for anyone was taken by a scan: %+v", act)
	}

	places, err := d.doors.GuestPlaces(ctx, d.alice.ID, []domain.IssuableType{{GuestPassType: d.typ}})
	if err != nil || !slices.Equal(places[d.typ.ID], []string{"Gate"}) {
		t.Fatalf("places = %v, %v", places, err)
	}
	sign, err := d.doors.SignOf(ctx, d.gate.ID, "en")
	if err != nil || sign.Values["call"] != "Open" || sign.Values["step3"] != "Press the button" {
		t.Fatalf("sign = %v, %v", sign.Values, err)
	}
}

func TestPointUseRules(t *testing.T) {
	t.Parallel()
	d := newAtDoor(t, domain.PointUse{Rings: true})
	set := func(u domain.PointUse) error {
		_, err := d.doors.SetPointUse(ctx, d.gate.ID, u, actor(d.boss))
		return err
	}
	for name, u := range map[string]domain.PointUse{
		"required":  {},
		"unknown":   {Rings: true, Actions: []domain.PointAction{gateAction("fly", true)}},
		"duplicate": {Rings: true, Actions: []domain.PointAction{gateAction("open", true), gateAction("open", false)}},
	} {
		var v *domain.ValidationError
		if err := set(u); !errors.As(err, &v) || v.Fields["actions"] != name {
			t.Errorf("%s: %v", name, err)
		}
	}
	d.must(set(domain.PointUse{Rings: true, Actions: []domain.PointAction{gateAction("open", true)}}))
	// An action whose module is switched off stays on the point, shows as unavailable and runs for nobody.
	_, err := d.rt.SetEnabled(ctx, "locks", false, actor(d.boss))
	d.must(err)
	ps, err := d.doors.Points(ctx, "en")
	if err != nil || len(ps[0].Actions) != 1 || ps[0].Actions[0].Available {
		t.Fatalf("points = %+v, %v", ps, err)
	}
	d.must(set(domain.PointUse{Rings: true, Actions: []domain.PointAction{gateAction("open", false)}}))
	d.link(d.alice, "1")
	if m := d.scan("1", d.gate.Code); strings.Contains(m.Text, "what you can do") {
		t.Fatalf("menu = %+v", m)
	}
}

func TestOpenOnRing(t *testing.T) {
	t.Parallel()
	d := newAtDoor(t, domain.PointUse{Rings: true, Actions: []domain.PointAction{gateAction("open", true), gateAction("status", false), gateAction("broken", true)}})
	d.link(d.alice, "1")
	bob := d.mkResident("+380500003002", d.apt(d.house, 1), func(u *domain.User) { u.Locale = "en" })
	d.link(bob, "2")
	d.scan("50", d.gate.Code)
	d.share("50", "+380671110050")
	if _, err := d.doors.OnText(ctx, "telegram", "50", "1"); err != nil {
		t.Fatal(err)
	}
	d.press("50", "door:w:guest")
	calls := func(u domain.User) domain.MyDoorCall {
		cs, err := d.doors.MyCalls(ctx, u.ID)
		if err != nil || len(cs) != 1 {
			t.Fatalf("calls = %+v, %v", cs, err)
		}
		return cs[0]
	}
	// Alice may open; Bob lives there too, but has no such right. "Status" lets nobody in.
	c := calls(d.alice)
	if len(c.Open) != 2 || len(calls(bob).Open) != 0 {
		t.Fatalf("open = %+v / %+v", c.Open, calls(bob).Open)
	}
	key := func(name string) string { return domain.PointActionKey("locks", name) }
	if _, err := d.doors.Open(ctx, bob.ID, c.Call.ID, key("open"), domain.ActionSurfaceCabinet); !errors.Is(err, domain.ErrActionForbidden) {
		t.Fatalf("bob = %v", err)
	}
	if _, err := d.doors.Open(ctx, d.boss.ID, c.Call.ID, key("open"), domain.ActionSurfaceCabinet); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("someone not rung = %v", err)
	}
	id := strings.TrimPrefix(domain.QRPointTarget(c.Call.ID), "qr_point:")
	r := d.press("1", "door:a:"+id+":o."+key("broken"))
	if !strings.Contains(r.Text, "does not answer") || calls(d.alice).Call.State != domain.CallOpen {
		t.Fatalf("a lock that failed answered the ring: %+v", r)
	}
	r = d.press("1", buttonAt(t, r.Keyboard, "🔓 Open"))
	if !strings.Contains(r.Text, "Opened") || len(r.Keyboard) != 0 {
		t.Fatalf("open = %+v", r)
	}
	if c = calls(d.alice); c.Call.State != domain.CallAnswered || c.Answer != domain.AnswerOpened || len(c.Open) != 0 {
		t.Fatalf("after = %+v", c)
	}
	if _, err := d.doors.Open(ctx, d.alice.ID, c.Call.ID, key("open"), domain.ActionSurfaceCabinet); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("twice = %v", err)
	}
	told, err := d.r.Outbox.Due(ctx, d.clock.Now(), 100)
	d.must(err)
	if !slices.ContainsFunc(told, func(it domain.OutboxItem) bool { return it.To.ChatID == "50" && strings.Contains(it.Msg.Text, "open for you") }) {
		t.Fatalf("the visitor was not told: %+v", told)
	}
}

func TestFlatActionsAreItsResidents(t *testing.T) {
	t.Parallel()
	d := newAtDoor(t, domain.PointUse{Rings: true})
	d.link(d.alice, "1")
	flat := d.apt(d.house, 1)
	pt, err := d.doors.MakeFlatPoint(ctx, d.alice.ID, flat, false, actor(d.alice))
	d.must(err)
	open := []domain.PointAction{gateAction("open", true)}
	carol := d.mkResident("+380500003003", d.apt(d.house, 2), func(u *domain.User) { u.Locale = "en" })
	d.link(carol, "3")
	var v *domain.ValidationError
	carolPoint, err := d.doors.MakeFlatPoint(ctx, carol.ID, d.apt(d.house, 2), false, actor(carol))
	d.must(err)
	if err := d.doors.SetFlatActions(ctx, carol.ID, *carolPoint.PremiseID, open, actor(carol)); !errors.As(err, &v) {
		t.Fatalf("an action she may not use = %v", err)
	}
	if err := d.doors.SetFlatActions(ctx, carol.ID, flat, open, actor(carol)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another's flat = %v", err)
	}
	d.must(d.doors.SetFlatActions(ctx, d.alice.ID, flat, open, actor(d.alice)))
	buttonAt(t, d.scan("1", pt.Code).Keyboard, "Open")

	// The module's permission alone doesn't open someone else's flat, and neither does an administrator's.
	lockers, err := d.r.Users.Get(ctx, d.alice.ID)
	d.must(err)
	d.must(d.roles.Assign(ctx, carol.ID, lockers.Roles[len(lockers.Roles)-1].ID, nil, actor(d.boss)))
	d.link(d.boss, "9")
	for _, ext := range []string{"3", "9"} {
		if m := d.scan(ext, pt.Code); strings.Contains(m.Text, "what you can do") {
			t.Fatalf("%s got %+v", ext, m)
		}
		if r := d.press(ext, "door:m:"+strings.TrimPrefix(domain.QRPointTarget(pt.ID), "qr_point:")+":"+domain.PointActionKey("locks", "open")); strings.Contains(r.Text, "Opened") {
			t.Fatalf("%s opened: %q", ext, r.Text)
		}
	}
	// A guest of the flat's resident may; a neighbour's guest may not.
	d.issue(domain.NewGuestPass{Phone: "+380671110060"})
	d.scan("60", pt.Code)
	buttonAt(t, d.share("60", "+380671110060").Then.Keyboard, "Open")
	if _, _, err := d.s.Issue(ctx, domain.NewGuestPass{TypeID: d.typ.ID, Hours: 3, Phone: "+380671110061"}, actor(carol)); err != nil {
		t.Fatal(err)
	}
	d.scan("61", pt.Code)
	if act := d.share("61", "+380671110061"); act.Result != domain.DoorPhoneTaken {
		t.Fatalf("a neighbour's guest = %+v", act)
	}
}
