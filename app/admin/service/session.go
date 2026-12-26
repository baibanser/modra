package service

import (
	"context"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/errs"
)

// 会话键（Session 中保存的管理员登录态）。
const (
	SessionAdminID = "admin_id"
	SessionToken   = "admin_token"
	SessionSafe    = "admin_safecode"

	// KeepLoginCookie 是“保持登录”Cookie 名。
	KeepLoginCookie = "fastadmin_keeplogin"
)

type identityKey struct{}
type opTitleKey struct{}

// Identity 是已通过 AdminAuth 的请求身份与权限集合。
type Identity struct {
	Admin  *model.Admin
	Access *Access
}

// WithIdentity 把身份写入请求上下文（由 AdminAuth 中间件调用）。
// 返回 restore 恢复函数，调用方应在 next(c) 之后 defer restore()（ADR-102）。
func WithIdentity(c *risego.Context, id *Identity) func() {
	if c == nil {
		return func() {}
	}
	return c.SetContext(context.WithValue(c.Context, identityKey{}, id))
}

// IdentityFrom 读取当前请求的管理员身份；未登录返回 nil。
func IdentityFrom(c *risego.Context) *Identity {
	if c == nil || c.Context == nil {
		return nil
	}
	id, _ := c.Context.Value(identityKey{}).(*Identity)
	return id
}

// SetOperationTitle 由控制器注入操作日志标题（如“添加管理员”“编辑角色组”）。
// 标题由内层控制器写入、外层 OperationLog 在 next(c) 之后读取，因此不恢复上下文。
func SetOperationTitle(c *risego.Context, title string) {
	if c == nil || c.Context == nil {
		return
	}
	c.SetContext(context.WithValue(c.Context, opTitleKey{}, title))
}

// OperationTitle 读取控制器注入的日志标题。
func OperationTitle(c *risego.Context) string {
	if c == nil || c.Context == nil {
		return ""
	}
	t, _ := c.Context.Value(opTitleKey{}).(string)
	return t
}

// ErrNoIdentity 表示请求上下文缺少已认证管理员（正常由 AdminAuth 拦截，控制器兜底用）。
var ErrNoIdentity = errs.NewError("unauthorized", "请先登录")
