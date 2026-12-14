package modra_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/event"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/testkit"
	"github.com/modra-framework/modra/web"
)

type cliEvent struct{ ID int64 }

type cliAdminConfig struct {
	PageSize int    `json:"page_size" validate:"required" modra:"default=20"`
	APIKey   string `json:"api_key" modra:"secret;default=should-not-leak"`
}

func cliHomeHandler(c *web.Context) error  { return c.String(http.StatusOK, "home") }
func cliUsersHandler(c *web.Context) error { return c.String(http.StatusOK, "users") }
func cliPingHandler(c *web.Context) error  { return c.String(http.StatusOK, "pong") }

func cliMiddleware(next web.Handler) web.Handler {
	return func(c *web.Context) error { return next(c) }
}

func cliModules() (*module.Module, *module.Module) {
	webMod := module.New("web",
		module.Prefix(""),
		module.Routes(func(r *routing.Router) {
			r.Get("/", cliHomeHandler).Name("home")
		}),
	)
	adminMod := module.New("admin",
		module.Prefix("/admin"),
		module.DependsOn("web"),
		module.Config(&cliAdminConfig{}),
		module.Middleware(cliMiddleware),
		module.Commands(testConsoleCommand("admin:sync")),
		module.Listeners(event.On("admin:notify", func(context.Context, cliEvent) error { return nil })),
		module.Migrations(migration.Source{
			Module: "admin",
			Migrations: []migration.Migration{
				{Name: "002_second", Up: "select 2"},
				{Name: "001_first", Up: "select 1"},
			},
		}),
		module.Routes(func(r *routing.Router) {
			r.Get("/users", cliUsersHandler).Name("users.index")
			r.Post("/users", cliUsersHandler).Name("users.create")
		}),
	)
	return adminMod, webMod
}

func newCLIApp(t *testing.T, mods ...*module.Module) (*modra.App, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	app := modra.New(
		modra.Modules(mods...),
		modra.ConsoleOutput(buf),
		modra.Logger(discardLogger()),
	)
	return app, buf
}

func TestCLIModuleList(t *testing.T) {
	ctx := context.Background()
	adminMod, webMod := cliModules()
	app, buf := newCLIApp(t, adminMod, webMod)

	if err := app.RunConsole(ctx, []string{"module:list", "--json"}); err != nil {
		t.Fatalf("module:list --json: %v", err)
	}
	var entries []struct {
		Name       string   `json:"name"`
		Prefix     string   `json:"prefix"`
		Exposed    bool     `json:"exposed"`
		DependsOn  []string `json:"dependsOn"`
		Routes     int      `json:"routes"`
		Migrations int      `json:"migrations"`
		Commands   []string `json:"commands"`
		Listeners  []string `json:"listeners"`
	}
	if err := json.Unmarshal(buf.Bytes(), &entries); err != nil {
		t.Fatalf("decode module:list: %v\n%s", err, buf.String())
	}
	if len(entries) != 2 || entries[0].Name != "admin" || entries[1].Name != "web" {
		t.Fatalf("entries = %#v", entries)
	}
	admin := entries[0]
	if admin.Prefix != "/admin" || !admin.Exposed || len(admin.DependsOn) != 1 || admin.DependsOn[0] != "web" ||
		admin.Routes != 2 || admin.Migrations != 2 || len(admin.Commands) != 1 || admin.Commands[0] != "admin:sync" ||
		len(admin.Listeners) != 1 || admin.Listeners[0] != "admin:notify" {
		t.Fatalf("admin entry = %#v", admin)
	}
	webEntry := entries[1]
	if webEntry.Prefix != "" || !webEntry.Exposed || len(webEntry.DependsOn) != 0 || webEntry.Routes != 1 || webEntry.Migrations != 0 {
		t.Fatalf("web entry = %#v", webEntry)
	}

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"module:list"}); err != nil {
		t.Fatalf("module:list: %v", err)
	}
	text := buf.String()
	if !strings.Contains(text, "NAME\tPREFIX\tEXPOSED\tROUTES\tMIGRATIONS\tCOMMANDS\tLISTENERS\tDEPENDSON") {
		t.Fatalf("module:list header = %q", text)
	}
	if !strings.Contains(text, "admin\t/admin\ttrue\t2\t2\tadmin:sync\tadmin:notify\tweb") {
		t.Fatalf("module:list row = %q", text)
	}
}

func TestCLIRouteList(t *testing.T) {
	ctx := context.Background()
	adminMod, webMod := cliModules()
	app, buf := newCLIApp(t, adminMod, webMod)

	if err := app.RunConsole(ctx, []string{"route:list", "--json"}); err != nil {
		t.Fatalf("route:list --json: %v", err)
	}
	var entries []struct {
		Method     string   `json:"method"`
		Path       string   `json:"path"`
		Name       string   `json:"name"`
		Module     string   `json:"module"`
		Handler    string   `json:"handler"`
		Middleware []string `json:"middleware"`
	}
	if err := json.Unmarshal(buf.Bytes(), &entries); err != nil {
		t.Fatalf("decode route:list: %v\n%s", err, buf.String())
	}
	if len(entries) != 3 {
		t.Fatalf("routes = %#v", entries)
	}
	wantPaths := []string{"/", "/admin/users", "/admin/users"}
	wantMethods := []string{"GET", "GET", "POST"}
	for i, entry := range entries {
		if entry.Path != wantPaths[i] || entry.Method != wantMethods[i] {
			t.Fatalf("route[%d] = %#v", i, entry)
		}
		if entry.Handler == "" || entry.Name == "" {
			t.Fatalf("route[%d] missing handler/name: %#v", i, entry)
		}
	}
	if entries[1].Module != "admin" || entries[1].Name != "admin.users.index" {
		t.Fatalf("admin route = %#v", entries[1])
	}
	if len(entries[1].Middleware) != 1 || !strings.Contains(entries[1].Middleware[0], "cliMiddleware") {
		t.Fatalf("admin middleware = %#v", entries[1].Middleware)
	}
	if entries[0].Module != "web" || entries[0].Name != "web.home" || !strings.Contains(entries[0].Handler, "cliHomeHandler") {
		t.Fatalf("web route = %#v", entries[0])
	}

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"route:list", "--module=admin", "--json"}); err != nil {
		t.Fatalf("route:list filtered: %v", err)
	}
	if err := json.Unmarshal(buf.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Module != "admin" || entries[1].Module != "admin" {
		t.Fatalf("filtered routes = %#v", entries)
	}

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"route:list", "--module", "admin"}); err != nil {
		t.Fatalf("route:list text: %v", err)
	}
	if !strings.Contains(buf.String(), "METHOD\tPATH\tNAME\tMODULE\tHANDLER\tMIDDLEWARE") || !strings.Contains(buf.String(), "/admin/users") {
		t.Fatalf("route:list text = %q", buf.String())
	}

	if err := app.RunConsole(ctx, []string{"route:list", "--module=missing"}); err == nil || !strings.Contains(err.Error(), "unknown module") {
		t.Fatalf("missing module err = %v", err)
	}
}

func writeCLIFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type cliManifest struct {
	Schema    string `json:"schema"`
	Framework string `json:"framework"`
	Modules   []struct {
		Name      string   `json:"name"`
		Prefix    string   `json:"prefix"`
		Exposed   bool     `json:"exposed"`
		DependsOn []string `json:"dependsOn"`
		Routes    []struct {
			Method     string   `json:"method"`
			Path       string   `json:"path"`
			Name       string   `json:"name"`
			Handler    string   `json:"handler"`
			Middleware []string `json:"middleware"`
		} `json:"routes"`
		Config map[string]struct {
			Type     string `json:"type"`
			Required bool   `json:"required"`
			Secret   bool   `json:"secret"`
		} `json:"config"`
		Migrations []string `json:"migrations"`
		Commands   []string `json:"commands"`
	} `json:"modules"`
	API *struct {
		Packages []struct {
			Path    string `json:"path"`
			Symbols []struct {
				Name      string `json:"name"`
				Kind      string `json:"kind"`
				Signature string `json:"signature"`
				Stability string `json:"stability"`
			} `json:"symbols"`
		} `json:"packages"`
	} `json:"api"`
}

func apiRootFixture(t *testing.T) string {
	root := t.TempDir()
	writeCLIFile(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n")
	writeCLIFile(t, root, "pkg/pkg.go", "package pkg\n\nfunc Exported(name string) string { return name }\n")
	writeCLIFile(t, root, "pkg/pkg_test.go", `package pkg_test

import (
	"fmt"

	"example.com/app/pkg"
)

func ExampleExported() {
	fmt.Println(pkg.Exported("modra"))
	// Output: modra
}
`)
	return root
}

func TestCLIAPIDumpAndCheck(t *testing.T) {
	ctx := context.Background()
	adminMod, webMod := cliModules()
	app, buf := newCLIApp(t, adminMod, webMod)
	apiRoot := apiRootFixture(t)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "modra.api.json")

	if err := app.RunConsole(ctx, []string{"api:dump", "--out", outPath, "--root", apiRoot}); err != nil {
		t.Fatalf("api:dump: %v", err)
	}
	if !strings.Contains(buf.String(), "api:dump: wrote") {
		t.Fatalf("api:dump output = %q", buf.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var got cliManifest
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode manifest: %v\n%s", err, data)
	}
	if got.Schema != "modra.modules/v1" || got.Framework != modra.Version {
		t.Fatalf("manifest header = %#v", got)
	}
	if len(got.Modules) != 2 || got.Modules[0].Name != "admin" || got.Modules[1].Name != "web" {
		t.Fatalf("modules = %#v", got.Modules)
	}
	admin := got.Modules[0]
	if len(admin.DependsOn) != 1 || admin.DependsOn[0] != "web" {
		t.Fatalf("admin dependsOn = %#v", admin.DependsOn)
	}
	if len(admin.Migrations) != 2 || admin.Migrations[0] != "001_first" || admin.Migrations[1] != "002_second" {
		t.Fatalf("admin migrations = %#v", admin.Migrations)
	}
	if len(admin.Commands) != 1 || admin.Commands[0] != "admin:sync" {
		t.Fatalf("admin commands = %#v", admin.Commands)
	}
	if admin.Config["page_size"].Type != "int" || !admin.Config["page_size"].Required {
		t.Fatalf("admin config = %#v", admin.Config)
	}
	if len(admin.Routes) != 2 || admin.Routes[0].Name != "admin.users.index" || admin.Routes[1].Name != "admin.users.create" {
		t.Fatalf("admin routes = %#v", admin.Routes)
	}
	if got.API == nil || len(got.API.Packages) != 1 || got.API.Packages[0].Path != "example.com/app/pkg" {
		t.Fatalf("api = %#v", got.API)
	}
	symbols := got.API.Packages[0].Symbols
	if len(symbols) != 1 || symbols[0].Name != "Exported" || symbols[0].Kind != "func" ||
		!strings.Contains(symbols[0].Signature, "func Exported(name string) string") || symbols[0].Stability != "provisional" {
		t.Fatalf("symbols = %#v", symbols)
	}

	// Deterministic output across runs and an up-to-date --check.
	secondPath := filepath.Join(outDir, "second.json")
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", secondPath, "--root", apiRoot}); err != nil {
		t.Fatalf("second api:dump: %v", err)
	}
	second, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, second) {
		t.Fatal("api:dump output is not deterministic")
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"api:dump", "--check", "--out", outPath, "--root", apiRoot}); err != nil {
		t.Fatalf("api:dump --check: %v", err)
	}
	if !strings.Contains(buf.String(), "up to date") {
		t.Fatalf("check output = %q", buf.String())
	}

	// Drift and missing file fail.
	if err := os.WriteFile(outPath, append(append([]byte{}, data...), '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.RunConsole(ctx, []string{"api:dump", "--check", "--out", outPath, "--root", apiRoot}); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("drift check err = %v", err)
	}
	missing := filepath.Join(outDir, "missing.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--check", "--out", missing, "--root", apiRoot}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing check err = %v", err)
	}

	// No Go packages under root: api omitted; still valid JSON.
	emptyRoot := t.TempDir()
	noAPIPath := filepath.Join(outDir, "no-api.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", noAPIPath, "--root", emptyRoot}); err != nil {
		t.Fatalf("api:dump without api: %v", err)
	}
	noAPIData, err := os.ReadFile(noAPIPath)
	if err != nil {
		t.Fatal(err)
	}
	var noAPI cliManifest
	if err := json.Unmarshal(noAPIData, &noAPI); err != nil {
		t.Fatal(err)
	}
	if noAPI.API != nil {
		t.Fatalf("api should be omitted: %#v", noAPI.API)
	}

	if err := app.RunConsole(ctx, []string{"api:dump", "--out", filepath.Join(outDir, "x.json"), "--root", filepath.Join(outDir, "missing")}); err == nil {
		t.Fatal("invalid api root succeeded")
	}

	// check api validates and compares the stored manifest.
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", outPath, "--root", apiRoot}); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("check api drift err = %v", err)
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", outPath, "--root", apiRoot}); err != nil {
		t.Fatalf("check api: %v", err)
	}
	if !strings.Contains(buf.String(), "check api: ok") {
		t.Fatalf("check api output = %q", buf.String())
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"check", "api", "--out", missing, "--root", apiRoot}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("check api missing manifest err = %v", err)
	}
}

func TestCLICheckModules(t *testing.T) {
	ctx := context.Background()
	adminMod, webMod := cliModules()
	app, buf := newCLIApp(t, adminMod, webMod)
	emptyRoot := t.TempDir()
	manifestPath := filepath.Join(t.TempDir(), "missing.json")

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"check", "modules"}); err != nil {
		t.Fatalf("check modules: %v", err)
	}
	if !strings.Contains(buf.String(), "check modules: ok") {
		t.Fatalf("check modules output = %q", buf.String())
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", manifestPath, "--root", emptyRoot}); err != nil {
		t.Fatalf("prepare manifest: %v", err)
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"check", "--root", emptyRoot, "--out", manifestPath}); err != nil {
		t.Fatalf("check all: %v", err)
	}
	for _, want := range []string{"check modules: ok", "check packages: ok", "check api: ok"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("check all output missing %q: %q", want, buf.String())
		}
	}
	if err := app.RunConsole(ctx, []string{"check", "nope"}); err == nil || !strings.Contains(err.Error(), "unknown target") {
		t.Fatalf("unknown target err = %v", err)
	}

	// Migration source ownership and metadata.
	badOwner := module.New("admin", module.Migrations(migration.Source{
		Module:     "other",
		Migrations: []migration.Migration{{Name: "001_bad", Up: "select 1"}},
	}))
	badOwnerApp, _ := newCLIApp(t, badOwner)
	if err := badOwnerApp.RunConsole(ctx, []string{"check", "modules"}); err == nil || !strings.Contains(err.Error(), "owns migration source") {
		t.Fatalf("ownership err = %v", err)
	}

	badMigrations := module.New("admin", module.Migrations(migration.Source{
		Module: "admin",
		Migrations: []migration.Migration{
			{Name: "", Up: "select 1"},
			{Name: "001_dup", Up: ""},
			{Name: "001_dup", Up: "select 1"},
		},
	}))
	badMigrationApp, _ := newCLIApp(t, badMigrations)
	err := badMigrationApp.RunConsole(ctx, []string{"check", "modules"})
	if err == nil || !strings.Contains(err.Error(), "empty name") || !strings.Contains(err.Error(), "empty Up SQL") || !strings.Contains(err.Error(), "duplicate migration") {
		t.Fatalf("migration check err = %v", err)
	}

	unnamedRoute := module.New("web",
		module.Prefix(""),
		module.Routes(func(r *routing.Router) { r.Get("/x", cliHomeHandler) }),
	)
	unnamedApp, _ := newCLIApp(t, unnamedRoute)
	if err := unnamedApp.RunConsole(ctx, []string{"check", "modules"}); err == nil || !strings.Contains(err.Error(), "empty name") {
		t.Fatalf("unnamed route err = %v", err)
	}
}

func TestCLIHelpAndBuiltins(t *testing.T) {
	ctx := context.Background()
	app, buf := newCLIApp(t)
	if err := app.RunConsole(ctx, nil); err != nil {
		t.Fatalf("list commands: %v", err)
	}
	for _, name := range []string{"ai:context", "api:dump", "check", "help", "migrate", "migrate:rollback", "migrate:status", "module:list", "route:list"} {
		if !strings.Contains(buf.String(), name) {
			t.Errorf("command list missing %q:\n%s", name, buf.String())
		}
	}
	buf.Reset()
	if err := app.RunConsole(ctx, []string{"help", "route:list"}); err != nil {
		t.Fatalf("help route:list: %v", err)
	}
	if !strings.Contains(buf.String(), "Usage: route:list") || !strings.Contains(buf.String(), "--module <value>") {
		t.Fatalf("help output = %q", buf.String())
	}
}

func TestCLIMigrateWithoutDB(t *testing.T) {
	app, _ := newCLIApp(t)
	if err := app.RunConsole(context.Background(), []string{"migrate"}); err == nil || !strings.Contains(err.Error(), "database not configured") {
		t.Fatalf("migrate without DB err = %v", err)
	}
}

func TestCLIMigrateIntegration(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	mod := module.New("blog", module.Migrations(migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{
				Name: "001_create_cli_items",
				Up:   `create table cli_items (id bigserial primary key)`,
				Down: `drop table cli_items`,
			},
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
	var exists bool
	if err := db.QueryRow(ctx, `select to_regclass('cli_items') is not null`).Scan(&exists); err != nil || !exists {
		t.Fatalf("table after migrate: %v, %v", exists, err)
	}

	buf.Reset()
	if err := app.RunConsole(ctx, []string{"migrate:status", "--json"}); err != nil {
		t.Fatalf("migrate:status: %v", err)
	}
	var statuses []struct {
		Module  string `json:"module"`
		Name    string `json:"name"`
		Applied bool   `json:"applied"`
	}
	if err := json.Unmarshal(buf.Bytes(), &statuses); err != nil {
		t.Fatalf("decode status: %v\n%s", err, buf.String())
	}
	if len(statuses) != 1 || statuses[0].Module != "blog" || statuses[0].Name != "001_create_cli_items" || !statuses[0].Applied {
		t.Fatalf("statuses = %#v", statuses)
	}

	if err := app.RunConsole(ctx, []string{"migrate:rollback", "--step", "1"}); err != nil {
		t.Fatalf("migrate:rollback: %v", err)
	}
	if err := db.QueryRow(ctx, `select to_regclass('cli_items') is not null`).Scan(&exists); err != nil || exists {
		t.Fatalf("table after rollback: %v, %v", exists, err)
	}
}
