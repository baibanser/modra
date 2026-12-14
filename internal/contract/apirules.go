package contract

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"

	"github.com/modra-framework/modra/internal/manifest"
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
			for _, decl := range file.Decls {
				d, ok := decl.(*ast.FuncDecl)
				if !ok || !d.Name.IsExported() {
					continue
				}
				recv := receiverTypeName(d.Recv)
				name := d.Name.Name
				if isRoot && recv == "App" && name == "Run" {
					issues = append(issues, fmt.Sprintf("package %s: App.Run is forbidden; use RunHTTP, RunConsole, or Serve", pkg.ImportPath))
				}
				if (isDatabase || isORM) && recv == "Query" {
					if name == "Where" {
						issues = append(issues, fmt.Sprintf("package %s: Query.Where is forbidden", pkg.ImportPath))
					}
					if isDatabase && name == "Get" {
						issues = append(issues, fmt.Sprintf("package %s: untyped Query.Get is forbidden; use Scan", pkg.ImportPath))
					}
					if name == "OrderBy" {
						checkOrderBy(d, fset, pkg.ImportPath, &issues)
					}
				}
				for _, typeName := range funcTypeStrings(d.Type, fset) {
					if strings.Contains(typeName, "httpx.Context") {
						issues = append(issues, fmt.Sprintf("package %s: %s uses forbidden httpx.Context; use *web.Context", pkg.ImportPath, name))
					}
				}
			}
		}
	}

	if m != nil && m.API != nil {
		if r.Framework {
			expected := manifest.PublicPackages()
			expectedSet := make(map[string]bool, len(expected))
			for _, path := range expected {
				expectedSet[path] = true
			}
			actualSet := make(map[string]bool, len(m.API.Packages))
			for _, pkg := range m.API.Packages {
				actualSet[pkg.Path] = true
				if !expectedSet[pkg.Path] {
					issues = append(issues, fmt.Sprintf("manifest api: package %s is not in the public package allowlist", pkg.Path))
				}
			}
			for _, path := range expected {
				if !actualSet[path] {
					issues = append(issues, fmt.Sprintf("manifest api: missing public package %s", path))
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

func checkOrderBy(d *ast.FuncDecl, fset *token.FileSet, importPath string, issues *[]string) {
	var params []*ast.Field
	if d.Type.Params != nil {
		params = d.Type.Params.List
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

func funcTypeStrings(ft *ast.FuncType, fset *token.FileSet) []string {
	var out []string
	if ft == nil {
		return out
	}
	for _, list := range []*ast.FieldList{ft.Params, ft.Results} {
		if list == nil {
			continue
		}
		for _, field := range list.List {
			if rendered := exprString(fset, field.Type); rendered != "" {
				out = append(out, rendered)
			}
		}
	}
	return out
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
