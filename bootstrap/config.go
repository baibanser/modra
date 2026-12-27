package bootstrap

import (
	"net"
	"os"
	"strings"
	"time"

	"github.com/baibanser/modra/app/admin/settings"
	apisettings "github.com/baibanser/modra/app/api/settings"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2/config"
	"github.com/baibanser/risego/v2/errs"
	"github.com/baibanser/risego/v2/session"
)

// configDir 是项目配置目录（config.Load 默认即可，但显式统一便于 ConfigDir/ConfigSchemas 一致）。
const configDir = "config"

// AppConfig 应用配置（config/app.yaml；env RISEGO_APP_ADDR 覆盖优先）。
// 监听地址优先级：RISEGO_APP_ADDR > config/app.yaml addr > APP_ADDR（兼容旧变量）> ":8080"。
// TrustedProxies 为受信反向代理 CIDR 列表（如 127.0.0.1/32、10.0.0.0/8），
// 默认空表示直连模式（忽略 X-Forwarded-For）；环境变量 RISEGO_TRUSTED_PROXIES 以逗号分隔覆盖。
type AppConfig struct {
	Addr           string   `yaml:"addr"`
	TrustedProxies []string `yaml:"trusted_proxies" config:"-"`
}

// CacheConfig 缓存/会话存储配置（config/cache.yaml；env 前缀 RISEGO_CACHE_）。
// driver 支持 memory（默认）/ redis；配置旧变量 REDIS_ADDR 时按 driver=redis 兼容回退（addr 优先级低于 yaml/env）。
type CacheConfig struct {
	Driver   string `yaml:"driver"`
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

// SessionConfig 全局 Session 配置（config/session.yaml；env 前缀 RISEGO_SESSION_）。
// 优先级：RISEGO_SESSION_* > config/session.yaml > config/admin.yaml 旧 session_* 字段（兼容回退）> 默认值。
type SessionConfig struct {
	CookieName      string        `yaml:"cookie_name"`
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	AbsoluteTimeout time.Duration `yaml:"absolute_timeout"`
}

// QueueConfig 队列 Worker 配置（config/queue.yaml；env 前缀 RISEGO_QUEUE_）。
// 当前未接入队列 Worker：启动期与 config:check 会做类型化解析与合法性校验，避免未知/非法字段潜伏。
type QueueConfig struct {
	Driver      string `yaml:"driver"`
	Concurrency int    `yaml:"concurrency"`
}

// IndexConfig 前台模块配置占位（config/index.yaml；env 前缀 RISEGO_INDEX_）。
// 当前前台模块无运行时配置项；新增字段须在此声明 yaml 标签并由 app/index 经 bootstrap 注入消费。
type IndexConfig struct{}

// resolveAppAddr 解析监听地址：config.Load 已让 RISEGO_APP_ADDR 覆盖 cfg.Addr；
// 空值时兼容旧变量 APP_ADDR，最后回落 ":8080"。
func resolveAppAddr(cfg AppConfig) string {
	if addr := strings.TrimSpace(cfg.Addr); addr != "" {
		return addr
	}
	if addr := strings.TrimSpace(os.Getenv("APP_ADDR")); addr != "" {
		return addr
	}
	return ":8080"
}

// resolveTrustedProxies 归一化并校验受信代理 CIDR：
// 优先级 RISEGO_TRUSTED_PROXIES（逗号分隔）> config/app.yaml trusted_proxies；默认空（不信任任何代理）。
// 拒绝非法 CIDR 与 /0 通配（避免信任任意来源的 X-Forwarded-For）。
func resolveTrustedProxies(cfg AppConfig) ([]string, error) {
	raw := cfg.TrustedProxies
	if env, ok := os.LookupEnv("RISEGO_TRUSTED_PROXIES"); ok && strings.TrimSpace(env) != "" {
		raw = strings.Split(env, ",")
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			return nil, errs.NewError("invalid_argument",
				"bootstrap: 非法 trusted_proxies CIDR "+item+"（示例 127.0.0.1/32 或 10.0.0.0/8）")
		}
		if ones, _ := network.Mask.Size(); ones == 0 {
			return nil, errs.NewError("invalid_argument",
				"bootstrap: trusted_proxies 禁止 /0 通配（会信任任意来源的 X-Forwarded-For）: "+item)
		}
		out = append(out, network.String())
	}
	return out, nil
}

// resolveCacheConfig 归一化缓存驱动并校验必填地址；兼容旧变量 REDIS_ADDR。
func resolveCacheConfig(cfg CacheConfig) (CacheConfig, error) {
	cfg.Driver = strings.ToLower(strings.TrimSpace(cfg.Driver))
	cfg.Addr = strings.TrimSpace(cfg.Addr)
	if cfg.Addr == "" {
		cfg.Addr = strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	}
	if cfg.Driver == "" {
		if cfg.Addr != "" {
			cfg.Driver = "redis"
		} else {
			cfg.Driver = "memory"
		}
	}
	if cfg.DB < 0 {
		return cfg, errs.NewError("invalid_argument", "bootstrap: cache.db 不得为负数")
	}
	switch cfg.Driver {
	case "memory":
	case "redis":
		if cfg.Addr == "" {
			return cfg, errs.NewError("invalid_argument",
				"bootstrap: cache.driver=redis 时 addr 必填（config/cache.yaml addr、RISEGO_CACHE_ADDR 或兼容变量 REDIS_ADDR）")
		}
	default:
		return cfg, errs.NewError("invalid_argument",
			"bootstrap: 不支持的 cache.driver "+cfg.Driver+"（可选 memory/redis）")
	}
	return cfg, nil
}

// resolveSessionConfig 把 SessionConfig 与后台旧配置合并为框架 session.Config。
// 本地 HTTP 开发可通过 ADMIN_SESSION_INSECURE=true 或 config/admin.yaml session_insecure 关闭 Secure。
func resolveSessionConfig(cfg SessionConfig, adminCfg settings.Config) (session.Config, error) {
	if cfg.IdleTimeout < 0 || cfg.AbsoluteTimeout < 0 {
		return session.Config{}, errs.NewError("invalid_argument", "bootstrap: session 超时不得为负数")
	}
	cookie := strings.TrimSpace(cfg.CookieName)
	if cookie == "" {
		cookie = strings.TrimSpace(adminCfg.SessionCookieName)
	}
	if cookie == "" {
		cookie = "fastadmin_session"
	}
	idle := cfg.IdleTimeout
	if idle == 0 {
		idle = adminCfg.SessionIdleTimeout
	}
	if idle <= 0 {
		idle = 30 * time.Minute
	}
	absolute := cfg.AbsoluteTimeout
	if absolute == 0 {
		absolute = adminCfg.SessionAbsoluteTimeout
	}
	if absolute <= 0 {
		absolute = 24 * time.Hour
	}
	insecure := adminCfg.SessionInsecure || envBool("ADMIN_SESSION_INSECURE", false)
	return session.Config{
		CookieName:      cookie,
		Secure:          !insecure,
		SameSite:        "Lax",
		IdleTimeout:     idle,
		AbsoluteTimeout: absolute,
		AllowInsecure:   insecure,
	}, nil
}

// validateQueueConfig 校验队列配置（driver 仅 postgres，并发数不得为负）。
func validateQueueConfig(cfg QueueConfig) error {
	driver := strings.ToLower(strings.TrimSpace(cfg.Driver))
	if driver == "" {
		driver = "postgres"
	}
	if driver != "postgres" {
		return errs.NewError("invalid_argument", "bootstrap: 不支持的 queue.driver "+cfg.Driver+"（仅支持 postgres）")
	}
	if cfg.Concurrency < 0 {
		return errs.NewError("invalid_argument", "bootstrap: queue.concurrency 不得为负数")
	}
	return nil
}

// configSchemas 返回 config:check 的类型化校验闭包：默认值补齐前的 YAML 严格解析
// （拒绝未知字段/错误类型）与关键语义校验，覆盖全部 config/*.yaml。
func configSchemas() []config.Schema {
	return []config.Schema{
		{Name: "log", Validate: validateConfig(func(dir string) error {
			cfg, err := config.Load[LogConfig]("log", config.WithDir(dir))
			if err != nil {
				return err
			}
			_, err = newLogger(cfg)
			return err
		})},
		{Name: "database", Validate: validateConfig(func(dir string) error {
			_, err := config.Load[DatabaseConfig]("database", config.WithDir(dir))
			return err
		})},
		{Name: "admin", Validate: validateConfig(func(dir string) error {
			_, err := config.Load[settings.Config]("admin", config.WithDir(dir))
			return err
		})},
		{Name: "api", Validate: validateConfig(func(dir string) error {
			_, err := config.Load[apisettings.Config]("api", config.WithDir(dir))
			return err
		})},
		{Name: "storage", Validate: validateConfig(func(dir string) error {
			_, err := config.Load[storage.Config]("storage", config.WithDir(dir))
			return err
		})},
		{Name: "app", Validate: validateConfig(func(dir string) error {
			cfg, err := config.Load[AppConfig]("app", config.WithDir(dir))
			if err != nil {
				return err
			}
			_, err = resolveTrustedProxies(cfg)
			return err
		})},
		{Name: "cache", Validate: validateConfig(func(dir string) error {
			cfg, err := config.Load[CacheConfig]("cache", config.WithDir(dir))
			if err != nil {
				return err
			}
			_, err = resolveCacheConfig(cfg)
			return err
		})},
		{Name: "session", Validate: validateConfig(func(dir string) error {
			cfg, err := config.Load[SessionConfig]("session", config.WithDir(dir))
			if err != nil {
				return err
			}
			adminCfg, err := config.Load[settings.Config]("admin", config.WithDir(dir))
			if err != nil {
				return err
			}
			_, err = resolveSessionConfig(cfg, adminCfg.WithDefaults())
			return err
		})},
		{Name: "queue", Validate: validateConfig(func(dir string) error {
			cfg, err := config.Load[QueueConfig]("queue", config.WithDir(dir))
			if err != nil {
				return err
			}
			return validateQueueConfig(cfg)
		})},
		{Name: "index", Validate: validateConfig(func(dir string) error {
			_, err := config.Load[IndexConfig]("index", config.WithDir(dir))
			return err
		})},
	}
}

// validateConfig 把具体配置加载/校验错误转换为 config.Schema 所需的 []string。
func validateConfig(check func(dir string) error) func(dir string) []string {
	return func(dir string) []string {
		if err := check(dir); err != nil {
			return []string{err.Error()}
		}
		return nil
	}
}
