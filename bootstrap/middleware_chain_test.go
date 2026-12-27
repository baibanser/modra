package bootstrap

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/metrics"
	"github.com/baibanser/risego/v2/middleware"
	"github.com/baibanser/risego/v2/session"
	"github.com/baibanser/risego/v2/session/memory"
)

// newProbeApp 按生产装配方式构建最小应用：基础设施链（infraMiddlewares）+
// 业务链（businessMiddlewares）+ 健康检查/指标/示例业务路由。
func newProbeApp(t *testing.T, cacheChecks map[string]risego.HealthCheck, ratePerMin int, metricsToken string) *risego.App {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mt := metrics.New()
	opts := []risego.Option{risego.WithAddr(":0"), risego.WithLogger(logger)}
	if len(cacheChecks) > 0 {
		opts = append(opts, risego.WithHealthChecks(cacheChecks))
	}
	app := risego.New(opts...)
	app.UseInfrastructure(infraMiddlewares(logger, mt, 1<<20)...)
	app.Use(businessMiddlewares(memory.New(), session.Config{
		CookieName:      "fastadmin_session",
		Secure:          true,
		SameSite:        "Lax",
		IdleTimeout:     30 * time.Minute,
		AbsoluteTimeout: 24 * time.Hour,
	}, middleware.RateLimit(ratePerMin, time.Minute))...)
	app.Routes(func(r *risego.Router) {
		if metricsToken != "" {
			r.Get("/metrics", metricsEndpoint(mt, metricsToken))
		}
		r.Get("/biz", func(c *risego.Context) error { return c.Success("ok", map[string]any{"status": "ok"}) })
	})
	return app
}

func TestInfraEndpointsBypassBusinessChain(t *testing.T) {
	app := newProbeApp(t, map[string]risego.HealthCheck{
		"redis": func(context.Context) error { return nil },
	}, 2, "s3cret-token")
	h := app.Handler()

	// /healthz、/readyz 连续请求不受业务限流（ratePerMin=2）影响，且具备安全头、无会话 Cookie。
	for _, path := range []string{"/healthz", "/readyz"} {
		for i := 0; i < 5; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s 第 %d 次请求应 200，实际 %d body=%s", path, i+1, rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("%s 缺少安全头 X-Content-Type-Options: %q", path, got)
			}
			if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
				t.Errorf("%s 缺少自定义 CSP: %q", path, csp)
			}
			if sc := rec.Header().Get("Set-Cookie"); sc != "" {
				t.Errorf("%s 不应启动 Session，实际 Set-Cookie=%q", path, sc)
			}
		}
	}

	// 基础设施端点的 405 响应也只走基础设施链：POST /healthz 不带 CSRF 应为 405 而非 403。
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz 应返回 405，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("POST /healthz 405 响应缺少安全头: %q", got)
	}

	// /metrics 自鉴权：无/错 token 401，正确 token 200。
	for _, tc := range []struct {
		auth string
		want int
	}{
		{"", http.StatusUnauthorized},
		{"Bearer wrong", http.StatusUnauthorized},
		{"Bearer s3cret-token", http.StatusOK},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("/metrics Authorization=%q 应返回 %d，实际 %d", tc.auth, tc.want, rec.Code)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("/metrics 缺少基础设施安全头")
		}
	}

	// 业务路由仍受业务链约束：超限返回 429；无 CSRF 的写请求返回 403。
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/biz", nil))
		if i < 2 && rec.Code != http.StatusOK {
			t.Fatalf("GET /biz 第 %d 次应 200，实际 %d", i+1, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("GET /biz 超限应 429，实际 %d", rec.Code)
		}
	}
	csrfApp := newProbeApp(t, nil, 100, "")
	rec = httptest.NewRecorder()
	csrfApp.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/biz", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST /biz 无 CSRF 应 403，实际 %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestReadyzReportsFailingCheck(t *testing.T) {
	app := newProbeApp(t, map[string]risego.HealthCheck{
		"redis": func(context.Context) error { return errors.New("redis down") },
	}, 100, "")
	h := app.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz 依赖失败应 503，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "redis") {
		t.Fatalf("/readyz 失败响应应包含失败项名称 redis: %s", rec.Body.String())
	}
}
