package routes

import (
	"github.com/baibanser/modra/app/api/controller"
	"github.com/baibanser/risego/v2"
)

// RegisterUserRoutes 注册 /api/v1/user/* 会员账号接口。
// userAuth 为 Bearer Token 鉴权中间件，loginLimit/registerLimit 为登录/注册限流中间件。
func RegisterUserRoutes(g *risego.Group, ctl *controller.UserController, userAuth, loginLimit, registerLimit risego.Middleware) {
	g.Post("/user/register", ctl.Register, risego.Use(registerLimit))
	g.Post("/user/login", ctl.Login, risego.Use(loginLimit))
	g.Post("/user/logout", ctl.Logout, risego.Use(userAuth))
	g.Get("/user/index", ctl.Index, risego.Use(userAuth))
	g.Get("/user/profile", ctl.Profile, risego.Use(userAuth))
	g.Post("/user/profile", ctl.Profile, risego.Use(userAuth))
	g.Post("/user/changepassword", ctl.ChangePassword, risego.Use(userAuth))
	g.Post("/user/refresh", ctl.Refresh, risego.Use(userAuth))
	g.Get("/user/check", ctl.Check)
}
