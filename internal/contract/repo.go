package contract

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/baibanser/modra/internal/manifest"
)

// FrameworkModulePath is the Go module path of the Modra framework repository.
const FrameworkModulePath = "github.com/baibanser/modra"

type packageInfo struct {
	Dir             string
	Rel             string
	ImportPath      string
	Name            string
	ProductionFiles []string
	TestFiles       []string
	Imports         map[string]bool
}

type repo struct {
	Root       string
	ModulePath string
	Framework  bool
	Packages   []packageInfo
}

func scanRepo(root string) (*repo, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("contract: root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("contract: root %q is not a directory", root)
	}
	r := &repo{Root: root}

	var dirs []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			return nil
		}
		if path != root {
			name := d.Name()
			if strings.HasPrefix(name, ".") || skipDir(name) {
				return filepath.SkipDir
			}
		}
		ok, err := hasProductionGo(path)
		if err != nil {
			return err
		}
		if ok {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("contract: scan: %w", err)
	}
	if len(dirs) == 0 {
		return r, nil
	}
	modulePath, err := readModulePath(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	r.ModulePath = modulePath
	r.Framework = modulePath == FrameworkModulePath
	sort.Strings(dirs)

	fset := token.NewFileSet()
	for _, dir := range dirs {
		pkg := packageInfo{Dir: dir, Imports: make(map[string]bool)}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("contract: read dir %s: %w", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if strings.HasSuffix(entry.Name(), "_test.go") {
				pkg.TestFiles = append(pkg.TestFiles, path)
				continue
			}
			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return nil, fmt.Errorf("contract: parse %s: %w", path, err)
			}
			if pkg.Name == "" {
				pkg.Name = file.Name.Name
			} else if pkg.Name != file.Name.Name {
				return nil, fmt.Errorf("contract: multiple package names in %s", dir)
			}
			pkg.ProductionFiles = append(pkg.ProductionFiles, path)
			for _, imp := range file.Imports {
				unquoted, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return nil, fmt.Errorf("contract: parse import in %s: %w", path, err)
				}
				pkg.Imports[unquoted] = true
			}
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return nil, fmt.Errorf("contract: relative path: %w", err)
		}
		pkg.Rel = filepath.ToSlash(rel)
		if pkg.Rel == "." {
			pkg.ImportPath = modulePath
		} else {
			pkg.ImportPath = modulePath + "/" + pkg.Rel
		}
		sort.Strings(pkg.ProductionFiles)
		sort.Strings(pkg.TestFiles)
		r.Packages = append(r.Packages, pkg)
	}
	sort.Slice(r.Packages, func(i, j int) bool { return r.Packages[i].ImportPath < r.Packages[j].ImportPath })
	return r, nil
}

func skipDir(name string) bool {
	switch name {
	case "vendor", "testdata", "examples", "spikes", "cmd", "docs", "node_modules":
		return true
	}
	return false
}

func hasProductionGo(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			return true, nil
		}
	}
	return false, nil
}

func readModulePath(goModPath string) (string, error) {
	data, err := os.ReadFile(goModPath) //nolint:gosec // path is a local repository scan target
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("contract: scan requires go.mod in %s", filepath.Dir(goModPath))
		}
		return "", fmt.Errorf("contract: read go.mod: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "module") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`), nil
		}
	}
	return "", fmt.Errorf("contract: go.mod in %s has no module directive", filepath.Dir(goModPath))
}

func (r *repo) relSuffix(importPath string) string {
	if importPath == r.ModulePath {
		return ""
	}
	if strings.HasPrefix(importPath, r.ModulePath+"/") {
		return strings.TrimPrefix(importPath, r.ModulePath+"/")
	}
	return ""
}

func (r *repo) publicPackages() []packageInfo {
	if r.Framework {
		allowed := make(map[string]bool)
		for _, path := range manifest.PublicPackages() {
			allowed[path] = true
		}
		var out []packageInfo
		for _, pkg := range r.Packages {
			if allowed[pkg.ImportPath] {
				out = append(out, pkg)
			}
		}
		return out
	}
	var out []packageInfo
	for _, pkg := range r.Packages {
		if isInternalRel(pkg.Rel) {
			continue
		}
		out = append(out, pkg)
	}
	return out
}

func isInternalRel(rel string) bool {
	return rel == "internal" || strings.HasPrefix(rel, "internal/") ||
		strings.Contains(rel, "/internal/") || strings.HasSuffix(rel, "/internal")
}

func isStdlib(importPath string) bool {
	first := importPath
	if idx := strings.IndexByte(first, '/'); idx >= 0 {
		first = first[:idx]
	}
	return !strings.Contains(first, ".")
}

func lastSegment(path string) string {
	if idx := strings.LastIndexByte(path, '/'); idx >= 0 {
		return path[idx+1:]
	}
	return path
}

func internalParent(importPath string) (string, bool) {
	if idx := strings.Index(importPath, "/internal/"); idx >= 0 {
		return importPath[:idx], true
	}
	if strings.HasSuffix(importPath, "/internal") {
		return strings.TrimSuffix(importPath, "/internal"), true
	}
	return "", false
}
