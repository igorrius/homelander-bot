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
	approved, declined []string // "chat/user"
	links              []string // "chat/name/expires"
	err                error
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
	resident := e.mkUser("+380500000002")
	e.link(resident, "602")
	pending := e.mkUser("+380500000003", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(pending, "603")

	ask := func(external string) {
		t.Helper()
		rt.OnJoinRequest(ctx, "telegram", "-100", external, e.clock.t)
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
