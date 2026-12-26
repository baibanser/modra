package middleware

import (
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/errs"
)

// LoginConcurrency 限制同时执行的登录密码校验数量，避免并发 Argon2id（默认 64MiB）耗尽内存。
// 超出并发上限快速返回 429（ErrRateLimited），与速率限流中间件叠加使用。
func LoginConcurrency(limit int) risego.Middleware {
	if limit <= 0 {
		limit = 4
	}
	sem := make(chan struct{}, limit)
	return func(next risego.Handler) risego.Handler {
		return func(c *risego.Context) error {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
				return next(c)
			default:
				c.Response().Header().Set("Retry-After", "1")
				return errs.ErrRateLimited
			}
		}
	}
}
