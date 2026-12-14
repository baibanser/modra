package manifest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeAPIFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func apiFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeAPIFile(t, root, "go.mod", "module example.com/app\n\ngo 1.27\n")
	writeAPIFile(t, root, "app.go", `package app

import "context"

type Server struct{}

func NewServer() *Server { return &Server{} }

func (s *Server) Start(ctx context.Context) error { return nil }

type Store interface {
	Get() (string, error)
}

const Max = 3

var ErrOops error

func helper() {}
`)
	writeAPIFile(t, root, "app_test.go", `package app

func TestNotPublic() {}
`)
	writeAPIFile(t, root, "sub/sub.go", `package sub

func Hello(name string) string { return name }
`)
	writeAPIFile(t, root, "internal/hidden/hidden.go", `package hidden

func ShouldNotAppear() {}
`)
	writeAPIFile(t, root, "cmd/tool/main.go", `package main

func main() {}
`)
	writeAPIFile(t, root, "examples/demo/demo.go", `package demo

func Excluded() {}
`)
	return root
}

func TestScanAPIFixture(t *testing.T) {
	root := apiFixture(t)
	api, err := ScanAPI(root)
	if err != nil {
		t.Fatalf("ScanAPI: %v", err)
	}
	if api == nil || len(api.Packages) != 2 {
		t.Fatalf("packages = %#v", api)
	}
	if api.Packages[0].Path != "example.com/app" || api.Packages[1].Path != "example.com/app/sub" {
		t.Fatalf("package paths = %#v", api.Packages)
	}
	rootPkg := api.Packages[0]
	byName := make(map[string]APISymbol)
	for _, sym := range rootPkg.Symbols {
		byName[sym.Name] = sym
	}
	wantKinds := map[string]string{
		"ErrOops":      "var",
		"Max":          "const",
		"NewServer":    "func",
		"Server":       "type",
		"Server.Start": "method",
		"Store":        "interface",
	}
	if len(byName) != len(wantKinds) {
		t.Fatalf("symbols = %#v", rootPkg.Symbols)
	}
	for name, kind := range wantKinds {
		sym, ok := byName[name]
		if !ok {
			t.Fatalf("missing symbol %q", name)
		}
		if sym.Kind != kind {
			t.Errorf("%s kind = %q, want %q", name, sym.Kind, kind)
		}
		if sym.Stability != "provisional" {
			t.Errorf("%s stability = %q", name, sym.Stability)
		}
	}
	if sig := byName["NewServer"].Signature; !strings.Contains(sig, "func NewServer() *Server") {
		t.Fatalf("NewServer signature = %q", sig)
	}
	if sig := byName["Server.Start"].Signature; !strings.Contains(sig, "Start(ctx context.Context) error") {
		t.Fatalf("Server.Start signature = %q", sig)
	}
	if !strings.HasPrefix(byName["Server"].Signature, "type Server") {
		t.Fatalf("Server signature = %q", byName["Server"].Signature)
	}
	if byName["ErrOops"].Signature != "" || byName["Max"].Signature != "" {
		t.Fatal("const/var should not have signatures")
	}
	for _, hidden := range []string{"helper", "TestNotPublic", "ShouldNotAppear", "Excluded", "main"} {
		if _, ok := byName[hidden]; ok {
			t.Fatalf("unexpected symbol %q", hidden)
		}
	}
	if len(api.Packages[1].Symbols) != 1 || api.Packages[1].Symbols[0].Name != "Hello" {
		t.Fatalf("sub symbols = %#v", api.Packages[1].Symbols)
	}

	again, err := ScanAPI(root)
	if err != nil {
		t.Fatalf("ScanAPI again: %v", err)
	}
	if !reflect.DeepEqual(api, again) {
		t.Fatal("ScanAPI is not deterministic")
	}

	m, err := Build("v0.5c", nil, nil, api)
	if err != nil {
		t.Fatalf("Build with API: %v", err)
	}
	if _, err := Encode(m); err != nil {
		t.Fatalf("Encode with API: %v", err)
	}
}

func TestScanAPIEmptyAndErrors(t *testing.T) {
	empty := t.TempDir()
	api, err := ScanAPI(empty)
	if err != nil || api != nil {
		t.Fatalf("empty root = %#v, %v", api, err)
	}

	if _, err := ScanAPI(filepath.Join(empty, "missing")); err == nil {
		t.Fatal("missing root succeeded")
	}
	file := filepath.Join(empty, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanAPI(file); err == nil {
		t.Fatal("file root succeeded")
	}

	noMod := t.TempDir()
	writeAPIFile(t, noMod, "pkg.go", "package pkg\n\nfunc Exported() {}\n")
	if _, err := ScanAPI(noMod); err == nil || !strings.Contains(err.Error(), "go.mod") {
		t.Fatalf("missing go.mod err = %v", err)
	}

	emptyMod := t.TempDir()
	writeAPIFile(t, emptyMod, "go.mod", "go 1.27\n")
	writeAPIFile(t, emptyMod, "pkg.go", "package pkg\n\nfunc Exported() {}\n")
	if _, err := ScanAPI(emptyMod); err == nil || !strings.Contains(err.Error(), "module directive") {
		t.Fatalf("empty go.mod err = %v", err)
	}
}

func TestScanAPIRepository(t *testing.T) {
	api, err := ScanAPI("../..")
	if err != nil {
		t.Fatalf("ScanAPI(repo): %v", err)
	}
	if api == nil || len(api.Packages) == 0 {
		t.Fatal("repository scan returned no packages")
	}
	seen := make(map[string]bool)
	for _, pkg := range api.Packages {
		seen[pkg.Path] = true
		if strings.Contains(pkg.Path, "/internal") || strings.Contains(pkg.Path, "/examples") || strings.Contains(pkg.Path, "/spikes") {
			t.Errorf("unexpected package %q", pkg.Path)
		}
		if len(pkg.Symbols) == 0 {
			t.Errorf("package %q has no symbols", pkg.Path)
		}
		for _, sym := range pkg.Symbols {
			if sym.Stability == "internal" || sym.Stability == "" {
				t.Errorf("%s %s stability = %q", pkg.Path, sym.Name, sym.Stability)
			}
		}
	}
	for _, want := range []string{
		"github.com/modra-framework/modra",
		"github.com/modra-framework/modra/console",
		"github.com/modra-framework/modra/database/schema",
	} {
		if !seen[want] {
			t.Errorf("missing package %q in repository scan", want)
		}
	}
	if got := stabilityFor("github.com/modra-framework/modra"); got != "frozen" {
		t.Fatalf("root stability = %q", got)
	}
	if got := stabilityFor("example.com/app"); got != "provisional" {
		t.Fatalf("unknown stability = %q", got)
	}
	var migrationPkg *APIPackage
	for i := range api.Packages {
		if api.Packages[i].Path == "github.com/modra-framework/modra/database/migration" {
			migrationPkg = &api.Packages[i]
			break
		}
	}
	if migrationPkg == nil {
		t.Fatal("migration package missing from repository scan")
	}
	stabilities := make(map[string]string)
	for _, sym := range migrationPkg.Symbols {
		stabilities[sym.Name] = sym.Stability
	}
	if stabilities["Runner.Down"] != "provisional" || stabilities["RunCLI"] != "provisional" {
		t.Fatalf("migration overrides = %#v", stabilities)
	}
	if stabilities["Runner.Up"] != "frozen" || stabilities["Source"] != "frozen" {
		t.Fatalf("migration frozen symbols = %#v", stabilities)
	}
	packages := PublicPackages()
	if len(packages) != 18 {
		t.Fatalf("public packages = %d: %#v", len(packages), packages)
	}
	for i := 1; i < len(packages); i++ {
		if packages[i-1] >= packages[i] {
			t.Fatalf("PublicPackages not sorted: %#v", packages)
		}
	}
}
