package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/baibanser/modra/web"
)

func ExampleErrorf() {
	err := web.Errorf(http.StatusNotFound, "not_found", "post %d missing", 7)
	fmt.Println(err.Status, err.Code, err.Message)
	// Output: 404 not_found post 7 missing
}

func ExampleSecurityHeaders() {
	rec := httptest.NewRecorder()
	c := web.NewContext(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	handler := web.SecurityHeaders()(func(*web.Context) error { return nil })
	_ = handler(c)
	fmt.Println(rec.Header().Get("X-Content-Type-Options"), rec.Header().Get("X-Frame-Options"))
	// Output: nosniff DENY
}
