package web

import (
	"net/http"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	called := false
	h := SecurityHeaders()(func(c *Context) error {
		called = true
		return c.String(http.StatusOK, "ok")
	})
	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c); err != nil {
		t.Fatalf("middleware: %v", err)
	}
	if !called {
		t.Fatal("next handler was not called")
	}
	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
		"X-Frame-Options":        "DENY",
	}
	for key, value := range want {
		if got := rec.Header().Get(key); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "" {
		t.Fatalf("unexpected CSP header %q", got)
	}
}
