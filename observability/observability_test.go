package observability_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/baibanser/modra/observability"
	"github.com/baibanser/modra/web"
)

func TestDefaultNoopTelemetry(t *testing.T) {
	tel := observability.New()
	if tel == nil {
		t.Fatal("New returned nil")
	}
	if got := tel.TraceID(context.Background()); got != "" {
		t.Fatalf("TraceID = %q", got)
	}
	if headers := tel.Inject(context.Background()); len(headers) != 0 {
		t.Fatalf("Inject headers = %#v", headers)
	}
	if tel.Tracer("test") == nil || tel.Meter("test") == nil || tel.PGXTracer() == nil {
		t.Fatal("noop accessors returned nil")
	}
	// Middleware passes through without providers.
	h := tel.HTTPMiddleware()(func(c *web.Context) error { return c.String(http.StatusOK, "ok") })
	rec := httptest.NewRecorder()
	if err := h(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestHTTPTracingMetricsAndPropagation(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer tp.Shutdown(context.Background())
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer mp.Shutdown(context.Background())

	tel := observability.New(
		observability.WithTracerProvider(tp),
		observability.WithMeterProvider(mp),
	)

	// Propagation via headers.
	ctx, parent := tp.Tracer("test").Start(context.Background(), "parent")
	headers := tel.Inject(ctx)
	if headers["traceparent"] == "" {
		t.Fatalf("headers = %#v", headers)
	}
	extracted := tel.Extract(context.Background(), headers)
	if got, want := observability.TraceID(extracted), observability.TraceID(ctx); got == "" || got != want {
		t.Fatalf("extracted trace id = %q, want %q", got, want)
	}
	parent.End()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	req.Header.Set("traceparent", headers["traceparent"])
	handler := web.RequestID()(tel.HTTPMiddleware()(func(c *web.Context) error {
		return c.String(http.StatusAccepted, "ok")
	}))
	if err := handler(web.NewContext(rec, req)); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d", rec.Code)
	}

	spans := exporter.GetSpans()
	if len(spans) == 0 {
		t.Fatal("no spans exported")
	}
	var httpSpan *tracetest.SpanStub
	for i := range spans {
		if spans[i].Name == "HTTP GET" {
			httpSpan = &spans[i]
			break
		}
	}
	if httpSpan == nil {
		t.Fatalf("HTTP span missing: %#v", spans)
	}
	attrs := make(map[attribute.Key]attribute.Value)
	for _, a := range httpSpan.Attributes {
		attrs[a.Key] = a.Value
	}
	if attrs["http.response.status_code"].AsInt64() != http.StatusAccepted {
		t.Fatalf("status attr = %v", attrs["http.response.status_code"])
	}
	if attrs["http.route"].AsString() != "unmatched" {
		t.Fatalf("route attr = %v", attrs["http.route"])
	}
	if attrs["trace_id"].AsString() == "" || attrs["request_id"].AsString() == "" {
		t.Fatalf("trace/request attrs missing: %#v", attrs)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	foundRequestMetric := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "http.server.request.count" || m.Name == "http.server.request.duration" {
				foundRequestMetric = true
			}
		}
	}
	if !foundRequestMetric {
		t.Fatalf("HTTP metrics missing: %#v", rm.ScopeMetrics)
	}
}

func TestZeroTelemetryIsSafe(t *testing.T) {
	var tel observability.Telemetry
	if headers := tel.Inject(context.Background()); len(headers) != 0 {
		t.Fatalf("Inject headers = %#v", headers)
	}
	if got := tel.Extract(context.Background(), map[string]string{"traceparent": "bad"}); got == nil {
		t.Fatal("Extract returned nil context")
	}
	h := tel.HTTPMiddleware()(func(c *web.Context) error {
		return c.String(http.StatusOK, "ok")
	})
	rec := httptest.NewRecorder()
	if err := h(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestHTTPMiddlewareUnmatchedRouteAndResponseController(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer tp.Shutdown(context.Background())
	tel := observability.New(observability.WithTracerProvider(tp))

	var flushErr error
	h := tel.HTTPMiddleware()(func(c *web.Context) error {
		flushErr = http.NewResponseController(c.Response()).Flush()
		if _, ok := c.Response().(http.Flusher); !ok {
			t.Error("wrapped ResponseWriter does not implement http.Flusher")
		}
		return c.String(http.StatusOK, "ok")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/random-secret-path/123", nil)
	if err := h(web.NewContext(rec, req)); err != nil {
		t.Fatal(err)
	}
	if flushErr != nil {
		t.Fatalf("ResponseController.Flush: %v", flushErr)
	}
	if !rec.Flushed {
		t.Fatal("underlying ResponseWriter was not flushed")
	}
	spans := exporter.GetSpans()
	if len(spans) == 0 {
		t.Fatal("no span exported")
	}
	attrs := make(map[attribute.Key]attribute.Value, len(spans[0].Attributes))
	for _, a := range spans[0].Attributes {
		attrs[a.Key] = a.Value
	}
	if got := attrs["http.route"].AsString(); got != "unmatched" {
		t.Fatalf("http.route = %q, want unmatched", got)
	}
	if got := attrs["url.path"].AsString(); got != "" {
		t.Fatalf("raw url.path leaked into span: %q", got)
	}
}

func TestHTTPMiddlewareDurationIsPerRequest(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	defer mp.Shutdown(context.Background())
	tel := observability.New(observability.WithMeterProvider(mp))
	h := tel.HTTPMiddleware()(func(c *web.Context) error {
		return c.String(http.StatusOK, "ok")
	})
	time.Sleep(120 * time.Millisecond)
	rec := httptest.NewRecorder()
	if err := h(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))); err != nil {
		t.Fatal(err)
	}
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "http.server.request.duration" {
				continue
			}
			hist, ok := m.Data.(metricdata.Histogram[float64])
			if !ok || len(hist.DataPoints) == 0 {
				t.Fatalf("unexpected duration data: %#v", m.Data)
			}
			found = true
			for _, dp := range hist.DataPoints {
				if dp.Sum <= 0 || dp.Sum > 0.08 {
					t.Fatalf("recorded duration = %fs, want per-request (<80ms)", dp.Sum)
				}
			}
		}
	}
	if !found {
		t.Fatal("http.server.request.duration metric missing")
	}
}

func TestPGXTracer(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer tp.Shutdown(context.Background())
	tel := observability.New(observability.WithTracerProvider(tp))
	tracer := tel.PGXTracer()

	ctx := context.Background()
	ctx = tracer.TraceQueryStart(ctx, (*pgx.Conn)(nil), pgx.TraceQueryStartData{SQL: "  SELECT 1"})
	tracer.TraceQueryEnd(ctx, (*pgx.Conn)(nil), pgx.TraceQueryEndData{})
	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Name != "postgresql select" {
		t.Fatalf("spans = %#v", spans)
	}
	attrs := make(map[attribute.Key]attribute.Value)
	for _, a := range spans[0].Attributes {
		attrs[a.Key] = a.Value
	}
	if attrs["db.system"].AsString() != "postgresql" || attrs["db.operation"].AsString() != "select" {
		t.Fatalf("attrs = %#v", attrs)
	}
}
