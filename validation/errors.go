package validation

import (
	"sort"
	"strings"
)

// Errors is a field-level validation error.
type Errors struct {
	Fields map[string][]string
}

// Error implements error.
func (e *Errors) Error() string {
	if e == nil || len(e.Fields) == 0 {
		return "validation failed"
	}
	keys := make([]string, 0, len(e.Fields))
	for key := range e.Fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString("validation failed:")
	for _, key := range keys {
		b.WriteString(" ")
		b.WriteString(key)
		b.WriteString(": ")
		b.WriteString(strings.Join(e.Fields[key], "; "))
	}
	return b.String()
}

// Has reports whether field has an error.
func (e *Errors) Has(field string) bool {
	if e == nil {
		return false
	}
	return len(e.Fields[field]) > 0
}

// ValidationErrors returns the field map for the HTTP layer.
func (e *Errors) ValidationErrors() map[string][]string {
	if e == nil {
		return nil
	}
	return e.Fields
}
