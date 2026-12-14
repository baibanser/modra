package web

import "context"

// Validator validates a request payload.
type Validator interface {
	Validate(input any) error
}

// Renderer renders a named template to bytes.
type Renderer interface {
	Render(ctx context.Context, name string, data any) ([]byte, error)
}

// Session is the request session contract.
type Session interface {
	Get(key string) any
	Set(key string, value any)
	Delete(key string)
	ID() string
	Regenerate(ctx context.Context) error
	Destroy(ctx context.Context) error
}
