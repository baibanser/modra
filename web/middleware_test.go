package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestRequestIDValidation(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantPreserve bool
	}{
		{name: "valid", input: "req-123_abc.def", wantPreserve: true},
		{name: "empty", input: ""},
		{name: "too long", input: strings.Repeat("a", 129)},
		{name: "space", input: "bad id"},
		{name: "control", input: "bad\nid"},
		{name: "quote", input: `bad"id`},
		{name: "semicolon", input: "bad;id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			h := RequestID()(func(c *Context) error {
				got = c.RequestID()
				return nil
			})
			c, rec := newTestContext(http.MethodGet, "/", nil)
			if tt.input != "" {
				c.Request().Header.Set("X-Request-ID", tt.input)
			}
			if err := h(c); err != nil {
				t.Fatalf("middleware: %v", err)
			}
			header := rec.Header().Get("X-Request-ID")
			if header == "" || got != header {
				t.Fatalf("request id = %q, header = %q", got, header)
			}
			if tt.wantPreserve {
				if header != tt.input {
					t.Fatalf("valid request id replaced: %q", header)
				}
			} else if header == tt.input || !validRequestID(header) {
				t.Fatalf("invalid request id reflected: %q", header)
			}
		})
	}
}
