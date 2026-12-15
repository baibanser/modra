package manifest

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var (
	durationType = reflect.TypeOf(time.Duration(0))
	timeType     = reflect.TypeOf(time.Time{})
)

func configSchema(target any) (map[string]ConfigField, error) {
	if target == nil {
		return nil, nil
	}
	v := reflect.ValueOf(target)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return nil, fmt.Errorf("config target must be a non-nil pointer to struct")
	}
	t := v.Type().Elem()
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("config target must point to a struct, got %s", t)
	}
	out := make(map[string]ConfigField)
	if err := walkConfigStruct(t, "", out, make(map[reflect.Type]bool)); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func walkConfigStruct(t reflect.Type, prefix string, out map[string]ConfigField, visiting map[reflect.Type]bool) error {
	if visiting[t] {
		return fmt.Errorf("recursive config type %s", t)
	}
	visiting[t] = true
	defer delete(visiting, t)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		base := f.Type
		for base.Kind() == reflect.Pointer {
			base = base.Elem()
		}
		jsonTag := f.Tag.Get("json")
		jsonName := strings.Split(jsonTag, ",")[0]
		if jsonName == "-" {
			continue
		}
		if f.Anonymous && jsonName == "" && base.Kind() == reflect.Struct && base != timeType {
			if err := walkConfigStruct(base, prefix, out, visiting); err != nil {
				return err
			}
			continue
		}
		name := jsonName
		if name == "" {
			name = f.Name
		}
		key := name
		if prefix != "" {
			key = prefix + "." + name
		}
		if base.Kind() == reflect.Struct && base != timeType {
			if err := walkConfigStruct(base, key, out, visiting); err != nil {
				return err
			}
			continue
		}
		typ, err := configType(base)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if _, exists := out[key]; exists {
			return fmt.Errorf("duplicate config key %q", key)
		}
		field := ConfigField{Type: typ}
		if hasTagOption(f.Tag.Get("validate"), "required") {
			field.Required = true
		}
		opts := parseConfigTag(f.Tag.Get("modra"))
		field.Secret = opts["secret"] == "true"
		if raw, ok := opts["default"]; ok && !field.Secret {
			def, err := parseConfigDefault(raw, typ)
			if err != nil {
				return fmt.Errorf("%s default: %w", key, err)
			}
			field.Default = def
		}
		out[key] = field
	}
	return nil
}

func configType(t reflect.Type) (string, error) {
	if t == durationType {
		return "duration", nil
	}
	if t == timeType {
		return "string", nil
	}
	switch t.Kind() {
	case reflect.String:
		return "string", nil
	case reflect.Bool:
		return "bool", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32:
		return "int", nil
	case reflect.Int64:
		return "int64", nil
	case reflect.Float32, reflect.Float64:
		return "float64", nil
	case reflect.Slice:
		switch t.Elem().Kind() {
		case reflect.String:
			return "string[]", nil
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return "int[]", nil
		default:
			return "object", nil
		}
	case reflect.Map, reflect.Struct:
		return "object", nil
	default:
		return "", fmt.Errorf("unsupported config type %s", t)
	}
}

func parseConfigDefault(raw, typ string) (any, error) {
	switch typ {
	case "string":
		if strings.HasPrefix(raw, `"`) {
			var s string
			if err := json.Unmarshal([]byte(raw), &s); err != nil {
				return nil, err
			}
			return s, nil
		}
		return raw, nil
	case "duration":
		if _, err := time.ParseDuration(raw); err != nil {
			return nil, err
		}
		return raw, nil
	case "bool":
		return strconv.ParseBool(raw)
	case "int":
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, err
		}
		return int(v), nil
	case "int64":
		return strconv.ParseInt(raw, 10, 64)
	case "float64":
		return strconv.ParseFloat(raw, 64)
	case "string[]":
		var v []string
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		return v, nil
	case "int[]":
		var v []int
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		return v, nil
	default:
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		return v, nil
	}
}

func hasTagOption(tag, option string) bool {
	for _, part := range strings.Split(tag, ",") {
		if strings.TrimSpace(part) == option {
			return true
		}
	}
	return false
}

func parseConfigTag(tag string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(tag, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			out[strings.TrimSpace(part[:idx])] = strings.TrimSpace(part[idx+1:])
			continue
		}
		out[part] = "true"
	}
	return out
}
