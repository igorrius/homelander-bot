// Package obs holds what components share to record metrics through the
// OpenTelemetry Metrics API, without knowing where the numbers go.
package obs

import (
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
)

// Meter returns m, or a meter that records nothing when m is nil, so a
// component built without telemetry (tests) needs no checks.
func Meter(m metric.Meter) metric.Meter {
	if m == nil {
		return noop.NewMeterProvider().Meter("")
	}
	return m
}

// Seconds are histogram bounds for durations from a few milliseconds to a
// minute.
var Seconds = metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60)

// Must drops the error of making an instrument: the SDK only reports a bad
// name or unit, which tests catch, and still returns a working instrument.
func Must[T any](v T, _ error) T { return v }
