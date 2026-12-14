package routing

import (
	"testing"

	"github.com/modra-framework/modra/web"
)

func FuzzSplitPathAndMatch(f *testing.F) {
	r := New()
	r.Get("/users/{id}", func(*web.Context) error { return nil })
	r.Get("/files/{path...}", func(*web.Context) error { return nil })
	if len(r.t.routes) != 2 {
		f.Fatalf("routes = %d, want 2", len(r.t.routes))
	}
	route := r.t.routes[0]

	f.Add("/users/42")
	f.Add("/users/")
	f.Add("")
	f.Add("a/b/c")
	f.Add("/files/a/b/c")
	f.Fuzz(func(t *testing.T, path string) {
		parts := splitPath(path)
		_, _, _ = route.match(parts)
	})
}
