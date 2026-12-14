package web

import (
	"net/http"
	"testing"
)

func TestContextValues(t *testing.T) {
	c, _ := newTestContext(http.MethodGet, "/", nil)
	if got := c.Value("missing"); got != nil {
		t.Fatalf("Value(missing) = %#v", got)
	}
	c.SetValue("", "ignored")
	c.SetValue("user", "alice")
	if got := c.Value("user"); got != "alice" {
		t.Fatalf("Value(user) = %#v", got)
	}
	c.SetValue("user", "bob")
	if got := c.Value("user"); got != "bob" {
		t.Fatalf("Value(user) overwrite = %#v", got)
	}
	if got := c.Value(""); got != nil {
		t.Fatalf("Value(empty) = %#v", got)
	}
}
