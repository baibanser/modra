package web_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modra-framework/modra/web"
)

func BenchmarkBindJSON(b *testing.B) {
	payload := []byte(`{"name":"modra","count":3}`)
	var value struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		c := web.NewContext(httptest.NewRecorder(), req)
		if err := c.BindJSON(&value); err != nil {
			b.Fatal(err)
		}
	}
}
