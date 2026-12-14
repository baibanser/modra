package routing

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/modra-framework/modra/web"
)

type table struct {
	routes []*Route
	names  map[string]*Route
	err    error
	frozen bool

	notFound         web.Handler
	methodNotAllowed web.Handler
}

// Router registers routes and dispatches requests.
type Router struct {
	t *table

	prefix     string
	namePrefix string
	module     string
	middleware []web.Middleware
}

// New creates an empty Router.
func New() *Router {
	return &Router{t: &table{names: make(map[string]*Route)}}
}

// Scope creates a child router with an additional path prefix, route-name
// prefix, and middleware. Module mounting uses this; it is framework-internal.
func (r *Router) Scope(prefix, namePrefix string, mws ...web.Middleware) *Router {
	module := r.module
	if namePrefix != "" {
		module = namePrefix
	}
	middleware := append([]web.Middleware{}, r.middleware...)
	middleware = append(middleware, mws...)
	return &Router{
		t:          r.t,
		prefix:     joinPath(r.prefix, prefix),
		namePrefix: joinName(r.namePrefix, namePrefix),
		module:     module,
		middleware: middleware,
	}
}

// Freeze prevents further routes from being added.
func (r *Router) Freeze() {
	r.t.frozen = true
}

// Err returns the first registration error.
func (r *Router) Err() error {
	return r.t.err
}

// NotFound sets a custom handler for unmatched paths.
func (r *Router) NotFound(h web.Handler) {
	r.t.notFound = h
}

// MethodNotAllowed sets a custom handler for method mismatches.
func (r *Router) MethodNotAllowed(h web.Handler) {
	r.t.methodNotAllowed = h
}

func (t *table) setErr(err error) {
	if t.err == nil {
		t.err = err
	}
}

func (r *Router) setErr(err error) {
	r.t.setErr(err)
}

func (r *Router) add(method, path string, h web.Handler) *Route {
	route := &Route{
		t:          r.t,
		method:     method,
		path:       path,
		handler:    h,
		namePrefix: r.namePrefix,
		module:     r.module,
		middleware: append([]web.Middleware{}, r.middleware...),
	}

	if r.t.frozen {
		r.setErr(fmt.Errorf("router is frozen; cannot add %s %s", method, path))
		return route
	}
	if h == nil {
		r.setErr(fmt.Errorf("route %s %s: nil handler", method, path))
		return route
	}
	if !strings.HasPrefix(path, "/") {
		r.setErr(fmt.Errorf("route path %q must start with /", path))
		return route
	}

	full := joinPath(r.prefix, path)
	route.path = full

	p, err := parsePattern(full)
	if err != nil {
		r.setErr(err)
		return route
	}
	route.pattern = p

	for _, existing := range r.t.routes {
		if samePattern(existing, route) {
			r.setErr(fmt.Errorf("route %s %s conflicts with %s %s", method, full, existing.method, existing.path))
			return route
		}
	}

	r.t.routes = append(r.t.routes, route)
	return route
}

func samePattern(a, b *Route) bool {
	if a.pattern.key() != b.pattern.key() {
		return false
	}
	return a.method == b.method || a.method == "ANY" || b.method == "ANY"
}

// Get registers a GET route.
func (r *Router) Get(path string, h web.Handler) *Route {
	return r.add(http.MethodGet, path, h)
}

// Post registers a POST route.
func (r *Router) Post(path string, h web.Handler) *Route {
	return r.add(http.MethodPost, path, h)
}

// Put registers a PUT route.
func (r *Router) Put(path string, h web.Handler) *Route {
	return r.add(http.MethodPut, path, h)
}

// Patch registers a PATCH route.
func (r *Router) Patch(path string, h web.Handler) *Route {
	return r.add(http.MethodPatch, path, h)
}

// Delete registers a DELETE route.
func (r *Router) Delete(path string, h web.Handler) *Route {
	return r.add(http.MethodDelete, path, h)
}

// Head registers a HEAD route.
func (r *Router) Head(path string, h web.Handler) *Route {
	return r.add(http.MethodHead, path, h)
}

// Options registers an OPTIONS route.
func (r *Router) Options(path string, h web.Handler) *Route {
	return r.add(http.MethodOptions, path, h)
}

// Any registers a route matching any HTTP method.
func (r *Router) Any(path string, h web.Handler) *Route {
	return r.add("ANY", path, h)
}

// Group creates a route group.
func (r *Router) Group(prefix string, fn func(*Group)) {
	if fn == nil {
		return
	}
	fn(&Group{r: r.Scope(prefix, "")})
}

type candidate struct {
	route  *Route
	params map[string]string
	score  int
}

// Dispatch matches c's request and invokes the route handler.
func (r *Router) Dispatch(c *web.Context) error {
	if r.t.err != nil {
		return r.t.err
	}

	path := c.Request().URL.Path
	if path == "" {
		path = "/"
	}
	parts := splitPath(path)
	method := c.Request().Method

	var best *candidate
	allowed := make(map[string]bool)

	for _, rt := range r.t.routes {
		params, score, ok := rt.match(parts)
		if !ok {
			continue
		}
		allowed[rt.method] = true
		if rt.method != method && rt.method != "ANY" {
			continue
		}
		if best == nil || score > best.score {
			best = &candidate{route: rt, params: params, score: score}
		}
	}

	if best != nil {
		if best.route.handler == nil {
			return web.ErrInternal
		}
		c.SetRouteInfo(web.RouteInfo{
			Module: best.route.module,
			Name:   best.route.name,
			Params: best.params,
		})
		h := best.route.handler
		for i := len(best.route.middleware) - 1; i >= 0; i-- {
			h = best.route.middleware[i](h)
		}
		return h(c)
	}

	if len(allowed) > 0 {
		methods := make([]string, 0, len(allowed))
		for m := range allowed {
			if m != "ANY" {
				methods = append(methods, m)
			}
		}
		sort.Strings(methods)
		if len(methods) > 0 {
			c.SetHeader("Allow", strings.Join(methods, ", "))
		}
		if r.t.methodNotAllowed != nil {
			return r.t.methodNotAllowed(c)
		}
		return web.ErrMethodNotAllowed
	}

	if r.t.notFound != nil {
		return r.t.notFound(c)
	}
	return web.ErrNotFound
}
