package main

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/session"
	"github.com/baibanser/modra/testkit"
	"github.com/baibanser/modra/validation"
	"github.com/baibanser/modra/view"
	"github.com/baibanser/modra/web"
)

var csrfPattern = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

func setupWeb(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()

	engine, err := view.New("views")
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}
	mgr, err := session.New(session.Config{
		Key:    []byte("0123456789abcdef0123456789abcdef"),
		MaxAge: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}

	app := testkit.NewApp(t,
		testkit.WithModules(newModule()),
		testkit.WithAppOptions(
			modra.Validator(validation.New()),
			modra.Renderer(engine),
			modra.Middleware(web.SecurityHeaders(), mgr.Middleware(), session.CSRFMiddleware()),
		),
	)
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := srv.Client()
	client.Jar = jar
	return srv, client
}

func TestSessionKeyRequiresEnvironment(t *testing.T) {
	t.Setenv("SESSION_KEY", "")
	if _, err := sessionKey(); err == nil || !strings.Contains(err.Error(), "SESSION_KEY is not set") {
		t.Fatalf("missing SESSION_KEY err = %v", err)
	}
	t.Setenv("SESSION_KEY", strings.Repeat("ab", 32))
	key, err := sessionKey()
	if err != nil || len(key) != 32 {
		t.Fatalf("valid SESSION_KEY = %x, %v", key, err)
	}
}

func TestSessionSecureConfig(t *testing.T) {
	t.Setenv("SESSION_SECURE", "")
	if sessionSecure() {
		t.Fatal("default SESSION_SECURE should be false")
	}
	t.Setenv("SESSION_SECURE", "true")
	if !sessionSecure() {
		t.Fatal("SESSION_SECURE=true not honored")
	}
	t.Setenv("SESSION_SECURE", "invalid")
	if sessionSecure() {
		t.Fatal("invalid SESSION_SECURE should default false")
	}
}

func TestSecurityHeadersOnLoginPage(t *testing.T) {
	srv, client := setupWeb(t)
	resp, _ := getBody(t, client, srv.URL+"/login")
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := resp.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
}

func getBody(t *testing.T, client *http.Client, url string) (*http.Response, string) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(data)
}

func csrfToken(t *testing.T, client *http.Client, srv *httptest.Server) string {
	t.Helper()
	resp, body := getBody(t, client, srv.URL+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page status = %d, body = %s", resp.StatusCode, body)
	}
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("csrf token not found in %q", body)
	}
	return match[1]
}

func sessionCookie(t *testing.T, client *http.Client, srv *httptest.Server) string {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range client.Jar.Cookies(u) {
		if c.Name == "modra_session" {
			return c.Value
		}
	}
	return ""
}

func TestLoginFlowAndFixation(t *testing.T) {
	srv, client := setupWeb(t)
	token := csrfToken(t, client, srv)
	before := sessionCookie(t, client, srv)
	if before == "" {
		t.Fatal("expected a session cookie from GET /login")
	}

	resp, err := client.PostForm(srv.URL+"/login", url.Values{
		"email":    {"admin@example.com"},
		"password": {"secret"},
		"_csrf":    {token},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), "Dashboard") {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, data)
	}
	if !strings.Contains(string(data), "admin@example.com") {
		t.Fatalf("dashboard user missing: %s", data)
	}

	after := sessionCookie(t, client, srv)
	if after == "" || after == before {
		t.Fatalf("session cookie should rotate: before=%q after=%q", before, after)
	}

	resp, body := getBody(t, client, srv.URL+"/dashboard")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Dashboard") {
		t.Fatalf("dashboard status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestLoginValidation(t *testing.T) {
	srv, client := setupWeb(t)
	token := csrfToken(t, client, srv)

	resp, err := client.PostForm(srv.URL+"/login", url.Values{
		"email":    {""},
		"password": {""},
		"_csrf":    {token},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, data)
	}
	if !strings.Contains(string(data), "email is required") {
		t.Fatalf("validation message missing: %s", data)
	}

	resp, err = client.PostForm(srv.URL+"/login", url.Values{
		"email":    {"admin@example.com"},
		"password": {"wrong!!"},
		"_csrf":    {token},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(data), "Invalid email or password") {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, data)
	}
}

func TestCSRFRejected(t *testing.T) {
	srv, client := setupWeb(t)
	resp, err := client.PostForm(srv.URL+"/login", url.Values{
		"email":    {"admin@example.com"},
		"password": {"secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, data)
	}
	if !strings.Contains(string(data), "csrf_failed") {
		t.Fatalf("body = %s", data)
	}
}

func TestLogout(t *testing.T) {
	srv, client := setupWeb(t)
	token := csrfToken(t, client, srv)
	resp, err := client.PostForm(srv.URL+"/login", url.Values{
		"email":    {"admin@example.com"},
		"password": {"secret"},
		"_csrf":    {token},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	_, body := getBody(t, client, srv.URL+"/dashboard")
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("logout csrf token not found: %s", body)
	}

	noRedirect := srv.Client()
	noRedirect.Jar = client.Jar
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	resp, err = noRedirect.PostForm(srv.URL+"/logout", url.Values{"_csrf": {match[1]}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout status = %d", resp.StatusCode)
	}

	resp, err = noRedirect.Get(srv.URL + "/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("dashboard after logout = %d, location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}
