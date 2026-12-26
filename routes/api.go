// Package routes 负责根路由层的薄接线：这里只把会员接口模块挂到 /api/v1，
// 并注册不依赖模块的存活探针。
package routes

import (
	"github.com/baibanser/modra/app/api"
	"github.com/baibanser/risego/v2"
)

// RegisterAPI 将 api 模块挂载到 /api/v1，并注册 /api/v1/healthz。
// registerGenerated 在同一分组内登记生成资源路由（可空）。
func RegisterAPI(r *risego.Router, deps api.Deps, registerGenerated func(g *risego.Group)) {
	r.Group("/api/v1", func(g *risego.Group) {
		g.Get("/healthz", func(c *risego.Context) error {
			return c.Success("ok", map[string]any{"status": "up"})
		})
		api.Mount(g, deps)
		if registerGenerated != nil {
			registerGenerated(g)
		}
	})
}
