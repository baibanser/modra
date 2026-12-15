package routing

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/baibanser/modra/web"
)

type segmentKind int

const (
	segmentStatic segmentKind = iota
	segmentParam
	segmentWildcard
)

type segment struct {
	kind  segmentKind
	value string
}

type pattern struct {
	segs []segment
}

func parsePattern(path string) (pattern, error) {
	if !strings.HasPrefix(path, "/") {
		return pattern{}, fmt.Errorf("route path %q must start with /", path)
	}

	parts := splitPath(path)
	segs := make([]segment, 0, len(parts))
	seen := make(map[string]bool, len(parts))

	for i, part := range parts {
		if part == "" {
			segs = append(segs, segment{kind: segmentStatic, value: ""})
			continue
		}

		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			inner := part[1 : len(part)-1]
			if strings.HasSuffix(inner, "...") {
				name := strings.TrimSuffix(inner, "...")
				if !validParamName(name) {
					return pattern{}, fmt.Errorf("invalid wildcard name %q", name)
				}
				if seen[name] {
					return pattern{}, fmt.Errorf("duplicate route parameter %q", name)
				}
				if i != len(parts)-1 {
					return pattern{}, fmt.Errorf("wildcard %q must be the last segment", name)
				}
				seen[name] = true
				segs = append(segs, segment{kind: segmentWildcard, value: name})
				continue
			}

			if !validParamName(inner) {
				return pattern{}, fmt.Errorf("invalid parameter name %q", inner)
			}
			if seen[inner] {
				return pattern{}, fmt.Errorf("duplicate route parameter %q", inner)
			}
			seen[inner] = true
			segs = append(segs, segment{kind: segmentParam, value: inner})
			continue
		}

		if strings.ContainsAny(part, "{}*") {
			return pattern{}, fmt.Errorf("invalid route segment %q", part)
		}
		if strings.Contains(part, "..") {
			return pattern{}, fmt.Errorf("route segment %q must not contain a parent segment", part)
		}
		segs = append(segs, segment{kind: segmentStatic, value: part})
	}

	return pattern{segs: segs}, nil
}

func validParamName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func (p pattern) key() string {
	var b strings.Builder
	for _, s := range p.segs {
		switch s.kind {
		case segmentStatic:
			b.WriteString("s:")
			b.WriteString(s.value)
		case segmentParam:
			b.WriteString("p")
		case segmentWildcard:
			b.WriteString("w")
		}
		b.WriteByte('|')
	}
	return b.String()
}

// Route is a registered route.
type Route struct {
	t *table

	method     string
	path       string
	pattern    pattern
	handler    web.Handler
	middleware []web.Middleware

	namePrefix string
	module     string
	name       string

	where map[string]*regexp.Regexp
}

// Name assigns a route name. The module namespace is applied automatically.
func (rt *Route) Name(name string) *Route {
	if rt == nil || rt.t == nil {
		return rt
	}
	if name == "" {
		rt.t.setErr(fmt.Errorf("route %s %s: empty route name", rt.method, rt.path))
		return rt
	}

	full := joinName(rt.namePrefix, name)
	if existing, ok := rt.t.names[full]; ok && existing != rt {
		rt.t.setErr(fmt.Errorf("route %s %s: duplicate route name %q", rt.method, rt.path, full))
		return rt
	}
	if rt.name != "" && rt.name != full {
		delete(rt.t.names, rt.name)
	}
	rt.name = full
	rt.t.names[full] = rt
	return rt
}

// Middleware appends middleware to the route.
func (rt *Route) Middleware(mw ...web.Middleware) *Route {
	if rt == nil {
		return rt
	}
	rt.middleware = append(rt.middleware, mw...)
	return rt
}

// Where constrains a route parameter with a regular expression.
func (rt *Route) Where(param, expr string) *Route {
	if rt == nil || rt.t == nil {
		return rt
	}

	found := false
	for _, s := range rt.pattern.segs {
		if (s.kind == segmentParam || s.kind == segmentWildcard) && s.value == param {
			found = true
			break
		}
	}
	if !found {
		rt.t.setErr(fmt.Errorf("route %s %s: unknown parameter %q", rt.method, rt.path, param))
		return rt
	}

	re, err := regexp.Compile("^(?:" + expr + ")$")
	if err != nil {
		rt.t.setErr(fmt.Errorf("route %s %s: invalid pattern for %q: %w", rt.method, rt.path, param, err))
		return rt
	}
	if rt.where == nil {
		rt.where = make(map[string]*regexp.Regexp)
	}
	rt.where[param] = re
	return rt
}

func (rt *Route) match(parts []string) (map[string]string, int, bool) {
	params := make(map[string]string)
	score := 0

	for i, s := range rt.pattern.segs {
		switch s.kind {
		case segmentStatic:
			if i >= len(parts) || parts[i] != s.value {
				return nil, 0, false
			}
			score += 3
		case segmentParam:
			if i >= len(parts) || parts[i] == "" {
				return nil, 0, false
			}
			if re := rt.where[s.value]; re != nil && !re.MatchString(parts[i]) {
				return nil, 0, false
			}
			params[s.value] = parts[i]
			score += 2
		case segmentWildcard:
			rest := parts[i:]
			value := strings.Join(rest, "/")
			if value == "" {
				return nil, 0, false
			}
			if re := rt.where[s.value]; re != nil && !re.MatchString(value) {
				return nil, 0, false
			}
			params[s.value] = value
			score += 1
			return params, score, true
		}
	}

	if len(parts) != len(rt.pattern.segs) {
		return nil, 0, false
	}
	return params, score, true
}

func splitPath(path string) []string {
	path = strings.TrimPrefix(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func joinPath(prefix, path string) string {
	if path == "" {
		if prefix == "" {
			return "/"
		}
		return prefix
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if prefix == "" || prefix == "/" {
		return path
	}
	prefix = strings.TrimSuffix(prefix, "/")
	if path == "/" {
		return prefix
	}
	return prefix + path
}

func joinName(prefix, name string) string {
	if prefix == "" {
		return name
	}
	if name == "" {
		return prefix
	}
	return prefix + "." + name
}
