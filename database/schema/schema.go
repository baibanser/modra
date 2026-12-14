package schema

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrInvalidIdentifier is returned for unsafe table or column names.
	ErrInvalidIdentifier = errors.New("schema: invalid identifier")

	// ErrInvalidDefinition is returned for unsupported column definitions.
	ErrInvalidDefinition = errors.New("schema: invalid definition")
)

// Create builds a single CREATE TABLE statement.
func Create(table string, fn func(*Blueprint)) (string, error) {
	if fn == nil {
		return "", fmt.Errorf("%w: nil blueprint", ErrInvalidDefinition)
	}
	b := &Blueprint{}
	fn(b)
	if b.err != nil {
		return "", b.err
	}
	if len(b.columns) == 0 {
		return "", fmt.Errorf("%w: table %q has no columns", ErrInvalidDefinition, table)
	}

	quotedTable, err := quoteIdent(table, true)
	if err != nil {
		return "", err
	}

	seen := make(map[string]bool, len(b.columns))
	rendered := make([]string, 0, len(b.columns))
	for _, column := range b.columns {
		if seen[column.name] {
			return "", fmt.Errorf("%w: duplicate column %q", ErrInvalidDefinition, column.name)
		}
		seen[column.name] = true
		sql, err := column.render()
		if err != nil {
			return "", err
		}
		rendered = append(rendered, "    "+sql)
	}
	return "CREATE TABLE " + quotedTable + " (\n" + strings.Join(rendered, ",\n") + "\n)", nil
}

// Drop builds a single DROP TABLE statement.
func Drop(table string) (string, error) {
	quoted, err := quoteIdent(table, true)
	if err != nil {
		return "", err
	}
	return "DROP TABLE " + quoted, nil
}

func quoteIdent(name string, allowSchema bool) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: empty identifier", ErrInvalidIdentifier)
	}
	parts := strings.Split(name, ".")
	if !allowSchema && len(parts) > 1 {
		return "", fmt.Errorf("%w: %q", ErrInvalidIdentifier, name)
	}
	for i, part := range parts {
		if !isSimpleIdent(part) {
			return "", fmt.Errorf("%w: %q", ErrInvalidIdentifier, name)
		}
		parts[i] = `"` + part + `"`
	}
	return strings.Join(parts, "."), nil
}

func isSimpleIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

func defaultValue(v any) (string, error) {
	switch value := v.(type) {
	case string:
		return quoteLiteral(value), nil
	case bool:
		return strconv.FormatBool(value), nil
	case int:
		return strconv.Itoa(value), nil
	case int8:
		return strconv.FormatInt(int64(value), 10), nil
	case int16:
		return strconv.FormatInt(int64(value), 10), nil
	case int32:
		return strconv.FormatInt(int64(value), 10), nil
	case int64:
		return strconv.FormatInt(value, 10), nil
	case uint:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(value), 10), nil
	case uint64:
		return strconv.FormatUint(value, 10), nil
	case float32:
		return strconv.FormatFloat(float64(value), 'g', -1, 32), nil
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64), nil
	case time.Time:
		return quoteLiteral(value.UTC().Format(time.RFC3339Nano)), nil
	default:
		return "", fmt.Errorf("%w: unsupported default %T", ErrInvalidDefinition, v)
	}
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
