package domain_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

type doorEnv struct {
	*env
	svc      *domain.DoorService
	auth     *domain.AuthService
	msgr     *fakeMessenger
	flat     int64
	owner    domain.User // of flat 1, channel 100
	tenant   domain.User // of flat 1, channel 200
	neighbor domain.User // of flat 2, channel 300
	point    domain.QRPoint
}

// newDoorEnv: the doorbell is on, the house has a code, and flat 1 has an owner and a tenant.
func newDoorEnv(t *testing.T) *doorEnv {
	t.Helper()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	e.must(err)
	d := &doorEnv{env: e, msgr: &fakeMessenger{}}
	mods := &domain.ModuleService{R: e.r, Now: e.clock.Now}
	secret := []byte("0123456789abcdef0123456789abcdef")
	limits := ratelimit.New(e.clock.Now)
	d.svc = &domain.DoorService{R: e.r, Now: e.clock.Now, Modules: mods, I18n: tr, DefaultLocale: func(context.Context) string { return "en" },
		Notifier: &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr}, Messengers: domain.Messengers{"telegram": d.msgr},
		Limits: limits, PublicURL: "https://example.org/", Secret: secret}
	if d.svc.Def().DefaultEnabled {
		t.Fatal("a built-in module is off by default")
	}
	mods.Defs = []domain.ModuleDef{on(d.svc.Def())}
	d.auth = &domain.AuthService{R: e.r, Now: e.clock.Now, Limits: limits, Secret: secret, Region: "UA", Messenger: d.msgr, I18n: tr,
		CodeTTL: 5 * time.Minute, MaxAttempts: 5, Doors: d.svc, Deliver: func(f func()) { f() }}
	en := func(u *domain.User) { u.Locale = "en" }
	d.flat = e.apt(e.house, 1)
	d.owner = e.mkResident("+380500000001", d.flat, en, func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Koval" })
	d.tenant = e.mkResident("+380500000002", e.apt(e.house, 3), en)
	d.neighbor = e.mkResident("+380500000003", e.apt(e.house, 2), en)
	d.live(d.tenant, d.flat, "tenant")
	for u, ext := range map[*domain.User]string{&d.owner: "100", &d.tenant: "200", &d.neighbor: "300"} {
		e.link(*u, ext)
	}
	d.point, err = d.svc.CreatePoint(ctx, domain.PointInput{HouseID: e.house.ID}, actor(d.owner))
	e.must(err)
	return d
}

// live makes a person's only residency one of the premise with the status.
func (d *doorEnv) live(u domain.User, premise int64, status string) {
	d.t.Helper()
	sts, err := d.r.Statuses.List(ctx, true)
	d.must(err)
	i := slices.IndexFunc(sts, func(s domain.ResidencyStatus) bool { return s.Code == status })
	if i < 0 {
		d.t.Fatalf("no status %q", status)
	}
	if _, err := d.db.ExecContext(ctx, `UPDATE residencies SET premise_id = ?, status_id = ? WHERE user_id = ?`, premise, sts[i].ID, u.ID); err != nil {
		d.t.Fatal(err)
	}
}

func (d *doorEnv) last() domain.OutMessage {
	d.t.Helper()
	d.msgr.mu.Lock()
	defer d.msgr.mu.Unlock()
	if len(d.msgr.sends) == 0 {
		d.t.Fatal("the bot said nothing")
	}
	return d.msgr.sends[len(d.msgr.sends)-1].Msg
}

func (d *doorEnv) scan(ext, code string) domain.OutMessage {
	d.t.Helper()
	if done, err := d.svc.OnStart(ctx, "telegram", ext, "chat"+ext, domain.DoorStartPrefix+code); err != nil || !done {
		d.t.Fatalf("scan = %v, %v", done, err)
	}
	return d.last()
}

func (d *doorEnv) share(ext, phone string) domain.Activation {
	d.t.Helper()
	act, err := d.auth.ActivateChannel(ctx, "telegram", ext, "chat"+ext, "", "Taras <b>", phone)
	d.must(err)
	return act
}

func (d *doorEnv) write(ext, text string) domain.OutMessage {
	d.t.Helper()
	if taken, err := d.svc.OnText(ctx, "telegram", ext, text); err != nil || !taken {
		d.t.Fatalf("text %q = %v, %v", text, taken, err)
	}
	return d.last()
}

func (d *doorEnv) press(ext, data string) domain.ButtonReply {
	d.t.Helper()
	r, err := d.svc.OnButton(ctx, "telegram", ext, "1", data)
	d.must(err)
	return r
}

// ring goes from the scan to the ring of a flat; the outsider's phone is known after their first one.
func (d *doorEnv) ring(ext, number string) string {
	d.t.Helper()
	if d.scan(ext, d.point.Code).AskPhone != "" {
		if act := d.share(ext, "+38067111"+(ext + "0000")[:4]); act.Result != domain.DoorPhoneTaken {
			d.t.Fatalf("share = %+v", act)
		}
	}
	d.write(ext, number)
	return d.press(ext, "door:w:courier").Text
}

func (d *doorEnv) incoming(u domain.User) []domain.MyDoorCall {
	d.t.Helper()
	cs, err := d.svc.MyCalls(ctx, u.ID)
	d.must(err)
	return cs
}

func (d *doorEnv) told(c domain.MyDoorCall) []domain.OutboxItem {
	d.t.Helper()
	items, err := d.r.Outbox.ListByOrigin(ctx, "doorv:"+itoa(c.Call.ID))
	d.must(err)
	return items
}

func (d *doorEnv) door(u domain.User) domain.MyDoor {
	d.t.Helper()
	ds, err := d.svc.MyDoors(ctx, u.ID)
	d.must(err)
	if len(ds) != 1 {
		d.t.Fatalf("doors = %+v", ds)
	}
	return ds[0]
}

func TestDoorOutsiderRings(t *testing.T) {
	d := newDoorEnv(t)
	if m := d.scan("900", d.point.Code); m.AskPhone == "" || len(m.Keyboard) != 0 || !strings.Contains(m.Text, "30 days") {
		t.Fatalf("first message = %+v", m)
	}
	// No phone, no ring: neither text nor a button gets through.
	if taken, err := d.svc.OnText(ctx, "telegram", "900", "1"); err != nil || taken {
		t.Fatalf("text without a phone = %v, %v", taken, err)
	}
	d.press("900", "door:w:courier")
	act := d.share("900", outsiderPhone)
	if act.Result != domain.DoorPhoneTaken || act.Then == nil {
		t.Fatalf("share = %+v", act)
	}
	if _, err := d.r.Users.GetByPhone(ctx, outsiderPhone); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a visitor became a user: %v", err)
	}
	if m := d.write("900", "77"); !strings.Contains(m.Text, "no such number") {
		t.Fatalf("unknown flat = %q", m.Text)
	}
	if m := d.write("900", " 1 "); len(m.Keyboard) != 3 {
		t.Fatalf("who = %+v", m)
	}
	if got := d.press("900", "door:w:courier").Text; !strings.Contains(got, "ringing") {
		t.Fatalf("ringing = %q", got)
	}
	cs := d.incoming(d.tenant)
	if len(cs) != 1 || !strings.Contains(cs[0].Visitor, outsiderPhone) || len(cs[0].Answers) != 4 {
		t.Fatalf("tenant's rings = %+v", cs)
	}
	if n := len(d.incoming(d.owner)) + len(d.incoming(d.neighbor)); n != 0 {
		t.Fatalf("%d others were rung", n)
	}
	items, err := d.r.Outbox.ListByOrigin(ctx, "door:"+itoa(cs[0].Call.ID))
	d.must(err)
	if len(items) != 1 || strings.Contains(items[0].Msg.Text, "<b>, ") || !strings.Contains(items[0].Msg.Text, "Taras &lt;b&gt;") {
		t.Fatalf("message = %+v", items)
	}

	r := d.press("200", "door:a:"+itoa(cs[0].Call.ID)+":coming")
	if len(r.Keyboard) != 1 {
		t.Fatalf("after coming = %+v", r)
	}
	d.press("200", "door:a:"+itoa(cs[0].Call.ID)+":phone")
	told := d.told(cs[0])
	if len(told) != 2 || !strings.Contains(told[1].Msg.Text, d.tenant.Phone) || strings.Contains(told[1].Msg.Text, d.tenant.LastName) {
		t.Fatalf("visitor was told %+v", told)
	}
	if _, err := d.svc.Answer(ctx, d.neighbor.ID, cs[0].Call.ID, domain.AnswerComing); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a neighbour answered: %v", err)
	}
}

func TestDoorNobodyThereLooksTheSame(t *testing.T) {
	d := newDoorEnv(t)
	d.ring("900", "1")
	d.ring("901", "7") // nobody of flat 7 is in the system
	empty, err := d.r.DoorCalls.Get(ctx, d.incoming(d.tenant)[0].Call.ID+1)
	d.must(err)
	if len(empty.Targets) != 0 {
		t.Fatalf("targets = %+v", empty.Targets)
	}
	d.clock.Advance(domain.DoorCallWait)
	n, err := d.svc.RunCalls(ctx)
	if err != nil || n != 2 {
		t.Fatalf("ended %d, %v", n, err)
	}
	c := d.incoming(d.tenant)[0]
	a, b := d.told(c), d.told(domain.MyDoorCall{Call: empty})
	if len(a) != 1 || len(b) != 1 || strings.Replace(a[0].Msg.Text, "1", "7", 1) != b[0].Msg.Text {
		t.Fatalf("told %+v and %+v", a, b)
	}
	if c.Call.State != domain.CallExpired || len(c.Answers) != 0 {
		t.Fatalf("ended = %+v", c)
	}
	if _, err := d.svc.Answer(ctx, d.tenant.ID, c.Call.ID, domain.AnswerComing); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("late answer = %v", err)
	}
	// Rings go after 30 days.
	d.clock.Advance(domain.DoorCallKeep)
	_, err = d.svc.RunCalls(ctx)
	d.must(err)
	if _, err := d.r.DoorCalls.Get(ctx, c.Call.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("old ring = %v", err)
	}
}

func TestDoorOwnerAndTenant(t *testing.T) {
	d := newDoorEnv(t)
	no, yes := false, true
	check := func(name string, u domain.User, rings bool, reason string) {
		t.Helper()
		if x := d.door(u); x.Rings != rings || x.Reason != reason {
			t.Errorf("%s: rings %v (%s), want %v (%s)", name, x.Rings, x.Reason, rings, reason)
		}
	}
	check("tenant by the rule", d.tenant, true, domain.RingOn)
	check("owner with a tenant", d.owner, false, domain.RingTenant)
	d.must(d.svc.SetRing(ctx, d.owner.ID, d.flat, &yes))
	check("owner who chose", d.owner, true, domain.RingChosen)
	d.must(d.svc.SetRing(ctx, d.owner.ID, d.flat, nil))
	d.must(d.svc.Mute(ctx, d.tenant.ID, d.flat, false))
	check("muted tenant", d.tenant, false, domain.RingMuted)
	check("quiet hours don't wake the owner", d.owner, false, domain.RingTenant)
	d.clock.Advance(domain.DoorMute)
	check("quiet hours over", d.tenant, true, domain.RingOn)
	d.must(d.svc.SetRing(ctx, d.tenant.ID, d.flat, &no))
	check("tenant off", d.tenant, false, domain.RingChosen)
	check("owner again", d.owner, true, domain.RingOn)
	d.must(d.svc.SetRing(ctx, d.tenant.ID, d.flat, nil))
	d.live(d.tenant, d.apt(d.house, 3), "tenant")
	check("owner after the tenant left", d.owner, true, domain.RingOn)
	if err := d.svc.SetRing(ctx, d.neighbor.ID, d.flat, &no); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another's flat = %v", err)
	}
}

func TestDoorLimitsAndSpam(t *testing.T) {
	d := newDoorEnv(t)
	d.ring("900", "1")
	if got := d.ring("900", "1"); !strings.Contains(got, "Too many") {
		t.Fatalf("at once again = %q", got)
	}
	id := d.incoming(d.tenant)[0].Call.ID
	d.press("200", "door:a:"+itoa(id)+":spam")
	if n := len(d.told(d.incoming(d.tenant)[0])); n != 0 {
		t.Fatalf("the visitor was told of the spam mark: %d", n)
	}
	d.clock.Advance(3 * time.Minute)
	d.ring("900", "1")
	if n := len(d.incoming(d.tenant)); n != 1 {
		t.Fatalf("a barred visitor rang: %d", n)
	}
	// Another resident of the house is still rung.
	d.ring("900", "2")
	if n := len(d.incoming(d.neighbor)); n != 1 {
		t.Fatalf("neighbour's rings = %d", n)
	}
	_, err := d.svc.SaveSettings(ctx, domain.DoorSettings{CallsPerDay: 3}, actor(d.owner))
	d.must(err)
	d.clock.Advance(3 * time.Minute)
	if got := d.ring("900", "2"); !strings.Contains(got, "Too many") {
		t.Fatalf("over the day's limit = %q", got)
	}
}

func TestDoorFlatSignAndResident(t *testing.T) {
	d := newDoorEnv(t)
	if _, err := d.svc.MakeFlatPoint(ctx, d.neighbor.ID, d.flat, false, actor(d.neighbor)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a code for another's flat = %v", err)
	}
	p, err := d.svc.MakeFlatPoint(ctx, d.owner.ID, d.flat, false, actor(d.owner))
	d.must(err)
	same, err := d.svc.MakeFlatPoint(ctx, d.tenant.ID, d.flat, false, actor(d.tenant))
	if err != nil || same.Code != p.Code {
		t.Fatalf("the flat's code for its other resident = %q, %v", same.Code, err)
	}
	// A resident of the house shares nothing and types nothing at a flat's own door.
	if m := d.scan("300", p.Code); m.AskPhone != "" || len(m.Keyboard) != 3 {
		t.Fatalf("a neighbour's scan = %+v", m)
	}
	d.press("300", "door:w:guest")
	if cs := d.incoming(d.tenant); len(cs) != 1 || !strings.Contains(cs[0].Visitor, "(resident)") || strings.Contains(cs[0].Visitor, d.neighbor.Phone) {
		t.Fatalf("rings = %+v", cs)
	}
	// Those who manage the shared points neither see nor change it.
	ps, err := d.svc.Points(ctx, "en")
	d.must(err)
	if len(ps) != 1 || !errors.Is(d.svc.RemovePoint(ctx, p.ID, actor(d.owner)), domain.ErrNotFound) {
		t.Fatalf("points = %+v", ps)
	}
	next, err := d.svc.MakeFlatPoint(ctx, d.owner.ID, d.flat, true, actor(d.owner))
	d.must(err)
	if m := d.scan("901", p.Code); !strings.Contains(m.Text, "doesn’t work") {
		t.Fatalf("the old code = %q", m.Text)
	}
	link, place, _, err := d.svc.QRBotLink(ctx, "https://t.me/bot", next.Code, "en")
	if err != nil || link != "https://t.me/bot?start=door_"+next.Code || !strings.Contains(place, "1") {
		t.Fatalf("link = %q, %q, %v", link, place, err)
	}
	sign, err := d.svc.FlatSign(ctx, d.owner.ID, d.flat, "en")
	d.must(err)
	if sign.Values["number"] != "1" || len(sign.Templates) != 4 || len(sign.Modules) < 21 {
		t.Fatalf("sign = %+v", sign.Values)
	}
}

func TestDoorCommunityGateAsksTheHouse(t *testing.T) {
	d := newDoorEnv(t)
	other := d.mkHouse("2", 1, 3)
	gate, err := d.svc.CreatePoint(ctx, domain.PointInput{Name: " Main  gate "}, actor(d.owner))
	d.must(err)
	if _, err := d.svc.CreatePoint(ctx, domain.PointInput{HouseID: d.house.ID}, actor(d.owner)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a second code of a house = %v", err)
	}
	if m := d.scan("300", gate.Code); !strings.Contains(m.Text, "Main gate") || len(m.Keyboard) != 3 {
		t.Fatalf("houses = %+v", m)
	}
	d.press("300", "door:h:"+itoa(other.ID))
	if m := d.write("300", "7"); !strings.Contains(m.Text, "no such number") {
		t.Fatalf("a flat of the other house = %q", m.Text)
	}
	d.press("300", "door:h:"+itoa(d.house.ID))
	d.write("300", "1")
	d.press("300", "door:w:guest")
	if n := len(d.incoming(d.tenant)); n != 1 {
		t.Fatalf("rings = %d", n)
	}
}

func TestSignTemplates(t *testing.T) {
	d := newDoorEnv(t)
	builtin, err := d.svc.BuiltinSigns("en")
	d.must(err)
	for _, x := range builtin {
		if err := domain.CheckSign(x.Kind, x.SVG); err != nil {
			t.Errorf("%s %s: %v", x.Builtin, x.Kind, err)
		}
	}
	const head = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 170">`
	const code = `<rect data-qr="" x="10" y="10" width="50" height="50" fill="#111111"/>`
	const good = head + `<text data-fit="90">{{number}}</text>` + code + `</svg>`
	for name, tc := range map[string]struct{ svg, why string }{
		"good":              {good, ""},
		"script":            {head + `<script>1</script>` + code + `</svg>`, "not allowed"},
		"style":             {head + `<style>a{}</style>` + code + `</svg>`, "not allowed"},
		"event":             {head + `<g onclick="x"/>` + code + `</svg>`, "event"},
		"outside picture":   {head + `<image href="https://example.org/a.png"/>` + code + `</svg>`, "carries its picture"},
		"outside url":       {head + `<rect fill="url(https://example.org/#a)"/>` + code + `</svg>`, "url()"},
		"javascript link":   {head + `<use href="javascript:1"/>` + code + `</svg>`, "links go only"},
		"doctype":           {`<!DOCTYPE svg>` + good, "DOCTYPE"},
		"no code":           {head + `<text>{{number}}</text></svg>`, "exactly one"},
		"two codes":         {head + `<text>{{number}}</text>` + code + code + `</svg>`, "exactly one"},
		"small code":        {head + `<text>{{number}}</text><rect data-qr="" width="20" height="20" fill="#111111"/></svg>`, "25 mm"},
		"light code":        {head + `<text>{{number}}</text><rect data-qr="" width="50" height="50" fill="#eeeeee"/></svg>`, "too light"},
		"placeholder":       {head + `<text>{{phone}}</text>` + code + `</svg>`, "unknown placeholder"},
		"no number":         {head + code + `</svg>`, "{{number}}"},
		"size":              {strings.Replace(good, "120 170", "12 17", 1), "viewBox"},
		"not closed":        {head + code, "well-formed"},
		"another namespace": {strings.Replace(good, "2000/svg", "1999/xhtml", 1), "namespace"},
	} {
		err := domain.CheckSign(domain.SignFlat, tc.svg)
		if tc.why == "" && err != nil || tc.why != "" && (err == nil || !strings.Contains(err.Error(), tc.why)) {
			t.Errorf("%s: %v, want %q", name, err, tc.why)
		}
	}

	other := d.mkHouse("2", 1, 1)
	_, err = d.svc.MakeFlatPoint(ctx, d.owner.ID, d.flat, false, actor(d.owner))
	d.must(err)
	names := func() []string {
		t.Helper()
		s, err := d.svc.FlatSign(ctx, d.owner.ID, d.flat, "en")
		d.must(err)
		out := []string{}
		for _, x := range s.Templates {
			out = append(out, x.Name)
		}
		return out
	}
	own, err := d.svc.SaveSignTemplate(ctx, domain.SignTemplate{Name: "Ours", Kind: domain.SignFlat, SVG: good, Enabled: true}, actor(d.owner))
	d.must(err)
	if got := names(); len(got) != 5 || got[0] != "Ours" {
		t.Fatalf("designs = %v", got)
	}
	own.HouseID = other.ID
	_, err = d.svc.SaveSignTemplate(ctx, own, actor(d.owner))
	d.must(err)
	if got := names(); len(got) != 4 {
		t.Fatalf("another house's design is offered: %v", got)
	}
	d.must(d.svc.RemoveSignTemplate(ctx, own.ID, actor(d.owner)))
	if err := d.svc.RemoveSignTemplate(ctx, own.ID, actor(d.owner)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted twice = %v", err)
	}
}
