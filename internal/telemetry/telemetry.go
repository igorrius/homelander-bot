// Package telemetry keeps the process's metrics: an OpenTelemetry
// MeterProvider whose readings are served in the Prometheus text format,
// with the Go runtime and process collectors next to them.
//
// Nothing is stored: the numbers live in memory. They are read in three
// ways, none of them public:
//
//   - Handler serves /metrics on a separate listener for one's own
//     Prometheus, VictoriaMetrics or OTel Collector (METRICS_ADDR, off by
//     default, internal network only);
//   - Dashboard is the PromTop web dashboard, which the admin panel serves
//     behind admin sign-in; it keeps a short in-memory history;
//   - Render draws that history as a PNG for the bot or a summary for MCP.
package telemetry

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/igorrius/promtop/dash"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// Telemetry is the process's metrics. Create it with New and Close it at
// shutdown.
type Telemetry struct {
	provider *sdkmetric.MeterProvider
	handler  http.Handler
	dash     *dash.Dashboard
}

// Options tune New; the zero value suits production.
type Options struct {
	Version string
	// Interval is how often the dashboard reads the metrics (default 5s).
	Interval time.Duration
}

// New sets up the metrics. Instruments are made from Meter.
func New(o Options) (*Telemetry, error) {
	reg := prometheus.NewRegistry()
	if err := reg.Register(collectors.NewGoCollector()); err != nil {
		return nil, err
	}
	if err := reg.Register(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{})); err != nil {
		return nil, err
	}
	exp, err := otelprom.New(otelprom.WithRegisterer(reg), otelprom.WithoutScopeInfo())
	if err != nil {
		return nil, err
	}
	res := resource.NewSchemaless(attribute.String("service.name", "homelander"),
		attribute.String("service.version", o.Version))
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exp), sdkmetric.WithResource(res))
	// HandlerFor without HandlerOpts.Registry: reading /metrics is not
	// itself counted, so the dashboard's polling stays out of the numbers.
	h := promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
	interval := o.Interval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	// Who may see it is decided by the admin sign-in in front of it.
	d := dash.New(h, dash.Allow(dash.Anyone), dash.Title("Homelander"), dash.Interval(interval))
	return &Telemetry{provider: provider, handler: h, dash: d}, nil
}

// Meter returns the meter a component makes its instruments from.
func (t *Telemetry) Meter(name string) metric.Meter { return t.provider.Meter(name) }

// Handler serves the metrics in the Prometheus text format.
func (t *Telemetry) Handler() http.Handler { return t.handler }

// Dashboard is the PromTop web dashboard; put it behind admin sign-in.
func (t *Telemetry) Dashboard() http.Handler { return t.dash }

// RenderOptions choose what Render draws.
type RenderOptions struct {
	// Metrics are name globs (e.g. "homelander_outbox_*"); none: all.
	Metrics []string
	// All adds what the dashboard hides by default (idle metrics, runtime noise).
	All bool
	// Notable keeps only what stands out (summary only).
	Notable bool
}

// PNG draws the dashboard's recent history as a picture.
func (t *Telemetry) PNG(ctx context.Context, w io.Writer, o RenderOptions) error {
	return t.dash.Render(ctx, w, dash.RenderOptions{Format: dash.FormatPNG, Metrics: o.Metrics, ShowAll: o.All})
}

// Summary writes the promtop.summary/v1 JSON document of the recent history,
// small enough for a model to read.
func (t *Telemetry) Summary(ctx context.Context, w io.Writer, o RenderOptions) error {
	return t.dash.Render(ctx, w, dash.RenderOptions{Format: dash.FormatSummary, Metrics: o.Metrics,
		ShowAll: o.All, Notable: o.Notable})
}

// CloseDashboard ends the dashboard's open browser streams and its reading
// of the metrics; later requests to it get 503. For http.Server.RegisterOnShutdown.
func (t *Telemetry) CloseDashboard() { _ = t.dash.Close() }

// Close stops the dashboard (ending open browser streams) and the provider.
func (t *Telemetry) Close(ctx context.Context) error {
	_ = t.dash.Close()
	return t.provider.Shutdown(ctx)
}
