// Package routes 共享认证前置检查（所有生成的模块 CRUD 路由通过显式参数注入）。
package routes

import (
	adminservice "github.com/baibanser/modra/app/admin/service"
	apiservice "github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/risego/v2"
)

// RequireAdminIdentity 要求请求上下文已写入后台管理员身份（AdminAuth Session 守卫）。
// Modra 后台登录态存放在 service.Identity 而非 c.User()，生成路由必须注入本包装。
func RequireAdminIdentity(next risego.Handler) risego.Handler {
	return func(c *risego.Context) error {
		if adminservice.IdentityFrom(c) == nil {
			return risego.ErrUnauthorized
		}
		return next(c)
	}
}

// RequireUserIdentity 要求请求上下文已写入会员身份（会员 Bearer Token 守卫）。
// Modra 会员登录态存放在 api/service.Identity 而非 c.User()，生成路由必须注入本包装。
func RequireUserIdentity(next risego.Handler) risego.Handler {
	return func(c *risego.Context) error {
		if apiservice.IdentityFrom(c) == nil {
			return risego.ErrUnauthorized
		}
		return next(c)
	}
}

// NoAuth 前台公开路由包装（不校验登录态）。
func NoAuth(next risego.Handler) risego.Handler { return next }
