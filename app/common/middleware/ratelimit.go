package middleware

import (
	"time"

	"github.com/baibanser/risego/v2"
	rmiddleware "github.com/baibanser/risego/v2/middleware"
)

// RateLimitKeyFactory 构造按 key 维度限流的中间件。
// bootstrap 在 cache.driver=redis 时注入 RedisRateLimitKey 实现，使多实例共享限流状态；
// 为 nil 时回退进程内内存令牌桶（仅单实例/开发）。
type RateLimitKeyFactory func(n int, window time.Duration, key func(c *risego.Context) string) risego.Middleware

// MemoryRateLimitKey 是进程内内存令牌桶实现。
func MemoryRateLimitKey(n int, window time.Duration, key func(c *risego.Context) string) risego.Middleware {
	return rmiddleware.RateLimitKey(n, window, key)
}

// ResolveRateLimitKey 返回可用的限流工厂（nil 回退内存实现）。
func ResolveRateLimitKey(factory RateLimitKeyFactory) RateLimitKeyFactory {
	if factory == nil {
		return MemoryRateLimitKey
	}
	return factory
}

// LoginRateLimitDual 登录双层限流（IP+账号 / 纯 IP），底层桶由 factory 决定（Redis 或内存）。
func LoginRateLimitDual(factory RateLimitKeyFactory, perAccount, perIP int, window time.Duration, usernameKeyFn func(c *risego.Context) string) risego.Middleware {
	if perAccount <= 0 || perIP <= 0 || window <= 0 {
		panic("middleware: LoginRateLimitDual 参数必须 > 0")
	}
	limitKey := ResolveRateLimitKey(factory)
	ipMW := limitKey(perIP, window, func(c *risego.Context) string {
		return "login:ip:" + c.ClientIP()
	})
	acctMW := limitKey(perAccount, window, func(c *risego.Context) string {
		u := ""
		if usernameKeyFn != nil {
			u = usernameKeyFn(c)
		}
		return "login:acct:" + c.ClientIP() + "|" + u
	})
	return func(next risego.Handler) risego.Handler {
		return ipMW(acctMW(next))
	}
}
