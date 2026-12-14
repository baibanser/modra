package modra

import (
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPServerDefaults(t *testing.T) {
	handler := http.NewServeMux()
	srv := newHTTPServer(":8081", handler)
	if srv.Addr != ":8081" || srv.Handler == nil {
		t.Fatalf("server = %#v", srv)
	}
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("ReadHeaderTimeout = %s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 30*time.Second {
		t.Fatalf("ReadTimeout = %s", srv.ReadTimeout)
	}
	if srv.IdleTimeout != 120*time.Second {
		t.Fatalf("IdleTimeout = %s", srv.IdleTimeout)
	}
	if srv.MaxHeaderBytes != 1<<20 {
		t.Fatalf("MaxHeaderBytes = %d", srv.MaxHeaderBytes)
	}
	if srv.WriteTimeout != 0 {
		t.Fatalf("WriteTimeout = %s, want unlimited", srv.WriteTimeout)
	}
}
