package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modra-framework/modra/testkit"
)

func TestHelloRoutes(t *testing.T) {
	app := testkit.NewApp(t, testkit.WithModules(newModule()))
	srv := httptest.NewServer(app.Handler())
	defer srv.Close()

	tests := []struct {
		name        string
		method      string
		path        string
		body        string
		contentType string
		wantStatus  int
		wantBody    string
	}{
		{
			name:       "home",
			method:     http.MethodGet,
			path:       "/",
			wantStatus: http.StatusOK,
			wantBody:   "Hello, Modra",
		},
		{
			name:       "hello",
			method:     http.MethodGet,
			path:       "/hello/Modra",
			wantStatus: http.StatusOK,
			wantBody:   "Hello, Modra",
		},
		{
			name:        "echo",
			method:      http.MethodPost,
			path:        "/echo",
			body:        `{"message":"hi"}`,
			contentType: "application/json",
			wantStatus:  http.StatusOK,
			wantBody:    `"hi"`,
		},
		{
			name:        "echo unknown field",
			method:      http.MethodPost,
			path:        "/echo",
			body:        `{"unknown":1}`,
			contentType: "application/json",
			wantStatus:  http.StatusBadRequest,
			wantBody:    "invalid_json",
		},
		{
			name:       "not found",
			method:     http.MethodGet,
			path:       "/nope",
			wantStatus: http.StatusNotFound,
			wantBody:   "not_found",
		},
		{
			name:       "method not allowed",
			method:     http.MethodDelete,
			path:       "/hello/Modra",
			wantStatus: http.StatusMethodNotAllowed,
			wantBody:   "method_not_allowed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(tt.method, srv.URL+tt.path, strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if resp.Header.Get("X-Request-ID") == "" {
				t.Fatal("missing X-Request-ID")
			}
			if tt.wantStatus == http.StatusMethodNotAllowed && resp.Header.Get("Allow") != "GET" {
				t.Fatalf("Allow = %q, want GET", resp.Header.Get("Allow"))
			}

			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), tt.wantBody) {
				t.Fatalf("body = %q, want contains %q", body, tt.wantBody)
			}
		})
	}
}
