// Package routes 负责根路由层的薄接线：index 模块不设前缀，直接挂载前台页面路由。
package routes

import (
	"net/http"
	"strings"

	"github.com/baibanser/modra/app/common/storage"
	"github.com/baibanser/modra/app/index"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// RegisterIndex 将 index 模块挂载到根路由；注入全局共享对象存储供前台业务复用。
// registerGenerated 在同一根分组内登记生成资源路由（可空）。
func RegisterIndex(r *risego.Router, db *database.DB, auth func(risego.Handler) risego.Handler, store *storage.Provider, cacheStore cache.Store, registerGenerated func(g *risego.Group)) {
	r.Group("", func(g *risego.Group) {
		index.Mount(g, index.Deps{DB: db, Auth: auth, Cache: cacheStore, Storage: store})
		if registerGenerated != nil {
			registerGenerated(g)
		}
	})
	// 未匹配路径：非 API/后台/上传路径的 GET 请求渲染前台 HTML 404；
	// 其余保持原有 JSON 错误包络（供 /admin/api、/api/v1 调用方消费）。
	notFound := index.NotFoundHandler(db, cacheStore)
	r.Fallback(func(c *risego.Context) error {
		req := c.Request()
		p := req.URL.Path
		if req.Method != http.MethodGet {
			return errs.ErrNotFound
		}
		for _, prefix := range []string{"/admin", "/api/", "/uploads", "/metrics", "/healthz", "/readyz"} {
			if p == prefix || strings.HasPrefix(p, prefix) {
				return errs.ErrNotFound
			}
		}
		return notFound(c)
	})
}
