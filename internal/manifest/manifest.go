package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
)

// SchemaVersion is the manifest schema version written by api:dump.
const SchemaVersion = "modra.modules/v1"

// Manifest is the machine-readable contract for modules, routes, config,
// migrations, commands and public API surface.
type Manifest struct {
	Schema    string   `json:"schema"`
	Framework string   `json:"framework"`
	Modules   []Module `json:"modules"`
	API       *API     `json:"api,omitempty"`
}

// Module describes one registered module.
type Module struct {
	Name       string                 `json:"name"`
	Prefix     string                 `json:"prefix"`
	Domain     string                 `json:"domain,omitempty"`
	DependsOn  []string               `json:"dependsOn,omitempty"`
	Exposed    bool                   `json:"exposed"`
	Routes     []Route                `json:"routes"`
	Config     map[string]ConfigField `json:"config,omitempty"`
	Migrations []string               `json:"migrations,omitempty"`
	Commands   []string               `json:"commands,omitempty"`
	Listeners  []string               `json:"listeners,omitempty"`
}

// Route describes one registered HTTP route.
type Route struct {
	Method     string   `json:"method"`
	Path       string   `json:"path"`
	Name       string   `json:"name"`
	Handler    string   `json:"handler"`
	Middleware []string `json:"middleware,omitempty"`
}

// ConfigField describes one module config key.
type ConfigField struct {
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	Default  any    `json:"default,omitempty"`
	Secret   bool   `json:"secret,omitempty"`
}

// API describes public Go packages and exported symbols.
type API struct {
	Packages []APIPackage `json:"packages"`
}

// APIPackage describes one public Go package.
type APIPackage struct {
	Path    string      `json:"path"`
	Symbols []APISymbol `json:"symbols"`
}

// APISymbol describes one exported Go declaration.
type APISymbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Signature string `json:"signature,omitempty"`
	Stability string `json:"stability"`
}

// Build creates a deterministic manifest from the configured modules, route
// snapshot and optional public API scan.
func Build(version string, modules []*module.Module, routes []routing.RouteInfo, api *API) (*Manifest, error) {
	m := &Manifest{
		Schema:    SchemaVersion,
		Framework: version,
		Modules:   make([]Module, 0, len(modules)),
	}
	if api != nil {
		m.API = normalizeAPI(api)
	}

	for _, mod := range modules {
		if mod == nil {
			continue
		}
		mm := Module{
			Name:      mod.Name(),
			Prefix:    mod.Prefix(),
			Exposed:   mod.Exposed(),
			Routes:    make([]Route, 0),
			DependsOn: dedupe(mod.DependsOn()),
		}
		for _, rt := range routes {
			if rt.Module != mod.Name() {
				continue
			}
			route := Route{
				Method:  rt.Method,
				Path:    rt.Path,
				Name:    rt.Name,
				Handler: rt.Handler,
			}
			if len(rt.Middleware) > 0 {
				route.Middleware = append([]string(nil), rt.Middleware...)
			}
			mm.Routes = append(mm.Routes, route)
		}
		sort.SliceStable(mm.Routes, func(i, j int) bool {
			if mm.Routes[i].Path != mm.Routes[j].Path {
				return mm.Routes[i].Path < mm.Routes[j].Path
			}
			return mm.Routes[i].Method < mm.Routes[j].Method
		})

		var migrations []string
		for _, src := range mod.MigrationSources() {
			for _, mig := range src.Migrations {
				migrations = append(migrations, mig.Name)
			}
		}
		if len(migrations) > 0 {
			sort.Strings(migrations)
			mm.Migrations = migrations
		}

		var commands []string
		for _, cmd := range mod.Commands() {
			commands = append(commands, cmd.Name)
		}
		if len(commands) > 0 {
			sort.Strings(commands)
			mm.Commands = commands
		}

		var listeners []string
		for _, listener := range mod.Listeners() {
			listeners = append(listeners, listener.Name())
		}
		if len(listeners) > 0 {
			sort.Strings(listeners)
			mm.Listeners = listeners
		}

		cfg, err := configSchema(mod.ConfigTarget())
		if err != nil {
			return nil, fmt.Errorf("manifest: module %q config: %w", mod.Name(), err)
		}
		if len(cfg) > 0 {
			mm.Config = cfg
		}
		m.Modules = append(m.Modules, mm)
	}
	sort.SliceStable(m.Modules, func(i, j int) bool { return m.Modules[i].Name < m.Modules[j].Name })

	if err := Validate(m); err != nil {
		return nil, err
	}
	return m, nil
}

// Decode strictly decodes and validates a manifest. Unknown fields and trailing
// JSON values are rejected.
func Decode(data []byte) (*Manifest, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest: decode: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("manifest: decode: trailing JSON value")
		}
		return nil, fmt.Errorf("manifest: decode: %w", err)
	}
	if err := Validate(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Encode validates m and encodes it as deterministic indented JSON with a
// trailing newline.
func Encode(m *Manifest) ([]byte, error) {
	if err := Validate(m); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, fmt.Errorf("manifest: encode: %w", err)
	}
	return buf.Bytes(), nil
}

func normalizeAPI(api *API) *API {
	out := &API{Packages: make([]APIPackage, 0, len(api.Packages))}
	for _, pkg := range api.Packages {
		cp := APIPackage{Path: pkg.Path, Symbols: make([]APISymbol, 0, len(pkg.Symbols))}
		cp.Symbols = append(cp.Symbols, pkg.Symbols...)
		sort.SliceStable(cp.Symbols, func(i, j int) bool { return cp.Symbols[i].Name < cp.Symbols[j].Name })
		out.Packages = append(out.Packages, cp)
	}
	sort.SliceStable(out.Packages, func(i, j int) bool { return out.Packages[i].Path < out.Packages[j].Path })
	return out
}

func dedupe(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
