package web

// Handler is the Modra HTTP handler signature.
type Handler func(*Context) error

// Middleware wraps a Handler.
type Middleware func(Handler) Handler
