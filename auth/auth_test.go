package auth_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baibanser/modra/auth"
	"github.com/baibanser/modra/session"
	"github.com/baibanser/modra/web"
)

type fakeSession struct {
	id          string
	values      map[string]any
	regenerated int
	destroyed   bool
}

func newFakeSession() *fakeSession {
	return &fakeSession{id: "s1", values: make(map[string]any)}
}

func (s *fakeSession) Get(key string) any {
	if s.values == nil {
		return nil
	}
	return s.values[key]
}

func (s *fakeSession) Set(key string, value any) {
	if s.values == nil {
		s.values = make(map[string]any)
	}
	s.values[key] = value
}

func (s *fakeSession) Delete(key string) { delete(s.values, key) }

func (s *fakeSession) ID() string { return s.id }

func (s *fakeSession) Regenerate(context.Context) error {
	s.regenerated++
	s.id += "-r"
	return nil
}

func (s *fakeSession) Destroy(context.Context) error {
	s.destroyed = true
	s.values = nil
	return nil
}

func contextWithSession(s web.Session) *web.Context {
	rec := httptest.NewRecorder()
	c := web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if s != nil {
		c.SetSession(s)
	}
	return c
}

type guardFunc func(context.Context, *web.Context) (*auth.User, error)

func (f guardFunc) Authenticate(ctx context.Context, c *web.Context) (*auth.User, error) {
	return f(ctx, c)
}

func TestSessionGuard(t *testing.T) {
	ctx := context.Background()
	guard := auth.NewSessionGuard()

	if _, err := guard.Authenticate(ctx, contextWithSession(nil)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("no session err = %v", err)
	}
	if _, err := guard.Authenticate(ctx, nil); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("nil context err = %v", err)
	}

	sess := newFakeSession()
	c := contextWithSession(sess)
	if _, err := guard.Authenticate(ctx, c); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("empty session err = %v", err)
	}
	if err := guard.Login(ctx, c, nil); !errors.Is(err, auth.ErrInvalidUser) {
		t.Fatalf("Login(nil) err = %v", err)
	}
	if err := guard.Login(ctx, c, &auth.User{}); !errors.Is(err, auth.ErrInvalidUser) {
		t.Fatalf("Login(empty ID) err = %v", err)
	}

	user := &auth.User{ID: "u1", Roles: []string{"admin"}, Claims: map[string]any{"plan": "pro"}}
	if err := guard.Login(ctx, c, user); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if sess.regenerated != 1 {
		t.Fatalf("regenerated = %d, want 1", sess.regenerated)
	}
	got, err := guard.Authenticate(ctx, c)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if got.ID != "u1" || !got.HasRole("admin") || got.Claims["plan"] != "pro" {
		t.Fatalf("user = %#v", got)
	}
	// Mutating the returned user must not corrupt the stored session.
	got.Roles[0] = "mutated"
	got.Claims["plan"] = "changed"
	again, err := guard.Authenticate(ctx, c)
	if err != nil || !again.HasRole("admin") || again.Claims["plan"] != "pro" {
		t.Fatalf("second Authenticate = %#v, %v", again, err)
	}

	if err := guard.Logout(ctx, c); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if !sess.destroyed {
		t.Fatal("Logout did not destroy the session")
	}
	if _, err := guard.Authenticate(ctx, c); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("Authenticate after Logout err = %v", err)
	}

	noSession := contextWithSession(nil)
	if err := guard.Login(ctx, noSession, user); err == nil {
		t.Fatal("Login without session middleware succeeded")
	}
	if err := guard.Logout(ctx, noSession); err == nil {
		t.Fatal("Logout without session middleware succeeded")
	}

	custom := auth.NewSessionGuard(auth.WithSessionKey("custom.user"))
	customSess := newFakeSession()
	customCtx := contextWithSession(customSess)
	if err := custom.Login(ctx, customCtx, user); err != nil {
		t.Fatal(err)
	}
	if customSess.Get("custom.user") == nil || customSess.Get("auth.user") != nil {
		t.Fatalf("custom session values = %#v", customSess.values)
	}
	if _, err := guard.Authenticate(ctx, customCtx); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("default guard should not read custom key: %v", err)
	}
	if _, err := custom.Authenticate(ctx, customCtx); err != nil {
		t.Fatalf("custom Authenticate: %v", err)
	}
}

func TestSessionGuardUserLoader(t *testing.T) {
	ctx := context.Background()
	sess := newFakeSession()
	c := contextWithSession(sess)
	base := auth.NewSessionGuard()
	if err := base.Login(ctx, c, &auth.User{ID: "u1", Roles: []string{"admin"}}); err != nil {
		t.Fatalf("Login: %v", err)
	}

	roles := []string{"member"}
	guard := auth.NewSessionGuard(auth.WithUserLoader(func(_ context.Context, id string) (*auth.User, error) {
		if id != "u1" {
			return nil, auth.ErrUnauthenticated
		}
		return &auth.User{ID: id, Roles: append([]string(nil), roles...)}, nil
	}))
	got, err := guard.Authenticate(ctx, c)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if got.HasRole("admin") || !got.HasRole("member") {
		t.Fatalf("fresh roles = %#v", got.Roles)
	}
	roles = []string{"owner"}
	got, err = guard.Authenticate(ctx, c)
	if err != nil || !got.HasRole("owner") || got.HasRole("member") {
		t.Fatalf("updated roles = %#v, %v", got, err)
	}

	deleted := auth.NewSessionGuard(auth.WithUserLoader(func(context.Context, string) (*auth.User, error) {
		return nil, nil
	}))
	if _, err := deleted.Authenticate(ctx, c); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("deleted user err = %v", err)
	}

	denied := auth.NewSessionGuard(auth.WithUserLoader(func(context.Context, string) (*auth.User, error) {
		return nil, fmt.Errorf("revoked: %w", auth.ErrUnauthenticated)
	}))
	if _, err := denied.Authenticate(ctx, c); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("wrapped unauthenticated err = %v", err)
	}

	failure := errors.New("user store down")
	broken := auth.NewSessionGuard(auth.WithUserLoader(func(context.Context, string) (*auth.User, error) {
		return nil, failure
	}))
	if _, err := broken.Authenticate(ctx, c); !errors.Is(err, failure) || errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("loader failure err = %v", err)
	}

	// Without a loader the stored session user remains authoritative.
	got, err = base.Authenticate(ctx, c)
	if err != nil || !got.HasRole("admin") {
		t.Fatalf("base Authenticate = %#v, %v", got, err)
	}
}

func TestSessionGuardMiddlewareIntegration(t *testing.T) {
	sm, err := session.New(session.Config{
		Key:        []byte("0123456789abcdef0123456789abcdef"),
		CookieName: "test_session",
		MaxAge:     time.Hour,
	})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}
	guard := auth.NewSessionGuard()

	login := sm.Middleware()(func(c *web.Context) error {
		if err := guard.Login(c.Context(), c, &auth.User{ID: "u1", Roles: []string{"editor"}}); err != nil {
			return err
		}
		return c.String(http.StatusOK, "ok")
	})
	rec := httptest.NewRecorder()
	if err := login(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/login", nil))); err != nil {
		t.Fatalf("login handler: %v", err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login did not set a session cookie")
	}

	protected := sm.Middleware()(auth.Require(guard)(func(c *web.Context) error {
		user := auth.Current(c)
		if user == nil || user.ID != "u1" || !user.HasRole("editor") {
			return fmt.Errorf("unexpected user: %#v", user)
		}
		return c.String(http.StatusOK, user.ID)
	}))

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.AddCookie(cookies[0])
	rec2 := httptest.NewRecorder()
	if err := protected(web.NewContext(rec2, req)); err != nil {
		t.Fatalf("protected handler: %v", err)
	}
	if rec2.Code != http.StatusOK || rec2.Body.String() != "u1" {
		t.Fatalf("protected response = %d %q", rec2.Code, rec2.Body.String())
	}

	c, _ := newTestContextForMiddleware()
	if err := protected(c); !errors.Is(err, web.ErrUnauthorized) {
		t.Fatalf("unauthenticated err = %v", err)
	}
}

func newTestContextForMiddleware() (*web.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	return web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/me", nil)), rec
}

func TestTokenGuard(t *testing.T) {
	ctx := context.Background()
	verify := func(ctx context.Context, token string) (*auth.User, error) {
		switch token {
		case "good":
			return &auth.User{ID: "api-user", Roles: []string{"service"}}, nil
		case "bad":
			return nil, fmt.Errorf("%w: expired", auth.ErrUnauthenticated)
		case "empty":
			return &auth.User{}, nil
		case "nil":
			return nil, nil
		case "boom":
			return nil, errors.New("db down")
		default:
			return nil, auth.ErrUnauthenticated
		}
	}
	guard, err := auth.NewTokenGuard(verify)
	if err != nil {
		t.Fatalf("NewTokenGuard: %v", err)
	}
	if _, err := auth.NewTokenGuard(nil); err == nil {
		t.Fatal("NewTokenGuard(nil) succeeded")
	}

	request := func(header string) *web.Context {
		req := httptest.NewRequest(http.MethodGet, "/api", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		return web.NewContext(httptest.NewRecorder(), req)
	}

	user, err := guard.Authenticate(ctx, request("Bearer good"))
	if err != nil || user.ID != "api-user" || !user.HasRole("service") {
		t.Fatalf("good token = %#v, %v", user, err)
	}
	user, err = guard.Authenticate(ctx, request("bearer good"))
	if err != nil || user.ID != "api-user" {
		t.Fatalf("case-insensitive scheme = %#v, %v", user, err)
	}
	for _, header := range []string{"", "Basic abc", "Bearer", "Bearer ", "Bearer bad", "Bearer empty", "Bearer nil", "Bearer unknown"} {
		if _, err := guard.Authenticate(ctx, request(header)); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("header %q err = %v, want ErrUnauthenticated", header, err)
		}
	}
	if _, err := guard.Authenticate(ctx, request("Bearer boom")); err == nil || errors.Is(err, auth.ErrUnauthenticated) || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("boom err = %v", err)
	}
	if _, err := guard.Authenticate(ctx, nil); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("nil context err = %v", err)
	}

	chain := auth.Require(guard)(func(c *web.Context) error {
		if u := auth.Current(c); u == nil || u.ID != "api-user" {
			return fmt.Errorf("user not attached: %#v", u)
		}
		return c.String(http.StatusOK, "ok")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api", nil)
	req.Header.Set("Authorization", "Bearer good")
	if err := chain(web.NewContext(rec, req)); err != nil {
		t.Fatalf("authorized chain: %v", err)
	}
	if err := chain(request("Bearer bad")); !errors.Is(err, web.ErrUnauthorized) {
		t.Fatalf("unauthorized chain err = %v", err)
	}
	if err := chain(request("Bearer boom")); err == nil || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("internal error chain err = %v", err)
	}
	if err := auth.Require(nil)(func(*web.Context) error { return nil })(request("Bearer good")); err == nil {
		t.Fatal("nil guard succeeded")
	}
}

func TestGateAndRBAC(t *testing.T) {
	ctx := context.Background()
	rbac := auth.NewRBAC()
	rbac.Grant("editor", "posts.edit")
	rbac.Grant("admin", "*")
	rbac.Grant("", "ignored")
	rbac.Grant("role", "")

	resourcePolicy := auth.PolicyFunc(func(ctx context.Context, user *auth.User, action string, resource any) bool {
		return action == "posts.delete" && resource == "post:1"
	})
	gate := auth.NewGate(nil, rbac, resourcePolicy)

	editor := &auth.User{ID: "u1", Roles: []string{"editor"}}
	admin := &auth.User{ID: "u2", Roles: []string{"admin"}}
	guest := &auth.User{ID: "u3"}

	if !gate.Can(ctx, editor, "posts.edit", nil) {
		t.Fatal("editor should edit posts")
	}
	if gate.Can(ctx, editor, "posts.delete", nil) {
		t.Fatal("editor should not delete posts")
	}
	if !gate.Can(ctx, editor, "posts.delete", "post:1") {
		t.Fatal("custom policy should allow resource")
	}
	if gate.Can(ctx, editor, "posts.delete", "post:2") {
		t.Fatal("custom policy should deny other resource")
	}
	if !gate.Can(ctx, admin, "anything.at.all", nil) {
		t.Fatal("admin wildcard should allow")
	}
	if gate.Can(ctx, guest, "posts.edit", nil) {
		t.Fatal("guest should be denied")
	}
	if gate.Can(ctx, nil, "posts.edit", nil) || gate.Can(ctx, &auth.User{}, "posts.edit", nil) {
		t.Fatal("nil/empty user should be denied")
	}
	if gate.Can(ctx, editor, "", nil) {
		t.Fatal("empty action should be denied")
	}
	if err := gate.Authorize(ctx, editor, "posts.edit", nil); err != nil {
		t.Fatalf("Authorize allowed: %v", err)
	}
	if err := gate.Authorize(ctx, editor, "posts.delete", nil); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("Authorize denied err = %v", err)
	}
	var nilGate *auth.Gate
	if nilGate.Can(ctx, editor, "posts.edit", nil) || !errors.Is(nilGate.Authorize(ctx, editor, "posts.edit", nil), auth.ErrForbidden) {
		t.Fatal("nil gate should deny")
	}

	// RBAC is safe for concurrent reads and writes.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				rbac.Grant("editor", "posts.review")
				_ = rbac.Allow(ctx, editor, "posts.review", nil)
				rbac.Revoke("editor", "posts.review")
			}
		}()
	}
	wg.Wait()
	if rbac.Allow(ctx, editor, "posts.review", nil) {
		t.Fatal("revoked permission still allowed")
	}
	rbac.Grant("editor", "posts.review")
	rbac.Revoke("editor", "posts.review")
	if rbac.Allow(ctx, editor, "posts.review", nil) {
		t.Fatal("Revoke did not remove permission")
	}
}

func TestRequirePermission(t *testing.T) {
	rbac := auth.NewRBAC()
	rbac.Grant("editor", "posts.edit")
	gate := auth.NewGate(rbac)
	editor := &auth.User{ID: "u1", Roles: []string{"editor"}}
	editorGuard := guardFunc(func(context.Context, *web.Context) (*auth.User, error) {
		return editor, nil
	})
	okHandler := func(c *web.Context) error {
		if auth.Current(c) == nil {
			return errors.New("current user missing")
		}
		return c.String(http.StatusOK, "ok")
	}

	allowed := auth.Require(editorGuard)(auth.RequirePermission(gate, "posts.edit")(okHandler))
	rec := httptest.NewRecorder()
	if err := allowed(web.NewContext(rec, httptest.NewRequest(http.MethodPost, "/posts/1", nil))); err != nil {
		t.Fatalf("allowed: %v", err)
	}
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
	}

	denied := auth.Require(editorGuard)(auth.RequirePermission(gate, "posts.delete")(okHandler))
	if err := denied(web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodDelete, "/posts/1", nil))); !errors.Is(err, web.ErrForbidden) {
		t.Fatalf("denied err = %v", err)
	}

	noUser := auth.RequirePermission(gate, "posts.edit")(okHandler)
	if err := noUser(web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))); !errors.Is(err, web.ErrUnauthorized) {
		t.Fatalf("no user err = %v", err)
	}

	noGate := auth.Require(editorGuard)(auth.RequirePermission(nil, "posts.edit")(okHandler))
	if err := noGate(web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))); err == nil {
		t.Fatal("nil gate succeeded")
	}
	if auth.Current(nil) != nil {
		t.Fatal("Current(nil) should be nil")
	}
}

func TestRequireRejectsInvalidUserAndMapsForbidden(t *testing.T) {
	nextCalled := false
	next := func(c *web.Context) error {
		nextCalled = true
		return c.String(http.StatusOK, "ok")
	}
	request := func() *web.Context {
		return web.NewContext(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}

	nilGuard := guardFunc(func(context.Context, *web.Context) (*auth.User, error) {
		return nil, nil
	})
	if err := auth.Require(nilGuard)(next)(request()); !errors.Is(err, web.ErrUnauthorized) {
		t.Fatalf("nil user err = %v, want ErrUnauthorized", err)
	}
	if nextCalled {
		t.Fatal("handler called for nil user")
	}

	blankGuard := guardFunc(func(context.Context, *web.Context) (*auth.User, error) {
		return &auth.User{ID: "   "}, nil
	})
	if err := auth.Require(blankGuard)(next)(request()); !errors.Is(err, web.ErrUnauthorized) {
		t.Fatalf("blank ID err = %v, want ErrUnauthorized", err)
	}

	forbiddenGuard := guardFunc(func(context.Context, *web.Context) (*auth.User, error) {
		return nil, auth.ErrForbidden
	})
	if err := auth.Require(forbiddenGuard)(next)(request()); !errors.Is(err, web.ErrForbidden) {
		t.Fatalf("forbidden err = %v, want ErrForbidden", err)
	}
	if nextCalled {
		t.Fatal("handler called for forbidden guard")
	}
}
