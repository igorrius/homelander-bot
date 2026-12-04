package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

// TestModulesEndToEnd: a module installed before start gets its install
// event from the running server, writes its own data and reports a metric.
func TestModulesEndToEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	seed := context.Background()
	raw, err := sqlite.Open(seed, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.Migrate(seed, raw, sqlite.Migrations); err != nil {
		t.Fatal(err)
	}
	repos := sqlite.NewRepos(sqlite.DB{DB: raw})
	now := time.Now()
	m := domain.ModuleManifest{Code: "watch", Version: "1.0.0", API: domain.ModuleAPI, Name: map[string]string{"en": "Watch"},
		Events: []string{"install"}, Data: domain.ModuleData{Own: []string{"watch.*"}}}
	if err := repos.InstalledModules.Save(seed, domain.InstalledModule{Code: "watch", Version: "1.0.0", Manifest: m, Enabled: true,
		Source: `export function on_event(e) {
  homelander.data.set("watch.started", e.type);
  homelander.metric("started_total", 1);
}`, Settings: json.RawMessage("{}"), InstalledAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := repos.InstalledModules.Enqueue(seed, &domain.QueuedModuleEvent{Module: "watch", Kind: "install", Payload: json.RawMessage(`{"version":"1.0.0"}`),
		NextAt: now, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	addr, metricsAddr := freeAddr(t), freeAddr(t)
	env := map[string]string{
		"APP_SECRET": "0123456789abcdef0123456789abcdef", "PUBLIC_URL": "https://home.example",
		"TELEGRAM_BOT_TOKEN": "1:test", "HTTP_ADDR": addr, "METRICS_ADDR": metricsAddr,
		"DATABASE_PATH": path, "LOG_LEVEL": "error",
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runWith(ctx, func(k string) string { return env[k] }, io.Discard, func(string) (telegram.API, error) { return &fakeTelegram{}, nil })
	}()
	waitUp(t, "http://"+addr+"/healthz")

	wants := []string{`homelander_module_runs_total{event="install",module="watch",result="ok"} 1`,
		"module_watch_started_total 1", "homelander_module_events_pending 0"}
	has := func(body string) bool {
		for _, w := range wants {
			if !strings.Contains(body, w) {
				return false
			}
		}
		return true
	}
	deadline := time.Now().Add(20 * time.Second)
	var body string
	for time.Now().Before(deadline) {
		r, err := http.Get("http://" + metricsAddr + "/metrics")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		body = string(b)
		if has(body) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics lacks %s", want)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runWith = %v", err)
	}

	raw, err = sqlite.Open(seed, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	it, err := sqlite.NewRepos(sqlite.DB{DB: raw}).Data.GetByKey(seed, "watch.started")
	if err != nil || it.Owner != "module:watch" || string(it.Value) != `"install"` {
		t.Fatalf("watch.started = %+v, %v", it, err)
	}
}
