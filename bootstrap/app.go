// Package bootstrap 是应用唯一装配点（文档 02 §6）：显式装配，无全局容器（D03）。
package bootstrap

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/admin"
	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/api"
	apisettings "github.com/baibanser/modra/app/api/settings"
	"github.com/baibanser/modra/app/common/cms"
	commonmw "github.com/baibanser/modra/app/common/middleware"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/cache"
	cachememory "github.com/baibanser/risego/v2/cache/memory"
	cacheredis "github.com/baibanser/risego/v2/cache/redis"
	"github.com/baibanser/risego/v2/cli"
	"github.com/baibanser/risego/v2/config"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/baibanser/risego/v2/metrics"
	"github.com/baibanser/risego/v2/middleware"
	"github.com/baibanser/risego/v2/session"
	"github.com/baibanser/risego/v2/session/memory"
	sessionredis "github.com/baibanser/risego/v2/session/redis"
	"html/template"

	commands "github.com/baibanser/modra/app/command"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/routes"
	"github.com/baibanser/risego/v2/view"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// DatabaseConfig 数据库配置（config/database.yaml；env RISEGO_DATABASE_DSN 覆盖优先，ADR-007）。
// DSN 可选：未配置时应用以无数据库模式启动；配置存在但解析/校验失败 MUST 返回错误。
type DatabaseConfig struct {
	DSN      string `yaml:"dsn"`
	MaxConns int    `yaml:"max_conns"`
	MinConns int    `yaml:"min_conns"`
}

// LogConfig 日志配置（config/log.yaml 或 env：RISEGO_LOG_FORMAT / RISEGO_LOG_LEVEL）。
// Format 支持 json/text（默认 text）；Level 支持 debug/info/warn/error（默认 info）。
type LogConfig struct {
	Format string `yaml:"format"`
	Level  string `yaml:"level"`
}

// newLogger 按 LogConfig 构造 slog.Logger；非法 format/level 返回错误（不静默降级）。
func newLogger(cfg LogConfig) (*slog.Logger, error) {
	format := strings.ToLower(strings.TrimSpace(cfg.Format))
	if format == "" {
		format = "text"
	}
	levelStr := strings.ToLower(strings.TrimSpace(cfg.Level))
	if levelStr == "" {
		levelStr = "info"
	}
	var level slog.Level
	switch levelStr {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		return nil, errs.NewError("invalid_argument",
			"bootstrap: 非法日志级别 "+cfg.Level+"（可选 debug/info/warn/error）")
	}
	opts := &slog.HandlerOptions{Level: level}
	switch format {
	case "json":
		return slog.New(slog.NewJSONHandler(os.Stdout, opts)), nil
	case "text":
		return slog.New(slog.NewTextHandler(os.Stdout, opts)), nil
	default:
		return nil, errs.NewError("invalid_argument",
			"bootstrap: 非法日志格式 "+cfg.Format+"（可选 json/text）")
	}
}

// initTracing 在设置 OTEL_EXPORTER_OTLP_ENDPOINT 时安装 OTLP/HTTP TracerProvider，
// 并在停机 StageFlush 刷新导出；未设置时不初始化导出器（no-op）。
// 采样率经 OTEL_TRACES_SAMPLER_ARG（0..1，默认 1）配置。
// 仅 HTTP 入口产生 span；DB/Queue 以 trace_id 字符串透传。
func initTracing(app *risego.App) error {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return nil
	}
	ratio := 1.0
	if raw := os.Getenv("OTEL_TRACES_SAMPLER_ARG"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < 0 || v > 1 {
			return errs.NewError("invalid_argument",
				"bootstrap: OTEL_TRACES_SAMPLER_ARG 须为 0..1 的小数")
		}
		ratio = v
	}
	exporter, err := otlptracehttp.New(context.Background())
	if err != nil {
		return errs.Wrap(err, "internal_error", "bootstrap: 初始化 OTLP 导出器失败")
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", "github.com/baibanser/modra"),
		)),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(tp)
	app.OnShutdown(risego.StageFlush, "otel", func(ctx context.Context) error {
		return tp.Shutdown(ctx)
	})
	return nil
}

// New 构造应用。配置了数据库 DSN（yaml 或 env）时接线数据库连接与就绪检查。
// v1.7.5：返回 error 由调用方（Execute/main）决定退出，不在构造期 os.Exit。
// v1.7.7：配置解析失败向上返回（不再静默降级为无数据库模式）；数据库关闭挂接停机钩子。
func New() (*risego.App, *database.DB, error) {
	// 启动最早阶段显式加载 .env（进程环境变量优先；RISEGO_NO_DOTENV=1 可关闭；缺失 .env 合法）。
	if _, err := config.LoadDotenv(".env"); err != nil {
		return nil, nil, err
	}
	logCfg, err := config.Load[LogConfig]("log", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	logger, err := newLogger(logCfg)
	if err != nil {
		return nil, nil, err
	}
	slog.SetDefault(logger)
	dbCfg, err := config.Load[DatabaseConfig]("database", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	adminCfg, err := config.Load[settings.Config]("admin", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	adminCfg = adminCfg.WithDefaults()
	adminCfg.AppDebug = resolveAppDebug(adminCfg.AppDebug)
	if envBool("ADMIN_SESSION_INSECURE", false) {
		adminCfg.SessionInsecure = true
	}
	apiCfg, err := config.Load[apisettings.Config]("api", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	apiCfg = apiCfg.WithDefaults()
	// 对象存储为全局共享配置（config/storage.yaml；env RISEGO_STORAGE_*），前台/API/后台共用。
	storageCfg, err := config.Load[storage.Config]("storage", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	storageCfg = storageCfg.WithDefaults()
	appCfg, err := config.Load[AppConfig]("app", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	trustedProxies, err := resolveTrustedProxies(appCfg)
	if err != nil {
		return nil, nil, err
	}
	cacheCfg, err := config.Load[CacheConfig]("cache", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	if cacheCfg, err = resolveCacheConfig(cacheCfg); err != nil {
		return nil, nil, err
	}
	sessionYAML, err := config.Load[SessionConfig]("session", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	// Session Cookie 名与超时由 config/session.yaml（兼容回退 config/admin.yaml）决定；
	// 在构造 Redis Session Store 前解析，使 Redis TTL 跟随 absolute_timeout。
	sessionCfg, err := resolveSessionConfig(sessionYAML, adminCfg)
	if err != nil {
		return nil, nil, err
	}
	queueCfg, err := config.Load[QueueConfig]("queue", config.WithDir(configDir))
	if err != nil {
		return nil, nil, err
	}
	if err := validateQueueConfig(queueCfg); err != nil {
		return nil, nil, err
	}
	if _, err := config.Load[IndexConfig]("index", config.WithDir(configDir)); err != nil {
		return nil, nil, err
	}
	// 缓存与会话：config/cache.yaml driver=redis（或兼容变量 REDIS_ADDR）时共用 Redis；否则内存实现（单实例/开发）。
	var cacheStore cache.Store = cachememory.New()
	var sessionStore session.Store = memory.New()
	var redisClient *goredis.Client
	healthChecks := map[string]risego.HealthCheck{}
	if cacheCfg.Driver == "redis" {
		redisClient = goredis.NewClient(&goredis.Options{
			Addr:     cacheCfg.Addr,
			Password: cacheCfg.Password,
			DB:       cacheCfg.DB,
		})
		sessionStore = sessionredis.New(redisClient, sessionCfg.AbsoluteTimeout)
		cacheStore = cacheredis.New(redisClient)
		healthChecks["redis"] = func(ctx context.Context) error {
			return redisClient.Ping(ctx).Err()
		}
	} else {
		slog.Warn("使用内存 Session/缓存（仅适合单实例/开发）；生产请配置 config/cache.yaml driver=redis 或 REDIS_ADDR")
	}
	var db *database.DB
	opts := []risego.Option{
		risego.WithAddr(resolveAppAddr(appCfg)),
		risego.WithLogger(logger),
	}
	if len(trustedProxies) > 0 {
		opts = append(opts, risego.WithTrustedProxies(trustedProxies))
	}
	if len(healthChecks) > 0 {
		opts = append(opts, risego.WithHealthChecks(healthChecks))
	}
	if dbCfg.DSN != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		pool, err := database.Open(ctx, database.Options{
			DSN:      dbCfg.DSN,
			MaxConns: int32(dbCfg.MaxConns),
			MinConns: int32(dbCfg.MinConns),
		})
		if err != nil {
			return nil, nil, err
		}
		var dbOpts []database.DBOption
		// 开发环境开启事务误用守卫：事务闭包内若误用 db 而非 tx 立即报错（v2.1.6 覆盖 Raw/Query/Exec）。
		if adminCfg.AppDebug {
			dbOpts = append(dbOpts, database.WithDebugTxGuard())
		}
		db = database.New(pool, dbOpts...) // 默认严格读取范围（ADR-086）
		opts = append(opts, risego.WithDB(db))
	}
	// 页面模板：view 下按相对路径命名（index/index → index/index.html）。
	// 配置或模板语法错误在 New 期 panic（启动即失败），见 docs/template/。
	// 前台分页由 view/cms/partials/pagination.html 手写模板实现，不注册未使用的 paginate.Links 模板函数。
	opts = append(opts, risego.WithViewConfig(view.Config{Directory: "view"}), risego.WithViewFuncs(template.FuncMap{
		"tagURL": cms.TagURL,
	}))
	app := risego.New(opts...)
	if err := initTracing(app); err != nil {
		return nil, nil, err
	}
	mt := metrics.New()
	secret, err := keepLoginSecret(logger, adminCfg.AppDebug)
	if err != nil {
		return nil, nil, err
	}

	// 基础设施全局链（ADR-102）：健康检查/指标端点在业务中间件之前，同样具备日志、
	// 指标、Trace、Recover、安全头与请求体限制。
	app.UseInfrastructure(infraMiddlewares(logger, mt, adminCfg.Upload.MaxSize+(1<<20))...)
	// 业务全局链（ADR-102）：仅作用于业务路由，基础设施健康检查端点不经限流/Session/CSRF。
	// Redis 驱动下全局/登录限流切到 Redis 计数，避免多实例阈值成倍放大（单机仍保留内存实现）。
	ratePerMin := envInt("RATE_LIMIT_PER_MIN", 600)
	globalRateLimit := middleware.RateLimit(ratePerMin, time.Minute)
	if redisClient != nil {
		globalRateLimit = middleware.RedisRateLimit(redisClient, ratePerMin, time.Minute)
	}
	app.Use(businessMiddlewares(sessionStore, sessionCfg, globalRateLimit)...)
	if db != nil {
		app.OnShutdown(risego.StageClose, "database", func(ctx context.Context) error {
			db.Close()
			return nil
		})
	}
	if redisClient != nil {
		app.OnShutdown(risego.StageClose, "redis", func(ctx context.Context) error {
			return redisClient.Close()
		})
	}

	// 静态路由注册前必须确保目录存在（r.Static 对缺失目录会 panic）。
	if err := ensureRuntimeDirs(); err != nil {
		return nil, nil, err
	}
	// 对象存储：默认 local（storage/uploads）；config/storage.yaml 配置 driver=s3 时启用 S3 兼容对象存储。
	store, err := storage.New(context.Background(), storageCfg)
	if err != nil {
		return nil, nil, err
	}
	slog.Info("对象存储已装配", "driver", store.Driver())

	metricsToken := os.Getenv("METRICS_TOKEN")
	app.Routes(func(r *risego.Router) {
		// /metrics：仅配置 METRICS_TOKEN 时注册并要求 Authorization: Bearer <token>（常量时间比较）；
		// 未配置时不暴露端点，生产请同时置于内网/网关鉴权之后。
		if metricsToken != "" {
			r.Get("/metrics", metricsEndpoint(mt, metricsToken))
		}
		rateLimitKey := rateLimitKeyFactory(redisClient)
		registerModules(r, db, store, admin.Deps{
			DB: db, Cache: cacheStore, Config: adminCfg, Logger: logger, Secret: secret, Auth: routes.RequireAdminIdentity, Storage: store,
			RateLimitKey: rateLimitKey,
			RegisterShutdown: func(name string, fn func(context.Context) error) {
				app.OnShutdown(risego.StageFlush, name, fn)
			},
		}, api.Deps{
			DB: db, Auth: routes.RequireUserIdentity, Storage: store, Cache: cacheStore, Secret: secret, Config: apiCfg, Logger: logger,
			RateLimitKey: rateLimitKey,
		})
		routes.RegisterWeb(r, store)
	})
	return app, db, nil
}

// infraMiddlewares 返回基础设施全局中间件（ADR-102）：作用于全部请求，
// 含内置健康检查（/healthz、/readyz）与自鉴权的 /metrics。
func infraMiddlewares(logger *slog.Logger, mt *metrics.Metrics, maxBody int64) []risego.Middleware {
	return []risego.Middleware{
		middleware.RequestID(),
		middleware.AccessLog(logger),
		middleware.Metrics(mt),
		middleware.Trace(),
		// Recover 位于观测中间件内侧：panic 请求仍写入 AccessLog/Metrics 500。
		middleware.Recover(),
		// CSP 放松 img-src data:/blob:（登录图形验证码为 data URL、上传预览/导出可能用 blob:），
		// style-src 允许 'unsafe-inline'（Vue/ECharts/wangEditor 内联样式）；脚本仍仅允许同源。
		middleware.SecurityHeaders(middleware.SecurityHeadersOptions{
			CSP: "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'",
		}),
		middleware.BodyLimit(maxBody),
		middleware.CORS(middleware.CORSOptions{}),
	}
}

// rateLimitKeyFactory 在 Redis 可用时返回 Redis 限流键工厂，否则返回 nil（调用方回退内存令牌桶）。
func rateLimitKeyFactory(redisClient *goredis.Client) commonmw.RateLimitKeyFactory {
	if redisClient == nil {
		return nil
	}
	return func(n int, window time.Duration, key func(c *risego.Context) string) risego.Middleware {
		return middleware.RedisRateLimitKey(redisClient, n, window, key)
	}
}

// businessMiddlewares 返回业务全局中间件（ADR-102）：仅作用于业务路由，
// 健康检查基础设施端点不经限流/Session/CSRF。
func businessMiddlewares(sessionStore session.Store, sessionCfg session.Config, globalRateLimit risego.Middleware) []risego.Middleware {
	return []risego.Middleware{
		globalRateLimit,
		middleware.Session(sessionStore, sessionCfg),
		csrfWithAPIExemption(),
	}
}

// metricsEndpoint 返回自鉴权的 /metrics 处理器：要求 Authorization: Bearer <token>（常量时间比较）。
func metricsEndpoint(mt *metrics.Metrics, token string) risego.Handler {
	return func(c *risego.Context) error {
		got := c.Header("Authorization")
		if subtle.ConstantTimeCompare([]byte(got), []byte("Bearer "+token)) != 1 {
			return risego.ErrUnauthorized
		}
		c.ServeHTTP(mt.Handler())
		return nil
	}
}

// Execute 装配并进入 CLI 分发（D14）：serve / migrate / route:list / config:check 等。
// 返回 error 由 main 统一记录并决定退出码；接入队列/调度时经 cli.Options 注入 Worker/Scheduler。
func Execute() error {
	app, db, err := New()
	if err != nil {
		return err
	}
	// 后台管理强依赖 PostgreSQL：未配置 DSN 时若继续 serve，登录等接口会在访问 nil DB 时 panic 并返回
	// 难以定位的 {"code":"internal_error"}，因此在启动阶段直接失败并给出明确提示。
	if db == nil && isServeCommand(os.Args[1:]) {
		return errs.NewError("invalid_argument",
			"数据库未配置，无法启动服务：请设置环境变量 RISEGO_DATABASE_DSN（或在 config/database.yaml 配置 dsn）；"+
				"本地开发可在 .env 中配置（启动时自动加载，RISEGO_NO_DOTENV=1 可关闭）")
	}
	return cli.Execute(cli.Options{
		App:           app,
		DB:            db,
		Migrations:    migrations.All(),
		Commands:      commands.All(db),
		Logger:        slog.Default(),
		ConfigDir:     configDir,
		ConfigSchemas: configSchemas(),
	})
}

// flagTakesValue 返回已知需要独立值参数的全局 flag（用于跳过其值，避免把值误判为子命令）。
func flagTakesValue(name string) bool {
	switch name {
	case "--config", "-c", "--config-dir", "--dir", "--env", "--log-level":
		return true
	}
	return false
}

// isServeCommand 判断命令行首个非 flag 参数是否为 serve（仅对 serve 强制要求数据库配置）。
// 支持 `--flag value`、`--flag=value` 与 `--` 终止符，避免带值全局 flag 的值被误判为子命令。
func isServeCommand(args []string) bool {
	skipNext := false
	for _, arg := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if arg == "--" {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			if !strings.Contains(arg, "=") && flagTakesValue(arg) {
				skipNext = true
			}
			continue
		}
		return arg == "serve"
	}
	return false
}

// resolveAppDebug 解析 app_debug：APP_DEBUG 显式设置时可双向覆盖 config/admin.yaml
// （或 RISEGO_ADMIN_APPDEBUG）；未设置时保留配置值。
func resolveAppDebug(cfg bool) bool {
	if _, ok := os.LookupEnv("APP_DEBUG"); ok {
		return envBool("APP_DEBUG", false)
	}
	return cfg
}

// envBool 解析布尔环境变量；非法值回退默认值。
func envBool(k string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		slog.Warn("忽略非法布尔环境变量", "key", k, "value", v)
		return def
	}
	return b
}

// isAPIPath 判断请求是否属于 /api/v1 模块（Bearer Token 认证，无 Cookie 认证）。
func isAPIPath(p string) bool {
	return p == "/api/v1" || strings.HasPrefix(p, "/api/v1/")
}

// csrfWithAPIExemption 对 /api/v1 请求跳过 Cookie CSRF 校验：
// 会员 API 仅使用 Authorization: Bearer Token 认证，不读取 Cookie/Session，
// 浏览器跨站请求无法自动携带 Bearer Token；/admin 等其他路径仍执行全局 CSRF。
func csrfWithAPIExemption() risego.Middleware {
	csrf := middleware.CSRF()
	return func(next risego.Handler) risego.Handler {
		guarded := csrf(next)
		return func(c *risego.Context) error {
			if isAPIPath(c.Request().URL.Path) {
				return next(c)
			}
			return guarded(c)
		}
	}
}

// keepLoginSecret 解析 keeplogin/safecode 的 HMAC 密钥：
// ADMIN_KEEP_LOGIN_SECRET → RISEGO_AUTH_SECRET；非调试模式缺失或长度 < 32 字节直接 fail-fast，
// 仅 APP_DEBUG=true 时允许降级为进程内随机临时密钥（重启后旧会话失效）。
func keepLoginSecret(logger *slog.Logger, appDebug bool) ([]byte, error) {
	for _, key := range []string{"ADMIN_KEEP_LOGIN_SECRET", "RISEGO_AUTH_SECRET"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			if len(v) < 32 {
				if !appDebug {
					return nil, errs.NewError("invalid_argument",
						"bootstrap: "+key+" 长度必须不小于 32 字节（当前 "+strconv.Itoa(len(v))+" 字节）；仅 APP_DEBUG=true 开发模式可放宽")
				}
				logger.Warn("签名密钥长度不足 32 字节（仅开发模式允许）", "key", key, "len", len(v))
			}
			return []byte(v), nil
		}
	}
	if !appDebug {
		return nil, errs.NewError("invalid_argument",
			"bootstrap: 未配置 ADMIN_KEEP_LOGIN_SECRET/RISEGO_AUTH_SECRET；生产模式必须配置不小于 32 字节的随机密钥（仅 APP_DEBUG=true 可生成临时密钥）")
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, errs.Wrap(err, "internal_error", "bootstrap: 生成临时签名密钥失败")
	}
	logger.Warn("未配置 ADMIN_KEEP_LOGIN_SECRET/RISEGO_AUTH_SECRET，已生成进程内临时密钥（重启后 keeplogin 与旧会话失效）")
	return []byte(hex.EncodeToString(buf)), nil
}

// envInt 解析整数环境变量；非法值回退默认值。
func envInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		slog.Warn("忽略非法整数环境变量", "key", k, "value", v)
		return def
	}
	return n
}

// ensureRuntimeDirs 启动前预建静态托管与上传目录，保证 r.Static 可注册。
func ensureRuntimeDirs() error {
	for _, dir := range []string{
		"storage/uploads",
		"storage/chunks",
		"storage/logs",
		"public/admin/assets",
		"public/admin/fa-assets",
		"public/cms-assets",
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return errs.Wrap(err, "internal_error", "创建运行目录失败: "+dir)
		}
	}
	return nil
}
