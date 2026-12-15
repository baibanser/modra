package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/baibanser/modra/web"
)

const userContextKey = "auth.user"

var (
	// ErrUnauthenticated indicates that no valid credentials were provided.
	ErrUnauthenticated = errors.New("auth: unauthenticated")

	// ErrForbidden indicates that the authenticated user lacks permission.
	ErrForbidden = errors.New("auth: forbidden")

	// ErrInvalidUser is returned when a user has no ID.
	ErrInvalidUser = errors.New("auth: invalid user")
)

// User is the authenticated principal. Claims hold application-specific data.
type User struct {
	ID     string         `json:"id"`
	Roles  []string       `json:"roles,omitempty"`
	Claims map[string]any `json:"claims,omitempty"`
}

// HasRole reports whether the user has the given role.
func (u *User) HasRole(role string) bool {
	if u == nil {
		return false
	}
	for _, r := range u.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// Guard authenticates a request and returns its user.
type Guard interface {
	Authenticate(ctx context.Context, c *web.Context) (*User, error)
}

// Require returns middleware that authenticates the request and stores the
// user on the Context. Missing or invalid credentials map to 401.
func Require(guard Guard) web.Middleware {
	return func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			if guard == nil {
				return errors.New("auth: nil guard")
			}
			user, err := guard.Authenticate(c.Context(), c)
			if err != nil {
				if errors.Is(err, ErrUnauthenticated) {
					return web.ErrUnauthorized
				}
				if errors.Is(err, ErrForbidden) {
					return web.ErrForbidden
				}
				return err
			}
			if user == nil || strings.TrimSpace(user.ID) == "" {
				return web.ErrUnauthorized
			}
			c.SetValue(userContextKey, user)
			return next(c)
		}
	}
}

// Current returns the user stored by Require, or nil outside authenticated
// middleware.
func Current(c *web.Context) *User {
	if c == nil {
		return nil
	}
	user, _ := c.Value(userContextKey).(*User)
	return user
}

// UserLoader resolves the current user record for a session user ID. Return
// ErrUnauthenticated (or a nil user) when the user no longer exists; other
// errors are propagated as internal failures.
type UserLoader func(ctx context.Context, id string) (*User, error)

// SessionOption configures a SessionGuard.
type SessionOption func(*SessionGuard)

// WithSessionKey sets the session key used to store the authenticated user.
func WithSessionKey(key string) SessionOption {
	return func(g *SessionGuard) {
		if strings.TrimSpace(key) != "" {
			g.key = key
		}
	}
}

// WithUserLoader makes SessionGuard reload the user by ID on every request so
// role and claim changes take effect without waiting for the session to expire.
func WithUserLoader(loader UserLoader) SessionOption {
	return func(g *SessionGuard) {
		if loader != nil {
			g.loader = loader
		}
	}
}

// SessionGuard authenticates users from the request session.
type SessionGuard struct {
	key    string
	loader UserLoader
}

// NewSessionGuard creates a session-backed guard using the "auth.user" key.
func NewSessionGuard(opts ...SessionOption) *SessionGuard {
	g := &SessionGuard{key: "auth.user"}
	for _, opt := range opts {
		if opt != nil {
			opt(g)
		}
	}
	return g
}

// Authenticate loads the user from the session.
func (g *SessionGuard) Authenticate(ctx context.Context, c *web.Context) (*User, error) {
	if c == nil {
		return nil, ErrUnauthenticated
	}
	sess := c.Session()
	if sess == nil {
		return nil, ErrUnauthenticated
	}
	raw := sess.Get(g.key)
	if raw == nil {
		return nil, ErrUnauthenticated
	}
	user, err := decodeUser(raw)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	if g.loader != nil {
		fresh, err := g.loader(ctx, user.ID)
		if err != nil {
			if errors.Is(err, ErrUnauthenticated) {
				return nil, ErrUnauthenticated
			}
			return nil, err
		}
		if fresh == nil || strings.TrimSpace(fresh.ID) == "" {
			return nil, ErrUnauthenticated
		}
		return cloneUser(fresh), nil
	}
	return user, nil
}

// Login rotates the session ID and stores user in the session.
func (g *SessionGuard) Login(ctx context.Context, c *web.Context, user *User) error {
	if c == nil || c.Session() == nil {
		return errors.New("auth: session middleware not enabled")
	}
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return ErrInvalidUser
	}
	if err := c.Session().Regenerate(ctx); err != nil {
		return fmt.Errorf("auth: regenerate session: %w", err)
	}
	c.Session().Set(g.key, cloneUser(user))
	return nil
}

// Logout destroys the session.
func (g *SessionGuard) Logout(ctx context.Context, c *web.Context) error {
	if c == nil || c.Session() == nil {
		return errors.New("auth: session middleware not enabled")
	}
	return c.Session().Destroy(ctx)
}

func decodeUser(raw any) (*User, error) {
	if u, ok := raw.(*User); ok {
		if u == nil || strings.TrimSpace(u.ID) == "" {
			return nil, ErrUnauthenticated
		}
		return cloneUser(u), nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	var user User
	if err := json.Unmarshal(data, &user); err != nil || strings.TrimSpace(user.ID) == "" {
		return nil, ErrUnauthenticated
	}
	return &user, nil
}

func cloneUser(user *User) *User {
	out := &User{ID: user.ID}
	if len(user.Roles) > 0 {
		out.Roles = append([]string(nil), user.Roles...)
	}
	if len(user.Claims) > 0 {
		out.Claims = make(map[string]any, len(user.Claims))
		for k, v := range user.Claims {
			out.Claims[k] = v
		}
	}
	return out
}

// TokenVerifier validates a bearer token. Return an error wrapping
// ErrUnauthenticated for invalid tokens; other errors are propagated as
// internal failures.
type TokenVerifier func(ctx context.Context, token string) (*User, error)

// TokenGuard authenticates "Authorization: Bearer <token>" requests.
type TokenGuard struct {
	verify TokenVerifier
}

// NewTokenGuard creates a bearer-token guard.
func NewTokenGuard(verify TokenVerifier) (*TokenGuard, error) {
	if verify == nil {
		return nil, errors.New("auth: nil token verifier")
	}
	return &TokenGuard{verify: verify}, nil
}

// Authenticate verifies the bearer token.
func (g *TokenGuard) Authenticate(ctx context.Context, c *web.Context) (*User, error) {
	if g == nil || g.verify == nil || c == nil || c.Request() == nil {
		return nil, ErrUnauthenticated
	}
	header := c.Header("Authorization")
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return nil, ErrUnauthenticated
	}
	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return nil, ErrUnauthenticated
	}
	user, err := g.verify(ctx, token)
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			return nil, ErrUnauthenticated
		}
		return nil, err
	}
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, ErrUnauthenticated
	}
	return cloneUser(user), nil
}

// RequirePermission returns middleware that rejects requests whose user cannot
// perform action. It must run after Require.
func RequirePermission(gate *Gate, action string) web.Middleware {
	return func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			user := Current(c)
			if user == nil {
				return web.ErrUnauthorized
			}
			if gate == nil {
				return errors.New("auth: nil gate")
			}
			if err := gate.Authorize(c.Context(), user, action, nil); err != nil {
				if errors.Is(err, ErrForbidden) {
					return web.ErrForbidden
				}
				return err
			}
			return next(c)
		}
	}
}
