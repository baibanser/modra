package contract

import (
	"fmt"
	"sort"
	"strings"

	"github.com/baibanser/modra/internal/manifest"
)

// CheckPackages validates public package allowlist, package naming, import
// boundaries, internal visibility and import cycles.
func CheckPackages(root string) ([]string, error) {
	r, err := scanRepo(root)
	if err != nil {
		return nil, err
	}
	if len(r.Packages) == 0 {
		return nil, nil
	}

	var issues []string
	allowlist := make(map[string]bool)
	if r.Framework {
		for _, path := range manifest.PublicPackages() {
			allowlist[path] = true
		}
	}
	byPath := make(map[string]packageInfo, len(r.Packages))
	for _, pkg := range r.Packages {
		byPath[pkg.ImportPath] = pkg
	}

	for _, pkg := range r.Packages {
		if forbiddenPackageNames[pkg.Name] {
			issues = append(issues, fmt.Sprintf("package %s: forbidden package name %q", pkg.ImportPath, pkg.Name))
		}
		suffix := r.relSuffix(pkg.ImportPath)
		public := !isInternalRel(pkg.Rel)
		if r.Framework && public && !allowlist[pkg.ImportPath] {
			issues = append(issues, fmt.Sprintf("package %s: not in the public package allowlist", pkg.ImportPath))
		}
		if r.Framework {
			if _, known := frameworkAllowedImports[suffix]; !known {
				issues = append(issues, fmt.Sprintf("package %s: not registered in PACKAGE_BOUNDARIES", pkg.ImportPath))
			}
		}

		for _, imp := range sortedKeys(pkg.Imports) {
			if parent, ok := internalParent(imp); ok {
				if pkg.ImportPath != parent && !strings.HasPrefix(pkg.ImportPath, parent+"/") {
					issues = append(issues, fmt.Sprintf("package %s imports %s: internal package is private to %s", pkg.ImportPath, imp, parent))
				}
			}
			localSuffix := r.relSuffix(imp)
			local := imp == r.ModulePath || strings.HasPrefix(imp, r.ModulePath+"/")
			if local {
				if reason := forbiddenEdge(suffix, localSuffix); reason != "" {
					issues = append(issues, fmt.Sprintf("package %s imports %s: %s", pkg.ImportPath, imp, reason))
				}
				if r.Framework {
					if allowed, ok := frameworkAllowedImports[suffix]; ok && !containsString(allowed, localSuffix) {
						issues = append(issues, fmt.Sprintf("package %s imports %s: import not allowed by PACKAGE_BOUNDARIES", pkg.ImportPath, imp))
					}
				}
				if r.Framework && pkg.ImportPath != r.ModulePath && public && isFrameworkInternal(imp) {
					issues = append(issues, fmt.Sprintf("package %s imports %s: public packages must not import internal packages", pkg.ImportPath, imp))
				}
				continue
			}
			if isStdlib(imp) {
				continue
			}
			if r.Framework {
				if _, known := frameworkAllowedImports[suffix]; known && !externalImportAllowed(frameworkAllowedExternal[suffix], imp) {
					issues = append(issues, fmt.Sprintf("package %s imports %s: external import not allowed by PACKAGE_BOUNDARIES", pkg.ImportPath, imp))
				}
			}
		}
	}

	issues = append(issues, findImportCycles(r, byPath)...)
	return issues, nil
}

func isFrameworkInternal(importPath string) bool {
	return importPath == FrameworkModulePath+"/internal" || strings.HasPrefix(importPath, FrameworkModulePath+"/internal/")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func findImportCycles(r *repo, byPath map[string]packageInfo) []string {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(byPath))
	var stack []string
	var issues []string
	reported := make(map[string]bool)

	var visit func(path string)
	visit = func(path string) {
		switch state[path] {
		case visiting:
			start := 0
			for i, item := range stack {
				if item == path {
					start = i
					break
				}
			}
			cycle := append(append([]string{}, stack[start:]...), path)
			key := strings.Join(cycle, " -> ")
			if !reported[key] {
				reported[key] = true
				issues = append(issues, "import cycle: "+key)
			}
			return
		case visited:
			return
		}
		state[path] = visiting
		stack = append(stack, path)
		pkg := byPath[path]
		for _, imp := range sortedKeys(pkg.Imports) {
			if _, ok := byPath[imp]; ok {
				visit(imp)
			}
		}
		stack = stack[:len(stack)-1]
		state[path] = visited
	}

	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		visit(path)
	}
	return issues
}
