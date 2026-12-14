package routing

import (
	"reflect"
	"runtime"
)

// RouteInfo is an immutable snapshot of a registered route. Handler and
// Middleware are runtime function names, which are deterministic for the same
// source and Go toolchain.
type RouteInfo struct {
	Method     string
	Path       string
	Name       string
	Module     string
	Handler    string
	Middleware []string
}

// Routes returns a snapshot of all routes in registration order.
func (r *Router) Routes() []RouteInfo {
	out := make([]RouteInfo, 0)
	if r == nil || r.t == nil {
		return out
	}
	out = make([]RouteInfo, 0, len(r.t.routes))
	for _, rt := range r.t.routes {
		info := RouteInfo{
			Method:  rt.method,
			Path:    rt.path,
			Name:    rt.name,
			Module:  rt.module,
			Handler: functionName(rt.handler),
		}
		if len(rt.middleware) > 0 {
			info.Middleware = make([]string, len(rt.middleware))
			for i, mw := range rt.middleware {
				info.Middleware[i] = functionName(mw)
			}
		}
		out = append(out, info)
	}
	return out
}

func functionName(fn any) string {
	if fn == nil {
		return "unknown"
	}
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return "unknown"
	}
	if f := runtime.FuncForPC(v.Pointer()); f != nil && f.Name() != "" {
		return f.Name()
	}
	return "unknown"
}
