// Package routes 负责根路由层的薄接线：这里只把 /admin/api 分组挂到 admin 模块，
// 具体资源路由与中间件由 app/admin 模块的 Mount 维护。
package routes

import (
	"github.com/baibanser/modra/app/admin"
	"github.com/baibanser/risego/v2"
)

// AdminAPIPrefix 是后台接口统一前缀（FastAdmin 协议 /admin/api/*）。
const AdminAPIPrefix = "/admin/api"

// RegisterAdmin 将 admin 模块挂载到 /admin/api。
// registerGenerated 在同一分组内登记生成资源路由（可空），共享 AdminAuth/AdminPerm/OperationLog 分组中间件。
func RegisterAdmin(r *risego.Router, deps admin.Deps, registerGenerated func(g *risego.Group)) {
	r.Group(AdminAPIPrefix, func(g *risego.Group) {
		admin.Mount(g, deps)
		if registerGenerated != nil {
			registerGenerated(g)
		}
	})
}
