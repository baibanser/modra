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
	nameTag := "`json:\"name\"`"
	writeAPIFile(t, root, "app.go", `package app

import "context"

type Base struct{}

type Server struct {
	Name string `+nameTag+`
	addr string
	*Base
}

func NewServer() *Server { return &Server{} }

func (s *Server) Start(ctx context.Context) error { return nil }

type Reader interface {
	Read() error
}

type Store interface {
	Reader
	Get() (string, error)
}

type ID = string

type Box[T any] struct {
	Value T
}

const Max int = 3

const Untyped = 4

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
		"Base":         "type",
		"Box":          "type",
		"ErrOops":      "var",
		"ID":           "type",
		"Max":          "const",
		"NewServer":    "func",
		"Reader":       "interface",
		"Server":       "type",
		"Server.Start": "method",
		"Store":        "interface",
		"Untyped":      "const",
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
	if sig := byName["Server"].Signature; !strings.HasPrefix(sig, "type Server") ||
		!strings.Contains(sig, "Name string `json:\"name\"`") ||
		!strings.Contains(sig, "addr string") ||
		!strings.Contains(sig, "*Base") {
		t.Fatalf("Server signature = %q", sig)
	}
	if sig := byName["Store"].Signature; !strings.HasPrefix(sig, "type Store interface") ||
		!strings.Contains(sig, "Reader") ||
		!strings.Contains(sig, "Get() (string, error)") {
		t.Fatalf("Store signature = %q", sig)
	}
	if sig := byName["Reader"].Signature; !strings.HasPrefix(sig, "type Reader interface") || !strings.Contains(sig, "Read() error") {
		t.Fatalf("Reader signature = %q", sig)
	}
	if sig := byName["ID"].Signature; sig != "type ID = string" {
		t.Fatalf("ID signature = %q", sig)
	}
	if sig := byName["Box"].Signature; !strings.HasPrefix(sig, "type Box[T any] struct") ||
		!strings.Contains(sig, "Value T") {
		t.Fatalf("Box signature = %q", sig)
	}
	if sig := byName["ErrOops"].Signature; sig != "var ErrOops error" {
		t.Fatalf("ErrOops signature = %q", sig)
	}
	if sig := byName["Max"].Signature; sig != "const Max int" {
		t.Fatalf("Max signature = %q", sig)
	}
	if sig := byName["Untyped"].Signature; sig != "" {
		t.Fatalf("Untyped signature = %q", sig)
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
	if len(packages) != 24 {
		t.Fatalf("public packages = %d: %#v", len(packages), packages)
	}
	for i := 1; i < len(packages); i++ {
		if packages[i-1] >= packages[i] {
			t.Fatalf("PublicPackages not sorted: %#v", packages)
		}
	}
}
