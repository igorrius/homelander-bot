package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fakeAdmitter struct {
	approved, declined []string        // "chat/user"
	links              []string        // "chat/name/expires"
	members            map[string]bool // "chat/user" in the chat already
	err                error
}

func (f *fakeAdmitter) IsMember(_ context.Context, chat, user string) (bool, error) {
	return f.members[chat+"/"+user], nil
}

func (f *fakeAdmitter) ApproveJoin(_ context.Context, chat, user string) error {
	f.approved = append(f.approved, chat+"/"+user)
	return f.err
}

func (f *fakeAdmitter) DeclineJoin(_ context.Context, chat, user string) error {
	f.declined = append(f.declined, chat+"/"+user)
	return f.err
}

func (f *fakeAdmitter) InviteLink(_ context.Context, chat, name string, expires time.Time) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.links = append(f.links, chat+"/"+name+"/"+expires.UTC().Format(time.RFC3339))
	return "https://t.me/+join", nil
}

// admitSource approves active residents who ask to join, declines the rest
// it knows, and invites a user when it hears that they were activated.
func admitSource(chat int64) string {
	return `
const CHAT = ` + itoa(chat) + `;
export function on_event(e) {
  if (e.type === "chat.join_request") {
    homelander.kv.set("req", e.data);
    if (e.data.user === null) return;
    const ok = e.data.active && e.data.resident;
    try { homelander.kv.set("r", ok ? homelander.chat.approve(e.data.chat, e.data.user) : homelander.chat.decline(e.data.chat, e.data.user)); }
    catch (err) { homelander.kv.set("r", err.code); }
    return;
  }
  if (e.type === "bus:user.activated") {
    homelander.kv.set("ev", e.data);
    const chat = CHAT;
    try { homelander.kv.set("inv", homelander.chat.invite(chat, e.data.payload.user)); } catch (err) { homelander.kv.set("inv", err.code); }
    try { homelander.chat.invite(chat + 1000, e.data.payload.user); } catch (err) { homelander.kv.set("other", err.code); }
  }
}`
}

func admitManifest() domain.ModuleManifest {
	m := manifest("admit", []string{"chat.join_request", "bus:user.activated"}, []string{"admit.*"}, nil)
	m.Members.Admit = true
	return m
}

func TestModuleManifestJoinRequestNeedsAdmit(t *testing.T) {
	t.Parallel()
	m := manifest("admit", []string{"chat.join_request"}, []string{"admit.*"}, nil)
	var v *domain.ValidationError
	if err := m.Validate(nil); !errors.As(err, &v) || v.Fields["events.0"] != "needs_members_admit" {
		t.Fatalf("err = %v", err)
	}
	m.Members.Admit = true
	if err := m.Validate(nil); err != nil {
		t.Fatal(err)
	}
}

func TestModuleAdmitsMembers(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	adm := &fakeAdmitter{}
	rt.Admitters = map[string]domain.ChatAdmitter{"telegram": adm}
	install(t, rt, admitManifest(), admitSource(ch.ID))
	resident := e.mkResident("+380500000002", e.apt(e.house, 2))
	e.link(resident, "602")
	pending := e.mkResident("+380500000003", e.apt(e.house, 3), func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(pending, "603")

	ask := func(external string) {
		t.Helper()
		rt.OnJoinRequest(ctx, "telegram", "-100", external, e.clock.t, domain.JoinRequester{})
		drain(t, rt)
	}
	// A stranger: the module hears of them but learns nothing about them.
	ask("999")
	if got := kv(t, e, "admit", "req"); !strings.Contains(got, `"user":null`) || !strings.Contains(got, `"active":false`) ||
		strings.Contains(got, "999") {
		t.Errorf("stranger = %s", got)
	}
	// Shadow mode decides nothing.
	ask("602")
	if got := kv(t, e, "admit", "r"); got != `{"done":false,"shadow":true}` || len(adm.approved) != 0 {
		t.Errorf("shadow = %s, %v", got, adm.approved)
	}
	if _, err := rt.SetShadow(ctx, "admit", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	ask("602")
	if got := kv(t, e, "admit", "r"); got != `{"done":true,"shadow":false}` || len(adm.approved) != 1 || adm.approved[0] != "-100/602" {
		t.Errorf("approve = %s, %v", got, adm.approved)
	}
	ask("603")
	if len(adm.declined) != 1 || adm.declined[0] != "-100/603" {
		t.Errorf("declined = %v", adm.declined)
	}
	// Telegram refuses (no pending request, no right): the log says so, the module goes on.
	adm.err = errors.New("Bad Request: HIDE_REQUESTER_MISSING")
	ask("602")
	if got := kv(t, e, "admit", "r"); got != `{"done":false,"reason":"refused"}` {
		t.Errorf("refused = %s", got)
	}
	if l := logs(t, rt, "admit"); !strings.Contains(l, "right to invite users") {
		t.Errorf("log:\n%s", l)
	}
	adm.err = nil

	// An activated user gets a one-time link from the core, in its words.
	rt.OnCoreEvent(ctx, domain.UserActivatedTopic, map[string]any{"user": resident.ID, "resident": true})
	drain(t, rt)
	if got := kv(t, e, "admit", "inv"); got != `{"sent":true,"shadow":false}` {
		t.Fatalf("invite = %s\nlog:\n%s", got, logs(t, rt, "admit"))
	}
	if got := kv(t, e, "admit", "other"); got != `"not_accepted"` {
		t.Errorf("other chat = %s", got)
	}
	if len(adm.links) != 1 || !strings.HasPrefix(adm.links[0], "-100/admit/") {
		t.Errorf("links = %v", adm.links)
	}
	items := outbox(t, e, domain.ModuleOrigin("admit"))
	if len(items) != 1 || items[0].To.ChatID != "602" || len(items[0].Msg.Buttons) != 1 || items[0].Msg.Buttons[0].URL != "https://t.me/+join" {
		t.Fatalf("outbox = %+v", items)
	}
	// Not active yet: nothing is sent.
	rt.OnCoreEvent(ctx, domain.UserActivatedTopic, map[string]any{"user": pending.ID, "resident": true})
	drain(t, rt)
	if got := kv(t, e, "admit", "inv"); got != `{"reason":"not_active","sent":false}` {
		t.Errorf("pending = %s", got)
	}
	// Someone in the group already gets no link.
	member := e.mkUser("+380500000004")
	e.link(member, "604")
	adm.members = map[string]bool{"-100/604": true}
	rt.OnCoreEvent(ctx, domain.UserActivatedTopic, map[string]any{"user": member.ID, "resident": true})
	drain(t, rt)
	if got := kv(t, e, "admit", "inv"); got != `{"reason":"already_member","sent":false}` || len(adm.links) != 1 {
		t.Errorf("member = %s, links %v", got, adm.links)
	}
}

func TestModuleAdmitNeedsTheManifest(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	rt.Admitters = map[string]domain.ChatAdmitter{"telegram": &fakeAdmitter{}}
	m := manifest("noadmit", []string{"bus:user.activated"}, []string{"noadmit.*"}, nil)
	install(t, rt, m, `
export function on_event(e) {
  try { homelander.chat.invite(`+itoa(ch.ID)+`, e.data.payload.user); } catch (err) { homelander.kv.set("r", err.code); }
}`)
	u := e.mkUser("+380500000002")
	e.link(u, "602")
	rt.OnCoreEvent(ctx, domain.UserActivatedTopic, map[string]any{"user": u.ID, "resident": true})
	drain(t, rt)
	if got := kv(t, e, "noadmit", "r"); got != `"forbidden"` {
		t.Errorf("without members.admit = %s", got)
	}
}

// A request made before the person was an approved resident is heard again once they become active (#389), and only
// while it is pending: not after a module decided it, nor after the person joined.
func TestModuleHearsJoinRequestAgainOnActivation(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	adm := &fakeAdmitter{}
	rt.Admitters = map[string]domain.ChatAdmitter{"telegram": adm}
	m := manifest("again", []string{"chat.join_request"}, []string{"again.*"}, nil)
	m.Members.Admit = true
	install(t, rt, m, `
export function on_event(e) {
  homelander.kv.set("req", e.data);
  homelander.kv.set("n", (homelander.kv.get("n") || 0) + 1);
  if (e.data.user !== null && e.data.active && e.data.resident) homelander.kv.set("r", homelander.chat.approve(e.data.chat, e.data.user));
}`)
	if _, err := rt.SetShadow(ctx, "again", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	activate := func(u domain.User) {
		t.Helper()
		u.Status = domain.StatusActive
		if err := e.r.Users.Update(ctx, &u); err != nil {
			t.Fatal(err)
		}
		rt.OnCoreEvent(ctx, domain.UserActivatedTopic, map[string]any{"user": u.ID, "resident": true})
		drain(t, rt)
	}

	// Asked while the application waited for an admin: left to the group's admins.
	pending := e.mkResident("+380500000003", e.apt(e.house, 3), func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(pending, "603")
	rt.OnJoinRequest(ctx, "telegram", "-100", "603", e.clock.t, domain.JoinRequester{})
	drain(t, rt)
	if got := kv(t, e, "again", "req"); !strings.Contains(got, `"active":false`) || !strings.Contains(got, `"again":false`) || len(adm.approved) != 0 {
		t.Fatalf("first = %s, %v", got, adm.approved)
	}
	// Approved: the module hears the same request again and lets them in.
	activate(pending)
	if got := kv(t, e, "again", "req"); !strings.Contains(got, `"active":true`) || !strings.Contains(got, `"again":true`) {
		t.Errorf("again = %s", got)
	}
	if len(adm.approved) != 1 || adm.approved[0] != "-100/603" {
		t.Fatalf("approved = %v\nlog:\n%s", adm.approved, logs(t, rt, "again"))
	}
	// Decided: never heard again.
	activate(pending)
	if got := kv(t, e, "again", "n"); got != "2" || len(adm.approved) != 1 {
		t.Errorf("after the decision: n = %s, approved = %v", got, adm.approved)
	}

	// A stranger asks, then joins (an admin let them in): the request is forgotten.
	rt.OnJoinRequest(ctx, "telegram", "-100", "777", e.clock.t, domain.JoinRequester{})
	drain(t, rt)
	rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-100", MessageID: "1", Kind: "member_joined",
		Joined: []domain.GroupMember{{ExternalID: "777", Name: "New"}}, At: e.clock.t})
	drain(t, rt)
	stranger := e.mkResident("+380500000004", e.apt(e.house, 4), func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(stranger, "777")
	activate(stranger)
	if got := kv(t, e, "again", "n"); got != "3" || len(adm.approved) != 1 {
		t.Errorf("after joining: n = %s, approved = %v", got, adm.approved)
	}

	// A request older than the time it is kept is left to the admins.
	old := e.mkResident("+380500000005", e.apt(e.house, 5), func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(old, "805")
	rt.OnJoinRequest(ctx, "telegram", "-100", "805", e.clock.t.Add(-31*24*time.Hour), domain.JoinRequester{})
	drain(t, rt)
	activate(old)
	if len(adm.approved) != 1 {
		t.Errorf("old request approved: %v", adm.approved)
	}
}

// kickAdmitter is a fakeAdmitter that can also take people out of a chat.
type kickAdmitter struct {
	fakeAdmitter
	kicked []string // "chat/user"
}

func (f *kickAdmitter) Kick(_ context.Context, chat, user string) error {
	if f.err != nil {
		return f.err
	}
	f.kicked = append(f.kicked, chat+"/"+user)
	return nil
}

// removeSource takes whoever the core says was deactivated out of the chat.
func removeSource(chat int64) string {
	return `
export function on_event(e) {
  if (e.type === "bus:user.deactivated") {
    homelander.kv.set("ev", e.data.payload);
    try { homelander.kv.set("r", homelander.chat.remove(` + itoa(chat) + `, e.data.payload.user)); } catch (err) { homelander.kv.set("r", err.code); }
  }
}`
}

func TestModuleRemovesMembers(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	adm := &kickAdmitter{fakeAdmitter: fakeAdmitter{members: map[string]bool{"-100/702": true, "-100/703": true}}}
	rt.Admitters = map[string]domain.ChatAdmitter{"telegram": adm}

	// Without members.remove the call is refused.
	m := manifest("remover", []string{"bus:user.deactivated"}, []string{"remover.*"}, nil)
	install(t, rt, m, removeSource(ch.ID))
	if _, err := rt.SetShadow(ctx, "remover", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	gone := e.mkUser("+380500000702", func(u *domain.User) { u.Status = domain.StatusDisabled })
	e.link(gone, "702")
	deactivate := func(u domain.User) {
		t.Helper()
		rt.OnCoreEvent(ctx, domain.UserDeactivatedTopic, map[string]any{"user": u.ID, "resident": true, "reason": domain.DeactivatedMovedOut})
		drain(t, rt)
	}
	deactivate(gone)
	if got := kv(t, e, "remover", "r"); got != `"forbidden"` {
		t.Fatalf("without members.remove = %s", got)
	}
	if got := kv(t, e, "remover", "ev"); !strings.Contains(got, `"reason":"moved_out"`) {
		t.Errorf("payload = %s", got)
	}

	m.Version = "1.0.1"
	m.Members.Remove = true
	install(t, rt, m, removeSource(ch.ID))
	deactivate(gone)
	if got := kv(t, e, "remover", "r"); got != `{"removed":true,"shadow":false}` || len(adm.kicked) != 1 || adm.kicked[0] != "-100/702" {
		t.Fatalf("remove = %s, %v\nlog:\n%s", got, adm.kicked, logs(t, rt, "remover"))
	}
	if n := e.auditCount(domain.ActModuleMemberRemoved); n != 1 {
		t.Errorf("audit = %d", n)
	}
	// Someone not in the chat is left alone; an admin is never removed; no account in the messenger is said so.
	delete(adm.members, "-100/702")
	deactivate(gone)
	if got := kv(t, e, "remover", "r"); got != `{"reason":"not_member","removed":false}` {
		t.Errorf("not member = %s", got)
	}
	boss := e.mkUser("+380500000703", admin)
	e.link(boss, "703")
	deactivate(boss)
	if got := kv(t, e, "remover", "r"); got != `{"reason":"staff","removed":false}` {
		t.Errorf("staff = %s", got)
	}
	lone := e.mkUser("+380500000704")
	deactivate(lone)
	if got := kv(t, e, "remover", "r"); got != `{"reason":"no_account","removed":false}` {
		t.Errorf("no account = %s", got)
	}
	if len(adm.kicked) != 1 {
		t.Errorf("kicked = %v", adm.kicked)
	}
}
