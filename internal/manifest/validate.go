package manifest

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var moduleNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

var reservedModuleNames = map[string]bool{
	"common":   true,
	"internal": true,
	"health":   true,
	"modra":    true,
	"_":        true,
}

var validRouteMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
	"HEAD": true, "OPTIONS": true, "ANY": true,
}

var validConfigTypes = map[string]bool{
	"string": true, "int": true, "int64": true, "bool": true, "float64": true,
	"duration": true, "string[]": true, "int[]": true, "object": true,
}

var validSymbolKinds = map[string]bool{
	"func": true, "method": true, "type": true, "const": true, "var": true, "interface": true,
}

var validStabilities = map[string]bool{
	"frozen": true, "provisional": true, "spike": true,
}

var forbiddenSymbolNames = map[string]bool{
	"Find": true, "All": true, "Resolve": true, "SetConfig": true,
}

// Validate checks the manifest against the schema and cross-object rules.
func Validate(m *Manifest) error {
	if m == nil {
		return fmt.Errorf("manifest: nil manifest")
	}
	var issues []string
	add := func(format string, args ...any) {
		issues = append(issues, fmt.Sprintf(format, args...))
	}

	if m.Schema != SchemaVersion {
		add("schema = %q, want %q", m.Schema, SchemaVersion)
	}
	if strings.TrimSpace(m.Framework) == "" {
		add("framework is empty")
	}
	if m.Modules == nil {
		add("modules must be an array")
	}

	moduleNames := make(map[string]bool, len(m.Modules))
	routeNames := make(map[string]string)
	routeKeys := make(map[string]string)
	rootCount := 0
	prevModule := ""
	for i, mod := range m.Modules {
		if !moduleNamePattern.MatchString(mod.Name) {
			add("modules[%d]: invalid name %q", i, mod.Name)
		}
		if reservedModuleNames[mod.Name] {
			add("modules[%d]: reserved name %q", i, mod.Name)
		}
		if i > 0 {
			if mod.Name == prevModule {
				add("duplicate module %q", mod.Name)
			} else if mod.Name < prevModule {
				add("modules must be sorted by name (%q before %q)", prevModule, mod.Name)
			}
		}
		prevModule = mod.Name
		moduleNames[mod.Name] = true
		if !validModulePrefix(mod.Prefix) {
			add("module %q: invalid prefix %q", mod.Name, mod.Prefix)
		}
		if mod.Exposed && mod.Prefix == "" {
			rootCount++
		}

		seenDeps := make(map[string]bool, len(mod.DependsOn))
		for _, dep := range mod.DependsOn {
			if !moduleNamePattern.MatchString(dep) {
				add("module %q: invalid dependency %q", mod.Name, dep)
			}
			if seenDeps[dep] {
				add("module %q: duplicate dependency %q", mod.Name, dep)
			}
			seenDeps[dep] = true
			if dep == mod.Name {
				add("module %q depends on itself", mod.Name)
			}
		}

		if mod.Routes == nil {
			add("module %q: routes must be an array", mod.Name)
		}
		prevRouteKey := ""
		for j, rt := range mod.Routes {
			if !validRouteMethods[rt.Method] {
				add("module %q route[%d]: invalid method %q", mod.Name, j, rt.Method)
			}
			if !strings.HasPrefix(rt.Path, "/") {
				add("module %q route[%d]: path %q must start with /", mod.Name, j, rt.Path)
			}
			if strings.TrimSpace(rt.Name) == "" {
				add("module %q route[%d]: empty name", mod.Name, j)
			}
			if strings.TrimSpace(rt.Handler) == "" {
				add("module %q route[%d]: empty handler", mod.Name, j)
			}
			for _, mw := range rt.Middleware {
				if strings.TrimSpace(mw) == "" {
					add("module %q route %q: empty middleware name", mod.Name, rt.Name)
				}
			}
			key := rt.Path + "\x00" + rt.Method
			if j > 0 {
				if key == prevRouteKey {
					add("module %q: duplicate route %s %s", mod.Name, rt.Method, rt.Path)
				} else if key < prevRouteKey {
					add("module %q: routes must be sorted by path and method", mod.Name)
				}
			}
			prevRouteKey = key
			if rt.Name != "" {
				if where, ok := routeNames[rt.Name]; ok {
					add("duplicate route name %q (%s and %s)", rt.Name, where, mod.Name)
				} else {
					routeNames[rt.Name] = mod.Name
				}
			}
			if rt.Path != "" && validRouteMethods[rt.Method] {
				rk := rt.Method + " " + rt.Path
				if where, ok := routeKeys[rk]; ok {
					add("duplicate route %s (%s and %s)", rk, where, mod.Name)
				} else {
					routeKeys[rk] = mod.Name
				}
			}
		}

		configKeys := make([]string, 0, len(mod.Config))
		for key := range mod.Config {
			configKeys = append(configKeys, key)
		}
		sort.Strings(configKeys)
		for _, key := range configKeys {
			field := mod.Config[key]
			if strings.TrimSpace(key) == "" {
				add("module %q: empty config key", mod.Name)
			}
			if !validConfigTypes[field.Type] {
				add("module %q config %q: invalid type %q", mod.Name, key, field.Type)
			}
			if field.Secret && field.Default != nil {
				add("module %q config %q: secret field must not include a default value", mod.Name, key)
			}
		}

		checkStringList := func(label string, values []string) {
			seen := make(map[string]bool, len(values))
			for _, value := range values {
				if strings.TrimSpace(value) == "" {
					add("module %q: empty %s entry", mod.Name, label)
					continue
				}
				if seen[value] {
					add("module %q: duplicate %s %q", mod.Name, label, value)
				}
				seen[value] = true
			}
		}
		checkStringList("migration", mod.Migrations)
		checkStringList("command", mod.Commands)
		checkStringList("listener", mod.Listeners)
	}
	if rootCount > 1 {
		add("multiple root modules")
	}

	for _, mod := range m.Modules {
		for _, dep := range mod.DependsOn {
			if dep != mod.Name && !moduleNames[dep] {
				add("module %q depends on unknown module %q", mod.Name, dep)
			}
		}
	}
	checkModuleCycles(m.Modules, add)
	validateAPI(m.API, add)

	if len(issues) > 0 {
		return fmt.Errorf("manifest: invalid: %s", strings.Join(issues, "; "))
	}
	return nil
}

func validModulePrefix(prefix string) bool {
	if prefix == "" {
		return true
	}
	if !strings.HasPrefix(prefix, "/") || prefix == "/" || strings.HasSuffix(prefix, "/") {
		return false
	}
	if strings.Contains(prefix, "..") || strings.Contains(prefix, "//") || strings.ContainsAny(prefix, "{}*") {
		return false
	}
	return true
}

func checkModuleCycles(modules []Module, add func(string, ...any)) {
	byName := make(map[string]Module, len(modules))
	for _, mod := range modules {
		byName[mod.Name] = mod
	}
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(modules))
	var stack []string
	reported := false
	var visit func(name string)
	visit = func(name string) {
		switch state[name] {
		case visiting:
			if !reported {
				reported = true
				start := 0
				for i, item := range stack {
					if item == name {
						start = i
						break
					}
				}
				cycle := append(append([]string{}, stack[start:]...), name)
				add("module dependency cycle: %s", strings.Join(cycle, " -> "))
			}
			return
		case visited:
			return
		}
		state[name] = visiting
		stack = append(stack, name)
		if mod, ok := byName[name]; ok {
			for _, dep := range mod.DependsOn {
				if _, exists := byName[dep]; exists {
					visit(dep)
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[name] = visited
	}
	for _, mod := range modules {
		visit(mod.Name)
	}
}

func validateAPI(api *API, add func(string, ...any)) {
	if api == nil {
		return
	}
	if api.Packages == nil {
		add("api.packages must be an array")
		return
	}
	prevPath := ""
	for i, pkg := range api.Packages {
		if strings.TrimSpace(pkg.Path) == "" {
			add("api.packages[%d]: empty path", i)
		}
		if i > 0 {
			if pkg.Path == prevPath {
				add("duplicate api package %q", pkg.Path)
			} else if pkg.Path < prevPath {
				add("api.packages must be sorted by path (%q before %q)", prevPath, pkg.Path)
			}
		}
		prevPath = pkg.Path
		if pkg.Symbols == nil {
			add("api package %q: symbols must be an array", pkg.Path)
		}
		prevSymbol := ""
		for j, sym := range pkg.Symbols {
			if strings.TrimSpace(sym.Name) == "" {
				add("api package %q symbol[%d]: empty name", pkg.Path, j)
			}
			if j > 0 {
				if sym.Name == prevSymbol {
					add("api package %q: duplicate symbol %q", pkg.Path, sym.Name)
				} else if sym.Name < prevSymbol {
					add("api package %q: symbols must be sorted by name", pkg.Path)
				}
			}
			prevSymbol = sym.Name
			if !validSymbolKinds[sym.Kind] {
				add("api package %q symbol %q: invalid kind %q", pkg.Path, sym.Name, sym.Kind)
			}
			if sym.Stability == "internal" {
				add("api package %q symbol %q: internal symbols must not appear in the manifest", pkg.Path, sym.Name)
			} else if !validStabilities[sym.Stability] {
				add("api package %q symbol %q: invalid stability %q", pkg.Path, sym.Name, sym.Stability)
			}
			base := sym.Name
			if idx := strings.LastIndexByte(base, '.'); idx >= 0 {
				base = base[idx+1:]
			}
			if forbiddenSymbolNames[base] {
				add("api package %q symbol %q: forbidden public name", pkg.Path, sym.Name)
			}
		}
	}
}
