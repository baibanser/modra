package settings

import "testing"

func TestCookieSecure(t *testing.T) {
	if (&Config{SessionInsecure: false}).CookieSecure() != true {
		t.Fatal("默认 HTTPS 场景 Cookie 应带 Secure")
	}
	if (&Config{SessionInsecure: true}).CookieSecure() != false {
		t.Fatal("开发 HTTP 场景 Cookie 不应带 Secure")
	}
}
