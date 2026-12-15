package observability

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

// Telemetry holds explicit OpenTelemetry providers and propagation helpers.
// It never reads or mutates OTel global providers.
type Telemetry struct {
	tracerProvider trace.TracerProvider
	meterProvider  metric.MeterProvider
	propagator     propagation.TextMapPropagator

	httpRequests metric.Int64Counter
	httpDuration metric.Float64Histogram
}

// Option configures Telemetry.
type Option func(*Telemetry)

// WithTracerProvider sets the tracer provider. A nil provider is ignored.
func WithTracerProvider(tp trace.TracerProvider) Option {
	return func(t *Telemetry) {
		if tp != nil {
			t.tracerProvider = tp
		}
	}
}

// WithMeterProvider sets the meter provider. A nil provider is ignored.
func WithMeterProvider(mp metric.MeterProvider) Option {
	return func(t *Telemetry) {
		if mp != nil {
			t.meterProvider = mp
		}
	}
}

// New creates a Telemetry with noop providers unless options override them.
func New(opts ...Option) *Telemetry {
	t := &Telemetry{
		tracerProvider: tracenoop.NewTracerProvider(),
		meterProvider:  metricnoop.NewMeterProvider(),
		propagator: propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{},
			propagation.Baggage{},
		),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(t)
		}
	}
	meter := t.meterProvider.Meter("modra/observability")
	t.httpRequests, _ = meter.Int64Counter("http.server.request.count")
	t.httpDuration, _ = meter.Float64Histogram("http.server.request.duration", metric.WithUnit("s"))
	return t
}

// Tracer returns a named tracer. A nil Telemetry returns a noop tracer.
func (t *Telemetry) Tracer(name string) trace.Tracer {
	if t == nil || t.tracerProvider == nil {
		return tracenoop.NewTracerProvider().Tracer(name)
	}
	return t.tracerProvider.Tracer(name)
}

// Meter returns a named meter. A nil Telemetry returns a noop meter.
func (t *Telemetry) Meter(name string) metric.Meter {
	if t == nil || t.meterProvider == nil {
		return metricnoop.NewMeterProvider().Meter(name)
	}
	return t.meterProvider.Meter(name)
}

// Inject serializes the trace context from ctx into a header map.
func (t *Telemetry) Inject(ctx context.Context) map[string]string {
	headers := make(map[string]string)
	if t == nil || t.propagator == nil {
		return headers
	}
	if ctx == nil {
		ctx = context.Background()
	}
	t.propagator.Inject(ctx, propagation.MapCarrier(headers))
	return headers
}

// Extract restores a trace context from headers.
func (t *Telemetry) Extract(ctx context.Context, headers map[string]string) context.Context {
	if t == nil || t.propagator == nil {
		if ctx == nil {
			return context.Background()
		}
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if len(headers) == 0 {
		return ctx
	}
	return t.propagator.Extract(ctx, propagation.MapCarrier(headers))
}

// TraceID returns the active trace ID, or "" when no valid span is present.
func (t *Telemetry) TraceID(ctx context.Context) string {
	return TraceID(ctx)
}

// TraceID returns the active trace ID, or "" when no valid span is present.
func TraceID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return ""
	}
	return sc.TraceID().String()
}

func stringAttrs(kv ...string) []attribute.KeyValue {
	out := make([]attribute.KeyValue, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, attribute.String(kv[i], kv[i+1]))
	}
	return out
}
