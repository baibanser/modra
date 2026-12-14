package contract

import (
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"sort"
	"strings"
)

// CheckExamples verifies that every public package has at least one valid
// runnable Example (an Example with an Output comment).
func CheckExamples(root string) ([]string, error) {
	r, err := scanRepo(root)
	if err != nil {
		return nil, err
	}
	if len(r.Packages) == 0 {
		return nil, nil
	}

	var issues []string
	for _, pkg := range r.publicPackages() {
		examples, exported, err := examplesForPackage(pkg)
		if err != nil {
			return nil, err
		}
		hasValid := false
		hasRunnable := false
		for _, ex := range examples {
			if !validExampleName(ex.Name, exported) {
				continue
			}
			hasValid = true
			if ex.Output != "" || ex.EmptyOutput {
				hasRunnable = true
				break
			}
		}
		if hasRunnable {
			continue
		}
		if hasValid {
			issues = append(issues, fmt.Sprintf("package %s: Examples have no Output comment and are not executed", pkg.ImportPath))
		} else {
			issues = append(issues, fmt.Sprintf("package %s: missing runnable Example", pkg.ImportPath))
		}
	}
	return issues, nil
}

func examplesForPackage(pkg packageInfo) ([]*doc.Example, map[string]bool, error) {
	fset := token.NewFileSet()
	exported := make(map[string]bool)
	for _, fileName := range pkg.ProductionFiles {
		file, err := parser.ParseFile(fset, fileName, nil, 0)
		if err != nil {
			return nil, nil, fmt.Errorf("contract: parse %s: %w", fileName, err)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() {
					exported[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() {
							exported[s.Name.Name] = true
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if name.IsExported() {
								exported[name.Name] = true
							}
						}
					}
				}
			}
		}
	}

	groups := make(map[string][]*ast.File)
	for _, fileName := range pkg.TestFiles {
		file, err := parser.ParseFile(fset, fileName, nil, parser.ParseComments)
		if err != nil {
			return nil, nil, fmt.Errorf("contract: parse %s: %w", fileName, err)
		}
		groups[file.Name.Name] = append(groups[file.Name.Name], file)
	}
	groupNames := make([]string, 0, len(groups))
	for name := range groups {
		groupNames = append(groupNames, name)
	}
	sort.Strings(groupNames)

	var examples []*doc.Example
	for _, name := range groupNames {
		examples = append(examples, doc.Examples(groups[name]...)...)
	}
	return examples, exported, nil
}

func validExampleName(name string, exported map[string]bool) bool {
	if name == "" {
		return true
	}
	base := name
	if idx := strings.IndexByte(base, '_'); idx >= 0 {
		base = base[:idx]
	}
	return exported[base]
}
