package session

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/web"
)

func testKey() []byte {
	return []byte("0123456789abcdef0123456789abcdef")
}

func testManager(t *testing.T) *Manager {
	t.Helper()
	m, err := New(Config{Key: testKey()})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCookieRoundTrip(t *testing.T) {
	m := testManager(t)
	h := m.Middleware()(func(c *web.Context) error {
		c.Session().Set("user", "alice")
		return c.String(http.StatusOK, "ok")
	})

	rec := httptest.NewRecorder()
	if err := h(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %#v", cookies)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookies[0])
	s := m.load(req)
	if got := s.Get("user"); got != "alice" {
		t.Fatalf("user = %#v", got)
	}
}

func TestTamperedCookie(t *testing.T) {
	m := testManager(t)
	h := m.Middleware()(func(c *web.Context) error {
		c.Session().Set("user", "alice")
		return c.String(http.StatusOK, "ok")
	})
	rec := httptest.NewRecorder()
	if err := h(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))); err != nil {
		t.Fatal(err)
	}
	cookie := rec.Result().Cookies()[0]
	tampered := byte('B')
	if cookie.Value[0] == tampered {
		tampered = 'C'
	}
	cookie.Value = string(tampered) + cookie.Value[1:]

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookie)
	s := m.load(req)
	if s.Get("user") != nil {
		t.Fatalf("tampered cookie should produce empty session, got %#v", s.Get("user"))
	}
}

func TestExpiredCookie(t *testing.T) {
	m := testManager(t)
	m.cfg.MaxAge = -time.Second
	s := newSession(m)
	s.Set("user", "alice")
	rec := httptest.NewRecorder()
	if err := m.save(rec, s); err != nil {
		t.Fatal(err)
	}
	cookie := rec.Result().Cookies()[0]
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookie)
	if got := m.load(req).Get("user"); got != nil {
		t.Fatalf("expired session = %#v", got)
	}
}

func TestRegenerate(t *testing.T) {
	m := testManager(t)
	s := newSession(m)
	oldID := s.ID()
	token1, err := CSRFToken(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Regenerate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.ID() == oldID {
		t.Fatal("session ID should change")
	}
	token2, err := CSRFToken(s)
	if err != nil {
		t.Fatal(err)
	}
	if token1 == token2 {
		t.Fatal("CSRF token should rotate")
	}
}

func TestCSRFMiddleware(t *testing.T) {
	m := testManager(t)
	s := newSession(m)
	token, _ := CSRFToken(s)
	_ = m

	nextCalled := 0
	next := func(c *web.Context) error {
		nextCalled++
		return c.String(http.StatusOK, "ok")
	}
	h := CSRFMiddleware()(next)

	newCtx := func(method, header, form string) (*web.Context, *httptest.ResponseRecorder) {
		var body *strings.Reader
		if form != "" {
			body = strings.NewReader(form)
		} else {
			body = strings.NewReader("")
		}
		req := httptest.NewRequest(method, "/", body)
		if form != "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if header != "" {
			req.Header.Set("X-CSRF-Token", header)
		}
		rec := httptest.NewRecorder()
		c := web.NewContext(rec, req)
		c.SetSession(s)
		return c, rec
	}

	c, _ := newCtx(http.MethodGet, "", "")
	if err := h(c); err != nil || nextCalled != 1 {
		t.Fatalf("GET: err=%v called=%d", err, nextCalled)
	}

	c, _ = newCtx(http.MethodPost, token, "")
	if err := h(c); err != nil || nextCalled != 2 {
		t.Fatalf("POST header: err=%v called=%d", err, nextCalled)
	}

	c, _ = newCtx(http.MethodPost, "", "_csrf="+token)
	if err := h(c); err != nil || nextCalled != 3 {
		t.Fatalf("POST form: err=%v called=%d", err, nextCalled)
	}

	c, _ = newCtx(http.MethodPost, "", "")
	err := h(c)
	var he *web.HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("missing token error = %v", err)
	}

	c, _ = newCtx(http.MethodPost, "", "")
	c.Request().Header.Set("Authorization", "Bearer x")
	if err := h(c); err != nil {
		t.Fatalf("bearer skip: %v", err)
	}

	c, _ = newCtx(http.MethodPost, "", "")
	c.Request().Header.Set("Authorization", "Bearer ")
	if err := h(c); err == nil {
		t.Fatal("empty bearer token skipped CSRF")
	}

	c, _ = newCtx(http.MethodPost, "", "")
	c.Request().Header.Set("Authorization", "Basic x")
	if err := h(c); err == nil {
		t.Fatal("non-bearer authorization skipped CSRF")
	}
}

func TestCSRFMiddlewareRejectsOversizedForm(t *testing.T) {
	m := testManager(t)
	s := newSession(m)
	_, _ = CSRFToken(s)
	h := CSRFMiddleware()(func(c *web.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	body := "_csrf=" + strings.Repeat("a", maxCSRFFormBody)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	c := web.NewContext(rec, req)
	c.SetSession(s)

	err := h(c)
	var he *web.HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized form error = %v", err)
	}
}

func TestDestroySetsExpiredCookie(t *testing.T) {
	m := testManager(t)
	h := m.Middleware()(func(c *web.Context) error {
		if err := c.Session().Destroy(context.Background()); err != nil {
			return err
		}
		return c.String(http.StatusOK, "ok")
	})
	rec := httptest.NewRecorder()
	if err := h(web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatalf("cookies = %#v", cookies)
	}
}
