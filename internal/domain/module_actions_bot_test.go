package domain_test

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func TestModuleActionsBot(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Limits.Timeout = 300 * time.Millisecond
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	rt.I18n, rt.DefaultLocale = tr, func(_ ctxT) string { return "en" }
	var menuChanged atomic.Int32
	rt.MenuChanged = func() { menuChanged.Add(1) }
	msgr := &fakeMessenger{}
	bot := &domain.ModuleActionsBot{RT: rt, Messengers: domain.Messengers{"telegram": msgr}}
	ls := &domain.LabelService{R: e.r, Now: e.clock.Now}
	boss := e.mkUser("+380500000071", admin)
	a := actor(boss)
	gate, err := ls.Create(ctx, "Barrier users", "", a)
	e.must(err)

	install(t, rt, gateManifest(), gateSource)
	if menuChanged.Load() != 1 {
		t.Errorf("after install: refreshed %d", menuChanged.Load())
	}
	if _, err := rt.SaveSettings(ctx, "gates", raw(`{"users":[`+itoa(gate.ID)+`]}`), a); err != nil {
		t.Fatal(err)
	}
	alice := e.mkUser("+380500000072", func(u *domain.User) { u.Locale = "en" })
	e.link(alice, "772")
	press := func(data string) domain.ButtonReply {
		t.Helper()
		r, err := bot.OnButton(ctx, "telegram", "772", "1", data)
		if err != nil {
			t.Fatalf("press %s: %v", data, err)
		}
		return r
	}

	// Someone the bot does not know gets the usual help; a person without access is told there is nothing yet.
	if taken, err := bot.OnCommand(ctx, "telegram", "999", "999"); taken || err != nil {
		t.Errorf("stranger: %v %v", taken, err)
	}
	if taken, err := bot.OnCommand(ctx, "telegram", "772", "772"); !taken || err != nil || !strings.Contains(msgr.sends[0].Msg.Text, "nothing here") {
		t.Fatalf("no access: %v %v %+v", taken, err, msgr.sends)
	}

	// /services is in the menu of the people who have an action to use.
	if bot.InMenuFor(ctx, alice) {
		t.Error("/services in the menu of someone without access")
	}

	// With access: the module (its state once it keeps one) and a button per action, two in a row, and Refresh.
	e.must(ls.SetLabels(ctx, userT(alice), []int64{gate.ID}, a))
	if !bot.InMenuFor(ctx, alice) {
		t.Error("/services not in the menu of someone with access")
	}
	if taken, err := bot.OnCommand(ctx, "telegram", "772", "772"); !taken || err != nil {
		t.Fatal(err)
	}
	menu := msgr.sends[1].Msg
	if !strings.Contains(menu.Text, "• Gates") || len(menu.Keyboard) != 4 || menu.Keyboard[0][0].Data != "ma:gates:open" ||
		menu.Keyboard[0][0].Text != "Open" || len(menu.Keyboard[0]) != 2 || menu.Keyboard[3][0].Data != "ma:" {
		t.Fatalf("menu = %+v", menu)
	}

	// An action that asks first; nothing runs until "Yes".
	if busy := bot.BusyText(ctx, "telegram", "772", "ma:gates:open"); busy != "" {
		t.Errorf("busy before confirming = %q", busy)
	}
	r := press("ma:gates:open")
	if !strings.Contains(r.Text, "Open: are you sure?") || r.Keyboard[0][0].Data != "ma:gates:open:y" || r.Keyboard[0][1].Data != "ma:" {
		t.Fatalf("confirm = %+v", r)
	}
	if _, err := e.r.InstalledModules.KVGet(ctx, "gates", "last", e.clock.Now()); err == nil {
		t.Fatal("ran before confirming")
	}
	if busy := bot.BusyText(ctx, "telegram", "772", "ma:gates:open:y"); busy != "⏳ Open…" {
		t.Errorf("busy = %q", busy)
	}
	r = press("ma:gates:open:y")
	if !strings.HasPrefix(r.Text, "✅ Open: Opening") || !strings.Contains(r.Text, "Gates: open") || len(r.Keyboard) != 4 {
		t.Fatalf("opened = %+v", r)
	}
	if r := press("ma:gates:open:y"); !strings.HasPrefix(r.Text, "⏱ Open: please wait 10 s") {
		t.Errorf("cooldown = %q", r.Text)
	}
	if r := press("ma:gates:status"); !strings.HasPrefix(r.Text, "✅ Status: It is open") {
		t.Errorf("status = %q", r.Text)
	}
	if r := press("ma:gates:busy"); !strings.HasPrefix(r.Text, "⚠️ Busy didn't work") {
		t.Errorf("timeout = %q", r.Text)
	}
	if r := press("ma:"); !strings.HasPrefix(r.Text, "What you can do") {
		t.Errorf("menu again = %q", r.Text)
	}

	// A stale or forged press runs nothing.
	if r := press("ma:gates:fly"); !strings.HasPrefix(r.Text, "This is not available") {
		t.Errorf("unknown action = %q", r.Text)
	}
	if _, err := bot.OnButton(ctx, "telegram", "772", "1", "ma:gates"); err == nil {
		t.Error("bad data taken")
	}
	e.must(ls.SetLabels(ctx, userT(alice), nil, a))
	if r := press("ma:gates:open:y"); !strings.HasPrefix(r.Text, "⛔ You may not use this") || !strings.Contains(r.Text, "nothing here") {
		t.Errorf("label taken off = %q", r.Text)
	}
	calls, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleAction}, Limit: 1})
	if len(calls) != 1 || calls[0].Details["result"] != "forbidden" || calls[0].Details["surface"] != "bot" {
		t.Errorf("refusal audit = %+v", calls)
	}
	if r, err := bot.OnButton(ctx, "telegram", "999", "1", "ma:gates:open:y"); err != nil || !r.Keep {
		t.Errorf("stranger's press = %+v, %v", r, err)
	}
}

func TestServicesMenuForPermissionHolder(t *testing.T) {
	t.Parallel()
	_, rt, h, res, a := rightsEnv(t)
	bot := &domain.ModuleActionsBot{RT: rt}
	if !bot.InMenuFor(ctx, h) || !bot.InMenuFor(ctx, a) {
		t.Error("/services not in the menu of someone holding the action's permission")
	}
	if bot.InMenuFor(ctx, res) {
		t.Error("/services in the menu of a resident without the permission")
	}
}
