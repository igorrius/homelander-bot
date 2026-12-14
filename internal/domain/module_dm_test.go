package domain_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const dmSource = `
export function on_event(e) {
  const p = e.data.payload;
  const one = (k, f) => { try { homelander.kv.set(k, f()); } catch (err) { homelander.kv.set(k, err.code); } };
  one("member", () => homelander.msg.dm(p.member, "Please vote", {buttons: [[{text: "Vote", data: "v"}]]}));
  one("resident", () => homelander.msg.dm(p.resident, "Hello"));
  one("admin", () => homelander.msg.dm(p.admin, "Hello"));
  one("missing", () => homelander.msg.dm(999999, "Ghost"));
  one("blank", () => homelander.msg.dm(p.member, " "));
}`

func TestModuleDM(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	e.mkRole("voters", domain.ModulePermission("board", "vote"))
	member := e.mkUser("+380500000041", holding("voters"))
	e.link(member, "641")
	res := e.mkResident("+380500000042", e.apt(e.house, 3))
	e.link(res, "642")
	admins, _, err := e.r.Users.List(ctx, domain.UserFilter{RoleKey: domain.RoleKeyAdmin, Limit: 1})
	if err != nil || len(admins) == 0 {
		t.Fatalf("admins = %v, %v", admins, err)
	}
	fire := func() {
		t.Helper()
		rt.OnCoreEvent(ctx, "board.remind", map[string]any{"member": member.ID, "resident": res.ID, "admin": admins[0].ID})
		drain(t, rt)
	}
	origin := domain.ModuleOrigin("board")
	label := map[string]string{"en": "Vote"}

	m := manifest("board", []string{"bus:board.remind", "button"}, []string{"board.*"}, nil)
	m.Permissions = []domain.ModuleRolePermission{{Key: "vote", Name: label}}
	m.Messages.Private = true
	install(t, rt, m, dmSource)
	fire()
	if got := kv(t, e, "board", "member"); got != `"forbidden"` {
		t.Errorf("without people.read = %s", got)
	}

	m.Version, m.People.Read = "1.0.1", true
	install(t, rt, m, dmSource)
	if _, err := rt.SetShadow(ctx, "board", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	fire()
	if got := kv(t, e, "board", "member"); !strings.Contains(got, `"queued":true`) || !strings.Contains(got, `"shadow":false`) {
		t.Fatalf("member = %s\n%s", got, logs(t, rt, "board"))
	}
	for k, want := range map[string]string{"resident": `"not_a_holder"`, "admin": `"not_a_holder"`, "missing": `"not_a_holder"`, "blank": `"invalid"`} {
		if got := kv(t, e, "board", k); got != want {
			t.Errorf("%s = %s, want %s", k, got, want)
		}
	}
	items := outbox(t, e, origin)
	if len(items) != 1 || items[0].To.ChatID != "641" || items[0].Msg.Text != "Please vote" || len(items[0].Msg.Keyboard) != 1 {
		t.Errorf("outbox = %+v", items)
	}
	if n := e.auditCount(domain.ActModulePersonMessage); n != 1 {
		t.Errorf("audited = %d", n)
	}
}
