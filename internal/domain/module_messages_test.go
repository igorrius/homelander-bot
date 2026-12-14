package domain_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// messagesEnv is a module environment with a notifier, an accepted forum
// chat (and its topic) and an admin with the bot.
func messagesEnv(t *testing.T) (*env, *domain.ModuleRuntime, domain.Chat, domain.Topic) {
	t.Helper()
	e, rt := moduleEnv(t)
	rt.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now}
	ch := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: "supergroup", Title: "House", State: domain.ChatAccepted,
		BotStatus: "member", IsForum: true}
	if err := e.r.Chats.Create(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	tp := domain.Topic{ChatID: ch.ID, ExternalID: "7", Title: "Power", FirstSeenAt: e.clock.t, LastSeenAt: e.clock.t}
	if err := e.r.Topics.Create(ctx, &tp); err != nil {
		t.Fatal(err)
	}
	boss := e.mkUser("+380500000001", admin)
	e.link(boss, "501")
	return e, rt, ch, tp
}

func outbox(t *testing.T, e *env, origin string) []domain.OutboxItem {
	t.Helper()
	items, err := e.r.Outbox.ListByOrigin(ctx, origin)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

const sendSource = `
export function on_event(e) {
  const s = homelander.settings.get();
  if (e.type === "button") { homelander.kv.set("pressed", e.data); return; }
  try {
    homelander.kv.set("r", homelander.msg.send(s.to, "Light is back", {buttons: [[{text: "Thanks", data: "thx"}, {text: "Map", url: "https://example.com/m"}]]}));
  } catch (err) { homelander.kv.set("r", err.code); }
  try { homelander.msg.send("chat:999", "elsewhere"); } catch (err) { homelander.kv.set("other", err.code); }
}`

func sendManifest() domain.ModuleManifest {
	m := manifest("power", []string{"install", "settings.changed", "button"}, []string{"power.*"}, nil)
	m.Messages.Send = true
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "to", Type: domain.SettingDestination, Label: map[string]string{"en": "To"}}}
	return m
}

func TestModuleMsgSend(t *testing.T) {
	t.Parallel()
	e, rt, ch, tp := messagesEnv(t)
	install(t, rt, sendManifest(), sendSource)
	drain(t, rt)
	// No destination chosen yet: the module may write nowhere.
	if got := kv(t, e, "power", "r"); got != `"forbidden"` {
		t.Errorf("without a destination = %s", got)
	}
	dest := fmt.Sprintf("chat:%d:%d", ch.ID, tp.ID)
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"to":"`+dest+`"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	// A new module is in shadow mode: the admin gets it privately.
	if got := kv(t, e, "power", "r"); got != `{"queued":1,"ref":"o1","shadow":true}` {
		t.Errorf("shadow send = %s", got)
	}
	if got := kv(t, e, "power", "other"); got != `"forbidden"` {
		t.Errorf("a destination not in the settings = %s", got)
	}
	items := outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 1 || items[0].To.ChatID != "501" || !strings.Contains(items[0].Msg.Text, "House › Power") ||
		!strings.HasSuffix(items[0].Msg.Text, "Light is back") {
		t.Fatalf("shadow outbox = %+v", items)
	}
	if kb := items[0].Msg.Keyboard; len(kb) != 1 || kb[0][0].Data != "mod:power:thx" || kb[0][1].URL != "https://example.com/m" {
		t.Errorf("buttons = %+v", kb)
	}

	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"to":"`+dest+`"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	items = outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 2 || items[1].To.ChatID != "-100" || items[1].To.ThreadID != "7" || items[1].Msg.Text != "Light is back" {
		t.Fatalf("group outbox = %+v", items)
	}

	// A press of its button becomes the module's button event.
	reply, err := rt.OnButton(ctx, "telegram", "501", "1", "mod:power:thx")
	if err != nil || !reply.Keep {
		t.Fatalf("press = %+v, %v", reply, err)
	}
	drain(t, rt)
	if got := kv(t, e, "power", "pressed"); !strings.Contains(got, `"data":"thx"`) || !strings.Contains(got, `"user":`) {
		t.Errorf("button event = %s", got)
	}
	if _, err := rt.OnButton(ctx, "telegram", "9", "1", "mod:water:x"); err == nil {
		t.Error("a press for a module that is not installed")
	}

	// A muted chat takes nothing.
	ch.Muted = true
	if err := e.r.Chats.Update(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"to":"`+dest+`"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "power", "r"); got != `"not_accepted"` {
		t.Errorf("muted chat = %s", got)
	}
}

func TestModuleMessagesNeedTheManifest(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	m := sendManifest()
	m.Messages.Send = false
	install(t, rt, m, sendSource)
	if _, err := rt.SaveSettings(ctx, "power", raw(fmt.Sprintf(`{"to":"chat:%d"}`, ch.ID)), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "power", "r"); got != `"forbidden"` {
		t.Errorf("send without messages.send = %s", got)
	}
	bad := sendManifest()
	bad.Messages.DM = true
	if err := bad.Validate(nil); err == nil || !strings.Contains(err.Error(), "messages.dm") {
		t.Errorf("dm = %v", err)
	}
}

func TestModuleSchedule(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Location = time.UTC
	m := manifest("tick", []string{"schedule:*/15 * * * *", "schedule:$daily"}, []string{"tick.*"}, nil)
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "daily", Type: domain.SettingTime, Label: map[string]string{"en": "Daily at"}}}
	install(t, rt, m, `
export function on_event(e) {
  const seen = homelander.kv.get("seen") || [];
  seen.push(e.type + "@" + e.data.at.slice(11, 16));
  homelander.kv.set("seen", seen);
}`)
	step := func(d time.Duration) {
		e.clock.Advance(d)
		if _, err := rt.Schedule(ctx); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
	}
	step(0)           // 12:00: a new schedule starts now
	step(time.Minute) // 12:01
	if _, err := rt.SaveSettings(ctx, "tick", raw(`{"daily":"12:30"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	step(14 * time.Minute) // 12:15
	step(0)                // the same minute: nothing more
	// The server was down from 12:16 to 12:59: the missed 12:30 and 12:45
	// fire once each schedule, as the latest missed minute.
	step(44 * time.Minute) // 12:59
	step(time.Minute)      // 13:00
	want := `["schedule:*/15 * * * *@12:00","schedule:*/15 * * * *@12:15","schedule:*/15 * * * *@12:45","schedule:$daily@12:30","schedule:*/15 * * * *@13:00"]`
	if got := kv(t, e, "tick", "seen"); got != want {
		t.Errorf("seen = %s\nwant %s", got, want)
	}
	bad := manifest("tock", []string{"schedule:$nope"}, nil, nil)
	if err := bad.Validate(nil); err == nil || !strings.Contains(err.Error(), "no_schedule_setting") {
		t.Errorf("unknown schedule setting = %v", err)
	}
}

func TestModuleRunNow(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	rt.Location = time.UTC
	m := manifest("tick", []string{"schedule:0 8 * * *", "schedule:$daily"}, []string{"tick.*"}, nil)
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "daily", Type: domain.SettingTime, Label: map[string]string{"en": "Daily at"}}}
	install(t, rt, m, `
export function on_event(e) {
  const seen = homelander.kv.get("seen") || [];
  seen.push(e.type + (e.data.manual ? "!" : ""));
  homelander.kv.set("seen", seen);
}`)
	if err := rt.RunNow(ctx, "tick", "schedule:0 8 * * *", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	// A schedule whose setting is not set, or an event that is no schedule, does not run.
	var ve *domain.ValidationError
	if err := rt.RunNow(ctx, "tick", "schedule:$daily", domain.Actor{}); !errors.As(err, &ve) {
		t.Errorf("unset schedule = %v", err)
	}
	if err := rt.RunNow(ctx, "tick", "install", domain.Actor{}); !errors.As(err, &ve) {
		t.Errorf("not a schedule = %v", err)
	}
	if got := domain.ScheduleEvents(mustGet(t, rt, "tick")); len(got) != 1 || got["schedule:0 8 * * *"] != "0 8 * * *" {
		t.Errorf("ScheduleEvents = %v", got)
	}
	if want := `["schedule:0 8 * * *!"]`; kv(t, e, "tick", "seen") != want {
		t.Errorf("seen = %s, want %s", kv(t, e, "tick", "seen"), want)
	}
	if e.auditCount(domain.ActModuleRunNow) != 1 {
		t.Error("run now not audited")
	}
	if _, err := rt.SetEnabled(ctx, "tick", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if err := rt.RunNow(ctx, "tick", "schedule:0 8 * * *", domain.Actor{}); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("off module = %v", err)
	}
}

func mustGet(t *testing.T, rt *domain.ModuleRuntime, code string) domain.InstalledModule {
	t.Helper()
	m, err := rt.Get(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// tlsClient trusts the test server and sends every request to it.
func tlsClient(srv *httptest.Server) *http.Client {
	target, _ := url.Parse(srv.URL)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // a test server
	base := tr.DialContext
	if base == nil {
		base = (&net.Dialer{}).DialContext
	}
	tr.DialContext = func(c context.Context, network, _ string) (net.Conn, error) { return base(c, network, target.Host) }
	return &http.Client{Transport: tr}
}

func TestModuleHTTPFetch(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/schedule":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"group":"3.1","off":[["10:00","12:00"]],"ua":"`+r.Header.Get("User-Agent")+`"}`)
		case "/away":
			http.Redirect(w, r, "https://evil.example.org/x", http.StatusFound)
		case "/slow":
			time.Sleep(2500 * time.Millisecond)
			_, _ = io.WriteString(w, "late")
		}
	}))
	defer srv.Close()
	e, rt := moduleEnv(t)
	rt.HTTP = tlsClient(srv)
	m := manifest("grid", []string{"install"}, []string{"grid.*"}, nil)
	m.HTTP = []string{"api.example.com"}
	install(t, rt, m, `
export async function on_event() {
  const out = {};
  const r = await homelander.http.fetch("https://api.example.com/schedule");
  out.ok = [r.status, r.json.group, r.json.ua];
  for (const [k, u] of [["host", "https://other.example.com/"], ["plain", "http://api.example.com/"], ["redirect", "https://api.example.com/away"]]) {
    try { homelander.http.fetch(u); out[k] = "fetched"; } catch (err) { out[k] = err.code; }
  }
  const slow = homelander.http.fetch({url: "https://api.example.com/slow", timeout: 5});
  out.slow = slow.body;
  try { for (let i = 0; i < 5; i++) homelander.http.fetch("https://api.example.com/schedule"); } catch (err) { out.limit = err.code; }
  homelander.kv.set("out", out);
}`)
	drain(t, rt)
	// The slow answer took longer than the module's 2 s: the host's time is not the module's.
	want := `{"ok":[200,"3.1","Homelander-module/grid"],"host":"forbidden","plain":"invalid","redirect":"forbidden","slow":"late","limit":"limit"}`
	if got := kv(t, e, "grid", "out"); got != want {
		t.Errorf("out = %s\nwant %s\nlog:\n%s", got, want, logs(t, rt, "grid"))
	}
}

func TestModuleTestMocksHTTPAndRecordsMessages(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	m := sendManifest()
	m.HTTP = []string{"api.example.com"}
	src := `
export function on_event(e) {
  const r = homelander.http.fetch("https://api.example.com/today");
  homelander.msg.send(homelander.settings.get().to, "Off at " + r.json.off);
  try { homelander.http.fetch({url: "https://api.example.com/hook", method: "POST", body: {a: 1}}); } catch (err) { homelander.log("info", err.code); }
}`
	if _, err := rt.SaveDraft(ctx, m, src, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "power", domain.ModuleTestScenario{
		Settings: raw(fmt.Sprintf(`{"to":"chat:%d"}`, ch.ID)),
		Events:   []domain.ModuleTestEvent{{Type: "install"}},
		HTTP:     []domain.ModuleTestHTTP{{URL: "https://api.example.com/today", Body: raw(`{"off":"10:00"}`)}},
	})
	if err != nil || !res.Passed {
		t.Fatalf("test = %+v, %v", res, err)
	}
	b, _ := json.Marshal(res.Actions)
	if !strings.Contains(string(b), `"call":"http.fetch"`) || !strings.Contains(string(b), `"call":"msg.send"`) ||
		!strings.Contains(string(b), `Off at 10:00`) || !strings.Contains(string(b), `"shadow":true`) {
		t.Errorf("actions = %s", b)
	}
	l, _ := json.Marshal(res.Log)
	if !strings.Contains(string(l), "test_needs_mock") {
		t.Errorf("log = %s", l)
	}
	if items := outbox(t, e, domain.ModuleOrigin("power")); len(items) != 0 {
		t.Errorf("a test sent %d messages", len(items))
	}
}

// A labels setting holds several labels: one message reaches every chat and
// person carrying any of them, each once, and the module never learns who.
func TestModuleMsgToLabels(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	group := domain.Label{Name: "group", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	people := domain.Label{Name: "people", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	for _, l := range []*domain.Label{&group, &people} {
		if err := e.r.Labels.Create(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, []int64{group.ID, people.ID}); err != nil {
		t.Fatal(err)
	}
	resident := e.mkUser("+380500000002")
	e.link(resident, "502")
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: resident.ID}, []int64{people.ID}); err != nil {
		t.Fatal(err)
	}
	m := manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil)
	m.Messages.Send = true
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "to", Type: domain.SettingLabels, Label: map[string]string{"en": "To"}}}
	install(t, rt, m, `
export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.to || e.type !== "settings.changed") return;
  homelander.kv.set("r", homelander.msg.send(s.to, "Schedule for today"));
  try { homelander.msg.send([s.to[0], 999], "x"); } catch (err) { homelander.kv.set("other", err.code); }
}`)
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SaveSettings(ctx, "power", raw(fmt.Sprintf(`{"to":[%d,%d,%d]}`, group.ID, people.ID, group.ID)), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	items := outbox(t, e, domain.ModuleOrigin("power"))
	to := map[string]bool{}
	for _, it := range items {
		to[it.To.ChatID] = true
	}
	if len(items) != 2 || !to["-100"] || !to["502"] {
		t.Fatalf("outbox = %+v\nlog:\n%s", items, logs(t, rt, "power"))
	}
	if got := kv(t, e, "power", "r"); !strings.Contains(got, `"queued":2`) || strings.Contains(got, "502") {
		t.Errorf("send = %s", got)
	}
	if got := kv(t, e, "power", "other"); got != `"forbidden"` {
		t.Errorf("a label not in the settings = %s", got)
	}
	var bad *domain.ValidationError
	if _, err := rt.SaveSettings(ctx, "power", raw(`{"to":[0]}`), domain.Actor{}); !errors.As(err, &bad) {
		t.Errorf("label id 0 = %v", err)
	}
}

// A label that reaches nobody: the module's log says so, and in shadow mode
// the admin still gets the message, told it would go nowhere.
func TestModuleMsgToEmptyLabel(t *testing.T) {
	t.Parallel()
	e, rt, _, _ := messagesEnv(t)
	l := domain.Label{Name: "tg:test", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	m := manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil)
	m.Messages.Send = true
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "where", Type: domain.SettingLabel, Label: map[string]string{"en": "Where"}}}
	install(t, rt, m, `
export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.where || e.type !== "settings.changed") return;
  homelander.kv.set("r", homelander.msg.send(s.where, "Schedule for today"));
}`)
	save := func() {
		t.Helper()
		if _, err := rt.SaveSettings(ctx, "power", raw(fmt.Sprintf(`{"where":%d}`, l.ID)), domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
	}
	save()
	items := outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 1 || items[0].To.ChatID != "501" || !strings.Contains(items[0].Msg.Text, "tg:test") ||
		!strings.Contains(items[0].Msg.Text, "Schedule for today") {
		t.Fatalf("shadow outbox = %+v", items)
	}
	if l := logs(t, rt, "power"); !strings.Contains(l, `label tg:test reaches no chat, topic or person`) {
		t.Errorf("no warning in the log:\n%s", l)
	}
	// Out of shadow mode nothing is queued.
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	save()
	if got := kv(t, e, "power", "r"); got != `{"queued":0,"ref":"","shadow":false}` {
		t.Errorf("send = %s", got)
	}
	if n := len(outbox(t, e, domain.ModuleOrigin("power"))); n != 1 {
		t.Errorf("outbox rows = %d", n)
	}
}

func TestModuleMsgToLabelAndDelete(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	l := domain.Label{Name: "residents", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	m := manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil)
	m.Messages.Send = true
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "where", Type: domain.SettingLabel, Label: map[string]string{"en": "Where"}}}
	install(t, rt, m, `
export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.where || e.type !== "settings.changed") return;
  const ref = homelander.kv.get("ref");
  if (ref) { homelander.kv.set("del", homelander.msg.delete(ref)); homelander.kv.set("ref", null); return; }
  const r = homelander.msg.send(s.where, "Schedule for today");
  homelander.kv.set("ref", r.ref);
  try { homelander.msg.send(s.where + 1000, "x"); } catch (err) { homelander.kv.set("other", err.code); }
  try { homelander.msg.delete("feed:1"); } catch (err) { homelander.kv.set("bad", err.code); }
}`)
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		if _, err := rt.SaveSettings(ctx, "power", raw(fmt.Sprintf(`{"where":%d}`, l.ID)), domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
	}
	save()
	items := outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 1 || items[0].To.ChatID != "-100" || items[0].Msg.Text != "Schedule for today" {
		t.Fatalf("label outbox = %+v", items)
	}
	if got := kv(t, e, "power", "ref"); got != fmt.Sprintf(`"o%d"`, items[0].ID) {
		t.Errorf("ref = %s\nlog:\n%s", got, logs(t, rt, "power"))
	}
	if got := kv(t, e, "power", "other"); got != `"forbidden"` {
		t.Errorf("a label not in the settings = %s", got)
	}
	if got := kv(t, e, "power", "bad"); got != `"invalid"` {
		t.Errorf("a ref that is not one = %s", got)
	}

	// Not sent yet: deleting it means it is never sent.
	save()
	if got := kv(t, e, "power", "del"); got != `{"deleted":1}` {
		t.Errorf("delete pending = %s", got)
	}
	items = outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 1 || items[0].State != domain.OutboxFailed {
		t.Fatalf("pending row after delete = %+v", items)
	}

	// Sent: deleting it queues a row that deletes the message.
	save()
	items = outbox(t, e, domain.ModuleOrigin("power"))
	last := items[len(items)-1]
	last.State, last.MessageID = domain.OutboxSent, "42"
	if err := e.r.Outbox.Update(ctx, &last); err != nil {
		t.Fatal(err)
	}
	save()
	items = outbox(t, e, domain.ModuleOrigin("power"))
	del := items[len(items)-1]
	if del.Msg.DeleteOf != last.ID || del.To != last.To || del.State != domain.OutboxPending {
		t.Fatalf("delete row = %+v", del)
	}
}

func TestModuleTestEventHTTPComesFirst(t *testing.T) {
	t.Parallel()
	_, rt, _, _ := messagesEnv(t)
	m := manifest("grid", []string{"schedule:*/15 * * * *"}, []string{"grid.*"}, nil)
	m.HTTP = []string{"api.example.com"}
	if _, err := rt.SaveDraft(ctx, m, `
export function on_event() { homelander.log("info", "off " + homelander.http.fetch("https://api.example.com/today").json.off); }`,
		domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	ev := domain.ModuleTestEvent{Type: "schedule:*/15 * * * *"}
	later := ev
	later.After = "15m"
	later.HTTP = []domain.ModuleTestHTTP{{URL: "https://api.example.com/", Body: raw(`{"off":"12:00"}`)}}
	res, err := rt.TestDraft(ctx, "grid", domain.ModuleTestScenario{
		Events: []domain.ModuleTestEvent{ev, later},
		HTTP:   []domain.ModuleTestHTTP{{URL: "https://api.example.com/today", Body: raw(`{"off":"10:00"}`)}},
	})
	if err != nil || !res.Passed {
		t.Fatalf("test = %+v, %v", res, err)
	}
	l, _ := json.Marshal(res.Log)
	if !strings.Contains(string(l), "off 10:00") || !strings.Contains(string(l), "off 12:00") {
		t.Errorf("log = %s", l)
	}
}

// Shadow labels: admins have different duties, so the admin who builds a
// module gets its shadow-mode messages, not every admin.
func TestModuleShadowLabels(t *testing.T) {
	t.Parallel()
	e, rt, ch, tp := messagesEnv(t)
	dev := e.mkUser("+380500000002", admin)
	e.link(dev, "502")
	l := domain.Label{Name: "dev", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: dev.ID}, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	install(t, rt, sendManifest(), sendSource)
	drain(t, rt)
	dest := fmt.Sprintf("chat:%d:%d", ch.ID, tp.ID)
	send := func() []domain.OutboxItem {
		t.Helper()
		if _, err := rt.SaveSettings(ctx, "power", raw(`{"to":"`+dest+`"}`), domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
		return outbox(t, e, domain.ModuleOrigin("power"))
	}
	// No shadow labels: every admin gets it.
	if items := send(); len(items) != 2 {
		t.Fatalf("to every admin = %+v", items)
	}

	var bad *domain.ValidationError
	if _, err := rt.SetShadowLabels(ctx, "power", []int64{l.ID + 100}, domain.Actor{}); !errors.As(err, &bad) {
		t.Errorf("an unknown label = %v", err)
	}
	m, err := rt.SetShadowLabels(ctx, "power", []int64{l.ID, l.ID}, domain.Actor{})
	if err != nil || len(m.ShadowLabels) != 1 {
		t.Fatalf("set = %+v, %v", m.ShadowLabels, err)
	}
	// Kept over an upgrade.
	up := sendManifest()
	up.Version = "1.0.1"
	install(t, rt, up, sendSource)
	if m, _ := e.r.InstalledModules.Get(ctx, "power"); len(m.ShadowLabels) != 1 || m.ShadowLabels[0] != l.ID {
		t.Fatalf("after upgrade = %+v", m.ShadowLabels)
	}
	items := send()
	if len(items) != 3 || items[2].To.ChatID != "502" || !strings.Contains(items[2].Msg.Text, "House › Power") ||
		!strings.HasSuffix(items[2].Msg.Text, "Light is back") {
		t.Fatalf("to the label = %+v", items[2:])
	}

	// A label that reaches nobody: nothing goes, and the log says so.
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: dev.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if items := send(); len(items) != 3 {
		t.Errorf("to an empty label = %+v", items[3:])
	}
	if lg := logs(t, rt, "power"); !strings.Contains(lg, "shadow-mode labels reach no chat") {
		t.Errorf("no warning in the log:\n%s", lg)
	}

	// Cleared: every admin again.
	if _, err := rt.SetShadowLabels(ctx, "power", nil, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if items := send(); len(items) != 5 {
		t.Errorf("cleared = %d rows", len(items))
	}
}

const cleanSource = `
export function on_event(e) {
  if (e.type !== "group.message" || (e.data.kind !== "member_joined" && e.data.kind !== "member_left")) return;
  try { homelander.kv.set("r", homelander.msg.delete_group(e.data.chat, e.data.message)); } catch (err) { homelander.kv.set("r", err.code); }
  try { homelander.msg.delete_group(e.data.chat + 1000, e.data.message); } catch (err) { homelander.kv.set("other", err.code); }
  try { homelander.msg.delete_group(e.data.chat, "x"); } catch (err) { homelander.kv.set("bad", err.code); }
}`

func TestModuleDeleteGroupMessage(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	m := manifest("clean", []string{"group.message"}, []string{"clean.*"}, nil)
	install(t, rt, m, cleanSource)
	join := func(id string) {
		t.Helper()
		rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-100", MessageID: id, Kind: "member_joined", At: e.clock.t})
		drain(t, rt)
	}
	join("40")
	if got := kv(t, e, "clean", "r"); got != `"forbidden"` {
		t.Errorf("without messages.delete = %s", got)
	}

	m.Version = "1.0.1"
	m.Messages.Delete = true
	install(t, rt, m, cleanSource)
	// The bot is not allowed to delete there: nothing is deleted, the log says why.
	join("41")
	if got := kv(t, e, "clean", "r"); got != `{"deleted":0}` {
		t.Errorf("without the right = %s", got)
	}
	if l := logs(t, rt, "clean"); !strings.Contains(l, "may not delete messages") {
		t.Errorf("log:\n%s", l)
	}
	if got := kv(t, e, "clean", "other"); got != `"not_accepted"` {
		t.Errorf("an unknown chat = %s", got)
	}
	if got := kv(t, e, "clean", "bad"); got != `"invalid"` {
		t.Errorf("a bad message id = %s", got)
	}

	ch.CanDelete = true
	if err := e.r.Chats.Update(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	// Shadow mode deletes nothing.
	join("42")
	if got := kv(t, e, "clean", "r"); got != `{"deleted":0,"shadow":true}` {
		t.Errorf("shadow = %s", got)
	}
	if items := outbox(t, e, domain.ModuleOrigin("clean")); len(items) != 0 {
		t.Fatalf("shadow outbox = %+v", items)
	}

	if _, err := rt.SetShadow(ctx, "clean", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	// A muted chat is still cleaned: deleting adds nothing.
	ch.Muted = true
	if err := e.r.Chats.Update(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	join("43")
	if got := kv(t, e, "clean", "r"); got != `{"deleted":1,"shadow":false}` {
		t.Errorf("delete = %s\nlog:\n%s", got, logs(t, rt, "clean"))
	}
	items := outbox(t, e, domain.ModuleOrigin("clean"))
	if len(items) != 1 || items[0].Msg.DeleteMessage != "43" || items[0].To != (domain.Destination{ChatID: "-100"}) || items[0].Msg.Text != "" {
		t.Fatalf("outbox = %+v", items)
	}
}

func TestModuleMsgEditAndSilent(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	l := domain.Label{Name: "residents", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	m := manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil)
	m.Messages.Send = true
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "where", Type: domain.SettingLabel, Label: map[string]string{"en": "Where"}}}
	install(t, rt, m, `
export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.where || e.type !== "settings.changed") return;
  const ref = homelander.kv.get("ref");
  if (ref) { homelander.kv.set("ed", homelander.msg.edit(ref, "Today and tomorrow")); return; }
  homelander.kv.set("ref", homelander.msg.send(s.where, "Today", {silent: true}).ref);
  try { homelander.msg.edit("feed:1", "x"); } catch (err) { homelander.kv.set("bad", err.code); }
  try { homelander.msg.edit("o1", ""); } catch (err) { homelander.kv.set("empty", err.code); }
}`)
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		if _, err := rt.SaveSettings(ctx, "power", raw(fmt.Sprintf(`{"where":%d}`, l.ID)), domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
	}
	save()
	items := outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 1 || !items[0].Msg.Silent || items[0].Msg.Text != "Today" {
		t.Fatalf("silent send = %+v\nlog:\n%s", items, logs(t, rt, "power"))
	}
	if got := kv(t, e, "power", "bad"); got != `"invalid"` {
		t.Errorf("a ref that is not one = %s", got)
	}
	if got := kv(t, e, "power", "empty"); got != `"invalid"` {
		t.Errorf("an empty text = %s", got)
	}

	// Not sent yet: the pending row gets the new text and stays silent.
	save()
	if got := kv(t, e, "power", "ed"); got != `{"edited":1}` {
		t.Errorf("edit pending = %s", got)
	}
	items = outbox(t, e, domain.ModuleOrigin("power"))
	if len(items) != 1 || items[0].Msg.Text != "Today and tomorrow" || !items[0].Msg.Silent || items[0].State != domain.OutboxPending {
		t.Fatalf("pending row after edit = %+v", items)
	}

	// Sent: editing it queues a row that edits the message in its place.
	sent := items[0]
	sent.State, sent.MessageID = domain.OutboxSent, "42"
	if err := e.r.Outbox.Update(ctx, &sent); err != nil {
		t.Fatal(err)
	}
	save()
	items = outbox(t, e, domain.ModuleOrigin("power"))
	ed := items[len(items)-1]
	if len(items) != 2 || ed.Msg.Edit != "42" || ed.To != sent.To || ed.Msg.Text != "Today and tomorrow" || ed.State != domain.OutboxPending {
		t.Fatalf("edit row = %+v", ed)
	}
}

func TestModuleMsgPinAndUnpin(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	l := domain.Label{Name: "residents", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
	if err := e.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	m := manifest("power", []string{"install", "settings.changed"}, []string{"power.*"}, nil)
	m.Messages.Send = true
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "where", Type: domain.SettingLabel, Label: map[string]string{"en": "Where"}}}
	install(t, rt, m, `
export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.where || e.type !== "settings.changed") return;
  const ref = homelander.kv.get("ref");
  const step = homelander.kv.get("step") || 0;
  homelander.kv.set("step", step + 1);
  if (step === 0) { homelander.kv.set("ref", homelander.msg.send(s.where, "Status", {pin: true}).ref); return; }
  if (step === 1) { homelander.kv.set("r", homelander.msg.pin(ref)); return; }
  homelander.kv.set("r", homelander.msg.unpin(ref));
  try { homelander.msg.pin("feed:1"); } catch (err) { homelander.kv.set("bad", err.code); }
}`)
	save := func() {
		t.Helper()
		if _, err := rt.SaveSettings(ctx, "power", raw(fmt.Sprintf(`{"where":%d}`, l.ID)), domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		drain(t, rt)
	}
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	save()
	items := outbox(t, e, domain.ModuleOrigin("power"))
	sent := items[len(items)-1]
	if !sent.Msg.Pin || sent.To.ChatID != "-100" {
		t.Fatalf("pinned send = %+v", sent)
	}
	sent.State, sent.MessageID = domain.OutboxSent, "42"
	if err := e.r.Outbox.Update(ctx, &sent); err != nil {
		t.Fatal(err)
	}

	// Pin a sent message: a row that only pins it.
	save()
	items = outbox(t, e, domain.ModuleOrigin("power"))
	pin := items[len(items)-1]
	if pin.Msg.Edit != "42" || !pin.Msg.Pin || pin.Msg.Text != "" || pin.To != sent.To {
		t.Fatalf("pin row = %+v\nlog:\n%s", pin, logs(t, rt, "power"))
	}
	if got := kv(t, e, "power", "r"); got != `{"done":1,"shadow":false}` {
		t.Errorf("pin = %s", got)
	}

	// Unpin: a row that takes the module's pins off in that chat.
	save()
	items = outbox(t, e, domain.ModuleOrigin("power"))
	un := items[len(items)-1]
	if un.Msg.Unpin != domain.ModuleOrigin("power") || un.To != sent.To {
		t.Fatalf("unpin row = %+v", un)
	}
	if got := kv(t, e, "power", "bad"); got != `"invalid"` {
		t.Errorf("a ref that is not one = %s", got)
	}
}

func TestButtonEventCarriesRights(t *testing.T) {
	t.Parallel()
	e, rt, h, _, _ := rightsEnv(t)
	plain := manifest("plain", []string{"button"}, nil, nil)
	install(t, rt, plain, `export function on_event(e) { homelander.kv.set("press." + e.data.data, e.data); }`)
	press := func(code, from, data string) {
		t.Helper()
		if _, err := rt.OnButton(ctx, "telegram", from, "1", domain.ModuleButtonPrefix+code+":"+data); err != nil {
			t.Fatalf("%s presses %s: %v", from, data, err)
		}
	}
	press("gate", "801", "h")
	press("gate", "802", "res")
	press("gate", "803", "a")
	press("gate", "999", "nobody")
	press("plain", "801", "h")
	drain(t, rt)

	// A has no premise here: an Administrator is not a resident by their role.
	for _, c := range []struct{ module, key, user, perms, resident string }{
		{"gate", "press.h", itoa(h.ID), `["open"]`, "false"},
		{"gate", "press.res", "", `[]`, "true"},
		{"gate", "press.a", "", `["open","cameras.view"]`, "false"},
		{"gate", "press.nobody", "null", `[]`, "false"},
		// Another module's permissions are never in a module's event; one declaring none gets [].
		{"plain", "press.h", itoa(h.ID), `[]`, "false"},
	} {
		f := eventFields(t, e, c.module, c.key)
		if f["permissions"] != c.perms || f["resident"] != c.resident || (c.user != "" && f["user"] != c.user) {
			t.Errorf("%s %s = %v; want permissions %s, resident %s", c.module, c.key, f, c.perms, c.resident)
		}
	}

	// Someone disabled may do nothing.
	h.Status = domain.StatusDisabled
	e.must(e.r.Users.Update(ctx, &h))
	press("gate", "801", "off")
	drain(t, rt)
	if f := eventFields(t, e, "gate", "press.off"); f["permissions"] != `[]` || f["resident"] != "false" || f["user"] != itoa(h.ID) {
		t.Errorf("a disabled presser = %v", f)
	}
}
