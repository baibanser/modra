package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestContext(method, target string, body io.Reader) (*Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(method, target, body)
	rec := httptest.NewRecorder()
	return NewContext(rec, req), rec
}

func TestJSON(t *testing.T) {
	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := c.JSON(http.StatusCreated, map[string]string{"message": "hi"}); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("content-type = %q", got)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["message"] != "hi" {
		t.Fatalf("body = %v", body)
	}
}

func TestStringAndNoContent(t *testing.T) {
	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := c.String(http.StatusOK, "hello"); err != nil {
		t.Fatalf("String: %v", err)
	}
	if rec.Body.String() != "hello" {
		t.Fatalf("body = %q", rec.Body.String())
	}

	c2, rec2 := newTestContext(http.MethodGet, "/", nil)
	if err := c2.NoContent(http.StatusNoContent); err != nil {
		t.Fatalf("NoContent: %v", err)
	}
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", rec2.Body.String())
	}
}

func TestBindJSON(t *testing.T) {
	type input struct {
		Name string `json:"name"`
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"modra"}`))
	req.Header.Set("Content-Type", "application/json")
	c := NewContext(httptest.NewRecorder(), req)

	var in input
	if err := c.BindJSON(&in); err != nil {
		t.Fatalf("BindJSON: %v", err)
	}
	if in.Name != "modra" {
		t.Fatalf("name = %q", in.Name)
	}
}

func TestBindJSONRejectsUnknownField(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"unknown":1}`))
	req.Header.Set("Content-Type", "application/json")
	c := NewContext(httptest.NewRecorder(), req)

	var in struct {
		Name string `json:"name"`
	}
	err := c.BindJSON(&in)
	var he *HTTPError
	if !errors.As(err, &he) {
		t.Fatalf("error = %v, want *HTTPError", err)
	}
	if he.Status != http.StatusBadRequest || he.Code != "invalid_json" {
		t.Fatalf("error = %+v", he)
	}
}

func TestBindJSONRejectsEmptyBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
	req.Header.Set("Content-Type", "application/json")
	c := NewContext(httptest.NewRecorder(), req)

	var in struct {
		Name string `json:"name"`
	}
	err := c.BindJSON(&in)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusBadRequest {
		t.Fatalf("error = %v, want 400", err)
	}
}

func TestBindJSONRejectsWrongContentType(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"modra"}`))
	req.Header.Set("Content-Type", "text/plain")
	c := NewContext(httptest.NewRecorder(), req)

	var in struct {
		Name string `json:"name"`
	}
	err := c.BindJSON(&in)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("error = %v, want 415", err)
	}
}

func TestBindJSONRejectsTrailingJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}{"name":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	c := NewContext(httptest.NewRecorder(), req)

	var in struct {
		Name string `json:"name"`
	}
	err := c.BindJSON(&in)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusBadRequest {
		t.Fatalf("error = %v, want 400", err)
	}
}

func TestBindJSONRejectsOversizedBody(t *testing.T) {
	body := `{"name":"` + strings.Repeat("a", maxJSONBody) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c := NewContext(httptest.NewRecorder(), req)

	var in struct {
		Name string `json:"name"`
	}
	err := c.BindJSON(&in)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("error = %v, want 413", err)
	}
}

func TestErrorHandler(t *testing.T) {
	logger := testLogger()
	h := RequestID()(ErrorHandler(logger)(func(*Context) error {
		return ErrNotFound
	}))

	c, rec := newTestContext(http.MethodGet, "/missing", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID")
	}
	var body struct {
		Error struct {
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != "not_found" {
		t.Fatalf("code = %q", body.Error.Code)
	}
	if body.Error.RequestID == "" {
		t.Fatal("missing error.request_id")
	}
}

func TestErrorHandlerUnknownError(t *testing.T) {
	logger := testLogger()
	h := RequestID()(ErrorHandler(logger)(func(*Context) error {
		return errors.New("boom")
	}))

	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestErrorHandlerWroteResponseNoDoubleWrite(t *testing.T) {
	h := RequestID()(ErrorHandler(testLogger())(func(c *Context) error {
		c.Response().WriteHeader(http.StatusAccepted)
		if _, err := io.WriteString(c.Response(), "partial"); err != nil {
			return err
		}
		return ErrInternal
	}))
	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler error = %v, want nil after response written", err)
	}
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
	if rec.Body.String() != "partial" {
		t.Fatalf("body = %q, want original body only", rec.Body.String())
	}
}

func TestErrorHandlerSanitizesServerErrors(t *testing.T) {
	h := ErrorHandler(testLogger())(func(*Context) error {
		return Errorf(http.StatusInternalServerError, "db_error", "secret database host")
	})
	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != "internal" || body.Error.Message != "internal server error" {
		t.Fatalf("error body = %#v", body.Error)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("5xx body leaked internal detail: %s", rec.Body.String())
	}
}

func TestQueryValues(t *testing.T) {
	c, _ := newTestContext(http.MethodGet, "/?name=modra&page=2", nil)
	if got := c.Query("name"); got != "modra" {
		t.Fatalf("Query(name) = %q", got)
	}
	if got := c.Query("page"); got != "2" {
		t.Fatalf("Query(page) = %q", got)
	}
	if got := c.Query("missing"); got != "" {
		t.Fatalf("Query(missing) = %q", got)
	}
}

func TestRecovery(t *testing.T) {
	logger := testLogger()
	h := Recovery(logger)(func(*Context) error {
		panic("boom")
	})

	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestRequestID(t *testing.T) {
	h := RequestID()(func(c *Context) error {
		return c.JSON(http.StatusOK, map[string]string{"request_id": c.RequestID()})
	})

	c, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID")
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["request_id"] != rec.Header().Get("X-Request-ID") {
		t.Fatalf("body request_id = %q, header = %q", body["request_id"], rec.Header().Get("X-Request-ID"))
	}
}

func TestRouteInfo(t *testing.T) {
	c, _ := newTestContext(http.MethodGet, "/users/42", nil)
	c.SetRouteInfo(RouteInfo{
		Module: "web",
		Name:   "web.users.show",
		Params: map[string]string{"id": "42"},
	})
	if c.Module() != "web" {
		t.Fatalf("module = %q", c.Module())
	}
	if c.RouteName() != "web.users.show" {
		t.Fatalf("route = %q", c.RouteName())
	}
	if c.Param("id") != "42" {
		t.Fatalf("id = %q", c.Param("id"))
	}
}

func TestErrorHandlerNoRows(t *testing.T) {
	logger := testLogger()
	h := RequestID()(ErrorHandler(logger)(func(*Context) error {
		return sql.ErrNoRows
	}))

	c, rec := newTestContext(http.MethodGet, "/missing", nil)
	if err := h(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

type stubRenderer struct {
	body string
	err  error
}

func (r stubRenderer) Render(ctx context.Context, name string, data any) ([]byte, error) {
	return []byte(r.body), r.err
}

type stubValidator struct {
	err error
}

func (v stubValidator) Validate(input any) error { return v.err }

type stubFieldError struct{}

func (stubFieldError) Error() string { return "validation failed" }
func (stubFieldError) ValidationErrors() map[string][]string {
	return map[string][]string{"email": {"must be valid"}}
}

func TestHTMLAndRedirect(t *testing.T) {
	c, rec := newTestContext(http.MethodGet, "/", nil)
	c.renderer = stubRenderer{body: "<h1>hi</h1>"}
	if err := c.HTML(http.StatusOK, "login", nil); err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if rec.Code != http.StatusOK || rec.Body.String() != "<h1>hi</h1>" {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("content-type = %q", got)
	}

	c2, rec2 := newTestContext(http.MethodGet, "/", nil)
	if err := c2.Redirect(http.StatusSeeOther, "/login"); err != nil {
		t.Fatalf("Redirect: %v", err)
	}
	if rec2.Code != http.StatusSeeOther || rec2.Header().Get("Location") != "/login" {
		t.Fatalf("status=%d location=%q", rec2.Code, rec2.Header().Get("Location"))
	}
}

func TestHTMLWithoutRenderer(t *testing.T) {
	c, _ := newTestContext(http.MethodGet, "/", nil)
	err := c.HTML(http.StatusOK, "login", nil)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusInternalServerError {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateAndFields(t *testing.T) {
	c, _ := newTestContext(http.MethodGet, "/", nil)
	if err := c.Validate(struct{}{}); err == nil {
		t.Fatal("validator not configured should fail")
	}
	c.validator = stubValidator{err: stubFieldError{}}
	if err := c.Validate(struct{}{}); err == nil {
		t.Fatal("expected validation error")
	}

	logger := testLogger()
	h := ErrorHandler(logger)(func(*Context) error { return stubFieldError{} })
	c2, rec := newTestContext(http.MethodGet, "/", nil)
	if err := h(c2); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"fields":{"email":["must be valid"]}`) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "a", Value: "b"})
	rec := httptest.NewRecorder()
	c := NewContext(rec, req)
	got, err := c.Cookie("a")
	if err != nil || got.Value != "b" {
		t.Fatalf("cookie = %#v, %v", got, err)
	}
	c.SetCookie(&http.Cookie{Name: "x", Value: "y"})
	if !strings.Contains(rec.Header().Get("Set-Cookie"), "x=y") {
		t.Fatalf("set-cookie = %q", rec.Header().Get("Set-Cookie"))
	}
}
