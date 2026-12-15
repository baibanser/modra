package validation

import (
	"fmt"
	"net/mail"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Option configures a Validator.
type Option func(*Validator)

// Validator validates structs using `validate` tags.
type Validator struct {
	cache sync.Map // reflect.Type -> []fieldRule
}

// New creates a Validator.
func New(opts ...Option) *Validator {
	v := &Validator{}
	for _, opt := range opts {
		if opt != nil {
			opt(v)
		}
	}
	return v
}

type fieldRule struct {
	name  string
	index int
	rules []rule
}

type rule struct {
	name  string
	param string
}

// Validate validates input and returns *Errors on failure.
func (v *Validator) Validate(input any) error {
	if input == nil {
		return &Errors{Fields: map[string][]string{"_": {"input is required"}}}
	}
	if v == nil {
		v = New()
	}

	rv := reflect.ValueOf(input)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return &Errors{Fields: map[string][]string{"_": {"input is required"}}}
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return &Errors{Fields: map[string][]string{"_": {"input must be a struct"}}}
	}

	var errs *Errors
	for _, f := range v.fields(rv.Type()) {
		value := rv.Field(f.index)
		for _, r := range f.rules {
			if msg := validateRule(f.name, value, r); msg != "" {
				if errs == nil {
					errs = &Errors{Fields: make(map[string][]string)}
				}
				errs.Fields[f.name] = append(errs.Fields[f.name], msg)
			}
		}
	}
	if errs != nil {
		return errs
	}
	return nil
}

func (v *Validator) fields(t reflect.Type) []fieldRule {
	if cached, ok := v.cache.Load(t); ok {
		return cached.([]fieldRule)
	}

	var out []fieldRule
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		tag := strings.TrimSpace(f.Tag.Get("validate"))
		if tag == "" || tag == "-" {
			continue
		}

		name := f.Tag.Get("json")
		if name == "-" {
			continue
		}
		if idx := strings.IndexByte(name, ','); idx >= 0 {
			name = name[:idx]
		}
		if name == "" {
			name = f.Name
		}

		rules := parseRules(tag)
		if len(rules) == 0 {
			continue
		}
		out = append(out, fieldRule{name: name, index: i, rules: rules})
	}
	v.cache.Store(t, out)
	return out
}

func parseRules(tag string) []rule {
	var out []rule
	for _, part := range strings.Split(tag, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			out = append(out, rule{name: part[:idx], param: part[idx+1:]})
			continue
		}
		// Support `in=admin,user`: a bare token extends the previous in param
		// unless it is itself a known validation rule name.
		if len(out) > 0 && out[len(out)-1].name == "in" && !isKnownRuleName(part) {
			out[len(out)-1].param += "," + part
			continue
		}
		out = append(out, rule{name: part})
	}
	return out
}

func isKnownRuleName(name string) bool {
	switch name {
	case "required", "min", "max", "len", "email", "in":
		return true
	default:
		return false
	}
}

func validateRule(name string, v reflect.Value, r rule) string {
	switch r.name {
	case "required":
		if !required(v) {
			return name + " is required"
		}
	case "min":
		n, err := strconv.Atoi(r.param)
		if err != nil {
			return fmt.Sprintf("%s has invalid min parameter", name)
		}
		value, ok := measure(v)
		if !ok {
			return fmt.Sprintf("%s cannot be measured", name)
		}
		if value < float64(n) {
			return fmt.Sprintf("%s must be at least %d", name, n)
		}
	case "max":
		n, err := strconv.Atoi(r.param)
		if err != nil {
			return fmt.Sprintf("%s has invalid max parameter", name)
		}
		value, ok := measure(v)
		if !ok {
			return fmt.Sprintf("%s cannot be measured", name)
		}
		if value > float64(n) {
			return fmt.Sprintf("%s must be at most %d", name, n)
		}
	case "len":
		n, err := strconv.Atoi(r.param)
		if err != nil {
			return fmt.Sprintf("%s has invalid len parameter", name)
		}
		value, ok := measure(v)
		if !ok {
			return fmt.Sprintf("%s cannot be measured", name)
		}
		if value != float64(n) {
			return fmt.Sprintf("%s must have length %d", name, n)
		}
	case "email":
		if !email(v) {
			return name + " must be a valid email"
		}
	case "in":
		if !inList(v, r.param) {
			return name + " must be one of: " + r.param
		}
	default:
		return fmt.Sprintf("%s has unsupported rule %q", name, r.name)
	}
	return ""
}

func required(v reflect.Value) bool {
	if !v.IsValid() {
		return false
	}
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.String:
		return strings.TrimSpace(v.String()) != ""
	case reflect.Bool:
		return v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return v.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return v.Float() != 0
	case reflect.Slice, reflect.Map, reflect.Array:
		return v.Len() > 0
	case reflect.Struct:
		return !v.IsZero()
	default:
		return !v.IsZero()
	}
}

func measure(v reflect.Value) (float64, bool) {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return 0, false
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.String:
		return float64(utf8.RuneCountInString(v.String())), true
	case reflect.Slice, reflect.Map, reflect.Array:
		return float64(v.Len()), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(v.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(v.Uint()), true
	case reflect.Float32, reflect.Float64:
		return v.Float(), true
	default:
		return 0, false
	}
}

func email(v reflect.Value) bool {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.String {
		return false
	}
	value := strings.TrimSpace(v.String())
	if value == "" || !strings.Contains(value, "@") {
		return false
	}
	addr, err := mail.ParseAddress(value)
	return err == nil && addr.Address == value
}

func inList(v reflect.Value, list string) bool {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.String {
		return false
	}
	value := v.String()
	for _, item := range strings.Split(list, ",") {
		if value == strings.TrimSpace(item) {
			return true
		}
	}
	return false
}
