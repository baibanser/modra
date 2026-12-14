package config

import (
	"errors"
	"fmt"
)

// ErrKeyNotAllowed is returned when a module config uses a key outside the
// whitelist.
var ErrKeyNotAllowed = errors.New("config: key not allowed")

// allowedModuleRoots mirrors ADR-005. Module-owned values live under "module".
var allowedModuleRoots = map[string]bool{
	"module":     true,
	"pagination": true,
	"upload":     true,
	"view":       true,
	"lang":       true,
	"log":        true,
	"cache":      true,
	"features":   true,
	"middleware": true,
}

// ValidateModuleSection checks that a module config section only uses
// whitelisted root keys. Global infrastructure keys such as database or
// session are rejected.
func ValidateModuleSection(v *View) error {
	if v == nil {
		return nil
	}
	for key := range v.data {
		if !allowedModuleRoots[key] {
			return fmt.Errorf("%w: %s", ErrKeyNotAllowed, key)
		}
	}
	return nil
}
