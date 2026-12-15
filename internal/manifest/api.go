package manifest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ScanAPI extracts exported Go declarations from public packages under root.
// It returns nil when no public Go packages are found.
func ScanAPI(root string) (*API, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("manifest: api root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("manifest: api root %q is not a directory", root)
	}

	var dirs []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if path != root {
			name := d.Name()
			if strings.HasPrefix(name, ".") || skipAPIDir(name) {
				return filepath.SkipDir
			}
		}
		hasGo, err := dirHasGoFiles(path)
		if err != nil {
			return err
		}
		if hasGo {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("manifest: scan api: %w", err)
	}
	if len(dirs) == 0 {
		return nil, nil
	}

	modulePath, err := readModulePath(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	api := &API{Packages: make([]APIPackage, 0, len(dirs))}
	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return nil, fmt.Errorf("manifest: api relative path: %w", err)
		}
		importPath := modulePath
		if rel != "." {
			importPath = modulePath + "/" + filepath.ToSlash(rel)
		}
		pkg, err := parsePublicPackage(fset, dir)
		if err != nil {
			return nil, err
		}
		if pkg == nil {
			continue
		}
		symbols, err := packageSymbols(fset, pkg, importPath)
		if err != nil {
			return nil, fmt.Errorf("manifest: api package %s: %w", importPath, err)
		}
		api.Packages = append(api.Packages, APIPackage{Path: importPath, Symbols: symbols})
	}
	if len(api.Packages) == 0 {
		return nil, nil
	}
	sort.SliceStable(api.Packages, func(i, j int) bool { return api.Packages[i].Path < api.Packages[j].Path })
	return api, nil
}

func skipAPIDir(name string) bool {
	switch name {
	case "internal", "vendor", "testdata", "examples", "spikes", "cmd", "docs", "node_modules":
		return true
	}
	return false
}

func dirHasGoFiles(dir string) (bool, error) {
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
	data, err := os.ReadFile(goModPath) //nolint:gosec // local repository scan target.
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("manifest: api scan requires go.mod in %s", filepath.Dir(goModPath))
		}
		return "", fmt.Errorf("manifest: read go.mod: %w", err)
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
	return "", fmt.Errorf("manifest: go.mod in %s has no module directive", filepath.Dir(goModPath))
}

// ModulePath returns the module path declared by root/go.mod.
func ModulePath(root string) (string, error) {
	return readModulePath(filepath.Join(root, "go.mod"))
}

type parsedPublicPackage struct {
	files     map[string]*ast.File
	fileNames []string
}

func parsePublicPackage(fset *token.FileSet, dir string) (*parsedPublicPackage, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("manifest: parse %s: %w", dir, err)
	}
	byName := make(map[string]*parsedPublicPackage)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("manifest: parse %s: %w", path, err)
		}
		if file.Name.Name == "main" {
			continue
		}
		pkg := byName[file.Name.Name]
		if pkg == nil {
			pkg = &parsedPublicPackage{files: make(map[string]*ast.File)}
			byName[file.Name.Name] = pkg
		}
		pkg.files[name] = file
		pkg.fileNames = append(pkg.fileNames, name)
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, nil
	}
	if len(names) > 1 {
		return nil, fmt.Errorf("manifest: multiple packages in %s: %s", dir, strings.Join(names, ", "))
	}
	pkg := byName[names[0]]
	sort.Strings(pkg.fileNames)
	return pkg, nil
}

func packageSymbols(fset *token.FileSet, pkg *parsedPublicPackage, importPath string) ([]APISymbol, error) {
	stability := stabilityFor(importPath)
	fileNames := append([]string(nil), pkg.fileNames...)
	sort.Strings(fileNames)

	byName := make(map[string]APISymbol)
	add := func(sym APISymbol, file string) error {
		if existing, ok := byName[sym.Name]; ok {
			if existing == sym {
				return nil
			}
			return fmt.Errorf("duplicate symbol %q in %s", sym.Name, filepath.Base(file))
		}
		byName[sym.Name] = sym
		return nil
	}

	for _, fileName := range fileNames {
		file := pkg.files[fileName]
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				if d.Recv == nil {
					sig, err := formatFuncSignature(fset, d)
					if err != nil {
						return nil, err
					}
					if err := add(APISymbol{Name: d.Name.Name, Kind: "func", Signature: sig, Stability: stabilityForSymbol(importPath, d.Name.Name, stability)}, fileName); err != nil {
						return nil, err
					}
					continue
				}
				recv := receiverName(d.Recv)
				if recv == "" || !ast.IsExported(recv) {
					continue
				}
				sig, err := formatFuncSignature(fset, d)
				if err != nil {
					return nil, err
				}
				name := recv + "." + d.Name.Name
				if err := add(APISymbol{Name: name, Kind: "method", Signature: sig, Stability: stabilityForSymbol(importPath, name, stability)}, fileName); err != nil {
					return nil, err
				}
			case *ast.GenDecl:
				switch d.Tok {
				case token.TYPE:
					for _, spec := range d.Specs {
						ts, ok := spec.(*ast.TypeSpec)
						if !ok || !ts.Name.IsExported() {
							continue
						}
						kind := "type"
						if _, ok := ts.Type.(*ast.InterfaceType); ok {
							kind = "interface"
						}
						sig, err := formatTypeSpec(fset, ts)
						if err != nil {
							return nil, err
						}
						if err := add(APISymbol{Name: ts.Name.Name, Kind: kind, Signature: sig, Stability: stabilityForSymbol(importPath, ts.Name.Name, stability)}, fileName); err != nil {
							return nil, err
						}
					}
				case token.CONST, token.VAR:
					kind := "const"
					if d.Tok == token.VAR {
						kind = "var"
					}
					for _, spec := range d.Specs {
						vs, ok := spec.(*ast.ValueSpec)
						if !ok {
							continue
						}
						for _, ident := range vs.Names {
							if !ident.IsExported() {
								continue
							}
							sig, err := formatValueSignature(fset, d.Tok, ident, vs.Type)
							if err != nil {
								return nil, err
							}
							if err := add(APISymbol{Name: ident.Name, Kind: kind, Signature: sig, Stability: stabilityForSymbol(importPath, ident.Name, stability)}, fileName); err != nil {
								return nil, err
							}
						}
					}
				}
			}
		}
	}

	out := make([]APISymbol, 0, len(byName))
	for _, sym := range byName {
		out = append(out, sym)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func receiverName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	expr := recv.List[0].Type
	for {
		switch typed := expr.(type) {
		case *ast.StarExpr:
			expr = typed.X
		case *ast.IndexExpr:
			expr = typed.X
		case *ast.IndexListExpr:
			expr = typed.X
		default:
			if ident, ok := expr.(*ast.Ident); ok {
				return ident.Name
			}
			return ""
		}
	}
}

func formatFuncSignature(fset *token.FileSet, decl *ast.FuncDecl) (string, error) {
	cp := *decl
	cp.Body = nil
	cp.Doc = nil
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, &cp); err != nil {
		return "", fmt.Errorf("format signature: %w", err)
	}
	return buf.String(), nil
}

func formatTypeSpec(fset *token.FileSet, spec *ast.TypeSpec) (string, error) {
	// Keep the complete type definition so field, method, tag, alias and
	// generic changes are visible in the manifest snapshot.
	cp := &ast.TypeSpec{Name: spec.Name, TypeParams: spec.TypeParams, Assign: spec.Assign, Type: spec.Type}
	decl := &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{cp}}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, decl); err != nil {
		return "", fmt.Errorf("format type signature: %w", err)
	}
	return buf.String(), nil
}

func formatValueSignature(fset *token.FileSet, tok token.Token, name *ast.Ident, typ ast.Expr) (string, error) {
	if typ == nil {
		return "", nil
	}
	spec := &ast.ValueSpec{Names: []*ast.Ident{name}, Type: typ}
	decl := &ast.GenDecl{Tok: tok, Specs: []ast.Spec{spec}}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, decl); err != nil {
		return "", fmt.Errorf("format value signature: %w", err)
	}
	return buf.String(), nil
}
