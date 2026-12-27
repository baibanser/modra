package routes

import (
	"github.com/baibanser/modra/app/api/controller"
	"github.com/baibanser/risego/v2"
)

// RegisterUserRoutes 注册 /api/v1/user/* 会员账号接口。
// userAuth 为 Bearer Token 鉴权中间件，loginLimit/registerLimit 为登录/注册限流中间件，
// checkLimit 为账号可用性检查限流，loginGuard 为密码哈希并发闸门（防并发 Argon2id 耗尽内存/CPU）。
func RegisterUserRoutes(g *risego.Group, ctl *controller.UserController, userAuth, loginLimit, registerLimit, checkLimit, loginGuard risego.Middleware) {
	g.Post("/user/register", ctl.Register, risego.Use(registerLimit, loginGuard))
	g.Post("/user/login", ctl.Login, risego.Use(loginLimit, loginGuard))
	g.Post("/user/logout", ctl.Logout, risego.Use(userAuth))
	g.Get("/user/index", ctl.Index, risego.Use(userAuth))
	g.Get("/user/profile", ctl.Profile, risego.Use(userAuth))
	g.Post("/user/profile", ctl.Profile, risego.Use(userAuth))
	g.Post("/user/changepassword", ctl.ChangePassword, risego.Use(userAuth))
	g.Post("/user/refresh", ctl.Refresh, risego.Use(userAuth))
	g.Get("/user/check", ctl.Check, risego.Use(checkLimit))
}
