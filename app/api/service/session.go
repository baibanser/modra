// Package service 实现 API 模块会员账号业务（注册、登录、退出、资料与密码）。
package service

import (
	"context"

	"github.com/baibanser/modra/app/common/model"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/errs"
)

type identityKey struct{}

// Identity 是通过 UserAuth 认证后的会员身份与当前 Token 声明。
type Identity struct {
	User  *model.User
	Token *cservice.UserTokenClaims
}

// WithIdentity 把认证身份写入请求上下文（由 UserAuth 中间件调用）。
// 返回 restore 恢复函数，调用方应在 next(c) 之后 defer restore()（ADR-102）。
func WithIdentity(c *risego.Context, id *Identity) func() {
	if c == nil || c.Context == nil {
		return func() {}
	}
	return c.SetContext(context.WithValue(c.Context, identityKey{}, id))
}

// IdentityFrom 读取当前请求的会员身份；未登录返回 nil。
func IdentityFrom(c *risego.Context) *Identity {
	if c == nil || c.Context == nil {
		return nil
	}
	id, _ := c.Context.Value(identityKey{}).(*Identity)
	return id
}

// ErrUnauthorized 未携带有效登录令牌。
var ErrUnauthorized = errs.NewError("unauthorized", "请先登录", errs.WithStatus(401))

// ErrNoIdentity 请求上下文缺少已认证会员（正常由 UserAuth 拦截）。
var ErrNoIdentity = errs.NewError("unauthorized", "登录已失效，请重新登录", errs.WithStatus(401))
