package database

import (
	"fmt"
	"strings"
)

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

func validateIdent(name string, allowStar bool) error {
	if name == "" {
		return fmt.Errorf("%w: empty identifier", ErrInvalidIdentifier)
	}
	parts := strings.Split(name, ".")
	for i, part := range parts {
		if part == "*" {
			if allowStar && i == len(parts)-1 {
				continue
			}
			return fmt.Errorf("%w: %q", ErrInvalidIdentifier, name)
		}
		if !isSimpleIdent(part) {
			return fmt.Errorf("%w: %q", ErrInvalidIdentifier, name)
		}
	}
	return nil
}

func quoteIdent(name string, allowStar bool) (string, error) {
	if err := validateIdent(name, allowStar); err != nil {
		return "", err
	}
	parts := strings.Split(name, ".")
	for i, part := range parts {
		if part == "*" {
			parts[i] = "*"
			continue
		}
		parts[i] = `"` + part + `"`
	}
	return strings.Join(parts, "."), nil
}
