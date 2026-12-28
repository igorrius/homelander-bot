package domain_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

var useGates = domain.ModulePermission("gates", "use")

// guestEnv has the gates module, a "helpers" role that may use it and issue passes, and one pass type.
type guestEnv struct {
	*env
	rt      *domain.ModuleRuntime
	s       *domain.GuestPassService
	auth    *domain.AuthService
	msgr    *fakeMessenger
	boss    domain.User // an administrator
	alice   domain.User // a resident holding helpers
	helpers domain.Role
	typ     domain.GuestPassType
	events  []string
}

func newGuestEnv(t *testing.T) *guestEnv {
	t.Helper()
	e, rt := moduleEnv(t)
	e.realTime()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	en := func(ctxT) string { return "en" }
	n := &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en}
	g := &guestEnv{env: e, rt: rt, msgr: &fakeMessenger{}}
	g.s = &domain.GuestPassService{R: e.r, Now: e.clock.Now, Secret: invitationSecret, Region: "UA", Limits: ratelimit.New(e.clock.Now),
		Notifier: n, Messengers: domain.Messengers{"telegram": g.msgr}, I18n: tr, DefaultLocale: en,
		BotURL: func() string { return "https://t.me/house_bot" }}
	g.auth = &domain.AuthService{R: e.r, Now: e.clock.Now, Limits: ratelimit.New(e.clock.Now), Secret: invitationSecret, Region: "UA",
		Messenger: g.msgr, I18n: tr, CodeTTL: 5 * time.Minute, MaxAttempts: 5, IdleTTL: 12 * time.Hour, MaxTTL: 168 * time.Hour,
		PublicURL: invPublicURL, TokenTTL: time.Hour, Deliver: func(f func()) { f() }, Guests: g.s,
		Events: func(_ ctxT, topic string, _ map[string]any) { g.events = append(g.events, topic) }}
	g.setModule(true)
	g.boss = e.mkUser("+380500003000", admin)
	install(t, rt, gateManifest(), gateSource)
	g.helpers = e.mkRole("helpers", useGates)
	g.alice = e.mkResident("+380500003001", e.apt(e.house, 1), func(u *domain.User) { u.Locale = "en" })
	if err := e.roles.Assign(ctx, g.alice.ID, g.helpers.ID, nil, actor(g.boss)); err != nil {
		t.Fatal(err)
	}
	g.typ = g.saveType(domain.GuestPassType{Name: "Visitor", Enabled: true, Permissions: []domain.Permission{useGates},
		Issuers: domain.GuestPassIssuers{RoleIDs: []int64{g.helpers.ID}}, MaxActive: 2, MaxHours: 24})
	return g
}

// setModule turns the guest passes module on or off, as in the panel.
func (g *guestEnv) setModule(on bool) {
	g.t.Helper()
	mods := &domain.ModuleService{R: g.r, Now: g.clock.Now, Defs: []domain.ModuleDef{domain.GuestPassesDef()}}
	if _, err := mods.SetEnabled(ctx, domain.GuestPassesCode, on, domain.Actor{}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *guestEnv) saveType(in domain.GuestPassType) domain.GuestPassType {
	g.t.Helper()
	out, err := g.s.SaveType(ctx, in, actor(g.boss))
	if err != nil {
		g.t.Fatal(err)
	}
	return out
}

func (g *guestEnv) issue(in domain.NewGuestPass) (domain.GuestPass, string) {
	g.t.Helper()
	if in.TypeID == 0 {
		in.TypeID = g.typ.ID
	}
	if in.Hours == 0 {
		in.Hours = 3
	}
	p, link, err := g.s.Issue(ctx, in, actor(g.alice))
	if err != nil {
		g.t.Fatal(err)
	}
	_, payload, ok := strings.Cut(link, "https://t.me/house_bot?start=")
	if !ok || !regexp.MustCompile(`^pass_[A-Za-z0-9_-]{20,}$`).MatchString(payload) || len(payload) > 64 {
		g.t.Fatalf("link = %q", link)
	}
	return p, payload
}

// open opens a link; true when the bot answered without asking for the phone.
func (g *guestEnv) open(ext, payload string) bool {
	g.t.Helper()
	done, err := g.s.OnStart(ctx, "telegram", ext, ext, payload)
	if err != nil {
		g.t.Fatal(err)
	}
	return done
}

func (g *guestEnv) share(ext, phone string) domain.Activation {
	g.t.Helper()
	a, err := g.auth.ActivateChannel(ctx, "telegram", ext, ext, "", "Ivan  Guest", phone)
	if err != nil {
		g.t.Fatal(err)
	}
	return a
}

func (g *guestEnv) guest(ext, phone string, in domain.NewGuestPass) (domain.GuestPass, domain.User) {
	g.t.Helper()
	p, payload := g.issue(in)
	if g.open(ext, payload) {
		g.t.Fatal("a stranger must share the phone")
	}
	a := g.share(ext, phone)
	if a.Result != domain.GuestPassGranted || a.Then == nil {
		g.t.Fatalf("activation = %+v", a)
	}
	return g.pass(p.ID), a.User
}

func (g *guestEnv) pass(id int64) domain.GuestPass {
	g.t.Helper()
	p, err := g.r.GuestPasses.Get(ctx, id)
	if err != nil {
		g.t.Fatal(err)
	}
	return p
}

// may reports whether the person may use the gates in the bot, checking that the menu and the press agree.
func (g *guestEnv) may(id int64) bool {
	g.t.Helper()
	views, err := g.rt.BotActionsFor(ctx, id)
	if err != nil {
		g.t.Fatal(err)
	}
	_, err = g.rt.RunAction(ctx, "gates", "status", id, domain.ActionSurfaceBot)
	if err != nil && !errors.Is(err, domain.ErrActionForbidden) {
		g.t.Fatal(err)
	}
	if (err == nil) != (len(views) > 0) {
		g.t.Fatalf("menu %d, run %v", len(views), err)
	}
	return err == nil
}

func (g *guestEnv) sweep(want int) {
	g.t.Helper()
	if n, err := g.s.Sweep(ctx); err != nil || n != want {
		g.t.Fatalf("Sweep = %d, %v; want %d", n, err, want)
	}
}

func (g *guestEnv) told(id int64, part string) int {
	g.t.Helper()
	n := 0
	for _, it := range outbox(g.t, g.env, domain.GuestPassTarget(id)) {
		if strings.Contains(it.Msg.Text, part) {
			n++
		}
	}
	return n
}

func TestGuestPassLife(t *testing.T) {
	t.Parallel()
	g := newGuestEnv(t)
	g.link(g.alice, "7000")
	p, guest := g.guest("7001", "+380500003101", domain.NewGuestPass{Note: "Courier"})
	if p.Status != domain.GuestPassAccepted || !p.Begun || p.GuestID == nil || *p.GuestID != guest.ID ||
		guest.FirstName != "Ivan" || guest.LastName != "Guest" {
		t.Fatalf("pass %+v, guest %+v", p, guest)
	}
	if g.told(p.ID, "Ivan Guest accepted") != 1 {
		t.Error("the issuer was not told once")
	}
	if len(g.events) != 0 {
		t.Errorf("events = %v", g.events)
	}

	// The rights reach the bot's actions only.
	if !g.may(guest.ID) {
		t.Fatal("a guest may not use the pass")
	}
	if got, err := g.rt.RunAction(ctx, "gates", "open", guest.ID, domain.ActionSurfaceBot); err != nil || !got.OK {
		t.Fatalf("open: %+v, %v", got, err)
	}
	if last := kv(t, g.env, "gates", "last"); !strings.Contains(last, `"guest":true`) || !strings.Contains(last, `"resident":false`) ||
		!strings.Contains(last, `"permissions":["use"]`) {
		t.Errorf("event = %s", last)
	}
	if views, _ := g.rt.ActionsFor(ctx, guest.ID); len(views) != 0 {
		t.Error("the cabinet shows a guest's actions")
	}
	if _, err := g.rt.RunAction(ctx, "gates", "status", guest.ID, domain.ActionSurfaceCabinet); !errors.Is(err, domain.ErrActionForbidden) {
		t.Errorf("the cabinet runs a guest's action: %v", err)
	}
	if u := g.get(guest.ID); u.Can(useGates) || u.HasRole() || u.Resident() {
		t.Error("a guest is staff or a resident")
	}
	if _, _, err := g.auth.CabinetLink(ctx, "telegram", "7001"); !errors.Is(err, domain.ErrGuestOnly) {
		t.Errorf("cabinet link: %v", err)
	}
	before := len(g.msgr.messages())
	if err := g.auth.RequestCode(ctx, "+380500003101", public); err != nil || len(g.msgr.messages()) != before {
		t.Errorf("a guest got a login code: %v", err)
	}
	if us, _, err := g.r.Users.List(ctx, domain.UserFilter{Guests: ptr(false)}); err != nil ||
		slices.ContainsFunc(us, func(u domain.User) bool { return u.ID == guest.ID }) {
		t.Errorf("listed among the residents: %v", err)
	}

	// The end is exact; the sweep only tidies up.
	g.clock.t = p.EndsAt
	if g.may(guest.ID) {
		t.Error("the pass works after its end")
	}
	g.sweep(1)
	g.sweep(0)
	if p = g.pass(p.ID); p.EndReason != domain.GuestPassTimeOver || p.Note != "Courier" {
		t.Errorf("ended pass = %+v", p)
	}
	if g.told(p.ID, "has ended") != 1 || g.get(guest.ID).AccessEndedAt == nil {
		t.Error("the guest was not told or marked")
	}
	g.clock.t = g.clock.t.Add(domain.GuestDataKeep + time.Hour)
	g.sweep(0)
	if p = g.pass(p.ID); p.Note != "" || p.Phone != "" {
		t.Errorf("personal data kept: %+v", p)
	}
}

// Whatever takes the issuer's right away takes the guest's, at once.
func TestGuestPassFollowsIssuer(t *testing.T) {
	t.Parallel()
	for name, take := range map[string]func(g *guestEnv) error{
		"role taken": func(g *guestEnv) error { return g.roles.Unassign(ctx, g.alice.ID, g.helpers.ID, actor(g.boss)) },
		"type off": func(g *guestEnv) error {
			g.typ.Enabled = false
			_, err := g.s.SaveType(ctx, g.typ, actor(g.boss))
			return err
		},
		"issuers changed": func(g *guestEnv) error {
			g.typ.Issuers = domain.GuestPassIssuers{}
			_, err := g.s.SaveType(ctx, g.typ, actor(g.boss))
			return err
		},
		"account closed": func(g *guestEnv) error {
			u := g.get(g.alice.ID)
			u.Status = domain.StatusDisabled
			return g.r.Users.Update(ctx, &u)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := newGuestEnv(t)
			p, guest := g.guest("7001", "+380500003101", domain.NewGuestPass{})
			_, waiting := g.issue(domain.NewGuestPass{})
			if err := take(g); err != nil {
				t.Fatal(err)
			}
			if g.may(guest.ID) {
				t.Error("the guest still may")
			}
			if !g.open("7002", waiting) {
				if a := g.share("7002", "+380500003102"); a.Result != domain.GuestPassRefused {
					t.Errorf("accepted: %+v", a)
				}
			}
			g.sweep(2)
			if p = g.pass(p.ID); p.EndReason != domain.GuestPassIssuerGone {
				t.Errorf("reason = %q", p.EndReason)
			}
		})
	}
}

func TestGuestPassAccept(t *testing.T) {
	t.Parallel()
	g := newGuestEnv(t)

	// A typed phone: only that one works; the link then still waits for it.
	p, payload := g.issue(domain.NewGuestPass{Phone: "050 000 32 01"})
	if p.Phone != "+380500003201" {
		t.Fatalf("phone = %q", p.Phone)
	}
	g.open("8001", payload)
	if a := g.share("8001", "+380500003299"); a.Result != domain.GuestPassRefused {
		t.Fatalf("wrong phone: %+v", a)
	}
	if _, err := g.r.Users.GetByPhone(ctx, "+380500003299"); !errors.Is(err, domain.ErrNotFound) {
		t.Error("a refused guest left an account")
	}
	g.open("8002", payload)
	if a := g.share("8002", "+380500003201"); a.Result != domain.GuestPassGranted {
		t.Fatalf("right phone: %+v", a)
	}
	// One link, one person: a second one hears the neutral answer; the guest's own second look repeats the pass.
	if !g.open("8003", payload) || !strings.Contains(last(g.msgr), "doesn't work") {
		t.Errorf("second person: %q", last(g.msgr))
	}
	if !g.open("8002", payload) || !strings.Contains(last(g.msgr), "Your guest pass: Visitor") {
		t.Errorf("own second look: %q", last(g.msgr))
	}

	// A person the bot knows accepts at once and stays what they are.
	bob := g.mkResident("+380500003202", g.apt(g.house, 2), func(u *domain.User) { u.Locale = "en" })
	g.link(bob, "8004")
	p, payload = g.issue(domain.NewGuestPass{})
	if !g.open("8004", payload) || !g.may(bob.ID) {
		t.Errorf("known person: %q", last(g.msgr))
	}
	if _, _, err := g.auth.CabinetLink(ctx, "telegram", "8004"); err != nil {
		t.Errorf("a resident with a pass lost the cabinet: %v", err)
	}
	if err := g.s.Revoke(ctx, p.ID, actor(g.alice)); err != nil || g.may(bob.ID) || g.get(bob.ID).AccessEndedAt != nil {
		t.Errorf("revoked: %v", err)
	}
	if err := g.s.Revoke(ctx, p.ID, actor(g.alice)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("revoked twice: %v", err)
	}

	// Not oneself, not with an account that is blocked, not with a link that expired.
	g.link(g.alice, "8005")
	p, payload = g.issue(domain.NewGuestPass{})
	if !g.open("8005", payload) || g.pass(p.ID).Status != domain.GuestPassOpen {
		t.Error("the issuer accepted their own pass")
	}
	g.mkUser("+380500003203", func(u *domain.User) { u.Status = domain.StatusDisabled })
	g.open("8006", payload)
	if a := g.share("8006", "+380500003203"); a.Result != domain.GuestPassRefused {
		t.Errorf("blocked: %+v", a)
	}
	g.clock.t = p.EndsAt
	if !g.open("8007", payload) || g.pass(p.ID).Status != domain.GuestPassOpen {
		t.Error("an expired link was taken")
	}
}

func last(m *fakeMessenger) string {
	ms := m.messages()
	return ms[len(ms)-1].Text
}

func TestGuestPassAheadAndEnd(t *testing.T) {
	t.Parallel()
	g := newGuestEnv(t)
	start := g.clock.t.Add(5 * time.Hour)
	p, guest := g.guest("7001", "+380500003101", domain.NewGuestPass{StartsAt: &start, Hours: 2})
	g.sweep(0)
	if g.may(guest.ID) || p.Begun {
		t.Error("works before its start")
	}
	g.clock.t = start
	if !g.may(guest.ID) {
		t.Error("does not work from its start")
	}
	g.sweep(0)
	g.sweep(0)
	if g.told(p.ID, "works now") != 1 {
		t.Error("the guest was not told of the start once")
	}
	if _, err := g.s.SetEnd(ctx, p.ID, start.Add(25*time.Hour), actor(g.alice)); untilErr(err, "endsAt") != "too_long" {
		t.Errorf("beyond the type's length: %v", err)
	}
	if _, err := g.s.SetEnd(ctx, p.ID, start.Add(24*time.Hour), actor(g.alice)); err != nil {
		t.Fatal(err)
	}
	stranger := g.mkResident("+380500003103", g.apt(g.house, 3))
	if _, err := g.s.SetEnd(ctx, p.ID, start.Add(4*time.Hour), actor(stranger)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("someone else's pass: %v", err)
	}
	g.clock.t = start.Add(23 * time.Hour)
	if !g.may(guest.ID) {
		t.Error("the later end does not hold")
	}
	g.clock.t = start.Add(24 * time.Hour)
	if _, err := g.s.SetEnd(ctx, p.ID, start.Add(24*time.Hour), actor(g.alice)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a pass whose time is over came back: %v", err)
	}
}

func TestGuestPassIssueRules(t *testing.T) {
	t.Parallel()
	g := newGuestEnv(t)
	issue := func(u domain.User, in domain.NewGuestPass) error {
		if in.TypeID == 0 {
			in.TypeID = g.typ.ID
		}
		_, _, err := g.s.Issue(ctx, in, actor(u))
		return err
	}
	past, far := g.clock.t.Add(-time.Hour), g.clock.t.Add(31*24*time.Hour)
	for name, c := range map[string]struct {
		in          domain.NewGuestPass
		field, want string
	}{
		"no length": {domain.NewGuestPass{}, "hours", "invalid"},
		"too long":  {domain.NewGuestPass{Hours: 25}, "hours", "too_long"},
		"past":      {domain.NewGuestPass{Hours: 1, StartsAt: &past}, "startsAt", "past"},
		"too far":   {domain.NewGuestPass{Hours: 1, StartsAt: &far}, "startsAt", "too_far"},
		"phone":     {domain.NewGuestPass{Hours: 1, Phone: "12"}, "phone", "invalid"},
		"note":      {domain.NewGuestPass{Hours: 1, Note: strings.Repeat("я", 101)}, "note", "too_long"},
	} {
		if err := issue(g.alice, c.in); untilErr(err, c.field) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	bob := g.mkResident("+380500003301", g.apt(g.house, 2))
	if err := issue(bob, domain.NewGuestPass{Hours: 1}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("not an issuer: %v", err)
	}
	// All residents may issue, but bob can't use the gates himself, so he has nothing to pass on.
	g.typ.Issuers.Residents = true
	g.typ = g.saveType(g.typ)
	if err := issue(bob, domain.NewGuestPass{Hours: 1}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("passes on what he may not do: %v", err)
	}
	if err := g.setResidents(g.boss, useGates); err != nil {
		t.Fatal(err)
	}
	if err := issue(bob, domain.NewGuestPass{Hours: 1}); err != nil {
		t.Errorf("a resident who may: %v", err)
	}
	agent := actor(g.alice)
	agent.Via = domain.ViaMCP
	if _, _, err := g.s.Issue(ctx, domain.NewGuestPass{TypeID: g.typ.ID, Hours: 1}, agent); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an agent issued: %v", err)
	}
	// Two live passes each; an administrator has no such limit.
	g.issue(domain.NewGuestPass{})
	p, _ := g.issue(domain.NewGuestPass{})
	if err := issue(g.alice, domain.NewGuestPass{Hours: 1}); untilErr(err, "typeId") != "too_many" {
		t.Errorf("third: %v", err)
	}
	if err := g.s.Revoke(ctx, p.ID, actor(g.alice)); err != nil {
		t.Fatal(err)
	}
	if err := issue(g.alice, domain.NewGuestPass{Hours: 1}); err != nil {
		t.Errorf("after revoking one: %v", err)
	}
	for range 3 {
		if err := issue(g.boss, domain.NewGuestPass{Hours: 1}); err != nil {
			t.Errorf("administrator: %v", err)
		}
	}
	// The guest's right does not let them give passes in turn.
	_, guest := g.guest("7001", "+380500003101", domain.NewGuestPass{TypeID: g.saveType(domain.GuestPassType{Name: "Second", Enabled: true,
		Permissions: []domain.Permission{useGates}, Issuers: domain.GuestPassIssuers{Residents: true}, MaxActive: 1, MaxHours: 5}).ID})
	if types, err := g.s.Issuable(ctx, guest.ID); err != nil || len(types) != 0 {
		t.Errorf("a guest may issue %d, %v", len(types), err)
	}
}

func TestGuestPassTypes(t *testing.T) {
	t.Parallel()
	g := newGuestEnv(t)
	bad := domain.GuestPassType{Name: "visitor", Permissions: []domain.Permission{domain.PermFeedPublish}, MaxActive: 0, MaxHours: 10000,
		Issuers: domain.GuestPassIssuers{RoleIDs: []int64{g.role(domain.RoleKeyAdmin).ID}, StatusIDs: []int64{999}}}
	_, err := g.s.SaveType(ctx, bad, actor(g.boss))
	for f, want := range map[string]string{"name": "taken", "permissions": "invalid", "maxActive": "invalid", "maxHours": "invalid",
		"roleIds": "invalid", "statusIds": "invalid"} {
		if got := untilErr(err, f); got != want {
			t.Errorf("%s = %q, want %q", f, got, want)
		}
	}
	// roles.manage, and nobody adds a permission they lack.
	g.mkRole("editors", domain.PermRolesManage)
	editor := g.mkUser("+380500003401", holding("editors"))
	good := domain.GuestPassType{Name: "Other", Enabled: true, Permissions: []domain.Permission{useGates}, MaxActive: 1, MaxHours: 1}
	for _, u := range []domain.User{editor, g.alice} {
		if _, err := g.s.SaveType(ctx, good, actor(u)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s saved a type: %v", u.Phone, err)
		}
	}
	// An agent narrows by itself and proposes what widens.
	agent := actor(g.boss)
	agent.Via = domain.ViaMCP
	wider, narrower := g.typ, g.typ
	wider.MaxHours, narrower.MaxHours = 48, 12
	for _, c := range []struct {
		in   domain.GuestPassType
		want bool
	}{{wider, true}, {good, true}, {narrower, false}} {
		if got, err := g.s.NeedsApproval(ctx, c.in); err != nil || got != c.want {
			t.Errorf("NeedsApproval(%s, %d h) = %v, %v", c.in.Name, c.in.MaxHours, got, err)
		}
		if _, err := g.s.SaveType(ctx, c.in, agent); errors.Is(err, domain.ErrForbidden) != c.want {
			t.Errorf("agent saves %s, %d h: %v", c.in.Name, c.in.MaxHours, err)
		}
	}
	p, guest := g.guest("7001", "+380500003101", domain.NewGuestPass{})
	if v, err := g.s.TypeViews(ctx); err != nil || len(v) != 1 || v[0].Active != 1 {
		t.Errorf("views = %+v, %v", v, err)
	}
	if err := g.s.DeleteType(ctx, g.typ.ID, agent); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an agent deleted a type in use: %v", err)
	}
	if err := g.s.DeleteType(ctx, g.typ.ID, actor(g.boss)); err != nil {
		t.Fatal(err)
	}
	if p = g.pass(p.ID); p.EndReason != domain.GuestPassTypeDeleted || p.TypeID != 0 || p.TypeName != "Visitor" || g.may(guest.ID) {
		t.Errorf("pass of a deleted type = %+v", p)
	}
}

func TestGuestPassBot(t *testing.T) {
	t.Parallel()
	g := newGuestEnv(t)
	g.link(g.alice, "9001")
	bob := g.mkResident("+380500003501", g.apt(g.house, 2))
	if !g.s.InMenuFor(ctx, g.get(g.alice.ID)) || g.s.InMenuFor(ctx, bob) {
		t.Error("menu")
	}
	if done, err := g.s.OnCommand(ctx, "telegram", "9001", "9001"); err != nil || !done || !strings.Contains(last(g.msgr), "guest pass") {
		t.Fatalf("/guest: %v, %v", done, err)
	}
	press := func(data string) domain.ButtonReply {
		t.Helper()
		r, err := g.s.OnButton(ctx, "telegram", "9001", "1", data)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	id := itoa(g.typ.ID)
	r := press("gst:t:" + id)
	if n := len(r.Keyboard); n != 3 || r.Keyboard[1][0].Text != "1 day" || r.Keyboard[0][1].Data != "gst:n:"+id+":3" {
		t.Fatalf("lengths = %+v", r)
	}
	r = press("gst:n:" + id + ":3")
	_, payload, ok := strings.Cut(r.Text, "?start=")
	payload, _, _ = strings.Cut(payload, "\n")
	if !ok || g.open("7001", payload) || g.share("7001", "+380500003101").Result != domain.GuestPassGranted {
		t.Fatalf("link = %q", r.Text)
	}
	if r = press("gst:"); !strings.Contains(r.Text, "Visitor, Ivan Guest: accepted") {
		t.Errorf("list = %q", r.Text)
	}
	live, err := g.r.GuestPasses.Live(ctx)
	if err != nil || len(live) != 1 {
		t.Fatal(err)
	}
	if r = press("gst:r:" + itoa(live[0].ID)); !strings.Contains(r.Text, "Ivan Guest") || g.pass(live[0].ID).Status != domain.GuestPassAccepted {
		t.Errorf("confirm = %q", r.Text)
	}
	if r = press("gst:y:" + itoa(live[0].ID)); !strings.Contains(r.Text, "revoked") || g.may(*live[0].GuestID) {
		t.Errorf("revoked = %q", r.Text)
	}
}

// While the module is off, an accepted pass gives nothing, nobody issues or accepts one and the types can't be changed;
// turned on again, a pass whose time is not over works as before.
func TestGuestPassModuleOff(t *testing.T) {
	g := newGuestEnv(t)
	if domain.GuestPassesDef().DefaultEnabled {
		t.Fatal("the module must be off by default")
	}
	p, guest := g.guest("900", "+380500009900", domain.NewGuestPass{})
	_, waiting := g.issue(domain.NewGuestPass{})
	if !g.may(guest.ID) {
		t.Fatal("the guest may not open while the module is on")
	}
	g.setModule(false)
	if g.may(guest.ID) {
		t.Error("the pass works while the module is off")
	}
	if types, err := g.s.Issuable(ctx, g.alice.ID); err != nil || len(types) != 0 {
		t.Errorf("issuable = %v %v", types, err)
	}
	if mine, err := g.s.Mine(ctx, g.alice.ID); err != nil || len(mine) != 0 {
		t.Errorf("mine = %v %v", mine, err)
	}
	if _, _, err := g.s.Issue(ctx, domain.NewGuestPass{TypeID: g.typ.ID, Hours: 1}, actor(g.alice)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("issue = %v", err)
	}
	if _, err := g.s.SaveType(ctx, g.typ, actor(g.boss)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("save type = %v", err)
	}
	if !g.open("901", waiting) { // answered at once: no phone is asked for
		t.Error("a link asks for a phone while the module is off")
	}
	g.sweep(0)
	g.setModule(true)
	if !g.may(guest.ID) || g.pass(p.ID).Status != domain.GuestPassAccepted {
		t.Error("the pass does not work after the module is on again")
	}
}
