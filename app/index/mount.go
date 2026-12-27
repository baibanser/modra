package index

import (
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/modra/app/index/controller"
	"github.com/baibanser/modra/app/index/routes"
	"github.com/baibanser/modra/app/index/service"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
)

// Deps 是前台模块装配依赖（由 bootstrap 显式注入，无全局容器）。
type Deps struct {
	DB      *database.DB
	Auth    func(risego.Handler) risego.Handler
	Cache   cache.Store       // 全局共享缓存（CMS 公开读缓存）
	Storage *storage.Provider // 全局共享对象存储（local/s3），供前台上传/媒体等业务复用
}

// Mount 装配前台模块路由：CMS 伪静态页面（/、/c/*.html、/article/*.html、/tag/*.html、/search.html）。
func Mount(g *risego.Group, deps Deps) {
	cmsSvc := service.NewCMSService(deps.DB, deps.Cache)
	ctl := controller.NewCMSController(cmsSvc)
	routes.RegisterCMSRoutes(g, ctl)
}

// NotFoundHandler 返回前台 HTML 404 处理器（由根路由 Fallback 在非 API/后台路径上调用）。
func NotFoundHandler(db *database.DB, store cache.Store) risego.Handler {
	ctl := controller.NewCMSController(service.NewCMSService(db, store))
	return ctl.NotFoundHandler
}
