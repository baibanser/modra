package contract

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"strings"

	"github.com/baibanser/modra/internal/manifest"
)

// CheckAPIRules validates forbidden package/API names and manifest stability
// consistency against the current source tree.
func CheckAPIRules(root string, m *manifest.Manifest) ([]string, error) {
	r, err := scanRepo(root)
	if err != nil {
		return nil, err
	}
	if len(r.Packages) == 0 {
		return nil, nil
	}

	var issues []string
	for _, pkg := range r.Packages {
		if forbiddenPackageNames[pkg.Name] {
			issues = append(issues, fmt.Sprintf("package %s: forbidden package name %q", pkg.ImportPath, pkg.Name))
		}
	}

	fset := token.NewFileSet()
	for _, pkg := range r.publicPackages() {
		isRoot := pkg.ImportPath == r.ModulePath
		isDatabase := pkg.Rel == "database" || lastSegment(pkg.Rel) == "database"
		isORM := pkg.Rel == "orm" || lastSegment(pkg.Rel) == "orm"
		for _, fileName := range pkg.ProductionFiles {
			file, err := parser.ParseFile(fset, fileName, nil, 0)
			if err != nil {
				return nil, fmt.Errorf("contract: parse %s: %w", fileName, err)
			}
			aliases := importAliases(file)
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if !d.Name.IsExported() {
						continue
					}
					recv := receiverTypeName(d.Recv)
					name := d.Name.Name
					if isRoot && recv == "App" && name == "Run" {
						issues = append(issues, fmt.Sprintf("package %s: App.Run is forbidden; use RunHTTP or RunConsole", pkg.ImportPath))
					}
					if (isDatabase || isORM) && recv == "Query" {
						if name == "Where" {
							issues = append(issues, fmt.Sprintf("package %s: Query.Where is forbidden", pkg.ImportPath))
						}
						if isDatabase && name == "Get" {
							issues = append(issues, fmt.Sprintf("package %s: untyped Query.Get is forbidden; use Scan", pkg.ImportPath))
						}
						if name == "OrderBy" {
							checkOrderByType(d.Type, fset, pkg.ImportPath, &issues)
						}
					}
					if usesForbiddenHTTPX(d.Type, aliases) {
						issues = append(issues, fmt.Sprintf("package %s: %s uses forbidden httpx.Context; use *web.Context", pkg.ImportPath, name))
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if !s.Name.IsExported() {
								continue
							}
							if (isDatabase || isORM) && s.Name.Name == "Query" {
								if iface, ok := s.Type.(*ast.InterfaceType); ok {
									checkQueryInterface(iface, fset, pkg.ImportPath, isDatabase, &issues)
								}
							}
							if usesForbiddenHTTPX(s.Type, aliases) {
								issues = append(issues, fmt.Sprintf("package %s: type %s uses forbidden httpx.Context; use *web.Context", pkg.ImportPath, s.Name.Name))
							}
						case *ast.ValueSpec:
							for _, name := range s.Names {
								if !name.IsExported() {
									continue
								}
								if usesForbiddenHTTPX(s.Type, aliases) {
									issues = append(issues, fmt.Sprintf("package %s: %s uses forbidden httpx.Context; use *web.Context", pkg.ImportPath, name.Name))
								}
							}
						}
					}
				}
			}
		}
	}

	if m != nil && m.API != nil {
		if r.Framework {
			expected := manifest.PublicPackages()
			expectedSet := make(map[string]bool, len(expected))
			for _, p := range expected {
				expectedSet[p] = true
			}
			actualSet := make(map[string]bool, len(m.API.Packages))
			for _, pkg := range m.API.Packages {
				actualSet[pkg.Path] = true
				if !expectedSet[pkg.Path] {
					issues = append(issues, fmt.Sprintf("manifest api: package %s is not in the public package allowlist", pkg.Path))
				}
			}
			for _, p := range expected {
				if !actualSet[p] {
					issues = append(issues, fmt.Sprintf("manifest api: missing public package %s", p))
				}
			}
		}
		for _, pkg := range m.API.Packages {
			for _, sym := range pkg.Symbols {
				want := manifest.StabilityFor(pkg.Path, sym.Name)
				if sym.Stability != want {
					issues = append(issues, fmt.Sprintf("manifest api: %s %s stability %q, want %q", pkg.Path, sym.Name, sym.Stability, want))
				}
			}
		}
	}
	return issues, nil
}

func importAliases(file *ast.File) map[string]string {
	out := make(map[string]string)
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "." || imp.Name.Name == "_" {
				continue
			}
			out[imp.Name.Name] = importPath
			continue
		}
		out[path.Base(importPath)] = importPath
	}
	return out
}

func usesForbiddenHTTPX(node ast.Node, aliases map[string]string) bool {
	if node == nil {
		return false
	}
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil || found {
			return false
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Context" {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if ident.Name == "httpx" {
			found = true
			return false
		}
		if importPath, ok := aliases[ident.Name]; ok && (importPath == "httpx" || strings.HasSuffix(importPath, "/httpx")) {
			found = true
			return false
		}
		return true
	})
	return found
}

func checkQueryInterface(iface *ast.InterfaceType, fset *token.FileSet, importPath string, isDatabase bool, issues *[]string) {
	if iface.Methods == nil {
		return
	}
	for _, field := range iface.Methods.List {
		ft, ok := field.Type.(*ast.FuncType)
		if !ok {
			continue
		}
		for _, name := range field.Names {
			if !name.IsExported() {
				continue
			}
			switch name.Name {
			case "Where":
				*issues = append(*issues, fmt.Sprintf("package %s: Query.Where is forbidden", importPath))
			case "Get":
				if isDatabase {
					*issues = append(*issues, fmt.Sprintf("package %s: untyped Query.Get is forbidden; use Scan", importPath))
				}
			case "OrderBy":
				checkOrderByType(ft, fset, importPath, issues)
			}
		}
	}
}

func checkOrderByType(ft *ast.FuncType, fset *token.FileSet, importPath string, issues *[]string) {
	var params []*ast.Field
	if ft != nil && ft.Params != nil {
		params = ft.Params.List
	}
	if len(params) != 2 {
		*issues = append(*issues, fmt.Sprintf("package %s: Query.OrderBy must accept (column string, dir Direction)", importPath))
		return
	}
	first := exprString(fset, params[0].Type)
	second := exprString(fset, params[1].Type)
	if first != "string" || (second != "Direction" && !strings.HasSuffix(second, ".Direction")) {
		*issues = append(*issues, fmt.Sprintf("package %s: Query.OrderBy must accept (column string, dir Direction)", importPath))
	}
}

func receiverTypeName(recv *ast.FieldList) string {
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

func exprString(fset *token.FileSet, expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, expr); err != nil {
		return ""
	}
	return buf.String()
}
