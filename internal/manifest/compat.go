package manifest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"sort"
)

// APIChange describes one potentially incompatible difference between two API
// snapshots. Breaking reports whether the change violates compatibility rules
// assuming the old symbol was frozen; callers decide whether the effective
// stability allows it.
type APIChange struct {
	ImportPath   string
	Symbol       string
	OldStability string
	NewStability string
	Breaking     bool
	Detail       string
}

// CompareAPI compares base and current API snapshots and returns all
// compatibility-relevant changes in deterministic order. Additive changes
// (new packages, new symbols, new exported struct fields) are not reported.
func CompareAPI(base, current *API) []APIChange {
	basePackages := indexAPI(base)
	currentPackages := indexAPI(current)

	paths := make([]string, 0, len(basePackages))
	for path := range basePackages {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	var changes []APIChange
	for _, path := range paths {
		oldSymbols := basePackages[path]
		newSymbols, ok := currentPackages[path]
		if !ok {
			changes = append(changes, APIChange{
				ImportPath:   path,
				OldStability: packageStabilityOf(oldSymbols),
				Breaking:     true,
				Detail:       "package removed",
			})
			continue
		}

		names := make([]string, 0, len(oldSymbols))
		for name := range oldSymbols {
			names = append(names, name)
		}
		sort.Strings(names)

		for _, name := range names {
			oldSym := oldSymbols[name]
			newSym, ok := newSymbols[name]
			if !ok {
				changes = append(changes, APIChange{
					ImportPath:   path,
					Symbol:       name,
					OldStability: oldSym.Stability,
					Breaking:     true,
					Detail:       "symbol removed",
				})
				continue
			}
			changes = append(changes, compareSymbol(path, oldSym, newSym)...)
		}
	}
	return changes
}

func indexAPI(api *API) map[string]map[string]APISymbol {
	packages := make(map[string]map[string]APISymbol)
	if api == nil {
		return packages
	}
	for _, pkg := range api.Packages {
		symbols := make(map[string]APISymbol, len(pkg.Symbols))
		for _, sym := range pkg.Symbols {
			symbols[sym.Name] = sym
		}
		packages[pkg.Path] = symbols
	}
	return packages
}

func packageStabilityOf(symbols map[string]APISymbol) string {
	for _, sym := range symbols {
		if sym.Stability == "frozen" {
			return "frozen"
		}
	}
	return "provisional"
}

func compareSymbol(path string, oldSym, newSym APISymbol) []APIChange {
	var changes []APIChange
	add := func(detail string) {
		changes = append(changes, APIChange{
			ImportPath:   path,
			Symbol:       oldSym.Name,
			OldStability: oldSym.Stability,
			NewStability: newSym.Stability,
			Breaking:     true,
			Detail:       detail,
		})
	}

	if oldSym.Stability == "frozen" && newSym.Stability == "provisional" {
		add("stability changed from frozen to provisional")
	}
	if oldSym.Kind != newSym.Kind {
		add(fmt.Sprintf("kind changed from %s to %s", oldSym.Kind, newSym.Kind))
		return changes
	}
	if oldSym.Signature == newSym.Signature {
		return changes
	}
	if oldSym.Kind == "interface" || newSym.Kind == "interface" {
		add("interface definition changed")
		return changes
	}
	if oldSym.Kind == "type" {
		if reasons, ok := compareStructSignatures(oldSym.Signature, newSym.Signature); ok {
			for _, reason := range reasons {
				add("struct " + reason)
			}
			return changes
		}
		add("type signature changed")
		return changes
	}
	add("signature changed")
	return changes
}

type structField struct {
	name string
	typ  string
	tag  string
}

func compareStructSignatures(oldSig, newSig string) ([]string, bool) {
	oldInfo, ok := parseStructSignature(oldSig)
	if !ok {
		return nil, false
	}
	newInfo, ok := parseStructSignature(newSig)
	if !ok {
		return nil, false
	}

	var reasons []string
	if oldInfo.typeParams != newInfo.typeParams {
		reasons = append(reasons, "type parameters changed")
	}
	for _, field := range oldInfo.fields {
		next, ok := newInfo.fields[field.name]
		if !ok {
			reasons = append(reasons, "field "+field.name+" removed")
			continue
		}
		if field.typ != next.typ {
			reasons = append(reasons, fmt.Sprintf("field %s type changed from %s to %s", field.name, field.typ, next.typ))
		}
		if field.tag != next.tag {
			reasons = append(reasons, "field "+field.name+" tag changed")
		}
	}
	for _, embedded := range oldInfo.embedded {
		if !containsEmbedded(newInfo.embedded, embedded) {
			reasons = append(reasons, "embedded field "+embedded+" removed")
		}
	}
	for _, embedded := range newInfo.embedded {
		if !containsEmbedded(oldInfo.embedded, embedded) {
			reasons = append(reasons, "embedded field "+embedded+" added")
		}
	}
	return reasons, true
}

type structSignature struct {
	typeParams string
	fields     map[string]structField
	embedded   []string
}

func parseStructSignature(sig string) (*structSignature, bool) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "signature.go", "package p\n"+sig, 0)
	if err != nil || file == nil {
		return nil, false
	}
	var ts *ast.TypeSpec
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE || len(gen.Specs) != 1 {
			continue
		}
		spec, ok := gen.Specs[0].(*ast.TypeSpec)
		if ok {
			ts = spec
			break
		}
	}
	if ts == nil || ts.Assign.IsValid() {
		return nil, false
	}
	structType, ok := ts.Type.(*ast.StructType)
	if !ok || structType.Fields == nil {
		return nil, false
	}

	info := &structSignature{fields: make(map[string]structField)}
	if ts.TypeParams != nil {
		typeParams, err := typeParamsSignature(fset, ts.TypeParams)
		if err != nil {
			return nil, false
		}
		info.typeParams = typeParams
	}
	for _, field := range structType.Fields.List {
		typ, err := nodeString(fset, field.Type)
		if err != nil {
			return nil, false
		}
		tag := ""
		if field.Tag != nil {
			tag = field.Tag.Value
		}
		if len(field.Names) == 0 {
			info.embedded = append(info.embedded, embeddedKey(typ, tag))
			continue
		}
		for _, name := range field.Names {
			if !name.IsExported() {
				continue
			}
			info.fields[name.Name] = structField{name: name.Name, typ: typ, tag: tag}
		}
	}
	return info, true
}

func nodeString(fset *token.FileSet, node ast.Node) (string, error) {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, node); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func typeParamsSignature(fset *token.FileSet, params *ast.FieldList) (string, error) {
	spec := &ast.TypeSpec{
		Name:       ast.NewIdent("T"),
		TypeParams: params,
		Type:       &ast.StructType{Fields: &ast.FieldList{}},
	}
	return nodeString(fset, &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{spec}})
}

func embeddedKey(typ, tag string) string {
	if tag == "" {
		return typ
	}
	return typ + " " + tag
}

func containsEmbedded(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
