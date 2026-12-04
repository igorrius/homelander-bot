package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

func newTelemetry(t *testing.T) *telemetry.Telemetry {
	t.Helper()
	tel, err := telemetry.New(telemetry.Options{Version: "test", Interval: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Close(ctx) })
	return tel
}

// TestMCPSystemHealth: an agent with the read scope gets the summary of
// Homelander's own metrics, tool calls among them.
func TestMCPSystemHealth(t *testing.T) {
	tel := newTelemetry(t)
	e := newEnvWith(t, func(e *env) {
		e.deps.Health = tel
		e.deps.Meter = tel.Meter("mcp")
	})
	s := e.session(e.tokenWith(e.admin, domain.ScopeRead, nil))
	ok(t, s, "data_catalog", nil)
	if res := call(t, s, "data_get", map[string]any{"key": "nope"}); !res.IsError {
		t.Fatal("data_get of a missing key succeeded")
	}
	time.Sleep(150 * time.Millisecond) // the dashboard reads the metrics every 50 ms in this test

	out := ok(t, s, "system_health", map[string]any{"metrics": []string{"homelander_mcp_*"}})
	raw, _ := json.Marshal(out["summary"])
	doc := string(raw)
	for _, want := range []string{"promtop.summary/v1", "homelander_mcp_tool_duration_seconds", "data_catalog", "error"} {
		if !strings.Contains(doc, want) {
			t.Errorf("summary lacks %q:\n%s", want, doc)
		}
	}

	// Without metrics: only what stands out.
	out = ok(t, s, "system_health", nil)
	if _, has := out["summary"].(map[string]any)["notable"]; !has {
		t.Fatalf("no notable list: %v", out)
	}
}
