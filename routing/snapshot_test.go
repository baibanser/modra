package routing

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modra-framework/modra/web"
)

func snapshotHandler(c *web.Context) error { return c.String(http.StatusOK, "ok") }

func snapshotMiddleware(next web.Handler) web.Handler {
	return func(c *web.Context) error { return next(c) }
}

func TestRoutesSnapshot(t *testing.T) {
	r := New()
	root := r.Get("/", snapshotHandler).Name("home")
	root.Middleware(snapshotMiddleware)
	admin := r.Scope("/admin", "admin", snapshotMiddleware)
	admin.Get("/users", snapshotHandler).Name("users.index").Middleware(snapshotMiddleware)
	admin.Post("/users", snapshotHandler).Name("users.create")
	r.Freeze()
	if err := r.Err(); err != nil {
		t.Fatalf("router error: %v", err)
	}

	got := r.Routes()
	if len(got) != 3 {
		t.Fatalf("routes = %d", len(got))
	}
	if got[0].Method != http.MethodGet || got[0].Path != "/" || got[0].Name != "home" || got[0].Module != "" {
		t.Fatalf("route[0] = %#v", got[0])
	}
	if !strings.Contains(got[0].Handler, "snapshotHandler") {
		t.Fatalf("handler = %q", got[0].Handler)
	}
	if len(got[0].Middleware) != 1 || !strings.Contains(got[0].Middleware[0], "snapshotMiddleware") {
		t.Fatalf("middleware = %#v", got[0].Middleware)
	}
	if got[1].Method != http.MethodGet || got[1].Path != "/admin/users" || got[1].Name != "admin.users.index" || got[1].Module != "admin" {
		t.Fatalf("route[1] = %#v", got[1])
	}
	if len(got[1].Middleware) != 2 {
		t.Fatalf("route[1] middleware = %#v", got[1].Middleware)
	}
	if got[2].Method != http.MethodPost || got[2].Name != "admin.users.create" || len(got[2].Middleware) != 1 {
		t.Fatalf("route[2] = %#v", got[2])
	}

	// Snapshot slices are copies and do not change router state.
	got[0].Middleware[0] = "changed"
	got[1].Middleware = append(got[1].Middleware, "changed")
	again := r.Routes()
	if again[0].Middleware[0] == "changed" || len(again[1].Middleware) != 2 {
		t.Fatalf("snapshot mutation leaked: %#v %#v", again[0].Middleware, again[1].Middleware)
	}

	// Snapshot is not affected by later route mutation.
	r2 := New()
	rt := r2.Get("/x", snapshotHandler).Name("x")
	before := r2.Routes()
	rt.Name("y")
	after := r2.Routes()
	if before[0].Name != "x" || after[0].Name != "y" {
		t.Fatalf("before=%#v after=%#v", before[0].Name, after[0].Name)
	}
}

func TestRoutesSnapshotEmptyAndDispatch(t *testing.T) {
	if got := New().Routes(); got == nil || len(got) != 0 {
		t.Fatalf("empty routes = %#v", got)
	}
	var nilRouter *Router
	if got := nilRouter.Routes(); got == nil || len(got) != 0 {
		t.Fatalf("nil router routes = %#v", got)
	}

	r := New()
	r.Get("/hello", snapshotHandler).Name("hello")
	if err := r.Dispatch(web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/hello", nil))); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
}
