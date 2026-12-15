package orm

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/baibanser/modra/database"
)

func (q *Query[T]) preload(ctx context.Context, items []T) error {
	if len(q.preloads) == 0 || len(items) == 0 {
		return nil
	}
	owners := reflect.ValueOf(&items).Elem()
	for _, name := range q.preloads {
		rel, ok := q.meta.relations[name]
		if !ok {
			return fmt.Errorf("%w: %s", ErrUnknownRelation, name)
		}
		if err := loadRelation(ctx, q.exec, q.meta, rel, owners, q.unscoped); err != nil {
			return err
		}
	}
	return nil
}

func loadRelation(ctx context.Context, exec querier, ownerMeta *meta, rel *relation, owners reflect.Value, unscoped bool) error {
	childMeta, err := metaForType(rel.childType)
	if err != nil {
		return err
	}
	switch rel.kind {
	case relHasMany, relHasOne:
		return loadHas(ctx, exec, ownerMeta, childMeta, rel, owners, unscoped)
	case relBelongsTo:
		return loadBelongsTo(ctx, exec, ownerMeta, childMeta, rel, owners, unscoped)
	default:
		return fmt.Errorf("%w: relation %q", ErrUnsupported, rel.name)
	}
}

func loadHas(ctx context.Context, exec querier, ownerMeta, childMeta *meta, rel *relation, owners reflect.Value, unscoped bool) error {
	localPath, ok := ownerMeta.fields[rel.localKey]
	if !ok {
		return fmt.Errorf("%w: local key %q", ErrInvalidModel, rel.localKey)
	}
	foreignPath, ok := childMeta.fields[rel.foreignKey]
	if !ok {
		return fmt.Errorf("%w: foreign key %q", ErrInvalidModel, rel.foreignKey)
	}

	values := make([]any, 0, owners.Len())
	for i := 0; i < owners.Len(); i++ {
		value := fieldValue(owners.Index(i), localPath)
		if normalized, ok := relationValue(value); ok {
			values = append(values, normalized)
		}
	}

	fieldType := owners.Type().Elem().FieldByIndex(rel.fieldIndex).Type
	childSliceType := reflect.SliceOf(rel.childType)
	if rel.kind == relHasMany {
		childSliceType = fieldType
	}
	children, err := loadChildren(ctx, exec, childMeta, rel.table, rel.foreignKey, childSliceType, values, unscoped)
	if err != nil {
		return err
	}

	group := groupBy(children, foreignPath)
	for i := 0; i < owners.Len(); i++ {
		owner := owners.Index(i)
		value := fieldValue(owner, localPath)
		field := owner.FieldByIndex(rel.fieldIndex)
		var matches []reflect.Value
		if key, ok := relationKey(value); ok {
			matches = group[key]
		}

		switch rel.kind {
		case relHasMany:
			slice := reflect.MakeSlice(field.Type(), 0, len(matches))
			for _, match := range matches {
				slice = reflect.Append(slice, match)
			}
			field.Set(slice)
		case relHasOne:
			if len(matches) == 0 {
				field.Set(reflect.Zero(field.Type()))
				continue
			}
			setSingle(field, matches[0])
		}
	}
	return nil
}

func loadBelongsTo(ctx context.Context, exec querier, ownerMeta, childMeta *meta, rel *relation, owners reflect.Value, unscoped bool) error {
	foreignPath, ok := ownerMeta.fields[rel.foreignKey]
	if !ok {
		return fmt.Errorf("%w: foreign key %q", ErrInvalidModel, rel.foreignKey)
	}
	ownerKey := rel.ownerKey
	if ownerKey == "" {
		ownerKey = childMeta.primaryKey
	}
	childPath, ok := childMeta.fields[ownerKey]
	if !ok {
		return fmt.Errorf("%w: owner key %q", ErrInvalidModel, ownerKey)
	}

	values := make([]any, 0, owners.Len())
	for i := 0; i < owners.Len(); i++ {
		value := fieldValue(owners.Index(i), foreignPath)
		if normalized, ok := relationValue(value); ok {
			values = append(values, normalized)
		}
	}

	childSliceType := reflect.SliceOf(rel.childType)
	children, err := loadChildren(ctx, exec, childMeta, rel.table, ownerKey, childSliceType, values, unscoped)
	if err != nil {
		return err
	}
	group := groupBy(children, childPath)

	for i := 0; i < owners.Len(); i++ {
		owner := owners.Index(i)
		value := fieldValue(owner, foreignPath)
		field := owner.FieldByIndex(rel.fieldIndex)
		var matches []reflect.Value
		if key, ok := relationKey(value); ok {
			matches = group[key]
		}
		if len(matches) == 0 {
			field.Set(reflect.Zero(field.Type()))
			continue
		}
		setSingle(field, matches[0])
	}
	return nil
}

func loadChildren(ctx context.Context, exec querier, childMeta *meta, table, keyColumn string, sliceType reflect.Type, values []any, unscoped bool) (reflect.Value, error) {
	if len(values) == 0 {
		return reflect.MakeSlice(sliceType, 0, 0), nil
	}
	query := exec.Table(table).WhereIn(keyColumn, values...)
	if len(childMeta.deletedAt) > 0 && !unscoped {
		query = query.WhereNull(childMeta.deletedCol)
	}
	if childMeta.primaryKey != "" {
		query = query.OrderBy(childMeta.primaryKey, database.Asc)
	}
	dest := reflect.New(sliceType)
	if err := query.Scan(ctx, dest.Interface()); err != nil {
		return reflect.Value{}, fmt.Errorf("orm: load %s: %w", table, err)
	}
	return dest.Elem(), nil
}

func groupBy(children reflect.Value, keyPath []int) map[string][]reflect.Value {
	group := make(map[string][]reflect.Value)
	for i := 0; i < children.Len(); i++ {
		child := children.Index(i)
		value := child
		if child.Kind() == reflect.Pointer {
			if child.IsNil() {
				continue
			}
			value = child.Elem()
		}
		key, ok := relationKey(value.FieldByIndex(keyPath).Interface())
		if !ok {
			continue
		}
		group[key] = append(group[key], child)
	}
	return group
}

func setSingle(field reflect.Value, child reflect.Value) {
	if field.Kind() == reflect.Pointer {
		if child.Kind() == reflect.Pointer {
			field.Set(child)
			return
		}
		ptr := reflect.New(child.Type())
		ptr.Elem().Set(child)
		field.Set(ptr)
		return
	}
	if child.Kind() == reflect.Pointer {
		child = child.Elem()
	}
	field.Set(child)
}

func relationValue(v any) (any, bool) {
	if v == nil {
		return nil, false
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil, false
	}
	return rv.Interface(), true
}

func relationKey(v any) (string, bool) {
	normalized, ok := relationValue(v)
	if !ok {
		return "", false
	}
	rv := reflect.ValueOf(normalized)
	if rv.Type() == timeType {
		t, _ := normalized.(time.Time)
		return "time:" + t.UTC().Format(time.RFC3339Nano), true
	}
	return fmt.Sprint(normalized), true
}
