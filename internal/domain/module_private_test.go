package domain_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const privateSource = `
export function on_event(e) {
  if (e.type === "button") {
    try { homelander.kv.set("reply", homelander.msg.reply("Your pair is flat 7", {buttons: [[{text: "Thanks", data: "ok"}]]})); }
    catch (err) { homelander.kv.set("reply", err.code); }
    return;
  }
  const p = e.data.payload;
  const one = (k, f) => { try { homelander.kv.set(k, f()); } catch (err) { homelander.kv.set(k, err.code); } };
  one("flat", () => homelander.msg.send_premise(p.flat, "Hello, flat", {buttons: [[{text: "Got it", data: "got"}]]}));
  one("owners", () => homelander.msg.send_premise(p.flat, "Owners only", {statuses: ["owner"]}));
  one("empty", () => homelander.msg.send_premise(p.empty, "Anyone?"));
  one("missing", () => homelander.msg.send_premise(999999, "Ghost"));
  one("blank", () => homelander.msg.send_premise(p.flat, " "));
  one("notbutton", () => homelander.msg.reply("Hi"));
  if (p.del) one("del", () => homelander.msg.delete(homelander.kv.get("flat").ref));
}`

func TestModulePrivateMessages(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	sts, err := e.r.Statuses.List(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]domain.ResidencyStatus{}
	for _, s := range sts {
		byCode[s.Code] = s
	}
	flat, empty := e.apt(e.house, 5), e.apt(e.house, 6)
	owner := e.mkUser("+380500000031")
	e.link(owner, "631")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: owner.ID, PremiseID: flat, StatusID: byCode["owner"].ID}))
	tenant := e.mkUser("+380500000032")
	e.link(tenant, "632")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: tenant.ID, PremiseID: flat, StatusID: byCode["tenant"].ID}))
	offline := e.mkUser("+380500000033") // no messenger account
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: offline.ID, PremiseID: flat, StatusID: byCode["owner"].ID}))
	pending := e.mkUser("+380500000034", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(pending, "634")
	e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: pending.ID, PremiseID: flat, StatusID: byCode["owner"].ID}))

	fire := func(del bool) {
		t.Helper()
		rt.OnCoreEvent(ctx, "santa.go", map[string]any{"flat": flat, "empty": empty, "del": del})
		drain(t, rt)
	}
	origin := domain.ModuleOrigin("santa")

	// Without the permission both calls are refused.
	m := manifest("santa", []string{"bus:santa.go", "button"}, []string{"santa.*"}, nil)
	install(t, rt, m, privateSource)
	fire(false)
	for _, k := range []string{"flat", "notbutton"} {
		if got := kv(t, e, "santa", k); got != `"forbidden"` {
			t.Errorf("%s without messages.private = %s", k, got)
		}
	}

	m.Version, m.Messages.Private = "1.0.1", true
	install(t, rt, m, privateSource)
	// Shadow mode: the admin sees it privately, with the premise it would have gone to; residents get nothing.
	fire(false)
	if got := kv(t, e, "santa", "flat"); !strings.Contains(got, `"queued":true`) || !strings.Contains(got, `"shadow":true`) {
		t.Errorf("shadow send = %s", got)
	}
	items := outbox(t, e, origin)
	for _, it := range items {
		if it.To.ChatID != "501" {
			t.Errorf("shadow mode reached %s", it.To.ChatID)
		}
	}
	if len(items) != 2 || !strings.Contains(items[0].Msg.Text, "Hello, flat") || !strings.Contains(items[0].Msg.Text, "5") {
		t.Fatalf("shadow outbox = %+v", items)
	}

	if _, err := rt.SetShadow(ctx, "santa", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	fire(false)
	got := kv(t, e, "santa", "flat")
	if !strings.Contains(got, `"queued":true`) || !strings.Contains(got, `"shadow":false`) || strings.Contains(got, itoa(owner.ID)) {
		t.Errorf("send = %s", got)
	}
	if got := kv(t, e, "santa", "owners"); !strings.Contains(got, `"queued":true`) {
		t.Errorf("owners = %s", got)
	}
	if got := kv(t, e, "santa", "empty"); !strings.Contains(got, `"queued":false`) || !strings.Contains(got, `"ref":""`) {
		t.Errorf("an empty premise = %s", got)
	}
	for k, want := range map[string]string{"missing": `"not_found"`, "blank": `"invalid"`, "notbutton": `"invalid"`} {
		if got := kv(t, e, "santa", k); got != want {
			t.Errorf("%s = %s, want %s", k, got, want)
		}
	}
	to := map[string][]string{}
	for _, it := range outbox(t, e, origin)[2:] {
		to[it.To.ChatID] = append(to[it.To.ChatID], it.Msg.Text)
	}
	// The flat's active residents who use the bot: both get the message, only the owner the owners' one.
	if strings.Join(to["631"], "|") != "Hello, flat|Owners only" || strings.Join(to["632"], "|") != "Hello, flat" || len(to) != 2 {
		t.Errorf("recipients = %v", to)
	}
	if !strings.Contains(logs(t, rt, "santa"), "nobody in") {
		t.Errorf("no log about the empty premise:\n%s", logs(t, rt, "santa"))
	}
	if n := e.auditCount(domain.ActModulePremiseMessage); n < 4 {
		t.Errorf("audited = %d", n)
	}

	// msg.delete takes such a message back.
	fire(true)
	if got := kv(t, e, "santa", "del"); got != `{"deleted":2}` {
		t.Errorf("delete = %s", got)
	}

	// A press: the reply goes to whoever pressed, privately; the module never sees their chat.
	if _, err := rt.OnButton(ctx, "telegram", "632", "1", "mod:santa:who"); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "santa", "reply"); !strings.Contains(got, `"queued":true`) {
		t.Fatalf("reply = %s\n%s", got, logs(t, rt, "santa"))
	}
	all := outbox(t, e, origin)
	last := all[len(all)-1]
	if last.To.ChatID != "632" || last.Msg.Text != "Your pair is flat 7" || len(last.Msg.Keyboard) != 1 {
		t.Errorf("reply outbox = %+v", last)
	}
}
