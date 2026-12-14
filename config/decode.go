package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Decode decodes the View into target using JSON. Unknown fields are rejected
// when target is a struct.
func Decode(v *View, target any) error {
	if target == nil {
		return errors.New("config: decode target must be non-nil")
	}
	if v == nil {
		v = New(nil)
	}

	b, err := json.Marshal(v.data)
	if err != nil {
		return fmt.Errorf("config: encode data: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return fmt.Errorf("config: decode: %w", err)
	}
	return nil
}
