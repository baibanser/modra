package api

import (
	"log/slog"
	"strings"
	"time"

	"github.com/baibanser/modra/app/api/controller"
	"github.com/baibanser/modra/app/api/middleware"
	"github.com/baibanser/modra/app/api/routes"
	"github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/modra/app/api/settings"
	commonmw "github.com/baibanser/modra/app/common/middleware"
	"github.com/baibanser/modra/app/common/password"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
)

// Deps 是 API 模块装配依赖（由 bootstrap 显式注入，无全局容器）。
type Deps struct {
	DB           *database.DB
	Auth         func(risego.Handler) risego.Handler
	Storage      *storage.Provider // 全局共享对象存储（local/s3），供 /api/v1 业务复用
	Cache        cache.Store       // Token 吊销缓存（与全局缓存/会话共用 Redis 或内存实现）
	Secret       []byte            // Token 签名密钥（来自 ADMIN_KEEP_LOGIN_SECRET / RISEGO_AUTH_SECRET）
	Config       settings.Config   // config/api.yaml
	Logger       *slog.Logger
	RateLimitKey commonmw.RateLimitKeyFactory
}

// Mount 装配 API 模块：构造会员服务、Token 服务与中间件，注册 /api/v1/user/* 路由。
func Mount(g *risego.Group, deps Deps) {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	cfg := deps.Config.WithDefaults()
	pw := password.Default(deps.Secret)
	tokenSvc := cservice.NewUserTokenService(pw, deps.Cache, deps.Secret, cfg.TokenTTL)
	userSvc := service.NewUserService(deps.DB, pw, cfg, tokenSvc, logger)
	ctl := controller.NewUserController(userSvc)

	limitKey := commonmw.ResolveRateLimitKey(deps.RateLimitKey)
	loginLimit := commonmw.LoginRateLimitDual(deps.RateLimitKey, cfg.Login.RateAccount, cfg.Login.RateIP, time.Minute, func(c *risego.Context) string {
		acct := strings.TrimSpace(c.Post("account"))
		if acct == "" {
			acct = strings.TrimSpace(c.Post("username"))
		}
		if acct == "" {
			return ""
		}
		return strings.ToLower(acct)
	})
	registerLimit := limitKey(cfg.Register.RateIP, time.Minute, func(c *risego.Context) string {
		return "api:register:ip:" + c.ClientIP()
	})
	checkLimit := limitKey(cfg.CheckRateIP, time.Minute, func(c *risego.Context) string {
		return "api:check:ip:" + c.ClientIP()
	})

	routes.RegisterUserRoutes(g, ctl, middleware.UserAuth(userSvc), loginLimit, registerLimit, checkLimit, commonmw.LoginConcurrency(4))

	// CMS 公开只读内容接口（/api/v1/cms/*，无需登录）。
	cmsSvc := service.NewCMSService(deps.DB, deps.Cache)
	routes.RegisterCMSRoutes(g, controller.NewCMSController(cmsSvc))
}
