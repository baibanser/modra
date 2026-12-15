package orm

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode"
)

type relationKind string

const (
	relHasMany   relationKind = "hasMany"
	relHasOne    relationKind = "hasOne"
	relBelongsTo relationKind = "belongsTo"
)

type relation struct {
	name       string
	kind       relationKind
	table      string
	foreignKey string
	localKey   string
	ownerKey   string
	fieldIndex []int
	childType  reflect.Type
}

type meta struct {
	table      string
	primaryKey string
	pkIndex    []int
	columns    []string
	fields     map[string][]int // column -> field path
	createdAt  []int
	updatedAt  []int
	updatedCol string
	deletedAt  []int
	deletedCol string
	relations  map[string]*relation
}

type metaResult struct {
	meta *meta
	err  error
}

var metaCache sync.Map // reflect.Type -> metaResult

var timeType = reflect.TypeOf(time.Time{})

func metaFor[T any]() (*meta, error) {
	t := reflect.TypeOf((*T)(nil)).Elem()
	return metaForType(t)
}

func metaForType(t reflect.Type) (*meta, error) {
	if cached, ok := metaCache.Load(t); ok {
		r := cached.(metaResult)
		return r.meta, r.err
	}
	m, err := deriveMeta(t)
	metaCache.Store(t, metaResult{meta: m, err: err})
	return m, err
}

func deriveMeta(t reflect.Type) (*meta, error) {
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: %s must be a struct", ErrInvalidModel, t)
	}

	m := &meta{
		primaryKey: "id",
		fields:     make(map[string][]int),
		relations:  make(map[string]*relation),
	}
	if name := tableName(t); name != "" {
		m.table = name
	} else {
		m.table = snake(t.Name())
	}
	if m.table == "" {
		return nil, fmt.Errorf("%w: %s has no table name", ErrInvalidModel, t)
	}

	b := &metaBuilder{meta: m, root: t}
	if err := b.walk(t, nil); err != nil {
		return nil, err
	}

	if _, ok := m.fields[m.primaryKey]; !ok {
		if idx, ok := m.fields["id"]; ok {
			m.primaryKey = "id"
			m.pkIndex = idx
		} else {
			return nil, fmt.Errorf("%w: %s has no primary key", ErrInvalidModel, t)
		}
	} else {
		m.pkIndex = m.fields[m.primaryKey]
	}

	for name, rel := range m.relations {
		switch rel.kind {
		case relHasMany, relHasOne:
			if rel.localKey == "" {
				rel.localKey = m.primaryKey
			}
			if _, ok := m.fields[rel.localKey]; !ok {
				return nil, fmt.Errorf("%w: relation %s localKey %q not found", ErrInvalidModel, name, rel.localKey)
			}
		case relBelongsTo:
			if _, ok := m.fields[rel.foreignKey]; !ok {
				return nil, fmt.Errorf("%w: relation %s foreignKey %q not found", ErrInvalidModel, name, rel.foreignKey)
			}
		}
	}
	return m, nil
}

type metaBuilder struct {
	meta *meta
	root reflect.Type
}

func (b *metaBuilder) walk(t reflect.Type, prefix []int) error {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		path := appendPath(prefix, i)
		opts := parseORMTag(f.Tag.Get("orm"))

		if kind := relationKindFromOptions(opts); kind != "" {
			rel, err := b.relation(f, path, kind, opts)
			if err != nil {
				return err
			}
			b.meta.relations[f.Name] = rel
			continue
		}
		if unknownORMOption(opts) {
			return fmt.Errorf("%w: %s.%s has unknown orm option", ErrInvalidModel, b.root, f.Name)
		}

		if f.Anonymous && f.Type.Kind() == reflect.Struct && f.Type != timeType {
			if err := b.walk(f.Type, path); err != nil {
				return err
			}
			continue
		}

		col := f.Tag.Get("db")
		if col == "-" {
			continue
		}
		if idx := strings.IndexByte(col, ','); idx >= 0 {
			col = col[:idx]
		}
		col = strings.TrimSpace(col)
		if col == "" {
			col = snake(f.Name)
		}
		if col == "" {
			continue
		}

		if opts["primaryKey"] == "true" {
			b.meta.primaryKey = col
			b.meta.pkIndex = path
			b.meta.fields[col] = path
			continue
		}
		if opts["createdAt"] == "true" {
			if f.Type != timeType {
				return fmt.Errorf("%w: %s.%s must be time.Time", ErrInvalidModel, b.root, f.Name)
			}
			b.meta.createdAt = path
		}
		if opts["updatedAt"] == "true" {
			if f.Type != timeType {
				return fmt.Errorf("%w: %s.%s must be time.Time", ErrInvalidModel, b.root, f.Name)
			}
			b.meta.updatedAt = path
			b.meta.updatedCol = col
		}
		if opts["deletedAt"] == "true" {
			if f.Type != timeType && f.Type != reflect.PointerTo(timeType) {
				return fmt.Errorf("%w: %s.%s must be time.Time or *time.Time", ErrInvalidModel, b.root, f.Name)
			}
			b.meta.deletedAt = path
			b.meta.deletedCol = col
		}

		b.meta.columns = append(b.meta.columns, col)
		b.meta.fields[col] = path
	}
	return nil
}

func (b *metaBuilder) relation(f reflect.StructField, path []int, kind relationKind, opts map[string]string) (*relation, error) {
	rel := &relation{
		name:       f.Name,
		kind:       relationKind(kind),
		table:      opts["table"],
		foreignKey: opts["foreignKey"],
		localKey:   opts["localKey"],
		ownerKey:   opts["ownerKey"],
		fieldIndex: path,
	}

	switch rel.kind {
	case relHasMany:
		if f.Type.Kind() != reflect.Slice {
			return nil, fmt.Errorf("%w: %s.%s must be a slice", ErrInvalidModel, b.root, f.Name)
		}
		rel.childType = f.Type.Elem()
	case relHasOne, relBelongsTo:
		rel.childType = f.Type
	default:
		return nil, fmt.Errorf("%w: %s.%s has unknown relation %q", ErrInvalidModel, b.root, f.Name, kind)
	}
	if rel.childType.Kind() == reflect.Pointer {
		rel.childType = rel.childType.Elem()
	}
	if rel.childType.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: %s.%s relation child must be a struct", ErrInvalidModel, b.root, f.Name)
	}
	if rel.table == "" {
		if name := tableName(rel.childType); name != "" {
			rel.table = name
		} else {
			rel.table = snake(rel.childType.Name())
		}
	}
	if rel.table == "" {
		return nil, fmt.Errorf("%w: %s.%s relation has no table", ErrInvalidModel, b.root, f.Name)
	}

	switch rel.kind {
	case relHasMany, relHasOne:
		if rel.foreignKey == "" {
			return nil, fmt.Errorf("%w: %s.%s relation needs foreignKey", ErrInvalidModel, b.root, f.Name)
		}
	case relBelongsTo:
		if rel.foreignKey == "" {
			return nil, fmt.Errorf("%w: %s.%s relation needs foreignKey", ErrInvalidModel, b.root, f.Name)
		}
	}
	return rel, nil
}

func tableName(t reflect.Type) string {
	if t.Kind() != reflect.Struct {
		return ""
	}
	ptr := reflect.New(t).Interface()
	if named, ok := ptr.(interface{ TableName() string }); ok {
		return named.TableName()
	}
	return ""
}

func parseORMTag(tag string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(tag, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			key := strings.TrimSpace(part[:idx])
			value := strings.TrimSpace(part[idx+1:])
			out[key] = value
			continue
		}
		out[part] = "true"
	}
	return out
}

func relationKindFromOptions(opts map[string]string) relationKind {
	if kind := opts["relation"]; kind != "" {
		return relationKind(kind)
	}
	for _, kind := range []relationKind{relHasMany, relHasOne, relBelongsTo} {
		if opts[string(kind)] == "true" {
			return kind
		}
	}
	return ""
}

var knownORMOptions = map[string]bool{
	"relation":   true,
	"table":      true,
	"foreignKey": true,
	"localKey":   true,
	"ownerKey":   true,
	"primaryKey": true,
	"createdAt":  true,
	"updatedAt":  true,
	"deletedAt":  true,
}

func unknownORMOption(opts map[string]string) bool {
	for key := range opts {
		if !knownORMOptions[key] {
			return true
		}
	}
	return false
}

func snake(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := runes[i-1]
				nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || nextLower {
					b.WriteByte('_')
				}
			}
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func appendPath(prefix []int, i int) []int {
	out := make([]int, len(prefix)+1)
	copy(out, prefix)
	out[len(prefix)] = i
	return out
}
