package main

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
)

// TestMetricsEndToEnd: /metrics answers on METRICS_ADDR and never on the
// public port; an admin's /metrics in the bot gets the dashboard picture.
func TestMetricsEndToEnd(t *testing.T) {
	addr, metricsAddr := freeAddr(t), freeAddr(t)
	env := map[string]string{
		"APP_SECRET": "0123456789abcdef0123456789abcdef", "PUBLIC_URL": "https://home.example",
		"TELEGRAM_BOT_TOKEN": "1:test", "HTTP_ADDR": addr, "METRICS_ADDR": metricsAddr,
		"DATABASE_PATH": filepath.Join(t.TempDir(), "db.sqlite"), "BOOTSTRAP_ADMIN_PHONE": "+380500000001", "LOG_LEVEL": "error",
	}
	tg := &fakeTelegram{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runWith(ctx, func(k string) string { return env[k] }, io.Discard, func(string) (telegram.API, error) { return tg, nil })
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("runWith = %v", err)
		}
	}()
	base := "http://" + addr
	waitUp(t, base+"/healthz")

	get := func(url string) (int, string) {
		t.Helper()
		r, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Body.Close() }()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	code, body := get("http://" + metricsAddr + "/metrics")
	if code != 200 || !strings.Contains(body, "http_server_request_duration_seconds") || !strings.Contains(body, "go_goroutines") {
		t.Fatalf("METRICS_ADDR /metrics = %d %.300s", code, body)
	}
	if _, body := get(base + "/metrics"); strings.Contains(body, "go_goroutines") {
		t.Fatal("metrics served on the public port")
	}

	admin := &gotgbot.User{Id: 42, FirstName: "Admin", LanguageCode: "uk"}
	tg.push(&gotgbot.Message{MessageId: 1, Chat: gotgbot.Chat{Id: 42, Type: "private"}, From: admin,
		Contact: &gotgbot.Contact{PhoneNumber: "380500000001", UserId: 42}})
	tg.waitFor(t, regexp.MustCompile(`/admin`))
	tg.push(&gotgbot.Message{MessageId: 2, Chat: gotgbot.Chat{Id: 42, Type: "private"}, From: admin, Text: "/metrics", Date: 1764244800})
	tg.waitForChat(t, 42, regexp.MustCompile(`^\[photo\] 📈 .*https://home\.example/api/v1/admin/metrics/`))

	// The outbox counts a delivery after the messenger answers, so the photo
	// can arrive before the count: wait for every line.
	wants := []string{`homelander_telegram_update_duration_seconds_count{update="private"}`,
		`homelander_db_transaction_duration_seconds_count{result="commit"}`, `homelander_outbox_deliveries_total{result="sent"}`,
		"homelander_db_connection_wait_seconds_total", "homelander_bus_queue_length"}
	all := func(body string) bool {
		for _, want := range wants {
			if !strings.Contains(body, want) {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, body = get("http://" + metricsAddr + "/metrics"); all(body) {
			break
		}
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics lacks %s", want)
		}
	}
}
