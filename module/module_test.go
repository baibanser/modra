package module

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

func testContext(method, target string) (*web.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	return web.NewContext(rec, req), rec
}

func TestDefaults(t *testing.T) {
	m := New("web")
	if m.Name() != "web" {
		t.Fatalf("name = %q", m.Name())
	}
	if m.Prefix() != "/web" {
		t.Fatalf("prefix = %q, want /web", m.Prefix())
	}
	if !m.Exposed() {
		t.Fatal("module should be exposed by default")
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestRootPrefix(t *testing.T) {
	m := New("web", Prefix(""))
	if m.Prefix() != "" {
		t.Fatalf("prefix = %q, want empty", m.Prefix())
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestInvalidName(t *testing.T) {
	for _, name := range []string{"Web", "1web", "web.modra", "common", "internal"} {
		m := New(name)
		if m.Validate() == nil {
			t.Errorf("name %q should be invalid", name)
		}
	}
}

func TestInvalidPrefix(t *testing.T) {
	for _, prefix := range []string{"admin", "/admin/", "/", "/a..b", "/a{b}"} {
		m := New("admin", Prefix(prefix))
		if m.Validate() == nil {
			t.Errorf("prefix %q should be invalid", prefix)
		}
	}
}

func TestMount(t *testing.T) {
	r := routing.New()
	m := New("admin",
		Prefix("/admin"),
		Routes(func(r *routing.Router) {
			r.Get("/users", func(c *web.Context) error {
				return c.JSON(http.StatusOK, map[string]string{
					"module": c.Module(),
					"route":  c.RouteName(),
				})
			}).Name("users.list")
		}),
	)
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	m.Mount(r)
	r.Freeze()
	if err := r.Err(); err != nil {
		t.Fatalf("router error: %v", err)
	}

	c, rec := testContext(http.MethodGet, "/admin/users")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if c.Module() != "admin" {
		t.Fatalf("module = %q", c.Module())
	}
	if c.RouteName() != "admin.users.list" {
		t.Fatalf("route = %q", c.RouteName())
	}
}

func TestMountRoot(t *testing.T) {
	r := routing.New()
	m := New("web", Prefix(""), Routes(func(r *routing.Router) {
		r.Get("/", func(c *web.Context) error {
			return c.String(http.StatusOK, "home")
		})
	}))
	m.Mount(r)
	r.Freeze()

	c, rec := testContext(http.MethodGet, "/")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if rec.Body.String() != "home" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestExposeFalse(t *testing.T) {
	r := routing.New()
	m := New("common", Prefix(""), Expose(false), Routes(func(r *routing.Router) {
		r.Get("/hidden", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })
	}))
	m.Mount(r)
	r.Freeze()

	c, _ := testContext(http.MethodGet, "/hidden")
	if err := r.Dispatch(c); !errors.Is(err, web.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestModuleMiddleware(t *testing.T) {
	r := routing.New()
	m := New("admin", Prefix("/admin"), Middleware(func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			c.SetHeader("X-Module", "admin")
			return next(c)
		}
	}), Routes(func(r *routing.Router) {
		r.Get("/users", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })
	}))
	m.Mount(r)
	r.Freeze()

	c, rec := testContext(http.MethodGet, "/admin/users")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if rec.Header().Get("X-Module") != "admin" {
		t.Fatalf("X-Module = %q", rec.Header().Get("X-Module"))
	}
}

func TestDuplicateRouteAcrossModules(t *testing.T) {
	r := routing.New()
	a := New("a", Prefix("/x"), Routes(func(r *routing.Router) {
		r.Get("/same", func(c *web.Context) error { return nil })
	}))
	b := New("b", Prefix("/x"), Routes(func(r *routing.Router) {
		r.Get("/same", func(c *web.Context) error { return nil })
	}))
	a.Mount(r)
	b.Mount(r)
	if r.Err() == nil {
		t.Fatal("expected duplicate route error")
	}
}

func TestDependsOnCopy(t *testing.T) {
	m := New("admin", DependsOn("a", "b"))
	got := m.DependsOn()
	got[0] = "changed"
	if m.DependsOn()[0] != "a" {
		t.Fatal("DependsOn should return a copy")
	}
}

func TestBootShutdown(t *testing.T) {
	var calls []string
	m := New("admin",
		Boot(func(context.Context) error {
			calls = append(calls, "boot")
			return nil
		}),
		Shutdown(func(context.Context) error {
			calls = append(calls, "shutdown")
			return nil
		}),
	)
	if err := m.Boot(context.Background()); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	if err := m.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if len(calls) != 2 || calls[0] != "boot" || calls[1] != "shutdown" {
		t.Fatalf("calls = %v", calls)
	}
}

func TestMigrationSourcesCopy(t *testing.T) {
	m := New("blog", Migrations(migration.Source{
		Module:     "blog",
		Migrations: []migration.Migration{{Name: "001_init", Up: "select 1"}},
	}))
	got := m.MigrationSources()
	if len(got) != 1 || len(got[0].Migrations) != 1 {
		t.Fatalf("sources = %#v", got)
	}
	got[0].Migrations[0].Name = "changed"
	if got := m.MigrationSources(); got[0].Migrations[0].Name != "001_init" {
		t.Fatal("MigrationSources should return a copy")
	}
}

func TestConfigTarget(t *testing.T) {
	type adminConfig struct {
		PageSize int `json:"page_size"`
	}
	m := New("admin", Config(nil), Config((*adminConfig)(nil)))
	if m.ConfigTarget() != nil {
		t.Fatal("nil/typed-nil targets should be ignored")
	}
	target := &adminConfig{PageSize: 10}
	m = New("admin", Config(target))
	if m.ConfigTarget() != target {
		t.Fatal("ConfigTarget should return the registered target")
	}
}
