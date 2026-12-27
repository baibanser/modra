package bootstrap

import (
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/baibanser/modra/app/admin/settings"
)

func TestResolveAppAddr(t *testing.T) {
	t.Setenv("APP_ADDR", "")
	if got := resolveAppAddr(AppConfig{}); got != ":8080" {
		t.Fatalf("默认地址 = %q，want :8080", got)
	}
	t.Setenv("APP_ADDR", ":9090")
	if got := resolveAppAddr(AppConfig{}); got != ":9090" {
		t.Fatalf("APP_ADDR 兼容回退 = %q，want :9090", got)
	}
	if got := resolveAppAddr(AppConfig{Addr: ":7070"}); got != ":7070" {
		t.Fatalf("yaml addr 应优先于 APP_ADDR，实际 %q", got)
	}
}

func TestResolveCacheConfig(t *testing.T) {
	t.Setenv("REDIS_ADDR", "")
	cfg, err := resolveCacheConfig(CacheConfig{})
	if err != nil || cfg.Driver != "memory" {
		t.Fatalf("未配置时应为 memory: %+v %v", cfg, err)
	}
	if _, err := resolveCacheConfig(CacheConfig{Driver: "redis"}); err == nil {
		t.Fatal("driver=redis 缺 addr 应报错")
	}
	if _, err := resolveCacheConfig(CacheConfig{Driver: "bogus"}); err == nil {
		t.Fatal("未知 driver 应报错")
	}
	t.Setenv("REDIS_ADDR", "127.0.0.1:6379")
	cfg, err = resolveCacheConfig(CacheConfig{})
	if err != nil || cfg.Driver != "redis" || cfg.Addr != "127.0.0.1:6379" {
		t.Fatalf("REDIS_ADDR 兼容回退失败: %+v %v", cfg, err)
	}
	cfg, err = resolveCacheConfig(CacheConfig{Driver: "redis", Addr: "redis.local:6379", Password: "p", DB: 2})
	if err != nil || cfg.Addr != "redis.local:6379" || cfg.Password != "p" || cfg.DB != 2 {
		t.Fatalf("yaml/env 配置应优先于 REDIS_ADDR: %+v %v", cfg, err)
	}
	if _, err := resolveCacheConfig(CacheConfig{Driver: "memory"}); err != nil {
		t.Fatalf("显式 memory 应允许: %v", err)
	}
}

func TestResolveSessionConfigPriority(t *testing.T) {
	_ = os.Unsetenv("ADMIN_SESSION_INSECURE")
	adminCfg := settings.Config{}.WithDefaults()
	adminCfg.SessionCookieName = "legacy_cookie"
	adminCfg.SessionIdleTimeout = 10 * time.Minute

	// session.yaml 优先于 admin.yaml 旧字段。
	got, err := resolveSessionConfig(SessionConfig{CookieName: "gc", IdleTimeout: 15 * time.Minute, AbsoluteTimeout: 2 * time.Hour}, adminCfg)
	if err != nil {
		t.Fatal(err)
	}
	if got.CookieName != "gc" || got.IdleTimeout != 15*time.Minute || got.AbsoluteTimeout != 2*time.Hour {
		t.Fatalf("session.yaml 应优先生效: %+v", got)
	}
	// session.yaml 缺省 → 回退 admin.yaml 旧字段。
	got, err = resolveSessionConfig(SessionConfig{}, adminCfg)
	if err != nil {
		t.Fatal(err)
	}
	if got.CookieName != "legacy_cookie" || got.IdleTimeout != 10*time.Minute || got.AbsoluteTimeout != 24*time.Hour {
		t.Fatalf("admin.yaml 兼容回退失败: %+v", got)
	}
	if _, err := resolveSessionConfig(SessionConfig{IdleTimeout: -time.Second}, adminCfg); err == nil {
		t.Fatal("负超时应报错")
	}
}

func TestConfigSchemasCurrentDir(t *testing.T) {
	dir := "../config"
	for _, p := range configSchemas() {
		if p.Validate == nil {
			t.Fatalf("schema %s 缺少 Validate", p.Name)
		}
		if problems := p.Validate(dir); len(problems) != 0 {
			t.Errorf("schema %s 校验现有 config 失败: %v", p.Name, problems)
		}
	}
}

func TestResolveTrustedProxies(t *testing.T) {
	t.Setenv("RISEGO_TRUSTED_PROXIES", "")
	got, err := resolveTrustedProxies(AppConfig{})
	if err != nil || len(got) != 0 {
		t.Fatalf("默认应为空直连模式: %v %v", got, err)
	}
	got, err = resolveTrustedProxies(AppConfig{TrustedProxies: []string{"127.0.0.1/32", "10.0.0.0/8"}})
	if err != nil || len(got) != 2 || got[0] != "127.0.0.1/32" {
		t.Fatalf("yaml CIDR 解析异常: %v %v", got, err)
	}
	t.Setenv("RISEGO_TRUSTED_PROXIES", "192.168.1.0/24, 127.0.0.1/32")
	got, err = resolveTrustedProxies(AppConfig{TrustedProxies: []string{"10.0.0.0/8"}})
	if err != nil || len(got) != 2 || got[0] != "192.168.1.0/24" {
		t.Fatalf("环境变量应覆盖 yaml: %v %v", got, err)
	}
	t.Setenv("RISEGO_TRUSTED_PROXIES", "")
	if _, err := resolveTrustedProxies(AppConfig{TrustedProxies: []string{"not-a-cidr"}}); err == nil {
		t.Fatal("非法 CIDR 应报错")
	}
	t.Setenv("RISEGO_TRUSTED_PROXIES", "0.0.0.0/0")
	if _, err := resolveTrustedProxies(AppConfig{}); err == nil {
		t.Fatal("/0 通配应被拒绝")
	}
}

func TestKeepLoginSecretValidation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Setenv("ADMIN_KEEP_LOGIN_SECRET", "")
	t.Setenv("RISEGO_AUTH_SECRET", "")
	if _, err := keepLoginSecret(logger, false); err == nil {
		t.Fatal("非调试模式缺失密钥应 fail-fast")
	}
	secret, err := keepLoginSecret(logger, true)
	if err != nil || len(secret) == 0 {
		t.Fatalf("调试模式应允许临时密钥: %v", err)
	}
	short := "0123456789abcdef"
	t.Setenv("ADMIN_KEEP_LOGIN_SECRET", short)
	if _, err := keepLoginSecret(logger, false); err == nil {
		t.Fatal("非调试模式短密钥应报错")
	}
	if _, err := keepLoginSecret(logger, true); err != nil {
		t.Fatalf("调试模式短密钥应仅告警: %v", err)
	}
	strong := "0123456789abcdef0123456789abcdef"
	t.Setenv("ADMIN_KEEP_LOGIN_SECRET", strong)
	got, err := keepLoginSecret(logger, false)
	if err != nil || string(got) != strong {
		t.Fatalf("合法密钥应通过: %v", err)
	}
}
