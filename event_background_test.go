package modra_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/event"
	"github.com/baibanser/modra/module"
	"github.com/baibanser/modra/observability"
	"github.com/baibanser/modra/routing"
	"github.com/baibanser/modra/web"
)

type welcomeEvent struct {
	Name string
}

func TestAppEventBus(t *testing.T) {
	ctx := context.Background()
	var got string
	listener := event.On("welcome:store", func(ctx context.Context, ev welcomeEvent) error {
		got = ev.Name
		return nil
	})
	m := module.New("demo", module.Prefix("/demo"), module.Listeners(listener))
	app := modra.New(modra.Modules(m), modra.Logger(discardLogger()))
	if err := app.Configure(ctx); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if app.EventBus() == nil {
		t.Fatal("EventBus is nil")
	}
	if err := event.Dispatch(ctx, app.EventBus(), welcomeEvent{Name: "modra"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if got != "modra" {
		t.Fatalf("listener got %q", got)
	}

	// Duplicate listener names across modules fail Configure.
	dup := event.On("dup:listener", func(context.Context, welcomeEvent) error { return nil })
	dupApp := modra.New(
		modra.Modules(
			module.New("one", module.Listeners(dup)),
			module.New("two", module.Listeners(dup)),
		),
		modra.Logger(discardLogger()),
	)
	if err := dupApp.Configure(ctx); err == nil || !strings.Contains(err.Error(), "duplicate listener") {
		t.Fatalf("duplicate listener err = %v", err)
	}
	if dupApp.State() != modra.StateFailed {
		t.Fatalf("state = %s", dupApp.State())
	}

	// Custom event bus is preserved.
	bus := event.NewBus()
	custom := modra.New(modra.EventBus(bus), modra.Logger(discardLogger()))
	if custom.EventBus() != bus {
		t.Fatal("EventBus did not return custom bus")
	}
}

func TestAppTelemetryHTTP(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer tp.Shutdown(context.Background())
	tel := observability.New(observability.WithTracerProvider(tp))

	m := module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Get("/ping", func(c *web.Context) error { return c.String(http.StatusOK, "pong") }).Name("ping")
	}))
	app := newCLIAppWith(m, modra.Telemetry(tel))
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	spans := exporter.GetSpans()
	if len(spans) == 0 {
		t.Fatal("no HTTP span exported")
	}
	attrs := make(map[attribute.Key]attribute.Value)
	for _, a := range spans[0].Attributes {
		attrs[a.Key] = a.Value
	}
	if attrs["http.route"].AsString() != "web.ping" {
		t.Fatalf("route attr = %v", attrs["http.route"])
	}
	if attrs["http.response.status_code"].AsInt64() != http.StatusOK {
		t.Fatalf("status attr = %v", attrs["http.response.status_code"])
	}
}

func newCLIAppWith(m *module.Module, opts ...modra.Option) *modra.App {
	base := []modra.Option{modra.Modules(m), modra.ConsoleOutput(&bytes.Buffer{}), modra.Logger(discardLogger())}
	base = append(base, opts...)
	return modra.New(base...)
}

func TestAppBackgroundRunHTTP(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var order []string
	record := func(s string) {
		mu.Lock()
		order = append(order, s)
		mu.Unlock()
	}
	started := make(chan struct{})
	bg := module.New("bg-module", module.Shutdown(func(context.Context) error {
		record("module-stop")
		return nil
	}))
	app := modra.New(
		modra.Modules(bg),
		modra.Background("worker", func(runCtx context.Context) error {
			record("bg-start")
			close(started)
			<-runCtx.Done()
			record("bg-stop")
			return nil
		}),
		modra.Logger(discardLogger()),
	)
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	runDone := make(chan error, 1)
	go func() { runDone <- app.RunHTTP(ctx, "127.0.0.1:0") }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("background did not start")
	}
	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("RunHTTP: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunHTTP did not stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 3 || order[0] != "bg-start" || order[1] != "bg-stop" || order[2] != "module-stop" {
		t.Fatalf("shutdown order = %#v", order)
	}
}

func TestAppBackgroundErrorAndValidation(t *testing.T) {
	ctx := context.Background()
	stopped := false
	app := modra.New(
		modra.Modules(module.New("m", module.Shutdown(func(context.Context) error {
			stopped = true
			return nil
		}))),
		modra.Background("broken", func(ctx context.Context) error {
			<-ctx.Done()
			return errors.New("boom")
		}),
		modra.Logger(discardLogger()),
	)
	_ = app
	// Background returning immediately with an error triggers RunHTTP shutdown.
	bad := modra.New(
		modra.Modules(module.New("m2", module.Shutdown(func(context.Context) error {
			stopped = true
			return nil
		}))),
		modra.Background("broken", func(context.Context) error { return errors.New("boom") }),
		modra.Logger(discardLogger()),
	)
	if err := bad.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := bad.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	err := bad.RunHTTP(ctx, "127.0.0.1:0")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("RunHTTP err = %v", err)
	}
	if !stopped {
		t.Fatal("module shutdown was not called after background failure")
	}

	dup := modra.New(
		modra.Background("", func(context.Context) error { return nil }),
		modra.Logger(discardLogger()),
	)
	if err := dup.Configure(ctx); err == nil {
		t.Fatal("empty background name accepted")
	}
	dup2 := modra.New(
		modra.Background("same", func(context.Context) error { return nil }),
		modra.Background("same", func(context.Context) error { return nil }),
		modra.Logger(discardLogger()),
	)
	if err := dup2.Configure(ctx); err == nil {
		t.Fatal("duplicate background accepted")
	}

	// RunConsole does not start Background components.
	ran := false
	consoleApp := modra.New(
		modra.Background("console-skip", func(context.Context) error { ran = true; return nil }),
		modra.ConsoleOutput(&bytes.Buffer{}),
		modra.Logger(discardLogger()),
	)
	if err := consoleApp.RunConsole(ctx, []string{"help"}); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("RunConsole started Background component")
	}
}

func TestShutdownBackgroundTimeoutKeepsModuleOpen(t *testing.T) {
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	moduleClosed := false
	app := modra.New(
		modra.Modules(module.New("m", module.Shutdown(func(context.Context) error {
			moduleClosed = true
			return nil
		}))),
		modra.Background("stuck", func(runCtx context.Context) error {
			close(started)
			<-release
			return nil
		}),
		modra.Logger(discardLogger()),
	)
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	runCtx, cancelRun := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- app.RunHTTP(runCtx, "127.0.0.1:0") }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("background did not start")
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelShutdown()
	err := app.Shutdown(shutdownCtx)
	if err == nil || !strings.Contains(err.Error(), "background shutdown") {
		t.Fatalf("Shutdown err = %v, want background shutdown error", err)
	}
	if moduleClosed {
		t.Fatal("module was closed while background was still running")
	}
	close(release)
	cancelRun()
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("RunHTTP did not stop")
	}
}

func TestConfigureFailureDoesNotRegisterListeners(t *testing.T) {
	ctx := context.Background()
	bus := event.NewBus()
	m := module.New("bad",
		module.Routes(func(r *routing.Router) {
			r.Get("/a", func(c *web.Context) error { return nil }).Name("dup")
			r.Get("/b", func(c *web.Context) error { return nil }).Name("dup")
		}),
		module.Listeners(event.On("should-not-register", func(context.Context, welcomeEvent) error {
			return nil
		})),
	)
	app := modra.New(modra.Modules(m), modra.EventBus(bus), modra.Logger(discardLogger()))
	if err := app.Configure(ctx); err == nil {
		t.Fatal("expected route duplicate name error")
	}
	if names := bus.Names(); len(names) != 0 {
		t.Fatalf("listeners registered on failed configure: %v", names)
	}
}

func TestShutdownErrorIsPreserved(t *testing.T) {
	ctx := context.Background()
	stopErr := errors.New("stop failed")
	app := modra.New(
		modra.Modules(module.New("m", module.Shutdown(func(context.Context) error { return stopErr }))),
		modra.Logger(discardLogger()),
	)
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Shutdown(ctx); !errors.Is(err, stopErr) {
		t.Fatalf("Shutdown err = %v, want stopErr", err)
	}
	if err := app.Shutdown(ctx); !errors.Is(err, stopErr) {
		t.Fatalf("second Shutdown err = %v, want stopErr", err)
	}
}
