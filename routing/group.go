package routing

import "github.com/modra-framework/modra/web"

// Group is a route group with a shared prefix and middleware.
type Group struct {
	r *Router
}

// Use appends middleware to the group. It applies to routes registered after
// the call.
func (g *Group) Use(mw ...web.Middleware) {
	g.r.middleware = append(g.r.middleware, mw...)
}

// Get registers a GET route in the group.
func (g *Group) Get(path string, h web.Handler) *Route { return g.r.Get(path, h) }

// Post registers a POST route in the group.
func (g *Group) Post(path string, h web.Handler) *Route { return g.r.Post(path, h) }

// Put registers a PUT route in the group.
func (g *Group) Put(path string, h web.Handler) *Route { return g.r.Put(path, h) }

// Patch registers a PATCH route in the group.
func (g *Group) Patch(path string, h web.Handler) *Route { return g.r.Patch(path, h) }

// Delete registers a DELETE route in the group.
func (g *Group) Delete(path string, h web.Handler) *Route { return g.r.Delete(path, h) }

// Head registers a HEAD route in the group.
func (g *Group) Head(path string, h web.Handler) *Route { return g.r.Head(path, h) }

// Options registers an OPTIONS route in the group.
func (g *Group) Options(path string, h web.Handler) *Route { return g.r.Options(path, h) }

// Any registers a route matching any method in the group.
func (g *Group) Any(path string, h web.Handler) *Route { return g.r.Any(path, h) }

// Group creates a nested group.
func (g *Group) Group(prefix string, fn func(*Group)) { g.r.Group(prefix, fn) }
