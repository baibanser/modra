// 模块注册表：由 rise 生成并维护标记区；Modra 固定三业务模块（admin→/admin/api、api→/api/v1、
// index→根路由），common 为共享层不挂路由。生成资源路由登记在各模块 module.go 的 <rise:resources> 标记区。
package bootstrap

import (
	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/modra/routes"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/database"

	// <rise:module-imports>
	mod_admin "github.com/baibanser/modra/app/admin"
	mod_api "github.com/baibanser/modra/app/api"
	mod_index "github.com/baibanser/modra/app/index"
	// </rise:module-imports>
)

// registerModules 注册各业务模块的生成资源路由；由 bootstrap/app.go 的 app.Routes 显式调用。
// 每个模块分组内使用该模块真实的登录鉴权包装（后台 Session 身份 / 会员 Bearer 身份 / 前台公开），
// 与手写路由共享同一分组及中间件链（AdminAuth/AdminPerm/OperationLog 等），避免重复注册。
func registerModules(r *risego.Router, db *database.DB, store *storage.Provider, adminDeps mod_admin.Deps, apiDeps mod_api.Deps) {
	// <rise:modules>
	routes.RegisterAdmin(r, adminDeps, func(g *risego.Group) {
		auth := routes.RequireAdminIdentity
		mod_admin.Register(g, db, auth)
	})
	routes.RegisterAPI(r, apiDeps, func(g *risego.Group) {
		auth := routes.RequireUserIdentity
		mod_api.Register(g, db, auth)
	})
	routes.RegisterIndex(r, db, routes.NoAuth, store, adminDeps.Cache, func(g *risego.Group) {
		auth := routes.NoAuth
		mod_index.Register(g, db, auth)
	})
	// 生成器扩展落点：rise make:module 新增模块默认登记到 /api/v1 + 会员 Bearer 鉴权包装（g/db/auth 在作用域内），
	// 保证生成后可直接编译；如需挂到 /admin/api 或根路由，按上方对应分组手工调整其包装并保留 doctor 约定。
	g := r.Group("/api/v1", func(*risego.Group) {})
	auth := routes.RequireUserIdentity
	_ = g
	_ = auth
	// </rise:modules>
}
