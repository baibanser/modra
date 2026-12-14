package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const maxJSONBody = 1 << 20 // 1 MiB

// BindJSON decodes a strict JSON request body into v.
//
// It requires Content-Type: application/json, rejects unknown fields, limits
// the body to 1 MiB, and rejects trailing JSON values.
func (c *Context) BindJSON(v any) error {
	ct := strings.ToLower(c.r.Header.Get("Content-Type"))
	if !strings.HasPrefix(ct, "application/json") {
		return Errorf(http.StatusUnsupportedMediaType, "unsupported_media_type", "expected Content-Type: application/json")
	}

	body := http.MaxBytesReader(c.w, c.r.Body, maxJSONBody)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return Errorf(http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds %d bytes", maxJSONBody)
		}
		if errors.Is(err, io.EOF) {
			return Errorf(http.StatusBadRequest, "invalid_json", "request body is empty")
		}
		return Errorf(http.StatusBadRequest, "invalid_json", "invalid JSON: %v", err)
	}

	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return Errorf(http.StatusBadRequest, "invalid_json", "multiple JSON values")
		}
		return Errorf(http.StatusBadRequest, "invalid_json", "invalid JSON: %v", err)
	}
	return nil
}
