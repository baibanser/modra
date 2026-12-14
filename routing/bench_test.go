package routing

import (
	"net/http"
	"testing"

	"github.com/modra-framework/modra/web"
)

func benchmarkDispatch(b *testing.B, target string) {
	b.Helper()
	r := New()
	noop := func(*web.Context) error { return nil }
	r.Get("/static/path", noop)
	r.Get("/users/{id}/files/{path...}", noop)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, _ := testContext(http.MethodGet, target)
		if err := r.Dispatch(c); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDispatchStatic(b *testing.B) {
	benchmarkDispatch(b, "/static/path")
}

func BenchmarkDispatchParam(b *testing.B) {
	benchmarkDispatch(b, "/users/42/files/a/b/c.txt")
}
