package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
)

func newTestApp(t *testing.T) (*modra.App, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := modra.New(
		modra.Modules(demoModule()),
		modra.ConsoleOutput(&out),
		modra.Logger(logger),
	)
	return app, &out
}

func TestCLIExample(t *testing.T) {
	ctx := context.Background()
	app, out := newTestApp(t)

	if err := app.RunConsole(ctx, []string{"demo:ping"}); err != nil {
		t.Fatalf("demo:ping: %v", err)
	}
	if out.String() != "pong\n" {
		t.Fatalf("demo:ping output = %q", out.String())
	}

	out.Reset()
	if err := app.RunConsole(ctx, []string{"module:list", "--json"}); err != nil {
		t.Fatalf("module:list: %v", err)
	}
	if !strings.Contains(out.String(), `"name": "demo"`) || !strings.Contains(out.String(), `"prefix": "/demo"`) {
		t.Fatalf("module:list output = %q", out.String())
	}

	out.Reset()
	if err := app.RunConsole(ctx, []string{"route:list", "--json"}); err != nil {
		t.Fatalf("route:list: %v", err)
	}
	if !strings.Contains(out.String(), `"path": "/demo/ping"`) || !strings.Contains(out.String(), `"name": "demo.ping"`) {
		t.Fatalf("route:list output = %q", out.String())
	}

	out.Reset()
	emptyRoot := t.TempDir()
	manifestPath := filepath.Join(t.TempDir(), "modra.api.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", manifestPath, "--root", emptyRoot}); err != nil {
		t.Fatalf("api:dump: %v", err)
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !strings.Contains(string(data), `"name": "demo"`) || !strings.Contains(string(data), `"commands"`) {
		t.Fatalf("manifest = %s", data)
	}
}
