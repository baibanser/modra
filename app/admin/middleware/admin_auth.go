// Package middleware 提供后台 /admin/api 分组中间件：登录校验、权限判定与操作日志。
package middleware

import (
	"log/slog"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// AdminAuth 校验后台登录态（Session + safecode + 可选单点/登录 IP），失败时尝试 keeplogin 自动登录。
// noNeedLogin 节点（index/login、index/captcha、index/init、index/lang）直接放行。
func AdminAuth(auth *service.AuthService, menu *service.MenuService) risego.Middleware {
	return func(next risego.Handler) risego.Handler {
		return func(c *risego.Context) error {
			if service.IsNoNeedLogin(service.PathFromURL(c.Request().URL.Path)) {
				return next(c)
			}
			ctx := c.Request().Context()
			sess := c.Session()
			var admin *modelAdmin
			ok := false
			if sess != nil {
				id := sess.GetInt64(service.SessionAdminID)
				if id > 0 {
					admin, ok = auth.VerifySession(ctx, id,
						sess.GetString(service.SessionToken), sess.GetString(service.SessionSafe), c.ClientIP())
				}
				if !ok {
					if a, err := auth.TryKeepLogin(ctx, sess, c.Cookie(service.KeepLoginCookie), c.ClientIP()); err != nil {
						slog.Warn("keeplogin 自动登录失败", "err", err)
					} else if a != nil {
						admin, ok = a, true
					}
				}
			}
			if !ok || admin == nil {
				if sess != nil {
					auth.ClearSession(sess)
				}
				return response.FailURL(c, "请先登录", "/admin/login")
			}
			access, err := menu.Access(ctx, admin.ID)
			if err != nil {
				slog.Error("计算管理员权限失败", "admin_id", admin.ID, "err", err)
				return response.Fail(c, "操作失败")
			}
			restore := service.WithIdentity(c, &service.Identity{Admin: admin, Access: access})
			defer restore()
			return next(c)
		}
	}
}

// AdminPerm 按 FastAdmin 规则树判定当前请求路径的权限。
func AdminPerm(menu *service.MenuService) risego.Middleware {
	return func(next risego.Handler) risego.Handler {
		return func(c *risego.Context) error {
			path := service.PathFromURL(c.Request().URL.Path)
			if service.IsNoNeedLogin(path) {
				return next(c)
			}
			identity := service.IdentityFrom(c)
			if identity == nil {
				return response.FailURL(c, "请先登录", "/admin/login")
			}
			if allowed, msg := menu.Authorize(identity.Access, path); !allowed {
				return response.Fail(c, msg)
			}
			return next(c)
		}
	}
}
