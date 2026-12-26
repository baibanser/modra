// Package controller 提供 API 模块 /api/v1 控制器（会员注册、登录、资料与密码）。
package controller

import (
	"net/http"
	"strings"

	"github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/risego/v2"
)

// UserController 会员账号接口。
type UserController struct {
	users *service.UserService
}

// NewUserController 构造会员控制器。
func NewUserController(users *service.UserService) *UserController {
	return &UserController{users: users}
}

// Register POST /api/v1/user/register 注册。
func (ctl *UserController) Register(c *risego.Context) error {
	var req service.RegisterInput
	if err := c.Bind(&req); err != nil {
		return err
	}
	req.IP = c.ClientIP()
	profile, err := ctl.users.Register(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return c.Success("注册成功", profile)
}

// Login POST /api/v1/user/login 登录（account 支持用户名/邮箱/手机号）。
func (ctl *UserController) Login(c *risego.Context) error {
	var req struct {
		Account  string `json:"account" form:"account"`
		Username string `json:"username" form:"username"`
		Password string `json:"password" form:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	account := strings.TrimSpace(req.Account)
	if account == "" {
		account = req.Username
	}
	res, err := ctl.users.Login(c.Request().Context(), service.LoginInput{
		Account: account, Password: req.Password, IP: c.ClientIP(),
	})
	if err != nil {
		return err
	}
	return c.Success("登录成功", res)
}

// Logout POST /api/v1/user/logout 退出登录（吊销当前 Token）。
func (ctl *UserController) Logout(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil {
		return service.ErrNoIdentity
	}
	if err := ctl.users.Logout(c.Request().Context(), id); err != nil {
		return err
	}
	return c.Success("退出成功", nil)
}

// Index GET /api/v1/user/index 会员中心（当前资料 + 权限规则名）。
func (ctl *UserController) Index(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil {
		return service.ErrNoIdentity
	}
	data, err := ctl.users.Center(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.Success("获取成功", data)
}

// Profile GET 获取当前资料；POST 更新当前资料。
func (ctl *UserController) Profile(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil {
		return service.ErrNoIdentity
	}
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodGet {
		profile, err := ctl.users.Profile(ctx, id)
		if err != nil {
			return err
		}
		return c.Success("获取成功", profile)
	}
	var req service.ProfileUpdateInput
	if err := c.Bind(&req); err != nil {
		return err
	}
	profile, err := ctl.users.UpdateProfile(ctx, id, req)
	if err != nil {
		return err
	}
	return c.Success("保存成功", profile)
}

// ChangePassword POST /api/v1/user/changepassword 修改密码并返回新 Token。
func (ctl *UserController) ChangePassword(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil {
		return service.ErrNoIdentity
	}
	var req service.ChangePasswordInput
	if err := c.Bind(&req); err != nil {
		return err
	}
	res, err := ctl.users.ChangePassword(c.Request().Context(), id, req)
	if err != nil {
		return err
	}
	return c.Success("密码修改成功", res)
}

// Refresh POST /api/v1/user/refresh 刷新 Token（旧 Token 同时吊销）。
func (ctl *UserController) Refresh(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil {
		return service.ErrNoIdentity
	}
	res, err := ctl.users.Refresh(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.Success("令牌刷新成功", res)
}

// Check GET /api/v1/user/check?field=username|email|mobile&value=xxx 检查是否可用。
func (ctl *UserController) Check(c *risego.Context) error {
	field := c.Query("field")
	value := c.Query("value")
	available, err := ctl.users.CheckAvailable(c.Request().Context(), field, value)
	if err != nil {
		return err
	}
	return c.Success("获取成功", map[string]any{
		"field": field, "value": strings.TrimSpace(value), "available": available,
	})
}
