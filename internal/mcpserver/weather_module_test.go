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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/samples"
)

// openMeteo is a fake of Open-Meteo's forecast API: today and tomorrow.
type openMeteo struct {
	mu    sync.Mutex
	body  string
	hits  int
	query url.Values
}

// set makes tomorrow's lowest temperature and highest gusts.
func (o *openMeteo) set(tomorrowMin, tomorrowGusts float64) {
	b, _ := json.Marshal(map[string]any{
		"latitude": 50.45, "longitude": 30.52, "timezone": "Europe/Kyiv", "utc_offset_seconds": 7200,
		"daily_units": map[string]any{"time": "iso8601", "temperature_2m_max": "°C"},
		"daily": map[string]any{
			"time":               []string{"2026-12-05", "2026-12-06"},
			"weather_code":       []int{3, 71},
			"temperature_2m_max": []float64{4.2, 1},
			"temperature_2m_min": []float64{0.4, tomorrowMin},
			"precipitation_sum":  []float64{0, 3.5},
			"wind_gusts_10m_max": []float64{28, tomorrowGusts},
		},
	})
	o.mu.Lock()
	o.body = string(b)
	o.mu.Unlock()
}

func (o *openMeteo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if r.URL.Path != "/v1/forecast" {
		http.NotFound(w, r)
		return
	}
	o.hits++
	o.query = r.URL.Query()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(o.body))
}

// TestMCPWeatherModule is the acceptance test of building a module with a
// model (#188): the sample weather module goes through MCP from draft to
// installed, then fetches the forecast, posts it and warns before frost and
// wind.
func TestMCPWeatherModule(t *testing.T) {
	source := samples.WeatherSource
	var manifest map[string]any
	if err := json.Unmarshal(samples.WeatherManifest, &manifest); err != nil {
		t.Fatal(err)
	}
	om := &openMeteo{}
	om.set(-1, 30)
	srv := httptest.NewTLSServer(om)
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

	// The model: guide, draft, a test with Open-Meteo's answer given, a proposal.
	s := e.session(e.tokenWith(e.admin, "read modules", nil))
	if g := text(call(t, s, "module_guide", nil)); !strings.Contains(g, "http.fetch") || !strings.Contains(g, "msg.send") {
		t.Errorf("the guide lacks the host API: %.300s", g)
	}
	ok(t, s, "module_draft_save", map[string]any{"manifest": manifest, "source": string(source)})
	var answer any
	_ = json.Unmarshal([]byte(om.body), &answer)
	res := ok(t, s, "module_test", map[string]any{"code": "weather",
		"settings": map[string]any{"to": dest, "latitude": 50.45, "longitude": 30.52},
		"events":   []any{map[string]any{"type": "install"}, map[string]any{"type": "schedule:$daily_at", "after": "20h"}},
		"http":     []any{map[string]any{"url": "https://api.open-meteo.com/", "body": answer}}})
	if res["passed"] != true {
		t.Fatalf("test = %v", res)
	}
	acts, _ := json.Marshal(res["actions"])
	if !strings.Contains(string(acts), `"msg.send"`) || !strings.Contains(string(acts), `Today: overcast, 0.4…4.2 °C`) || om.hits != 0 {
		t.Fatalf("actions = %s (hits %d)", acts, om.hits)
	}
	p := ok(t, s, "module_propose", map[string]any{"code": "weather", "note": "The building's forecast and warnings"})
	e.applyProposal(int64(p["id"].(float64)))

	// The admin chooses the chat and the place: the module warns about
	// tomorrow's frost and posts the forecast, in shadow mode to the admin.
	if _, err := rt.SaveSettings(ctx, "weather", json.RawMessage(`{"to":"`+dest+`","latitude":50.45,"longitude":30.52}`),
		domain.Actor{UserID: &e.admin.ID}); err != nil {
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
		items, err := e.r.Outbox.ListByOrigin(ctx, domain.ModuleOrigin("weather"))
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	items := sent()
	if len(items) != 2 || items[0].To.ChatID != "501" || !strings.Contains(items[0].Msg.Text, "⚠️ Tomorrow, 2026-12-06:") ||
		!strings.Contains(items[0].Msg.Text, "frost down to −1 °C") || !strings.Contains(items[1].Msg.Text, "Tomorrow: snow, −1…1 °C") {
		lines, _ := rt.Logs(ctx, "weather", 0, 20)
		t.Fatalf("first posts = %+v\nlog: %+v", items, lines)
	}
	if q := om.query; q.Get("latitude") != "50.45" || q.Get("longitude") != "30.52" || q.Get("timezone") != "auto" {
		t.Errorf("query = %v", q)
	}
	if v, err := e.deps.Data.Get(ctx, "weather.forecast"); err != nil || !strings.Contains(string(v.Item.Value), `"date":"2026-12-06"`) {
		t.Errorf("weather.forecast = %+v, %v", v.Item, err)
	}

	// Out of shadow mode. The next check sees the same frost: nothing new.
	// Then strong wind joins it: the chat hears the new warning.
	if _, err := rt.SetShadow(ctx, "weather", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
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
	at(3, 0)
	if items = sent(); len(items) != 2 {
		t.Fatalf("a repeated warning = %+v", items)
	}
	om.set(-1, 75)
	at(6, 0)
	items = sent()
	if len(items) != 3 || items[2].To.ChatID != "-100" || !strings.Contains(items[2].Msg.Text, "wind gusts up to 75 km/h") {
		t.Fatalf("new warning = %+v", items)
	}
	// At the daily time it posts the forecast.
	at(7, 30)
	items = sent()
	if len(items) != 4 || !strings.HasPrefix(items[3].Msg.Text, "🌤 Today: overcast") {
		t.Fatalf("daily = %+v", items)
	}
	logs := ok(t, s, "module_logs", map[string]any{"code": "weather"})
	if raw, _ := json.Marshal(logs); strings.Contains(string(raw), `"error"`) {
		t.Errorf("errors in the log: %s", raw)
	}
}
