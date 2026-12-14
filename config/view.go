package config

import "strings"

// View is an immutable nested configuration view.
type View struct {
	data map[string]any
}

// New creates a View over data. A nil data is treated as an empty map.
func New(data map[string]any) *View {
	if data == nil {
		data = make(map[string]any)
	}
	return &View{data: data}
}

// Get resolves a dot-separated key and returns its value.
func (v *View) Get(key string) (any, bool) {
	if v == nil {
		return nil, false
	}
	if key == "" {
		return v.data, true
	}

	var cur any = v.data
	parts := strings.Split(key, ".")
	for _, part := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// Sub returns a nested View at key. Missing keys return an empty View.
func (v *View) Sub(key string) *View {
	raw, ok := v.Get(key)
	if !ok {
		return New(nil)
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return New(nil)
	}
	return &View{data: m}
}

// Map returns a shallow copy of the top-level values.
func (v *View) Map() map[string]any {
	if v == nil {
		return make(map[string]any)
	}
	out := make(map[string]any, len(v.data))
	for k, val := range v.data {
		out[k] = val
	}
	return out
}
