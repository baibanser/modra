package manifest

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/console"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/module"
	"github.com/baibanser/modra/routing"
)

type testUploadConfig struct {
	MaxMB   int      `json:"max_mb" validate:"required" modra:"default=10"`
	Allowed []string `json:"allowed_types"`
	APIKey  string   `json:"api_key" modra:"secret;default=should-not-appear"`
}

type EmbeddedConfig struct {
	Region string `json:"region"`
}

type testConfig struct {
	EmbeddedConfig
	PageSize int              `json:"page_size" validate:"required,min=1"`
	Upload   testUploadConfig `json:"upload"`
	Timeout  time.Duration    `json:"timeout" modra:"default=5s"`
	Enabled  bool             `json:"enabled" modra:"default=true"`
	Ratio    float64          `json:"ratio" modra:"default=0.5"`
	Count    int64            `json:"count" modra:"default=7"`
	Skip     string           `json:"-"`
	NoTag    string
	Mapping  map[string]string `json:"mapping"`
}

func TestConfigSchema(t *testing.T) {
	cfg, err := configSchema(&testConfig{})
	if err != nil {
		t.Fatalf("configSchema: %v", err)
	}
	wantKeys := []string{
		"region", "page_size", "upload.max_mb", "upload.allowed_types", "upload.api_key",
		"timeout", "enabled", "ratio", "count", "NoTag", "mapping",
	}
	if len(cfg) != len(wantKeys) {
		t.Fatalf("keys = %#v", cfg)
	}
	for _, key := range wantKeys {
		if _, ok := cfg[key]; !ok {
			t.Fatalf("missing key %q in %#v", key, cfg)
		}
	}
	if _, ok := cfg["Skip"]; ok {
		t.Fatal("json:\"-\" field should be skipped")
	}
	if got := cfg["page_size"]; got.Type != "int" || !got.Required || got.Default != nil {
		t.Fatalf("page_size = %#v", got)
	}
	if got := cfg["upload.max_mb"]; got.Type != "int" || !got.Required || got.Default != 10 {
		t.Fatalf("upload.max_mb = %#v", got)
	}
	if got := cfg["upload.allowed_types"]; got.Type != "string[]" {
		t.Fatalf("upload.allowed_types = %#v", got)
	}
	if got := cfg["upload.api_key"]; got.Type != "string" || !got.Secret || got.Default != nil {
		t.Fatalf("upload.api_key = %#v", got)
	}
	if got := cfg["timeout"]; got.Type != "duration" || got.Default != "5s" {
		t.Fatalf("timeout = %#v", got)
	}
	if got := cfg["enabled"]; got.Type != "bool" || got.Default != true {
		t.Fatalf("enabled = %#v", got)
	}
	if got := cfg["ratio"]; got.Type != "float64" || got.Default != 0.5 {
		t.Fatalf("ratio = %#v", got)
	}
	if got := cfg["count"]; got.Type != "int64" || got.Default != int64(7) {
		t.Fatalf("count = %#v", got)
	}
	if got := cfg["mapping"]; got.Type != "object" {
		t.Fatalf("mapping = %#v", got)
	}
	if got := cfg["NoTag"]; got.Type != "string" {
		t.Fatalf("NoTag = %#v", got)
	}

	if cfg, err := configSchema(nil); err != nil || cfg != nil {
		t.Fatalf("nil target = %#v, %v", cfg, err)
	}
	if _, err := configSchema(42); err == nil {
		t.Fatal("non-pointer target succeeded")
	}
	if _, err := configSchema((*testConfig)(nil)); err == nil {
		t.Fatal("nil pointer target succeeded")
	}
	if _, err := configSchema(&struct {
		Ch chan int `json:"ch"`
	}{}); err == nil {
		t.Fatal("unsupported type succeeded")
	}
	if _, err := configSchema(&struct {
		Enabled bool `json:"enabled" modra:"default=maybe"`
	}{}); err == nil {
		t.Fatal("invalid bool default succeeded")
	}

	type recursiveConfig struct {
		Child *recursiveConfig `json:"child"`
	}
	if _, err := configSchema(&recursiveConfig{}); err == nil || !strings.Contains(err.Error(), "recursive") {
		t.Fatalf("recursive config err = %v, want recursive error", err)
	}
}

func testCommand(name string) console.Command {
	return console.Command{
		Name: name,
		Run:  func(context.Context, *console.Invocation) error { return nil },
	}
}

func TestBuildManifest(t *testing.T) {
	apiModule := module.New("api",
		module.Prefix("/api"),
		module.DependsOn("web"),
		module.Config(&testConfig{}),
		module.Migrations(migration.Source{
			Module: "api",
			Migrations: []migration.Migration{
				{Name: "002_second", Up: "select 2"},
				{Name: "001_first", Up: "select 1"},
			},
		}),
		module.Commands(testCommand("api:z"), testCommand("api:a")),
	)
	webModule := module.New("web", module.Prefix(""))
	routes := []routing.RouteInfo{
		{Method: "POST", Path: "/api/users", Name: "api.users.create", Module: "api", Handler: "example.create"},
		{Method: "GET", Path: "/api/users/{id}", Name: "api.users.show", Module: "api", Handler: "example.show", Middleware: []string{"example.auth"}},
		{Method: "GET", Path: "/", Name: "web.home", Module: "web", Handler: "example.home"},
		{Method: "GET", Path: "/ignored", Name: "other.route", Module: "other", Handler: "x"},
	}
	api := &API{Packages: []APIPackage{
		{Path: "example.com/app/b", Symbols: []APISymbol{{Name: "Zed", Kind: "func", Stability: "provisional"}, {Name: "Alpha", Kind: "type", Stability: "frozen"}}},
		{Path: "example.com/app/a", Symbols: []APISymbol{{Name: "Beta", Kind: "const", Stability: "frozen"}}},
	}}

	m, err := Build("v0.5c", []*module.Module{apiModule, webModule}, routes, api)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if m.Schema != SchemaVersion || m.Framework != "v0.5c" {
		t.Fatalf("header = %#v", m)
	}
	if len(m.Modules) != 2 || m.Modules[0].Name != "api" || m.Modules[1].Name != "web" {
		t.Fatalf("modules = %#v", m.Modules)
	}
	apiM := m.Modules[0]
	if !reflect.DeepEqual(apiM.DependsOn, []string{"web"}) {
		t.Fatalf("dependsOn = %#v", apiM.DependsOn)
	}
	if len(apiM.Routes) != 2 || apiM.Routes[0].Path != "/api/users" || apiM.Routes[0].Method != "POST" || apiM.Routes[1].Path != "/api/users/{id}" {
		t.Fatalf("routes = %#v", apiM.Routes)
	}
	if len(apiM.Routes[1].Middleware) != 1 || apiM.Routes[1].Middleware[0] != "example.auth" {
		t.Fatalf("middleware = %#v", apiM.Routes[1].Middleware)
	}
	if !reflect.DeepEqual(apiM.Migrations, []string{"001_first", "002_second"}) {
		t.Fatalf("migrations = %#v", apiM.Migrations)
	}
	if !reflect.DeepEqual(apiM.Commands, []string{"api:a", "api:z"}) {
		t.Fatalf("commands = %#v", apiM.Commands)
	}
	if apiM.Domain != "" || apiM.Listeners != nil {
		t.Fatalf("unsupported fields should be omitted: %#v", apiM)
	}
	if len(apiM.Config) == 0 || apiM.Config["upload.max_mb"].Default != 10 {
		t.Fatalf("config = %#v", apiM.Config)
	}
	webM := m.Modules[1]
	if webM.Routes == nil || len(webM.Routes) != 1 || webM.Routes[0].Name != "web.home" {
		t.Fatalf("web routes = %#v", webM.Routes)
	}
	if m.API == nil || len(m.API.Packages) != 2 || m.API.Packages[0].Path != "example.com/app/a" {
		t.Fatalf("api packages = %#v", m.API)
	}
	if m.API.Packages[1].Symbols[0].Name != "Alpha" || m.API.Packages[1].Symbols[1].Name != "Zed" {
		t.Fatalf("api symbols = %#v", m.API.Packages[1].Symbols)
	}

	data1, err := Encode(m)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	m2, err := Build("v0.5c", []*module.Module{apiModule, webModule}, routes, api)
	if err != nil {
		t.Fatalf("Build again: %v", err)
	}
	data2, err := Encode(m2)
	if err != nil {
		t.Fatalf("Encode again: %v", err)
	}
	if string(data1) != string(data2) {
		t.Fatal("manifest encoding is not deterministic")
	}
	if !strings.HasSuffix(string(data1), "\n") || !strings.Contains(string(data1), "\n  \"framework\": \"v0.5c\"") {
		t.Fatalf("encoded format = %q", data1)
	}
	var decoded Manifest
	if err := json.Unmarshal(data1, &decoded); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if err := Validate(&decoded); err != nil {
		t.Fatalf("decoded manifest invalid: %v", err)
	}
	if strings.Contains(string(data1), "should-not-appear") {
		t.Fatal("secret default leaked into manifest")
	}
}

func TestBuildEmptyAndInvalid(t *testing.T) {
	m, err := Build("v0.5c", nil, nil, nil)
	if err != nil {
		t.Fatalf("Build empty: %v", err)
	}
	data, err := Encode(m)
	if err != nil {
		t.Fatalf("Encode empty: %v", err)
	}
	if !strings.Contains(string(data), `"modules": []`) || strings.Contains(string(data), `"api"`) {
		t.Fatalf("empty manifest = %s", data)
	}
	if _, err := Build("", nil, nil, nil); err == nil {
		t.Fatal("empty framework version accepted")
	}
}

func TestDecode(t *testing.T) {
	m, err := Build("v0.5c", nil, nil, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	data, err := Encode(m)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	decoded, err := Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.Schema != SchemaVersion || decoded.Framework != "v0.5c" || len(decoded.Modules) != 0 {
		t.Fatalf("decoded = %#v", decoded)
	}

	bad := map[string]string{
		"unknown field": `{"schema":"modra.modules/v1","framework":"v0.5c","modules":[],"extra":true}`,
		"trailing json": `{"schema":"modra.modules/v1","framework":"v0.5c","modules":[]} {}`,
		"invalid":       `{"schema":"bad","framework":"v0.5c","modules":[]}`,
		"malformed":     `{`,
	}
	for name, input := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(input)); err == nil {
				t.Fatal("Decode succeeded")
			}
		})
	}
}

func TestValidateRules(t *testing.T) {
	valid := func() *Manifest {
		return &Manifest{
			Schema:    SchemaVersion,
			Framework: "v0.5c",
			Modules: []Module{{
				Name:    "web",
				Prefix:  "",
				Exposed: true,
				Routes: []Route{{
					Method:  "GET",
					Path:    "/",
					Name:    "web.home",
					Handler: "web.handler",
				}},
			}},
		}
	}
	if err := Validate(valid()); err != nil {
		t.Fatalf("valid base: %v", err)
	}
	if err := Validate(nil); err == nil {
		t.Fatal("nil manifest accepted")
	}

	cases := []struct {
		name   string
		mutate func(*Manifest)
		want   string
	}{
		{"schema", func(m *Manifest) { m.Schema = "v0" }, "schema"},
		{"framework", func(m *Manifest) { m.Framework = " " }, "framework"},
		{"modules null", func(m *Manifest) { m.Modules = nil }, "modules must be an array"},
		{"module name", func(m *Manifest) { m.Modules[0].Name = "Web" }, "invalid name"},
		{"reserved module", func(m *Manifest) { m.Modules[0].Name = "common" }, "reserved name"},
		{"unsorted modules", func(m *Manifest) {
			m.Modules = append(m.Modules, Module{Name: "api", Prefix: "/api", Routes: []Route{}})
		}, "sorted by name"},
		{"duplicate module", func(m *Manifest) {
			dup := m.Modules[0]
			dup.Routes = []Route{{Method: "GET", Path: "/x", Name: "web.x", Handler: "h"}}
			m.Modules = append(m.Modules, dup)
		}, "duplicate module"},
		{"prefix trailing", func(m *Manifest) { m.Modules[0].Prefix = "/web/" }, "invalid prefix"},
		{"prefix root slash", func(m *Manifest) { m.Modules[0].Prefix = "/" }, "invalid prefix"},
		{"prefix no slash", func(m *Manifest) { m.Modules[0].Prefix = "web" }, "invalid prefix"},
		{"prefix braces", func(m *Manifest) { m.Modules[0].Prefix = "/a{b}" }, "invalid prefix"},
		{"invalid dep name", func(m *Manifest) { m.Modules[0].DependsOn = []string{"Bad"} }, "invalid dependency"},
		{"duplicate dep", func(m *Manifest) {
			m.Modules = append(m.Modules, Module{Name: "api", Prefix: "/api", DependsOn: []string{"web", "web"}, Routes: []Route{}})
			m.Modules[0].DependsOn = []string{"api"}
		}, "duplicate dependency"},
		{"self dep", func(m *Manifest) { m.Modules[0].DependsOn = []string{"web"} }, "depends on itself"},
		{"unknown dep", func(m *Manifest) { m.Modules[0].DependsOn = []string{"missing"} }, "unknown module"},
		{"cycle", func(m *Manifest) {
			m.Modules = []Module{
				{Name: "api", Prefix: "/api", DependsOn: []string{"web"}, Routes: []Route{}},
				{Name: "web", Prefix: "", DependsOn: []string{"api"}, Routes: []Route{}},
			}
		}, "cycle"},
		{"routes null", func(m *Manifest) { m.Modules[0].Routes = nil }, "routes must be an array"},
		{"bad method", func(m *Manifest) { m.Modules[0].Routes[0].Method = "TRACE" }, "invalid method"},
		{"bad path", func(m *Manifest) { m.Modules[0].Routes[0].Path = "x" }, "must start with /"},
		{"empty route name", func(m *Manifest) { m.Modules[0].Routes[0].Name = "" }, "empty name"},
		{"empty handler", func(m *Manifest) { m.Modules[0].Routes[0].Handler = "" }, "empty handler"},
		{"empty middleware", func(m *Manifest) { m.Modules[0].Routes[0].Middleware = []string{""} }, "empty middleware"},
		{"unsorted routes", func(m *Manifest) {
			m.Modules[0].Routes = append(m.Modules[0].Routes,
				Route{Method: "GET", Path: "/b", Name: "web.b", Handler: "h"},
				Route{Method: "GET", Path: "/a", Name: "web.a", Handler: "h"},
			)
		}, "sorted by path"},
		{"duplicate route name", func(m *Manifest) {
			m.Modules[0].Routes = append(m.Modules[0].Routes, Route{Method: "GET", Path: "/x", Name: "web.home", Handler: "h"})
		}, "duplicate route name"},
		{"duplicate route key", func(m *Manifest) {
			m.Modules[0].Routes = append(m.Modules[0].Routes, Route{Method: "GET", Path: "/", Name: "web.other", Handler: "h"})
		}, "duplicate route"},
		{"config type", func(m *Manifest) { m.Modules[0].Config = map[string]ConfigField{"x": {Type: "blob"}} }, "invalid type"},
		{"secret default", func(m *Manifest) {
			m.Modules[0].Config = map[string]ConfigField{"x": {Type: "string", Secret: true, Default: "secret"}}
		}, "secret field"},
		{"empty migration", func(m *Manifest) { m.Modules[0].Migrations = []string{""} }, "empty migration"},
		{"duplicate command", func(m *Manifest) { m.Modules[0].Commands = []string{"a", "a"} }, "duplicate command"},
		{"empty listener", func(m *Manifest) { m.Modules[0].Listeners = []string{""} }, "empty listener"},
		{"multiple roots", func(m *Manifest) {
			m.Modules = append(m.Modules, Module{Name: "api", Prefix: "", Exposed: true, Routes: []Route{}})
		}, "multiple root modules"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m)
			err := Validate(m)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestValidateAPI(t *testing.T) {
	valid := func() *Manifest {
		m := &Manifest{
			Schema:    SchemaVersion,
			Framework: "v0.5c",
			Modules:   []Module{},
			API: &API{Packages: []APIPackage{{
				Path:    "example.com/mod/pkg",
				Symbols: []APISymbol{{Name: "Alpha", Kind: "func", Stability: "frozen"}},
			}}},
		}
		return m
	}
	if err := Validate(valid()); err != nil {
		t.Fatalf("valid api: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*API)
		want   string
	}{
		{"null packages", func(a *API) { a.Packages = nil }, "api.packages must be an array"},
		{"empty path", func(a *API) { a.Packages[0].Path = "" }, "empty path"},
		{"unsorted packages", func(a *API) {
			a.Packages = append([]APIPackage{{Path: "example.com/z", Symbols: []APISymbol{}}}, a.Packages...)
		}, "sorted by path"},
		{"duplicate package", func(a *API) {
			a.Packages = append(a.Packages, APIPackage{Path: "example.com/mod/pkg", Symbols: []APISymbol{}})
		}, "duplicate api package"},
		{"nil symbols", func(a *API) { a.Packages[0].Symbols = nil }, "symbols must be an array"},
		{"empty symbol", func(a *API) { a.Packages[0].Symbols[0].Name = "" }, "empty name"},
		{"unsorted symbols", func(a *API) {
			a.Packages[0].Symbols = append(a.Packages[0].Symbols, APISymbol{Name: "Zed", Kind: "var", Stability: "frozen"})
			a.Packages[0].Symbols[0], a.Packages[0].Symbols[1] = a.Packages[0].Symbols[1], a.Packages[0].Symbols[0]
		}, "sorted by name"},
		{"duplicate symbol", func(a *API) {
			a.Packages[0].Symbols = append(a.Packages[0].Symbols, APISymbol{Name: "Alpha", Kind: "var", Stability: "frozen"})
		}, "duplicate symbol"},
		{"invalid kind", func(a *API) { a.Packages[0].Symbols[0].Kind = "field" }, "invalid kind"},
		{"invalid stability", func(a *API) { a.Packages[0].Symbols[0].Stability = "draft" }, "invalid stability"},
		{"internal stability", func(a *API) { a.Packages[0].Symbols[0].Stability = "internal" }, "internal symbols"},
		{"forbidden Find", func(a *API) { a.Packages[0].Symbols[0].Name = "Find" }, "forbidden"},
		{"forbidden method", func(a *API) { a.Packages[0].Symbols[0].Name = "Query.All" }, "forbidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m.API)
			err := Validate(m)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}
