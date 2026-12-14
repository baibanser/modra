package modra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/testkit"
)

func TestCLICheckPackages(t *testing.T) {
	ctx := context.Background()
	app, buf := newCLIApp(t)
	if err := app.RunConsole(ctx, []string{"check", "packages", "--root", "."}); err != nil {
		t.Fatalf("repository check packages: %v", err)
	}
	if !strings.Contains(buf.String(), "check packages: ok") {
		t.Fatalf("output = %q", buf.String())
	}

	root := t.TempDir()
	writeCLIFile(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n")
	writeCLIFile(t, root, "web/web.go", "package web\n\nimport _ \"example.com/app/routing\"\n")
	writeCLIFile(t, root, "routing/routing.go", "package routing\n")
	err := app.RunConsole(ctx, []string{"check", "packages", "--root", root})
	if err == nil || !strings.Contains(err.Error(), "web must not import routing") {
		t.Fatalf("violation err = %v", err)
	}

	if err := app.RunConsole(ctx, []string{"check", "packages", "--root", filepath.Join(root, "missing")}); err == nil {
		t.Fatal("missing root succeeded")
	}
}

func TestCLICheckAgents(t *testing.T) {
	ctx := context.Background()
	app, buf := newCLIApp(t)
	if err := app.RunConsole(ctx, []string{"check", "agents", "--root", ".", "--file", "AGENTS.md"}); err != nil {
		t.Fatalf("check agents: %v", err)
	}
	if !strings.Contains(buf.String(), "check agents: ok") {
		t.Fatalf("output = %q", buf.String())
	}

	data, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	stale := strings.Replace(string(data), "Framework: "+modra.Version, "Framework: v0.0", 1)
	stalePath := filepath.Join(t.TempDir(), "AGENTS.md")
	if err := os.WriteFile(stalePath, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.RunConsole(ctx, []string{"check", "agents", "--root", ".", "--file", stalePath}); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("stale agents err = %v", err)
	}
	if err := app.RunConsole(ctx, []string{"check", "agents", "--root", ".", "--file", filepath.Join(t.TempDir(), "missing.md")}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing agents err = %v", err)
	}
}

func TestCLIAIContext(t *testing.T) {
	ctx := context.Background()
	adminMod, webMod := cliModules()
	app, buf := newCLIApp(t, adminMod, webMod)

	if err := app.RunConsole(ctx, []string{"ai:context", "--json"}); err != nil {
		t.Fatalf("ai:context: %v", err)
	}
	if strings.Contains(buf.String(), "should-not-leak") {
		t.Fatal("secret default leaked into ai:context")
	}
	var got struct {
		Schema    string `json:"schema"`
		Framework string `json:"framework"`
		Modules   []struct {
			Name      string   `json:"name"`
			Prefix    string   `json:"prefix"`
			Exposed   bool     `json:"exposed"`
			DependsOn []string `json:"dependsOn"`
			Routes    []struct {
				Method  string `json:"method"`
				Path    string `json:"path"`
				Name    string `json:"name"`
				Handler string `json:"handler"`
			} `json:"routes"`
			Config map[string]struct {
				Type     string `json:"type"`
				Required bool   `json:"required"`
				Secret   bool   `json:"secret"`
			} `json:"config"`
			Migrations []struct {
				Module string `json:"module"`
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"migrations"`
			Commands  []string `json:"commands"`
			Listeners []string `json:"listeners"`
		} `json:"modules"`
	}
	raw := append([]byte(nil), buf.Bytes()...)
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode ai:context: %v\n%s", err, raw)
	}
	if got.Schema != "modra.context/v1" || got.Framework != modra.Version {
		t.Fatalf("header = %#v", got)
	}
	if len(got.Modules) != 2 || got.Modules[0].Name != "admin" || got.Modules[1].Name != "web" {
		t.Fatalf("modules = %#v", got.Modules)
	}
	admin := got.Modules[0]
	if admin.Prefix != "/admin" || !admin.Exposed || len(admin.DependsOn) != 1 || admin.DependsOn[0] != "web" {
		t.Fatalf("admin = %#v", admin)
	}
	if len(admin.Routes) != 2 || admin.Routes[0].Path != "/admin/users" || admin.Routes[0].Method != "GET" || admin.Routes[0].Handler == "" {
		t.Fatalf("admin routes = %#v", admin.Routes)
	}
	if admin.Config["page_size"].Type != "int" || !admin.Config["page_size"].Required {
		t.Fatalf("admin config = %#v", admin.Config)
	}
	if !admin.Config["api_key"].Secret {
		t.Fatalf("secret flag missing: %#v", admin.Config)
	}
	if len(admin.Migrations) != 2 || admin.Migrations[0].Module != "admin" || admin.Migrations[0].Name != "001_first" || admin.Migrations[0].Status != "unknown" {
		t.Fatalf("admin migrations = %#v", admin.Migrations)
	}
	if len(admin.Commands) != 1 || admin.Commands[0] != "admin:sync" {
		t.Fatalf("admin commands = %#v", admin.Commands)
	}
	if len(admin.Listeners) != 1 || admin.Listeners[0] != "admin:notify" {
		t.Fatalf("admin listeners = %#v", admin.Listeners)
	}
	if web := got.Modules[1]; web.Name != "web" || len(web.Migrations) != 0 || len(web.Routes) != 1 {
		t.Fatalf("web = %#v", web)
	}

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"ai:context"}); err != nil {
		t.Fatalf("ai:context second run: %v", err)
	}
	if !bytes.Equal(raw, buf.Bytes()) {
		t.Fatal("ai:context output is not deterministic")
	}
}

func TestCLIAIContextWithDB(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	mod := module.New("blog", module.Migrations(migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{Name: "001_ai_items", Up: `create table ai_items (id int)`, Down: `drop table ai_items`},
		},
	}))
	buf := &bytes.Buffer{}
	app := modra.New(
		modra.Modules(mod),
		modra.DB("", db),
		modra.ConsoleOutput(buf),
		modra.Logger(discardLogger()),
	)
	if err := app.RunConsole(ctx, []string{"migrate"}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"ai:context", "--json"}); err != nil {
		t.Fatalf("ai:context: %v", err)
	}
	var got struct {
		Modules []struct {
			Migrations []struct {
				Status string `json:"status"`
			} `json:"migrations"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v\n%s", err, buf.String())
	}
	if len(got.Modules) != 1 || len(got.Modules[0].Migrations) != 1 || got.Modules[0].Migrations[0].Status != "applied" {
		t.Fatalf("migrations = %#v", got.Modules)
	}
}

func TestCLICheckAPICompatibility(t *testing.T) {
	ctx := context.Background()
	app, buf := newCLIApp(t)

	writeRoot := func(t *testing.T, signature, call string) string {
		t.Helper()
		root := t.TempDir()
		writeCLIFile(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n")
		writeCLIFile(t, root, "pkg/pkg.go", "package pkg\n\nfunc "+signature+" { return name }\n")
		writeCLIFile(t, root, "pkg/pkg_test.go", `package pkg_test

import (
	"fmt"

	"example.com/app/pkg"
)

func ExampleExported() {
	fmt.Println(`+call+`)
	// Output: modra
}
`)
		return root
	}

	oldRoot := writeRoot(t, "Exported(name string) string", `pkg.Exported("modra")`)
	newRoot := writeRoot(t, "Exported(name string, n int) string", `pkg.Exported("modra", 1)`)
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "baseline.json")
	currentPath := filepath.Join(dir, "current.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", baselinePath, "--root", oldRoot}); err != nil {
		t.Fatalf("dump baseline: %v", err)
	}
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", currentPath, "--root", newRoot}); err != nil {
		t.Fatalf("dump current: %v", err)
	}

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", currentPath, "--root", newRoot, "--base", baselinePath}); err != nil {
		t.Fatalf("provisional break should pass: %v", err)
	}
	if got := buf.String(); !strings.Contains(got, "check api: ok") ||
		!strings.Contains(got, "1 breaking change(s) allowed in provisional symbols") ||
		!strings.Contains(got, "example.com/app/pkg.Exported: signature changed") {
		t.Fatalf("provisional break output = %q", got)
	}

	if err := app.RunConsole(ctx, []string{"check", "api", "--out", currentPath, "--root", newRoot, "--base", filepath.Join(dir, "missing.json")}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing baseline err = %v", err)
	}
	malformed := filepath.Join(dir, "malformed.json")
	if err := os.WriteFile(malformed, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", currentPath, "--root", newRoot, "--base", malformed}); err == nil || !strings.Contains(err.Error(), "baseline manifest") {
		t.Fatalf("malformed baseline err = %v", err)
	}
	noAPI := filepath.Join(dir, "no-api.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", noAPI, "--root", t.TempDir()}); err != nil {
		t.Fatalf("dump no-api baseline: %v", err)
	}
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", currentPath, "--root", newRoot, "--base", noAPI}); err == nil || !strings.Contains(err.Error(), "has no api section") {
		t.Fatalf("baseline without api err = %v", err)
	}

	data, err := os.ReadFile("modra.api.json")
	if err != nil {
		t.Fatal(err)
	}
	frozenBaseline := strings.Replace(string(data),
		`func (a *App) Boot(ctx context.Context) error`,
		`func (a *App) Boot() error`, 1)
	if frozenBaseline == string(data) {
		t.Fatal("frozen symbol signature not found in modra.api.json")
	}
	frozenPath := filepath.Join(dir, "frozen.json")
	if err := os.WriteFile(frozenPath, []byte(frozenBaseline), 0o644); err != nil {
		t.Fatal(err)
	}
	err = app.RunConsole(ctx, []string{"check", "api", "--out", "modra.api.json", "--root", ".", "--base", frozenPath})
	if err == nil || !strings.Contains(err.Error(), "breaking API change in frozen symbol") ||
		!strings.Contains(err.Error(), "github.com/modra-framework/modra.App.Boot") {
		t.Fatalf("frozen baseline err = %v", err)
	}
}

func TestCLICheckAPIRejectsInvalidStoredManifest(t *testing.T) {
	ctx := context.Background()
	adminMod, webMod := cliModules()
	app, _ := newCLIApp(t, adminMod, webMod)
	apiRoot := apiRootFixture(t)
	outPath := filepath.Join(t.TempDir(), "modra.api.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", outPath, "--root", apiRoot}); err != nil {
		t.Fatalf("api:dump: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	unknown := strings.Replace(string(data), `"framework": "`+modra.Version+`",`, `"framework": "`+modra.Version+`", "extra": true,`, 1)
	if err := os.WriteFile(outPath, []byte(unknown), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", outPath, "--root", apiRoot}); err == nil || !strings.Contains(err.Error(), `unknown field "extra"`) {
		t.Fatalf("unknown field err = %v", err)
	}
	if err := os.WriteFile(outPath, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", outPath, "--root", apiRoot}); err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("malformed json err = %v", err)
	}
}
