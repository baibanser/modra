// 模块显式注册表：原始骨架由 rise 生成，已按 Modra 规划手工调整挂载前缀。
// 规划固定四模块：admin → /admin/api，api → /api/v1，index → 根路由；common 为共享层不挂路由。
// 资源级路由仍在各模块的 module.go 中维护，未来 make:resource 新增资源无需修改本文件。
package bootstrap

import (
	"github.com/baibanser/modra/app/admin"
	"github.com/baibanser/modra/app/api"
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/modra/routes"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/database"
)

// registerModules 注册各业务模块；由 bootstrap/app.go 的 app.Routes 显式调用。
// store 为全局共享对象存储（由 config/storage.yaml 决定 local/s3），注入后台/API/前台模块。
func registerModules(r *risego.Router, db *database.DB, auth func(risego.Handler) risego.Handler, store *storage.Provider, adminDeps admin.Deps, apiDeps api.Deps) {
	routes.RegisterAdmin(r, adminDeps)
	routes.RegisterAPI(r, apiDeps)
	routes.RegisterIndex(r, db, auth, store)
}
