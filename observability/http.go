package observability

import (
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/modra-framework/modra/web"
)

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.status = status
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.status = http.StatusOK
		w.wrote = true
	}
	return w.ResponseWriter.Write(b)
}

// HTTPMiddleware creates a server span and request metrics for HTTP handlers.
// It should run after RequestID and outside ErrorHandler so status codes written
// by the error handler are observed.
func (t *Telemetry) HTTPMiddleware() web.Middleware {
	return func(next web.Handler) web.Handler {
		if t == nil {
			return next
		}
		tracer := t.Tracer("modra/http")
		start := time.Now()
		return func(c *web.Context) error {
			req := c.Request()
			ctx := t.propagator.Extract(c.Context(), propagation.HeaderCarrier(req.Header))
			ctx, span := tracer.Start(ctx, "HTTP "+req.Method,
				trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(stringAttrs(
					"http.request.method", req.Method,
					"url.path", req.URL.Path,
				)...),
			)
			defer span.End()
			c.SetContext(ctx)

			rw := &statusWriter{ResponseWriter: c.Response(), status: http.StatusOK}
			c.SetResponse(rw)

			err := next(c)
			status := rw.status
			if err != nil && !rw.wrote {
				status = http.StatusInternalServerError
			}
			route := c.RouteName()
			if route == "" {
				route = req.URL.Path
			}
			attrs := []attribute.KeyValue{
				attribute.String("http.request.method", req.Method),
				attribute.String("http.route", route),
				attribute.Int("http.response.status_code", status),
				attribute.String("request_id", c.RequestID()),
			}
			if tid := TraceID(ctx); tid != "" {
				attrs = append(attrs, attribute.String("trace_id", tid))
			}
			span.SetAttributes(attrs...)
			if err != nil {
				span.RecordError(err)
			}
			if status >= http.StatusInternalServerError {
				span.SetStatus(codes.Error, http.StatusText(status))
			}

			if t.httpRequests != nil {
				t.httpRequests.Add(ctx, 1, metric.WithAttributes(
					attribute.String("http.request.method", req.Method),
					attribute.String("http.route", route),
					attribute.Int("http.response.status_code", status),
				))
			}
			if t.httpDuration != nil {
				t.httpDuration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(
					attribute.String("http.request.method", req.Method),
					attribute.String("http.route", route),
					attribute.Int("http.response.status_code", status),
				))
			}
			return err
		}
	}
}
