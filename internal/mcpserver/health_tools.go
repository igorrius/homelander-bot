package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/obs"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

// Health summarises the process's recent metrics (telemetry.Telemetry).
type Health interface {
	Summary(ctx context.Context, w io.Writer, o telemetry.RenderOptions) error
}

const systemHealthDesc = `How Homelander itself is doing, from its own metrics over the last minutes (kept in memory, no history): ` +
	`a promtop.summary/v1 document. By default only "notable" — what stands out, most urgent first: down, near_limit, errors ` +
	`(5xx), changed (a restart), rising/falling (≥50% across the window). Pass metrics (name globs such as "homelander_outbox_*", ` +
	`"http_server_*", "homelander_db_*") for their values: rates, quantiles (p50/p99 of durations in seconds), trends. ` +
	`What is measured: HTTP requests (http_server_request_duration_seconds by route and status), Telegram updates, the outbox ` +
	`(deliveries by result, pending, oldest age), the event bus (queue length, drops per subscriber), MCP tool calls, ` +
	`SQLite transactions and waits for the connection, Go runtime and process. An empty notable list is not a verdict: ` +
	`read the metrics the question is about. Counts are since the last restart.`

type (
	systemHealthIn struct {
		Metrics []string `json:"metrics,omitempty" jsonschema:"metric name globs to include with their values, e.g. homelander_outbox_*; none: only what stands out"`
		All     bool     `json:"all,omitempty" jsonschema:"also metrics the dashboard hides: idle ones and Go runtime noise"`
	}
	systemHealthOut struct {
		Summary any `json:"summary" jsonschema:"the promtop.summary/v1 document: notable[], and metrics[] when metrics were asked for"`
	}
)

func (t tools) addHealth(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "system_health", Description: systemHealthDesc},
		handler(t, func(ctx context.Context, _ domain.Actor, in systemHealthIn) (systemHealthOut, error) {
			var b bytes.Buffer
			o := telemetry.RenderOptions{Metrics: in.Metrics, All: in.All, Notable: len(in.Metrics) == 0}
			if err := d.Health.Summary(ctx, &b, o); err != nil {
				return systemHealthOut{}, err
			}
			var doc any
			if err := json.Unmarshal(b.Bytes(), &doc); err != nil {
				return systemHealthOut{}, err
			}
			return systemHealthOut{Summary: doc}, nil
		}))
}

// measureTools records every tool call: its name, whether it failed, and
// how long it took.
func measureTools(m metric.Meter) mcp.Middleware {
	calls := obs.Must(obs.Meter(m).Float64Histogram("homelander.mcp.tool.duration", metric.WithUnit("s"),
		metric.WithDescription("MCP tool calls by tool and result (ok, error) and how long each took."), obs.Seconds))
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			ct, ok := req.(*mcp.CallToolRequest)
			if !ok || ct.Params == nil {
				return next(ctx, method, req)
			}
			start := time.Now()
			res, err := next(ctx, method, req)
			result := "ok"
			if r, isTool := res.(*mcp.CallToolResult); err != nil || (isTool && r != nil && r.IsError) {
				result = "error"
			}
			name := ct.Params.Name
			if _, known := toolScopes[name]; !known {
				name = "unknown" // a made-up name never becomes a label
			}
			calls.Record(context.Background(), time.Since(start).Seconds(), metric.WithAttributes(
				attribute.String("tool", name), attribute.String("result", result)))
			return res, err
		}
	}
}
