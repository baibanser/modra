package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// RouteInfo is the route metadata attached to a request by the router.
type RouteInfo struct {
	Module string
	Name   string
	Params map[string]string
}

// Context wraps the HTTP request and response for a single request.
type Context struct {
	w http.ResponseWriter
	r *http.Request

	params    map[string]string
	module    string
	routeName string
	requestID string
	validator Validator
	renderer  Renderer
	session   Session
	values    map[string]any
	wrote     bool
}

// ContextOption configures a request Context.
type ContextOption func(*Context)

// WithValidator sets the request validator.
func WithValidator(v Validator) ContextOption {
	return func(c *Context) { c.validator = v }
}

// WithRenderer sets the request renderer.
func WithRenderer(r Renderer) ContextOption {
	return func(c *Context) { c.renderer = r }
}

// NewContext creates a request Context. It is called by the App; handlers
// normally receive the Context rather than constructing one.
func NewContext(w http.ResponseWriter, r *http.Request, opts ...ContextOption) *Context {
	c := &Context{
		w:      w,
		r:      r,
		params: make(map[string]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Context returns the standard request context.
func (c *Context) Context() context.Context { return c.r.Context() }

// SetContext replaces the request context. Middleware use it to attach
// request-scoped data such as trace spans before calling the next handler.
func (c *Context) SetContext(ctx context.Context) {
	if ctx != nil && c.r != nil {
		c.r = c.r.WithContext(ctx)
	}
}

// Request returns the underlying HTTP request.
func (c *Context) Request() *http.Request { return c.r }

// Response returns the underlying response writer.
func (c *Context) Response() http.ResponseWriter { return c.w }

// Param returns a route path parameter.
func (c *Context) Param(name string) string { return c.params[name] }

// Query returns a query string value.
func (c *Context) Query(name string) string { return c.r.URL.Query().Get(name) }

// Header returns a request header value.
func (c *Context) Header(name string) string { return c.r.Header.Get(name) }

// SetHeader sets a response header. It must be called before the response is written.
func (c *Context) SetHeader(key, value string) { c.w.Header().Set(key, value) }

// Cookie returns a request cookie.
func (c *Context) Cookie(name string) (*http.Cookie, error) { return c.r.Cookie(name) }

// SetCookie writes a response cookie.
func (c *Context) SetCookie(cookie *http.Cookie) { http.SetCookie(c.w, cookie) }

// Validate validates v with the injected Validator.
func (c *Context) Validate(v any) error {
	if c.validator == nil {
		return Errorf(http.StatusInternalServerError, "internal", "validator not configured")
	}
	return c.validator.Validate(v)
}

// Session returns the request session, or nil when session middleware is not
// enabled.
func (c *Context) Session() Session { return c.session }

// SetSession attaches the request session. It is called by session middleware.
func (c *Context) SetSession(s Session) { c.session = s }

// SetValue attaches a request-scoped value. Middleware and handlers use it to
// share state such as the authenticated user. Empty keys are ignored.
func (c *Context) SetValue(key string, value any) {
	if key == "" {
		return
	}
	if c.values == nil {
		c.values = make(map[string]any)
	}
	c.values[key] = value
}

// Value returns a request-scoped value, or nil when it is not set.
func (c *Context) Value(key string) any {
	if c.values == nil {
		return nil
	}
	return c.values[key]
}

// SetResponse replaces the response writer. It is used by session middleware.
func (c *Context) SetResponse(w http.ResponseWriter) {
	if w != nil {
		c.w = w
	}
}

// Module returns the current module name, or "" if no route matched.
func (c *Context) Module() string { return c.module }

// RouteName returns the matched route name, or "" if no route matched.
func (c *Context) RouteName() string { return c.routeName }

// RequestID returns the request ID set by the RequestID middleware.
func (c *Context) RequestID() string { return c.requestID }

// SetRouteInfo attaches route metadata. It is called by the router.
func (c *Context) SetRouteInfo(info RouteInfo) {
	c.module = info.Module
	c.routeName = info.Name
	if len(info.Params) == 0 {
		c.params = make(map[string]string)
		return
	}
	params := make(map[string]string, len(info.Params))
	for k, v := range info.Params {
		params[k] = v
	}
	c.params = params
}

func (c *Context) wroteAlready() bool { return c.wrote }

// JSON writes v as JSON with the given status.
func (c *Context) JSON(status int, v any) error {
	if c.wrote {
		return errors.New("web: response already written")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("web: marshal json: %w", err)
	}
	c.SetHeader("Content-Type", "application/json; charset=utf-8")
	c.w.WriteHeader(status)
	c.wrote = true
	_, err = c.w.Write(b)
	return err
}

// String writes s as plain text with the given status.
func (c *Context) String(status int, s string) error {
	if c.wrote {
		return errors.New("web: response already written")
	}
	c.SetHeader("Content-Type", "text/plain; charset=utf-8")
	c.w.WriteHeader(status)
	c.wrote = true
	_, err := io.WriteString(c.w, s)
	return err
}

// NoContent writes a response with no body.
func (c *Context) NoContent(status int) error {
	if c.wrote {
		return errors.New("web: response already written")
	}
	c.w.WriteHeader(status)
	c.wrote = true
	return nil
}

// HTML renders name with the injected Renderer and writes it as text/html.
func (c *Context) HTML(status int, name string, data any) error {
	if c.wrote {
		return errors.New("web: response already written")
	}
	if c.renderer == nil {
		return Errorf(http.StatusInternalServerError, "internal", "renderer not configured")
	}
	b, err := c.renderer.Render(c.Context(), name, data)
	if err != nil {
		return fmt.Errorf("web: render %q: %w", name, err)
	}
	c.SetHeader("Content-Type", "text/html; charset=utf-8")
	c.w.WriteHeader(status)
	c.wrote = true
	_, err = c.w.Write(b)
	return err
}

// Redirect writes a redirect response.
func (c *Context) Redirect(status int, url string) error {
	if c.wrote {
		return errors.New("web: response already written")
	}
	c.SetHeader("Location", url)
	c.w.WriteHeader(status)
	c.wrote = true
	return nil
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code      string              `json:"code"`
	Message   string              `json:"message"`
	Fields    map[string][]string `json:"fields,omitempty"`
	RequestID string              `json:"request_id,omitempty"`
}

func (c *Context) writeError(e *HTTPError) error {
	if c.wrote {
		return e
	}
	if e == nil {
		e = ErrInternal
	}
	status := e.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	body := errorBody{
		Code:      e.Code,
		Message:   e.Message,
		Fields:    e.Fields,
		RequestID: c.requestID,
	}
	if body.Code == "" {
		body.Code = http.StatusText(status)
	}
	if body.Message == "" {
		body.Message = http.StatusText(status)
	}
	b, err := json.Marshal(errorEnvelope{Error: body})
	if err != nil {
		return err
	}
	c.SetHeader("Content-Type", "application/json; charset=utf-8")
	c.w.WriteHeader(status)
	c.wrote = true
	_, err = c.w.Write(b)
	return err
}
