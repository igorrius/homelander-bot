package mcpserver_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// yasno is a fake of Yasno's planned outages API, serving one group.
type yasno struct {
	mu   sync.Mutex
	body string
	hits int
}

func (y *yasno) set(todayOff [][2]int) {
	slots := []map[string]any{}
	at := 0
	for _, o := range todayOff {
		slots = append(slots, map[string]any{"start": at, "end": o[0], "type": "NotPlanned"},
			map[string]any{"start": o[0], "end": o[1], "type": "Definite"})
		at = o[1]
	}
	b, _ := json.Marshal(map[string]any{
		"3.1": map[string]any{
			"today":    map[string]any{"slots": slots, "date": "2026-12-05T00:00:00+02:00", "status": "ScheduleApplies"},
			"tomorrow": map[string]any{"slots": []any{}, "date": "2026-12-06T00:00:00+02:00", "status": "WaitingForSchedule"},
		},
		"updatedOn": "2026-12-05T06:00:00+00:00",
	})
	y.mu.Lock()
	y.body = string(b)
	y.mu.Unlock()
}

func (y *yasno) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	y.mu.Lock()
	defer y.mu.Unlock()
	if r.URL.Path != "/api/blackout-service/public/shutdowns/regions/25/dsos/902/planned-outages" {
		http.NotFound(w, r)
		return
	}
	y.hits++
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(y.body))
}

// TestMCPPowerModule is the acceptance test of building a module with a
// model (#188, #5): the example power module goes through MCP from draft to
// installed, then fetches the schedule, posts it and tells when it changes.
func TestMCPPowerModule(t *testing.T) {
	manifestJSON, err := os.ReadFile("../../docs/examples/modules/power/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("../../docs/examples/modules/power/module.js")
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		t.Fatal(err)
	}
	y := &yasno{}
	y.set([][2]int{{600, 720}})
	srv := httptest.NewTLSServer(y)
	defer srv.Close()

	e := newEnv(t)
	rt := e.deps.Runtime
	rt.Notifier = &domain.Notifier{R: e.r, Now: rt.Now}
	rt.Location = time.UTC
	target, _ := url.Parse(srv.URL)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the test server
	tr.DialContext = func(c context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(c, network, target.Host)
	}
	rt.HTTP = &http.Client{Transport: tr}
	ch := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: "supergroup", Title: "House", State: domain.ChatAccepted, BotStatus: "member"}
	if err := e.r.Chats.Create(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Channels.Create(ctx, &domain.Channel{UserID: e.admin.ID, Type: "telegram", ExternalID: "501", ChatID: "501"}); err != nil {
		t.Fatal(err)
	}
	dest := fmt.Sprintf("chat:%d", ch.ID)

	// The model: guide, draft, a test with Yasno's answer given, a proposal.
	s := e.session(e.tokenWith(e.admin, "read modules", nil))
	if g := text(call(t, s, "module_guide", nil)); !strings.Contains(g, "http.fetch") || !strings.Contains(g, "msg.send") {
		t.Errorf("the guide lacks the new host API: %.300s", g)
	}
	ok(t, s, "module_draft_save", map[string]any{"manifest": manifest, "source": string(source)})
	var answer any
	_ = json.Unmarshal([]byte(y.body), &answer)
	res := ok(t, s, "module_test", map[string]any{"code": "power",
		"settings": map[string]any{"to": dest, "group": "3.1"},
		"events":   []any{map[string]any{"type": "install"}, map[string]any{"type": "schedule:$daily_at", "after": "20h"}},
		"http":     []any{map[string]any{"url": "https://app.yasno.ua/", "body": answer}}})
	if res["passed"] != true {
		t.Fatalf("test = %v", res)
	}
	acts, _ := json.Marshal(res["actions"])
	if !strings.Contains(string(acts), `"msg.send"`) || !strings.Contains(string(acts), `10:00–12:00`) || y.hits != 0 {
		t.Fatalf("actions = %s (hits %d)", acts, y.hits)
	}
	p := ok(t, s, "module_propose", map[string]any{"code": "power", "note": "Outage schedule for group 3.1"})
	e.applyProposal(int64(p["id"].(float64)))

	// The admin chooses the chat and the group: the module posts the schedule,
	// in shadow mode to the admin privately.
	if _, err := rt.SaveSettings(ctx, "power", json.RawMessage(`{"to":"`+dest+`","group":"3.1"}`), domain.Actor{UserID: &e.admin.ID}); err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		for range 10 {
			n, err := rt.RunOnce(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				return
			}
		}
	}
	run()
	sent := func() []domain.OutboxItem {
		items, err := e.r.Outbox.ListByOrigin(ctx, domain.ModuleOrigin("power"))
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	items := sent()
	if len(items) != 1 || items[0].To.ChatID != "501" || !strings.Contains(items[0].Msg.Text, "Сьогодні без світла: 10:00–12:00.") ||
		!strings.Contains(items[0].Msg.Text, "Завтра: графіка ще немає.") {
		lines, _ := rt.Logs(ctx, "power", 0, 20)
		t.Fatalf("first post = %+v\nlog: %+v", items, lines)
	}
	if v, err := e.deps.Data.Get(ctx, "power.schedule"); err != nil || !strings.Contains(string(v.Item.Value), `"group":"3.1"`) {
		t.Errorf("power.schedule = %+v, %v", v.Item, err)
	}

	// Out of shadow mode; at the half hour the schedule changed: the chat hears it.
	if _, err := rt.SetShadow(ctx, "power", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	y.set([][2]int{{600, 720}, {960, 1140}})
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	at := func(h, m int) {
		t.Helper()
		now := day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
		rt.Now = func() time.Time { return now }
		if _, err := rt.Schedule(ctx); err != nil {
			t.Fatal(err)
		}
		run()
	}
	at(7, 30)
	items = sent()
	if len(items) != 2 || items[1].To.ChatID != "-100" || !strings.HasPrefix(items[1].Msg.Text, "Графік змінився.") ||
		!strings.Contains(items[1].Msg.Text, "10:00–12:00, 16:00–19:00") {
		t.Fatalf("change = %+v", items)
	}
	// At the daily time it posts the schedule (the poll in the same minute
	// sees no change and says nothing).
	at(8, 0)
	items = sent()
	if len(items) != 3 || strings.Contains(items[2].Msg.Text, "змінився") || !strings.Contains(items[2].Msg.Text, "⚡ Черга 3.1") {
		t.Fatalf("daily = %+v", items)
	}
	logs := ok(t, s, "module_logs", map[string]any{"code": "power"})
	if raw, _ := json.Marshal(logs); strings.Contains(string(raw), `"error"`) {
		t.Errorf("errors in the log: %s", raw)
	}
}
