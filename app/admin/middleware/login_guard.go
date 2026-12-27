package middleware

import (
	commonmw "github.com/baibanser/modra/app/common/middleware"
	"github.com/baibanser/risego/v2"
)

// LoginConcurrency 保留后台原有入口，统一委托 app/common/middleware 实现。
func LoginConcurrency(limit int) risego.Middleware {
	return commonmw.LoginConcurrency(limit)
}
