package routing

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baibanser/modra/web"
)

func testContext(method, target string) (*web.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	return web.NewContext(rec, req), rec
}

func jsonName(c *web.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"name": c.Param("name")})
}

func TestStaticAndParam(t *testing.T) {
	r := New()
	r.Get("/", func(c *web.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "home"})
	}).Name("home")
	r.Get("/hello/{name}", jsonName).Name("hello")

	c, rec := testContext(http.MethodGet, "/hello/Modra")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if c.Param("name") != "Modra" {
		t.Fatalf("name = %q", c.Param("name"))
	}
	if c.RouteName() != "hello" {
		t.Fatalf("route = %q", c.RouteName())
	}
}

func TestNotFound(t *testing.T) {
	r := New()
	r.Get("/", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })

	c, _ := testContext(http.MethodGet, "/missing")
	if err := r.Dispatch(c); !errors.Is(err, web.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	r := New()
	r.Get("/users", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })

	c, rec := testContext(http.MethodPost, "/users")
	if err := r.Dispatch(c); !errors.Is(err, web.ErrMethodNotAllowed) {
		t.Fatalf("error = %v, want ErrMethodNotAllowed", err)
	}
	if got := rec.Header().Get("Allow"); got != "GET" {
		t.Fatalf("Allow = %q, want GET", got)
	}
}

func TestWildcard(t *testing.T) {
	r := New()
	r.Get("/files/{path...}", func(c *web.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"path": c.Param("path")})
	})

	c, _ := testContext(http.MethodGet, "/files/a/b/c")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if got := c.Param("path"); got != "a/b/c" {
		t.Fatalf("path = %q", got)
	}
}

func TestWhere(t *testing.T) {
	r := New()
	r.Get("/users/{id}", jsonName).Where("id", `\d+`)

	c, _ := testContext(http.MethodGet, "/users/42")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("numeric id: %v", err)
	}

	c2, _ := testContext(http.MethodGet, "/users/abc")
	if err := r.Dispatch(c2); !errors.Is(err, web.ErrNotFound) {
		t.Fatalf("non-numeric id = %v, want ErrNotFound", err)
	}
}

func TestGroupMiddleware(t *testing.T) {
	var order []string
	mw := func(tag string) web.Middleware {
		return func(next web.Handler) web.Handler {
			return func(c *web.Context) error {
				order = append(order, tag)
				return next(c)
			}
		}
	}

	r := New()
	r.Group("/admin", func(g *Group) {
		g.Use(mw("group"))
		g.Get("/users", func(c *web.Context) error {
			order = append(order, "handler")
			return c.NoContent(http.StatusNoContent)
		})
	})

	c, _ := testContext(http.MethodGet, "/admin/users")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	want := []string{"group", "handler"}
	if len(order) != len(want) || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestScopePrefixNameAndMiddleware(t *testing.T) {
	r := New()
	mw := func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			c.SetHeader("X-Module-MW", "1")
			return next(c)
		}
	}
	scoped := r.Scope("/admin", "admin", mw)
	scoped.Get("/users", func(c *web.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"module": c.Module(),
			"route":  c.RouteName(),
		})
	}).Name("users.list")

	c, rec := testContext(http.MethodGet, "/admin/users")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if got := c.Module(); got != "admin" {
		t.Fatalf("module = %q", got)
	}
	if got := c.RouteName(); got != "admin.users.list" {
		t.Fatalf("route = %q", got)
	}
	if got := rec.Header().Get("X-Module-MW"); got != "1" {
		t.Fatalf("middleware header = %q", got)
	}
}

func TestDuplicateRoute(t *testing.T) {
	r := New()
	r.Get("/users/{id}", func(c *web.Context) error { return nil })
	r.Get("/users/{name}", func(c *web.Context) error { return nil })
	if r.Err() == nil {
		t.Fatal("expected duplicate route error")
	}
}

func TestDifferentMethodsSamePath(t *testing.T) {
	r := New()
	r.Get("/users", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })
	r.Post("/users", func(c *web.Context) error { return c.NoContent(http.StatusCreated) })
	if r.Err() != nil {
		t.Fatalf("unexpected error: %v", r.Err())
	}
}

func TestDuplicateName(t *testing.T) {
	r := New()
	r.Get("/a", func(c *web.Context) error { return nil }).Name("x")
	r.Get("/b", func(c *web.Context) error { return nil }).Name("x")
	if r.Err() == nil {
		t.Fatal("expected duplicate route name error")
	}
}

func TestFreeze(t *testing.T) {
	r := New()
	r.Get("/a", func(c *web.Context) error { return nil })
	r.Freeze()
	r.Get("/b", func(c *web.Context) error { return nil })
	if r.Err() == nil {
		t.Fatal("expected frozen router error")
	}
}

func TestTrailingSlashStrict(t *testing.T) {
	r := New()
	r.Get("/users", func(c *web.Context) error { return c.NoContent(http.StatusNoContent) })

	c, _ := testContext(http.MethodGet, "/users/")
	if err := r.Dispatch(c); !errors.Is(err, web.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestWhereRequiresFullMatch(t *testing.T) {
	r := New()
	r.Get("/users/{id}", jsonName).Where("id", `\d+`)
	r.Get("/slugs/{slug}", jsonName).Where("slug", `[a-z]+`)

	for _, path := range []string{"/users/42abc", "/users/1e9", "/slugs/abc-123"} {
		c, _ := testContext(http.MethodGet, path)
		if err := r.Dispatch(c); !errors.Is(err, web.ErrNotFound) {
			t.Fatalf("%s error = %v, want ErrNotFound", path, err)
		}
	}
	c, _ := testContext(http.MethodGet, "/users/42")
	if err := r.Dispatch(c); err != nil {
		t.Fatalf("numeric id: %v", err)
	}
}

func TestEmptyParamsDoNotMatch(t *testing.T) {
	r := New()
	r.Get("/users/{id}", functionNoContent)
	r.Get("/files/{path...}", functionNoContent)

	for _, path := range []string{"/users/", "/files/"} {
		c, _ := testContext(http.MethodGet, path)
		if err := r.Dispatch(c); !errors.Is(err, web.ErrNotFound) {
			t.Fatalf("%s error = %v, want ErrNotFound", path, err)
		}
	}
}

func functionNoContent(c *web.Context) error {
	return c.NoContent(http.StatusNoContent)
}
