// Package routes 负责根路由层的薄接线：这里只把会员接口模块挂到 /api/v1，
// 并注册不依赖模块的存活探针。
package routes

import (
	"github.com/baibanser/modra/app/api"
	"github.com/baibanser/risego/v2"
)

// RegisterAPI 将 api 模块挂载到 /api/v1，并注册 /api/v1/healthz。
func RegisterAPI(r *risego.Router, deps api.Deps) {
	r.Group("/api/v1", func(g *risego.Group) {
		g.Get("/healthz", func(c *risego.Context) error {
			return c.Success("ok", map[string]any{"status": "up"})
		})
		api.Mount(g, deps)
	})
}
