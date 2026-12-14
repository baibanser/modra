package modra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
)

func TestRepositoryContract(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	app := modra.New(modra.ConsoleOutput(&out), modra.Logger(discardLogger()))

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		if err := app.RunConsole(ctx, args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}

	if got := run("check", "packages", "--root", "."); !strings.Contains(got, "check packages: ok") {
		t.Fatalf("check packages output = %q", got)
	}
	if got := run("check", "agents", "--root", ".", "--file", "AGENTS.md"); !strings.Contains(got, "check agents: ok") {
		t.Fatalf("check agents output = %q", got)
	}
	if got := run("check", "api", "--root", ".", "--out", "modra.api.json"); !strings.Contains(got, "check api: ok") {
		t.Fatalf("check api output = %q", got)
	}
	if got := run("check", "modules"); !strings.Contains(got, "check modules: ok") {
		t.Fatalf("check modules output = %q", got)
	}
	if got := run("api:dump", "--check", "--root", ".", "--out", "modra.api.json"); !strings.Contains(got, "up to date") {
		t.Fatalf("api:dump --check output = %q", got)
	}
	if got := run("check", "--root", ".", "--out", "modra.api.json"); !strings.Contains(got, "check modules: ok") ||
		!strings.Contains(got, "check packages: ok") || !strings.Contains(got, "check api: ok") {
		t.Fatalf("check all output = %q", got)
	}

	first := run("ai:context", "--json")
	var contextDoc struct {
		Schema    string `json:"schema"`
		Framework string `json:"framework"`
		Modules   []any  `json:"modules"`
	}
	if err := json.Unmarshal([]byte(first), &contextDoc); err != nil {
		t.Fatalf("decode ai:context: %v\n%s", err, first)
	}
	if contextDoc.Schema != "modra.context/v1" || contextDoc.Framework != modra.Version || contextDoc.Modules == nil {
		t.Fatalf("ai:context = %#v", contextDoc)
	}
	second := run("ai:context", "--json")
	if first != second {
		t.Fatal("ai:context output is not deterministic")
	}
}
