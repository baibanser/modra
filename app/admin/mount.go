package admin

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/baibanser/modra/app/admin/controller"
	authctl "github.com/baibanser/modra/app/admin/controller/auth"
	generalctl "github.com/baibanser/modra/app/admin/controller/general"
	userctl "github.com/baibanser/modra/app/admin/controller/user"
	"github.com/baibanser/modra/app/admin/middleware"
	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/common/password"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
	rmiddleware "github.com/baibanser/risego/v2/middleware"
)

// Deps 是后台模块装配依赖（由 bootstrap 显式注入，无全局容器）。
type Deps struct {
	DB      *database.DB
	Cache   cache.Store
	Config  settings.Config
	Logger  *slog.Logger
	Secret  []byte
	Auth    func(risego.Handler) risego.Handler
	Storage *storage.Provider
	// RegisterShutdown 注册停机前刷盘钩子（由 bootstrap 注入 app.OnShutdown）。
	RegisterShutdown func(name string, fn func(context.Context) error)
}

// Mount 装配后台模块：构造服务与中间件，挂载 /admin/api 分组内路由。
// 中间件顺序：AdminAuth → AdminPerm → OperationLog；随后调用 Register 挂载生成资源（P2 起）。
func Mount(g *risego.Group, deps Deps) {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	pw := password.Default(deps.Secret)
	authSvc := service.NewAuthService(deps.DB, deps.Config, pw, logger)
	menuSvc := service.NewMenuService(deps.DB, deps.Cache, logger)
	cfgSvc := service.NewConfigService(deps.DB, deps.Cache, logger)
	logSvc := service.NewLogService(deps.DB, logger)
	if deps.RegisterShutdown != nil {
		deps.RegisterShutdown("admin_log", logSvc.Close)
	}

	g.Use(
		middleware.AdminAuth(authSvc, menuSvc),
		middleware.AdminPerm(menuSvc),
		middleware.OperationLog(logSvc),
	)

	ctl := controller.NewIndexController(authSvc, menuSvc, cfgSvc,
		service.LayoutFromConfig(deps.Config.Layout), service.UploadFromConfig(deps.Config.Upload),
		deps.Config.CookieSecure(), deps.Config.Login.Captcha, deps.Config.AppDebug)

	loginLimit := rmiddleware.LoginRateLimitDual(deps.Config.Login.RateAccount, deps.Config.Login.RateIP, time.Minute, func(c *risego.Context) string {
		return strings.ToLower(strings.TrimSpace(c.Post("username")))
	})

	g.Get("/index/init", ctl.Init)
	g.Get("/index/captcha", ctl.Captcha)
	g.Post("/index/login", ctl.Login, risego.Use(loginLimit, middleware.LoginConcurrency(4)))
	g.Post("/index/logout", ctl.Logout)
	g.Post("/index/refreshmenu", ctl.RefreshMenu)
	g.Get("/index/lang", ctl.Lang)

	// P2 权限管理
	scopeSvc := service.NewScopeService(deps.DB)
	adminSvc := service.NewAdminService(deps.DB, pw).WithMenu(menuSvc)
	groupSvc := service.NewGroupService(deps.DB, menuSvc)
	ruleSvc := service.NewRuleService(deps.DB, menuSvc)
	adminCtl := authctl.NewAdminController(adminSvc, scopeSvc)
	groupCtl := authctl.NewGroupController(groupSvc, scopeSvc)
	ruleCtl := authctl.NewRuleController(ruleSvc)
	logCtl := authctl.NewAdminLogController(logSvc)

	g.Get("/auth/admin/index", adminCtl.Index)
	g.Post("/auth/admin/add", adminCtl.Add)
	g.Get("/auth/admin/edit", adminCtl.Edit)
	g.Post("/auth/admin/edit", adminCtl.Edit)
	g.Post("/auth/admin/del", adminCtl.Del)
	g.Post("/auth/admin/multi", adminCtl.Multi)
	g.Get("/auth/admin/selectpage", adminCtl.SelectPage)

	g.Get("/auth/group/index", groupCtl.Index)
	g.Post("/auth/group/add", groupCtl.Add)
	g.Get("/auth/group/edit", groupCtl.Edit)
	g.Post("/auth/group/edit", groupCtl.Edit)
	g.Post("/auth/group/del", groupCtl.Del)
	g.Post("/auth/group/multi", groupCtl.Multi)
	g.Post("/auth/group/roletree", groupCtl.RoleTree)

	g.Get("/auth/rule/index", ruleCtl.Index)
	g.Post("/auth/rule/add", ruleCtl.Add)
	g.Get("/auth/rule/edit", ruleCtl.Edit)
	g.Post("/auth/rule/edit", ruleCtl.Edit)
	g.Post("/auth/rule/del", ruleCtl.Del)
	g.Post("/auth/rule/multi", ruleCtl.Multi)

	g.Get("/auth/adminlog/index", logCtl.Index)
	g.Get("/auth/adminlog/detail", logCtl.Detail)
	g.Post("/auth/adminlog/del", logCtl.Del)

	weighCtl := controller.NewWeighController(deps.DB, menuSvc)
	g.Post("/ajax/weigh", weighCtl.Weigh)

	// P3 常规管理：上传/附件、配置中心、个人资料、分类与辅助接口
	uploadSvc := service.NewUploadService(deps.DB, deps.Config.Upload, cfgSvc).WithStorage(deps.Storage)
	attachmentSvc := service.NewAttachmentService(deps.DB).WithStorage(deps.Storage)
	profileSvc := service.NewProfileService(deps.DB, pw)
	categorySvc := service.NewCategoryService(deps.DB, cfgSvc)
	uploadCtl := controller.NewUploadController(uploadSvc)
	attachCtl := generalctl.NewAttachmentController(attachmentSvc)
	configCtl := generalctl.NewConfigController(cfgSvc, deps.Config.AppDebug)
	profileCtl := generalctl.NewProfileController(profileSvc, logSvc, authSvc)
	categoryCtl := controller.NewCategoryController(categorySvc)
	ajaxCtl := controller.NewAjaxController(deps.DB, menuSvc, cfgSvc)

	g.Post("/ajax/upload", uploadCtl.Upload)
	g.Post("/ajax/wipecache", ajaxCtl.WipeCache)
	g.Get("/ajax/category", ajaxCtl.Category)
	g.Get("/ajax/area", ajaxCtl.Area)
	g.Get("/ajax/icon", ajaxCtl.Icon)
	g.Post("/ajax/iconlist", ajaxCtl.IconList)

	g.Get("/general/attachment/index", attachCtl.Index)
	g.Get("/general/attachment/select", attachCtl.Select)
	g.Post("/general/attachment/edit", attachCtl.Edit)
	g.Post("/general/attachment/del", attachCtl.Del)
	g.Post("/general/attachment/classify", attachCtl.Classify)

	g.Get("/general/config/index", configCtl.Index)
	g.Post("/general/config/index", configCtl.Index)
	g.Post("/general/config/add", configCtl.Add)
	g.Get("/general/config/edit", configCtl.Edit)
	g.Post("/general/config/edit", configCtl.Edit)
	g.Post("/general/config/del", configCtl.Del)
	g.Get("/general/config/check", configCtl.Check)
	g.Get("/general/config/rulelist", configCtl.RuleList)
	g.Get("/general/config/selectpage", configCtl.SelectPage)
	g.Get("/general/config/get_table_list", configCtl.GetTableList)
	g.Get("/general/config/get_fields_list", configCtl.GetFieldsList)
	g.Post("/general/config/emailtest", configCtl.EmailTest)

	g.Get("/general/profile/index", profileCtl.Index)
	g.Post("/general/profile/update", profileCtl.Update)

	g.Get("/category/index", categoryCtl.Index)
	g.Post("/category/add", categoryCtl.Add)
	g.Get("/category/edit", categoryCtl.Edit)
	g.Post("/category/edit", categoryCtl.Edit)
	g.Post("/category/del", categoryCtl.Del)
	g.Post("/category/multi", categoryCtl.Multi)
	g.Get("/category/selectpage", categoryCtl.SelectPage)

	// P4 会员管理与仪表盘
	dashCtl := controller.NewDashboardController(service.NewDashboardService(deps.DB))
	userSvc := cservice.NewUserService(deps.DB, pw)
	ugSvc := cservice.NewUserGroupService(deps.DB)
	urSvc := cservice.NewUserRuleService(deps.DB)
	userCtl := userctl.NewUserController(userSvc)
	ugCtl := userctl.NewGroupController(ugSvc)
	urCtl := userctl.NewRuleController(urSvc)
	ulogCtl := userctl.NewLogController(userSvc)

	g.Get("/dashboard/index", dashCtl.Index)

	g.Get("/user/user/index", userCtl.Index)
	g.Get("/user/user/edit", userCtl.Edit)
	g.Post("/user/user/edit", userCtl.Edit)
	g.Post("/user/user/del", userCtl.Del)
	g.Post("/user/user/multi", userCtl.Multi)
	g.Post("/user/user/adjust", userCtl.Adjust)

	g.Get("/user/group/index", ugCtl.Index)
	g.Post("/user/group/add", ugCtl.Add)
	g.Get("/user/group/edit", ugCtl.Edit)
	g.Post("/user/group/edit", ugCtl.Edit)
	g.Post("/user/group/del", ugCtl.Del)
	g.Post("/user/group/multi", ugCtl.Multi)

	g.Get("/user/rule/index", urCtl.Index)
	g.Post("/user/rule/add", urCtl.Add)
	g.Get("/user/rule/edit", urCtl.Edit)
	g.Post("/user/rule/edit", urCtl.Edit)
	g.Post("/user/rule/del", urCtl.Del)
	g.Post("/user/rule/multi", urCtl.Multi)

	g.Get("/user/money_log/index", ulogCtl.MoneyLogIndex)
	g.Get("/user/score_log/index", ulogCtl.ScoreLogIndex)

	// CMS 原生内容管理模块（P1：模型/字段/栏目/内容/标签/配置）。
	registerCMS(g, deps)

	auth := deps.Auth
	if auth == nil {
		auth = func(h risego.Handler) risego.Handler { return h }
	}
	Register(g, deps.DB, auth)
}
