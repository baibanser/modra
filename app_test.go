package modra_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/config"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/testkit"
	"github.com/modra-framework/modra/web"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestApp(mods ...*module.Module) *modra.App {
	return modra.New(modra.Modules(mods...), modra.Logger(discardLogger()))
}

func home(c *web.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"message": "home"})
}

func hello(c *web.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"message": "Hello, " + c.Param("name")})
}

func echo(c *web.Context) error {
	var in struct {
		Message string `json:"message"`
	}
	if err := c.BindJSON(&in); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, in)
}

func TestLifecycleAndHandler(t *testing.T) {
	m := module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Get("/", home).Name("home")
		r.Get("/hello/{name}", hello).Name("hello")
		r.Post("/echo", echo).Name("echo")
	}))

	app := newTestApp(m)
	if got := app.State(); got != modra.StateNew {
		t.Fatalf("state = %s, want new", got)
	}

	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if got := app.State(); got != modra.StateConfigured {
		t.Fatalf("state = %s, want configured", got)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	if got := app.State(); got != modra.StateReady {
		t.Fatalf("state = %s, want ready", got)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/hello/Modra", nil)
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Hello, Modra") {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID")
	}

	if err := app.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := app.State(); got != modra.StateStopped {
		t.Fatalf("state = %s, want stopped", got)
	}
}

func TestHandlerErrors(t *testing.T) {
	m := module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Get("/ok", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })
		r.Get("/panic", func(c *web.Context) error { panic("boom") })
	}))
	app := newTestApp(m)
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })

	handler := app.Handler()

	t.Run("not found", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ok", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Fatalf("Allow = %q", got)
		}
	})

	t.Run("panic", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
}

func TestBootFailureRollback(t *testing.T) {
	var events []string
	bootErr := errors.New("boom")

	a := module.New("a", module.Prefix("/a"), module.Expose(false),
		module.Boot(func(context.Context) error {
			events = append(events, "a-boot")
			return nil
		}),
		module.Shutdown(func(context.Context) error {
			events = append(events, "a-shutdown")
			return nil
		}),
	)
	b := module.New("b", module.Prefix("/b"), module.Expose(false), module.DependsOn("a"),
		module.Boot(func(context.Context) error {
			events = append(events, "b-boot")
			return bootErr
		}),
	)

	app := newTestApp(b, a)
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if err := app.Boot(ctx); !errors.Is(err, bootErr) {
		t.Fatalf("Boot error = %v, want boom", err)
	}
	if got := app.State(); got != modra.StateFailed {
		t.Fatalf("state = %s, want failed", got)
	}
	want := []string{"a-boot", "b-boot", "a-shutdown"}
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", events, want)
	}

	if err := app.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := app.State(); got != modra.StateFailed {
		t.Fatalf("state = %s, want failed", got)
	}
	if len(events) != len(want) {
		t.Fatalf("rollback should not run twice: %v", events)
	}
}

func TestModuleOrder(t *testing.T) {
	var events []string
	a := module.New("a", module.Prefix("/a"), module.Expose(false),
		module.Boot(func(context.Context) error {
			events = append(events, "a-boot")
			return nil
		}),
		module.Shutdown(func(context.Context) error {
			events = append(events, "a-shutdown")
			return nil
		}),
	)
	b := module.New("b", module.Prefix("/b"), module.Expose(false), module.DependsOn("a"),
		module.Boot(func(context.Context) error {
			events = append(events, "b-boot")
			return nil
		}),
		module.Shutdown(func(context.Context) error {
			events = append(events, "b-shutdown")
			return nil
		}),
	)

	app := newTestApp(b, a)
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"a-boot", "b-boot", "b-shutdown", "a-shutdown"}
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestRepeatBoot(t *testing.T) {
	m := module.New("web", module.Prefix(""), module.Expose(false))
	app := newTestApp(m)
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); !errors.Is(err, modra.ErrAlreadyBooted) {
		t.Fatalf("second Boot = %v, want ErrAlreadyBooted", err)
	}
	if err := app.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestConfigureInvalidModule(t *testing.T) {
	m := module.New("Bad")
	app := newTestApp(m)
	if err := app.Configure(context.Background()); err == nil {
		t.Fatal("expected Configure error")
	}
	if got := app.State(); got != modra.StateFailed {
		t.Fatalf("state = %s, want failed", got)
	}
}

func TestMultipleRootModules(t *testing.T) {
	a := module.New("a", module.Prefix(""))
	b := module.New("b", module.Prefix(""))
	app := newTestApp(a, b)
	if err := app.Configure(context.Background()); err == nil {
		t.Fatal("expected multiple root modules error")
	}
}

func TestDependencyCycle(t *testing.T) {
	a := module.New("a", module.Prefix("/a"), module.Expose(false), module.DependsOn("b"))
	b := module.New("b", module.Prefix("/b"), module.Expose(false), module.DependsOn("a"))
	app := newTestApp(a, b)
	if err := app.Configure(context.Background()); err == nil {
		t.Fatal("expected dependency cycle error")
	}
}

func TestHandlerBeforeConfigure(t *testing.T) {
	app := modra.New()
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":"internal"`) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestTwoAppsIsolation(t *testing.T) {
	appA := newTestApp(module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Get("/a", func(c *web.Context) error { return c.String(http.StatusOK, "a") })
	})))
	appB := newTestApp(module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Get("/b", func(c *web.Context) error { return c.String(http.StatusOK, "b") })
	})))

	ctx := context.Background()
	for _, app := range []*modra.App{appA, appB} {
		if err := app.Configure(ctx); err != nil {
			t.Fatal(err)
		}
		if err := app.Boot(ctx); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_ = appA.Shutdown(context.Background())
		_ = appB.Shutdown(context.Background())
	})

	check := func(t *testing.T, app *modra.App, path string, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, want)
		}
	}

	check(t, appA, "/a", http.StatusOK)
	check(t, appA, "/b", http.StatusNotFound)
	check(t, appB, "/b", http.StatusOK)
	check(t, appB, "/a", http.StatusNotFound)
}

func TestEchoJSONError(t *testing.T) {
	m := module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Post("/echo", echo)
	}))
	app := newTestApp(m)
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(`{"unknown":1}`))
	req.Header.Set("Content-Type", "application/json")
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "invalid_json" {
		t.Fatalf("code = %q", body.Error.Code)
	}
}

func TestModuleConfigDecode(t *testing.T) {
	type adminConfig struct {
		PageSize int `json:"page_size"`
	}
	cfg := &adminConfig{}

	m := module.New("admin",
		module.Prefix("/admin"),
		module.Config(cfg),
		module.Routes(func(r *routing.Router) {
			r.Get("/users", func(c *web.Context) error {
				return c.JSON(http.StatusOK, map[string]any{"page_size": cfg.PageSize})
			})
		}),
	)

	app := modra.New(
		modra.Modules(m),
		modra.Config(config.New(map[string]any{
			"modules": map[string]any{
				"admin": map[string]any{
					"module": map[string]any{"page_size": 10},
				},
			},
		})),
		modra.Logger(discardLogger()),
	)

	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Shutdown(context.Background()) })

	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/users", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"page_size":10`) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestModuleConfigBlacklist(t *testing.T) {
	m := module.New("admin",
		module.Prefix("/admin"),
		module.Config(&struct{}{}),
	)
	app := modra.New(
		modra.Modules(m),
		modra.Config(config.New(map[string]any{
			"modules": map[string]any{
				"admin": map[string]any{
					"database": map[string]any{"dsn": "x"},
				},
			},
		})),
		modra.Logger(discardLogger()),
	)
	err := app.Configure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("Configure error = %v, want not allowed", err)
	}
}

func TestModuleConfigUnknownField(t *testing.T) {
	type adminConfig struct {
		PageSize int `json:"page_size"`
	}
	m := module.New("admin",
		module.Prefix("/admin"),
		module.Config(&adminConfig{}),
	)
	app := modra.New(
		modra.Modules(m),
		modra.Config(config.New(map[string]any{
			"modules": map[string]any{
				"admin": map[string]any{
					"module": map[string]any{"page_size": 10, "unknown": true},
				},
			},
		})),
		modra.Logger(discardLogger()),
	)
	err := app.Configure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("Configure error = %v, want unknown field", err)
	}
}

func TestAppDefaultConfig(t *testing.T) {
	app := modra.New()
	cfg := app.Config()
	if cfg == nil {
		t.Fatal("App.Config should never be nil")
	}
	if _, ok := cfg.Get("anything"); ok {
		t.Fatal("default config should be empty")
	}
	if _, ok := cfg.Sub("modules").Get("x"); ok {
		t.Fatal("default modules view should be empty")
	}
}

func TestAppDBLifecycle(t *testing.T) {
	db := testkit.NewDB(t)
	app := modra.New(modra.DB("", db), modra.Logger(discardLogger()))
	if app.DB() != db {
		t.Fatal("App.DB should return the registered default DB")
	}
	if _, err := app.NamedDB("missing"); !errors.Is(err, modra.ErrUnknownDB) {
		t.Fatalf("NamedDB missing = %v", err)
	}

	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if app.DB() != nil {
		t.Fatal("App.DB should be nil after Shutdown")
	}
	if _, err := db.Exec(ctx, `select 1`); err == nil {
		t.Fatal("database should be closed after App.Shutdown")
	}
}

func TestAppNamedDB(t *testing.T) {
	db := testkit.NewDB(t)
	app := modra.New(modra.DB("analytics", db), modra.Logger(discardLogger()))
	got, err := app.NamedDB("analytics")
	if err != nil || got != db {
		t.Fatalf("NamedDB = %v, %v", got, err)
	}
	if app.DB() != nil {
		t.Fatal("default DB should be nil when only a named DB is registered")
	}
}

func TestAppDBPingFailure(t *testing.T) {
	db := testkit.NewDB(t)
	db.Close()
	app := modra.New(modra.DB("", db), modra.Logger(discardLogger()))
	ctx := context.Background()
	if err := app.Configure(ctx); err != nil {
		t.Fatal(err)
	}
	if err := app.Boot(ctx); err == nil {
		t.Fatal("Boot should fail when the DB is closed")
	}
	if app.State() != modra.StateFailed {
		t.Fatalf("state = %s, want failed", app.State())
	}
	_ = app.Shutdown(ctx)
}
