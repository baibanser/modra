package database

import (
	"fmt"
	"reflect"
	"strings"
)

func scanRows(rows Rows, dest any) error {
	rv := reflect.ValueOf(dest)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("database: Scan dest must be a non-nil pointer to slice")
	}
	slice := rv.Elem()
	if slice.Kind() != reflect.Slice {
		return fmt.Errorf("database: Scan dest must point to a slice")
	}

	elemType := slice.Type().Elem()
	result := reflect.MakeSlice(slice.Type(), 0, 0)

	for rows.Next() {
		value, err := scanValue(rows, elemType)
		if err != nil {
			return err
		}
		result = reflect.Append(result, value)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	slice.Set(result)
	return nil
}

func scanValue(rows Rows, elemType reflect.Type) (reflect.Value, error) {
	if elemType.Kind() == reflect.Pointer {
		inner := elemType.Elem()
		if inner.Kind() != reflect.Struct {
			return reflect.Value{}, fmt.Errorf("database: unsupported slice element %s", elemType)
		}
		v := reflect.New(inner)
		if err := scanStruct(rows, v.Elem()); err != nil {
			return reflect.Value{}, err
		}
		return v, nil
	}

	switch elemType.Kind() {
	case reflect.Struct:
		v := reflect.New(elemType).Elem()
		if err := scanStruct(rows, v); err != nil {
			return reflect.Value{}, err
		}
		return v, nil
	case reflect.Map:
		if elemType.Key().Kind() != reflect.String || elemType.Elem().Kind() != reflect.Interface {
			return reflect.Value{}, fmt.Errorf("database: unsupported map type %s", elemType)
		}
		values, err := rows.Values()
		if err != nil {
			return reflect.Value{}, err
		}
		m := reflect.MakeMapWithSize(elemType, len(values))
		for i, col := range rows.Columns() {
			value := reflect.ValueOf(values[i])
			if !value.IsValid() {
				value = reflect.Zero(elemType.Elem())
			}
			m.SetMapIndex(reflect.ValueOf(col), value)
		}
		return m, nil
	default:
		return reflect.Value{}, fmt.Errorf("database: unsupported slice element %s", elemType)
	}
}

func scanOne(rows Rows, dest any) error {
	rv := reflect.ValueOf(dest)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("database: First dest must be a non-nil pointer")
	}
	elem := rv.Elem()

	if elem.Kind() == reflect.Pointer {
		if elem.Type().Elem().Kind() != reflect.Struct {
			return fmt.Errorf("database: unsupported First dest %s", elem.Type())
		}
		v := reflect.New(elem.Type().Elem())
		if err := scanStruct(rows, v.Elem()); err != nil {
			return err
		}
		elem.Set(v)
		return nil
	}

	switch elem.Kind() {
	case reflect.Struct:
		return scanStruct(rows, elem)
	case reflect.Map:
		if elem.Type().Key().Kind() != reflect.String || elem.Type().Elem().Kind() != reflect.Interface {
			return fmt.Errorf("database: unsupported map dest %s", elem.Type())
		}
		values, err := rows.Values()
		if err != nil {
			return err
		}
		m := reflect.MakeMapWithSize(elem.Type(), len(values))
		for i, col := range rows.Columns() {
			value := reflect.ValueOf(values[i])
			if !value.IsValid() {
				value = reflect.Zero(elem.Type().Elem())
			}
			m.SetMapIndex(reflect.ValueOf(col), value)
		}
		elem.Set(m)
		return nil
	default:
		return fmt.Errorf("database: unsupported First dest %s", elem.Type())
	}
}

func scanStruct(rows Rows, v reflect.Value) error {
	fields := structFields(v.Type())
	columns := rows.Columns()
	ptrs := make([]any, len(columns))

	for i, col := range columns {
		if idx, ok := fields[strings.ToLower(col)]; ok {
			field := v.FieldByIndex(idx)
			if field.CanAddr() && field.CanSet() {
				ptrs[i] = field.Addr().Interface()
				continue
			}
		}
		var discard any
		ptrs[i] = &discard
	}
	return rows.Scan(ptrs...)
}

func structFields(t reflect.Type) map[string][]int {
	fields := make(map[string][]int)
	if t.Kind() != reflect.Struct {
		return fields
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		tag := f.Tag.Get("db")
		if tag == "-" {
			continue
		}
		if tag == "" {
			tag = f.Name
		}
		if idx := strings.IndexByte(tag, ','); idx >= 0 {
			tag = tag[:idx]
		}
		tag = strings.TrimSpace(tag)

		// Embedded struct without an explicit column name: recurse into its
		// fields so models can compose base structs.
		if f.Anonymous && (tag == f.Name || tag == "") && f.Type.Kind() == reflect.Struct {
			for key, path := range structFields(f.Type) {
				if _, exists := fields[key]; !exists {
					fields[key] = append([]int{i}, path...)
				}
			}
			continue
		}

		if tag == "" {
			continue
		}
		fields[strings.ToLower(tag)] = []int{i}
		fields[strings.ToLower(f.Name)] = []int{i}
	}
	return fields
}
