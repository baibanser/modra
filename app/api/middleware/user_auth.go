// Package middleware 提供 API 模块路由中间件：会员 Bearer Token 鉴权。
package middleware

import (
	"strings"

	"github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/risego/v2"
)

// UserAuth 校验 Authorization: Bearer <token>，失败返回 401 unauthorized。
// 仅读取 Authorization 请求头，不使用 Cookie/Session（cookie 认证不适用于本 API）。
func UserAuth(users *service.UserService) risego.Middleware {
	return func(next risego.Handler) risego.Handler {
		return func(c *risego.Context) error {
			token := BearerToken(c.Header("Authorization"))
			if token == "" {
				return service.ErrUnauthorized
			}
			id, err := users.Authenticate(c.Request().Context(), token)
			if err != nil {
				return err
			}
			restore := service.WithIdentity(c, id)
			defer restore()
			return next(c)
		}
	}
}

// BearerToken 从 Authorization 头解析 Bearer Token；格式不合法返回空串。
func BearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
