package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baibanser/modra/internal/manifest"
)

func writeContractFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func moduleFixture(t *testing.T, modulePath string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeContractFile(t, root, "go.mod", "module "+modulePath+"\n\ngo 1.27\n")
	for rel, content := range files {
		writeContractFile(t, root, rel, content)
	}
	return root
}

func containsIssue(issues []string, want string) bool {
	for _, issue := range issues {
		if strings.Contains(issue, want) {
			return true
		}
	}
	return false
}

func TestCheckPackagesGenericRules(t *testing.T) {
	root := moduleFixture(t, "example.com/app", map[string]string{
		"app.go":               "package app\n",
		"web/web.go":           "package web\n\nimport _ \"example.com/app/routing\"\n",
		"routing/routing.go":   "package routing\n",
		"web/sub/sub.go":       "package sub\n\nimport _ \"example.com/app/routing/sub\"\n",
		"routing/sub/sub.go":   "package sub\n",
		"database/database.go": "package database\n\nimport _ \"example.com/app/orm\"\n",
		"orm/orm.go":           "package orm\n",
		"module/module.go":     "package module\n\nimport _ \"example.com/app\"\n",
		"testkit/testkit.go":   "package testkit\n",
		"consumer/consumer.go": "package consumer\n\nimport _ \"example.com/app/testkit\"\n",
		"util/util.go":         "package util\n",
		"public/public.go":     "package public\n\nimport _ \"other.com/lib/internal/secret\"\n",
		"clean/clean.go":       "package clean\n\nimport \"context\"\n",
	})
	issues, err := CheckPackages(root)
	if err != nil {
		t.Fatalf("CheckPackages: %v", err)
	}
	for _, want := range []string{
		"web must not import routing",
		"web must not import routing/sub",
		"database must not import orm",
		"module must not import the root modra package",
		"production code must not import testkit",
		"forbidden package name \"util\"",
		"internal package is private to other.com/lib",
	} {
		if !containsIssue(issues, want) {
			t.Errorf("issues missing %q:\n%s", want, strings.Join(issues, "\n"))
		}
	}
	for _, issue := range issues {
		if strings.Contains(issue, "example.com/app/clean") {
			t.Errorf("clean package reported: %s", issue)
		}
	}
}

func TestCheckPackagesCycles(t *testing.T) {
	root := moduleFixture(t, "example.com/app", map[string]string{
		"a/a.go": "package a\n\nimport _ \"example.com/app/b\"\n",
		"b/b.go": "package b\n\nimport _ \"example.com/app/a\"\n",
	})
	issues, err := CheckPackages(root)
	if err != nil {
		t.Fatalf("CheckPackages: %v", err)
	}
	if !containsIssue(issues, "import cycle") {
		t.Fatalf("cycle missing:\n%s", strings.Join(issues, "\n"))
	}
}

func TestCheckPackagesFrameworkPolicy(t *testing.T) {
	root := moduleFixture(t, FrameworkModulePath, map[string]string{
		"app.go": `package modra

import (
	_ "github.com/baibanser/modra/internal/lifecycle"
	_ "github.com/baibanser/modra/module"
)
`,
		"internal/lifecycle/lifecycle.go": "package lifecycle\n",
		"module/module.go":                "package module\n",
		"web/web.go":                      "package web\n\nimport _ \"github.com/baibanser/modra/routing\"\n",
		"routing/routing.go":              "package routing\n",
		"database/database.go":            "package database\n\nimport _ \"example.com/external/pkg\"\n",
		"auth/auth.go":                    "package auth\n\nimport _ \"golang.org/x/crypto/bcrypt\"\n",
		"console/console.go":              "package console\n",
		"extra/extra.go":                  "package extra\n",
		"internal/hidden/hidden.go":       "package hidden\n",
		"internal/unregistered/u.go":      "package unregistered\n",
	})
	issues, err := CheckPackages(root)
	if err != nil {
		t.Fatalf("CheckPackages: %v", err)
	}
	for _, want := range []string{
		"package github.com/baibanser/modra/web imports github.com/baibanser/modra/routing: web must not import routing",
		"package github.com/baibanser/modra/extra: not in the public package allowlist",
		"package github.com/baibanser/modra/internal/unregistered: not registered in PACKAGE_BOUNDARIES",
		"package github.com/baibanser/modra/database imports example.com/external/pkg: external import not allowed",
	} {
		if !containsIssue(issues, want) {
			t.Errorf("issues missing %q:\n%s", want, strings.Join(issues, "\n"))
		}
	}
	for _, issue := range issues {
		if strings.Contains(issue, "/auth") || strings.Contains(issue, "/console") || strings.Contains(issue, "internal/lifecycle") {
			t.Errorf("allowed package reported: %s", issue)
		}
	}
}

func TestCheckPackagesEmptyAndErrors(t *testing.T) {
	if issues, err := CheckPackages(t.TempDir()); err != nil || len(issues) != 0 {
		t.Fatalf("empty root = %v, %v", issues, err)
	}
	if _, err := CheckPackages(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing root succeeded")
	}
	noMod := t.TempDir()
	writeContractFile(t, noMod, "pkg.go", "package pkg\n")
	if _, err := CheckPackages(noMod); err == nil {
		t.Fatal("missing go.mod succeeded")
	}
}

func TestCheckExamples(t *testing.T) {
	root := moduleFixture(t, "example.com/app", map[string]string{
		"good/good.go": "package good\n\nfunc Exported() {}\n",
		"good/good_test.go": `package good_test

import "fmt"

func ExampleExported() {
	fmt.Println("ok")
	// Output: ok
}
`,
		"missing/missing.go":   "package missing\n\nfunc Exported() {}\n",
		"nooutput/nooutput.go": "package nooutput\n\nfunc Exported() {}\n",
		"nooutput/nooutput_test.go": `package nooutput_test

func ExampleExported() {}
`,
		"badname/badname.go": "package badname\n\nfunc Exported() {}\n",
		"badname/badname_test.go": `package badname_test

import "fmt"

func ExampleNotExported() {
	fmt.Println("ok")
	// Output: ok
}
`,
	})
	issues, err := CheckExamples(root)
	if err != nil {
		t.Fatalf("CheckExamples: %v", err)
	}
	if !containsIssue(issues, "example.com/app/missing: missing runnable Example") {
		t.Errorf("missing issue:\n%s", strings.Join(issues, "\n"))
	}
	if !containsIssue(issues, "example.com/app/nooutput: Examples have no Output") {
		t.Errorf("no output issue:\n%s", strings.Join(issues, "\n"))
	}
	if !containsIssue(issues, "example.com/app/badname: missing runnable Example") {
		t.Errorf("bad name issue:\n%s", strings.Join(issues, "\n"))
	}
	if containsIssue(issues, "example.com/app/good") {
		t.Errorf("good package reported:\n%s", strings.Join(issues, "\n"))
	}
}

func TestCheckAPIRules(t *testing.T) {
	root := moduleFixture(t, "example.com/app", map[string]string{
		"app.go": `package app

import "context"

type App struct{}

func (a *App) Run(ctx context.Context) error { return nil }
func (a *App) RunHTTP(ctx context.Context, addr string) error { return nil }
`,
		"database/database.go": `package database

import "context"

type Direction string
type Query struct{}

func (q *Query) Where(column string, value any) *Query { return q }
func (q *Query) Get(ctx context.Context) error { return nil }
func (q *Query) OrderBy(column string, dir Direction) *Query { return q }
func (q *Query) BadOrder(column string, dir string) *Query { return q }
`,
		"orm/orm.go": `package orm

import (
	"context"
	"example.com/app/database"
)

type Query[T any] struct{}

func (q *Query[T]) OrderBy(column string, dir string) *Query[T] { return q }
func (q *Query[T]) OrderByDirection(column string, dir database.Direction) *Query[T] { return q }
func (q *Query[T]) Get(ctx context.Context) ([]T, error) { return nil, nil }
func (q *Query[T]) WhereEq(column string, value any) *Query[T] { return q }
`,
		"util/util.go": "package util\n\nfunc Use() {}\n",
		"http/http.go": `package http

import "context"

func Handler(c *httpx.Context) error { return nil }
var _ = context.Background
`,
	})
	issues, err := CheckAPIRules(root, nil)
	if err != nil {
		t.Fatalf("CheckAPIRules: %v", err)
	}
	for _, want := range []string{
		"App.Run is forbidden",
		"Query.Where is forbidden",
		"untyped Query.Get is forbidden",
		"Query.OrderBy must accept (column string, dir Direction)",
		"forbidden package name \"util\"",
		"forbidden package name \"http\"",
		"uses forbidden httpx.Context",
	} {
		if !containsIssue(issues, want) {
			t.Errorf("issues missing %q:\n%s", want, strings.Join(issues, "\n"))
		}
	}
	for _, issue := range issues {
		if strings.Contains(issue, "OrderByDirection") || strings.Contains(issue, "WhereEq") {
			t.Errorf("allowed API reported: %s", issue)
		}
	}
	// orm typed Query.Get is allowed; only database untyped Get triggers.
	for _, issue := range issues {
		if strings.Contains(issue, "untyped Query.Get") && !strings.Contains(issue, "/database") {
			t.Errorf("typed Query.Get reported: %s", issue)
		}
	}
}

func TestCheckAPIRulesInterfaceAndAlias(t *testing.T) {
	root := moduleFixture(t, "example.com/app", map[string]string{
		"database/database.go": `package database

import h "example.com/thirdparty/httpx"

type Query interface {
	Where(column string, value any) Query
	Get(ctx any) error
	OrderBy(column string, dir string) Query
}

var Handler func(h.Context) error
`,
	})
	issues, err := CheckAPIRules(root, nil)
	if err != nil {
		t.Fatalf("CheckAPIRules: %v", err)
	}
	for _, want := range []string{
		"Query.Where is forbidden",
		"untyped Query.Get is forbidden",
		"Query.OrderBy must accept (column string, dir Direction)",
		"uses forbidden httpx.Context",
	} {
		if !containsIssue(issues, want) {
			t.Errorf("issues missing %q:\n%s", want, strings.Join(issues, "\n"))
		}
	}
}

func TestCheckAPIStability(t *testing.T) {
	root := moduleFixture(t, "example.com/app", map[string]string{
		"pkg/pkg.go": "package pkg\n\nfunc Exported() {}\n",
	})
	m := &manifest.Manifest{
		Schema:    manifest.SchemaVersion,
		Framework: "v0.5c",
		Modules:   []manifest.Module{},
		API: &manifest.API{Packages: []manifest.APIPackage{{
			Path:    "example.com/app/pkg",
			Symbols: []manifest.APISymbol{{Name: "Exported", Kind: "func", Stability: "frozen"}},
		}}},
	}
	issues, err := CheckAPIRules(root, m)
	if err != nil {
		t.Fatalf("CheckAPIRules: %v", err)
	}
	if !containsIssue(issues, `stability "frozen", want "provisional"`) {
		t.Fatalf("stability issue missing:\n%s", strings.Join(issues, "\n"))
	}
}

func TestAgentsBlock(t *testing.T) {
	block := RenderAgentsBlock("v0.5c", []string{"example.com/app/b", "example.com/app/a"})
	if !strings.Contains(block, "- example.com/app/a\n- example.com/app/b") {
		t.Fatalf("packages not sorted:\n%s", block)
	}
	file := filepath.Join(t.TempDir(), "AGENTS.md")
	content := "# Rules\n\n" + block + "\n\nfooter\n"
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if issues := CheckAgents(file, block); len(issues) != 0 {
		t.Fatalf("CheckAgents valid = %v", issues)
	}
	if issues := CheckAgents(file, RenderAgentsBlock("v0.4", []string{"example.com/app/a"})); len(issues) == 0 {
		t.Fatal("stale block accepted")
	}
	if issues := CheckAgents(filepath.Join(t.TempDir(), "missing.md"), block); len(issues) == 0 {
		t.Fatal("missing file accepted")
	}
	bad := filepath.Join(t.TempDir(), "AGENTS.md")
	if err := os.WriteFile(bad, []byte("no markers\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if issues := CheckAgents(bad, block); len(issues) == 0 {
		t.Fatal("missing markers accepted")
	}
}

func TestFrameworkModulePathMatchesGoMod(t *testing.T) {
	data, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	modulePath := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && fields[0] == "module" {
			modulePath = strings.Trim(fields[1], `"`)
			break
		}
	}
	if modulePath != FrameworkModulePath {
		t.Fatalf("go.mod module = %q, FrameworkModulePath = %q", modulePath, FrameworkModulePath)
	}
	r, err := scanRepo("../..")
	if err != nil {
		t.Fatalf("scanRepo: %v", err)
	}
	if !r.Framework || r.ModulePath != FrameworkModulePath {
		t.Fatalf("repository not detected as framework: framework=%v module=%q", r.Framework, r.ModulePath)
	}
}

func TestRepositoryPackagesAndAPI(t *testing.T) {
	root := "../.."
	if issues, err := CheckPackages(root); err != nil || len(issues) != 0 {
		t.Fatalf("repository CheckPackages = %v, %v", issues, err)
	}
	api, err := manifest.ScanAPI(root)
	if err != nil {
		t.Fatalf("ScanAPI: %v", err)
	}
	m, err := manifest.Build("v0.5c", nil, nil, api)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if issues, err := CheckAPIRules(root, m); err != nil || len(issues) != 0 {
		t.Fatalf("repository CheckAPIRules = %v, %v", issues, err)
	}
	if issues, err := CheckExamples(root); err != nil || len(issues) != 0 {
		t.Fatalf("repository CheckExamples = %v, %v", issues, err)
	}
}
