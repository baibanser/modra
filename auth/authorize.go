package auth

import (
	"context"
	"sync"
)

// Policy decides whether a user may perform action on resource.
type Policy interface {
	Allow(ctx context.Context, user *User, action string, resource any) bool
}

// PolicyFunc adapts a function to a Policy.
type PolicyFunc func(ctx context.Context, user *User, action string, resource any) bool

// Allow implements Policy.
func (f PolicyFunc) Allow(ctx context.Context, user *User, action string, resource any) bool {
	if f == nil {
		return false
	}
	return f(ctx, user, action, resource)
}

// Gate evaluates authorization policies. A user is allowed when any policy
// allows the action.
type Gate struct {
	policies []Policy
}

// NewGate creates a gate with the given policies.
func NewGate(policies ...Policy) *Gate {
	out := make([]Policy, 0, len(policies))
	for _, policy := range policies {
		if policy != nil {
			out = append(out, policy)
		}
	}
	return &Gate{policies: out}
}

// Can reports whether any policy allows action for user.
func (g *Gate) Can(ctx context.Context, user *User, action string, resource any) bool {
	if g == nil || user == nil || user.ID == "" || action == "" {
		return false
	}
	for _, policy := range g.policies {
		if policy != nil && policy.Allow(ctx, user, action, resource) {
			return true
		}
	}
	return false
}

// Authorize returns ErrForbidden when Can is false.
func (g *Gate) Authorize(ctx context.Context, user *User, action string, resource any) error {
	if g.Can(ctx, user, action, resource) {
		return nil
	}
	return ErrForbidden
}

// RBAC grants permissions to roles. A role granted "*" may perform any action.
type RBAC struct {
	mu     sync.RWMutex
	grants map[string]map[string]struct{}
}

// NewRBAC creates an empty role-based policy.
func NewRBAC() *RBAC {
	return &RBAC{grants: make(map[string]map[string]struct{})}
}

// Grant allows role to perform permission. Empty role or permission is ignored.
func (r *RBAC) Grant(role, permission string) {
	if r == nil || role == "" || permission == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.grants == nil {
		r.grants = make(map[string]map[string]struct{})
	}
	perms := r.grants[role]
	if perms == nil {
		perms = make(map[string]struct{})
		r.grants[role] = perms
	}
	perms[permission] = struct{}{}
}

// Revoke removes permission from role.
func (r *RBAC) Revoke(role, permission string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if perms := r.grants[role]; perms != nil {
		delete(perms, permission)
		if len(perms) == 0 {
			delete(r.grants, role)
		}
	}
}

// Allow implements Policy.
func (r *RBAC) Allow(ctx context.Context, user *User, action string, resource any) bool {
	if r == nil || user == nil || action == "" {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, role := range user.Roles {
		perms := r.grants[role]
		if perms == nil {
			continue
		}
		if _, ok := perms["*"]; ok {
			return true
		}
		if _, ok := perms[action]; ok {
			return true
		}
	}
	return false
}
