package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/telemetry"
)

func TestTelemetry(t *testing.T) {
	ctx := context.Background()
	tel, err := telemetry.New(telemetry.Options{Version: "v1.2.3", Interval: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tel.Close(ctx) }()
	c, err := tel.Meter("test").Int64Counter("homelander.test.things", metric.WithDescription("Things."))
	if err != nil {
		t.Fatal(err)
	}
	c.Add(ctx, 3)

	rec := httptest.NewRecorder()
	tel.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	out := rec.Body.String()
	for _, want := range []string{"homelander_test_things_total 3", "go_goroutines", `service_version="v1.2.3"`} {
		if !strings.Contains(out, want) {
			t.Errorf("/metrics lacks %q", want)
		}
	}

	time.Sleep(100 * time.Millisecond) // a few dashboard readings
	var png bytes.Buffer
	if err := tel.PNG(ctx, &png, telemetry.RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(png.Bytes(), []byte("\x89PNG")) {
		t.Fatalf("not a PNG: %.20q", png.String())
	}
	var sum bytes.Buffer
	if err := tel.Summary(ctx, &sum, telemetry.RenderOptions{Metrics: []string{"homelander_test_*"}}); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema  string `json:"schema"`
		Metrics []struct {
			Name string `json:"name"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(sum.Bytes(), &doc); err != nil || doc.Schema != "promtop.summary/v1" ||
		len(doc.Metrics) != 1 || doc.Metrics[0].Name != "homelander_test_things_total" {
		t.Fatalf("summary %v: %s", err, sum.String())
	}

	tel.CloseDashboard()
	rec = httptest.NewRecorder()
	tel.Dashboard().ServeHTTP(rec, httptest.NewRequest("GET", "/x/", nil))
	if rec.Code != 503 {
		t.Fatalf("dashboard after close: %d", rec.Code)
	}
}
