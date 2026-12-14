package config

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrKeyNotFound is returned when a key is missing.
var ErrKeyNotFound = errors.New("config: key not found")

// Get resolves a key and converts it to T. Type assertions are tried first;
// otherwise the value goes through a JSON round-trip.
func Get[T any](v *View, key string) (T, error) {
	var zero T

	raw, ok := v.Get(key)
	if !ok {
		return zero, fmt.Errorf("%w: %s", ErrKeyNotFound, key)
	}

	if t, ok := raw.(T); ok {
		return t, nil
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return zero, fmt.Errorf("config: encode %s: %w", key, err)
	}
	if err := json.Unmarshal(b, &zero); err != nil {
		return zero, fmt.Errorf("config: key %s cannot be converted to %T: %w", key, zero, err)
	}
	return zero, nil
}

// MustGet behaves like Get but panics on error.
func MustGet[T any](v *View, key string) T {
	value, err := Get[T](v, key)
	if err != nil {
		panic(err)
	}
	return value
}
