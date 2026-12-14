package testkit_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/testkit"
	"github.com/modra-framework/modra/web"
)

func TestNewApp(t *testing.T) {
	m := module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
		r.Get("/health", func(c *web.Context) error {
			return c.String(http.StatusOK, "ok")
		})
	}))

	app := testkit.NewApp(t, testkit.WithModules(m))
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestNoModules(t *testing.T) {
	app := testkit.NewApp(t)
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestAppsAreIsolated(t *testing.T) {
	newApp := func(path, body string) *testkitApp {
		m := module.New("web", module.Prefix(""), module.Routes(func(r *routing.Router) {
			r.Get(path, func(c *web.Context) error {
				return c.String(http.StatusOK, body)
			})
		}))
		return &testkitApp{app: testkit.NewApp(t, testkit.WithModules(m))}
	}

	a := newApp("/a", "a")
	b := newApp("/b", "b")

	check := func(app *testkitApp, path string, wantCode int, wantBody string) {
		t.Helper()
		rec := httptest.NewRecorder()
		app.app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != wantCode {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, wantCode)
		}
		if wantBody != "" && rec.Body.String() != wantBody {
			t.Fatalf("%s body = %q, want %q", path, rec.Body.String(), wantBody)
		}
	}

	check(a, "/a", http.StatusOK, "a")
	check(a, "/b", http.StatusNotFound, "")
	check(b, "/b", http.StatusOK, "b")
	check(b, "/a", http.StatusNotFound, "")
}

type testkitApp struct {
	app interface {
		Handler() http.Handler
	}
}
