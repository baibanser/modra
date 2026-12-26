// Package controller 实现后台 /admin/api 控制器。P1 仅包含框架级 Index 控制器（init/登录/验证码/退出/菜单）。
package controller

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/captcha"
	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// IndexController 处理 /admin/api/index/* 框架接口。
type IndexController struct {
	auth           *service.AuthService
	menu           *service.MenuService
	config         *service.ConfigService
	layout         service.LayoutOptions
	upload         service.UploadOptions
	secure         bool
	captchaEnabled bool
	appDebug       bool
}

// NewIndexController 构造 Index 控制器；secure 表示 Cookie 是否带 Secure。
func NewIndexController(auth *service.AuthService, menu *service.MenuService, cfg *service.ConfigService, layout service.LayoutOptions, upload service.UploadOptions, secure, captchaEnabled, appDebug bool) *IndexController {
	return &IndexController{auth: auth, menu: menu, config: cfg, layout: layout, upload: upload, secure: secure, captchaEnabled: captchaEnabled, appDebug: appDebug}
}

type adminInfo struct {
	ID       int64   `json:"id"`
	Username string  `json:"username"`
	Nickname string  `json:"nickname"`
	Avatar   string  `json:"avatar"`
	Email    string  `json:"email"`
	GroupIDs []int64 `json:"group_ids"`
}

type initData struct {
	CSRF         string                `json:"csrf"`
	LoggedIn     bool                  `json:"logged_in"`
	Admin        *adminInfo            `json:"admin"`
	IsSuperAdmin bool                  `json:"is_super_admin"`
	Menus        []service.MenuItem    `json:"menus"`
	Rules        []string              `json:"rules"`
	Site         map[string]string     `json:"site"`
	Layout       service.LayoutOptions `json:"layout"`
	Upload       service.UploadOptions `json:"upload"`
	CaptchaOn    bool                  `json:"captcha_enabled"`
	AppDebug     bool                  `json:"app_debug"`
}

// Init GET /admin/api/index/init：公开；返回 CSRF、站点配置、登录态、管理员信息、菜单树与权限列表。
func (ctl *IndexController) Init(c *risego.Context) error {
	ctx := c.Request().Context()
	sess := c.Session()
	var admin *model.Admin
	var access *service.Access
	if id := service.IdentityFrom(c); id != nil {
		admin, access = id.Admin, id.Access
	}
	// init 不经 AdminAuth：先从 Session 校验现有登录态，失效时再尝试 keeplogin 自动登录。
	if admin == nil && sess != nil {
		if sid := sess.GetInt64(service.SessionAdminID); sid > 0 {
			if a, ok := ctl.auth.VerifySession(ctx, sid, sess.GetString(service.SessionToken),
				sess.GetString(service.SessionSafe), c.ClientIP()); ok && a != nil {
				if acc, aerr := ctl.menu.Access(ctx, a.ID); aerr == nil {
					admin, access = a, acc
				}
			}
		}
	}
	if admin == nil && sess != nil {
		if a, err := ctl.auth.TryKeepLogin(ctx, sess, c.Cookie(service.KeepLoginCookie), c.ClientIP()); err != nil {
			slog.Warn("init 自动登录失败", "err", err)
		} else if a != nil {
			if acc, aerr := ctl.menu.Access(ctx, a.ID); aerr == nil {
				admin, access = a, acc
			}
		}
	}
	var csrf string
	if sess != nil {
		csrf = sess.CSRFToken()
	}
	site, err := ctl.config.PublicSite(ctx)
	if err != nil {
		slog.Warn("读取站点配置失败", "err", err)
		site = map[string]string{}
	}
	data := initData{
		CSRF: csrf, LoggedIn: false, Admin: nil, IsSuperAdmin: false,
		Menus: []service.MenuItem{}, Rules: []string{}, Site: site, Layout: ctl.layout, Upload: ctl.upload, CaptchaOn: ctl.captchaEnabled, AppDebug: ctl.appDebug,
	}
	if admin != nil && access != nil {
		data.LoggedIn = true
		groupIDs, gerr := ctl.auth.GroupIDs(ctx, admin.ID)
		if gerr != nil {
			slog.Warn("读取管理员角色组失败", "err", gerr)
			groupIDs = []int64{}
		}
		data.Admin = &adminInfo{ID: admin.ID, Username: admin.Username, Nickname: admin.Nickname, Avatar: admin.Avatar, Email: admin.Email, GroupIDs: groupIDs}
		data.IsSuperAdmin = access.Super
		data.Menus = access.Menus()
		data.Rules = access.RuleNames()
	}
	return response.Success(c, "", data)
}

type loginRequest struct {
	Username string `json:"username" form:"username"`
	Password string `json:"password" form:"password"`
	Captcha  string `json:"captcha" form:"captcha"`
}

// Login POST /admin/api/index/login：登录成功返回 FastAdmin 风格结构。
func (ctl *IndexController) Login(c *risego.Context) error {
	var req loginRequest
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	keep := strings.TrimSpace(c.Post("keeplogin"))
	keepLogin := keep == "1" || strings.EqualFold(keep, "true")
	out, err := ctl.auth.Login(c.Request().Context(), service.LoginInput{
		Username: req.Username, Password: req.Password, Captcha: req.Captcha,
		KeepLogin: keepLogin, IP: c.ClientIP(), UserAgent: c.Request().UserAgent(), Session: c.Session(),
	})
	if err != nil {
		return response.Error(c, err)
	}
	if out.KeepLoginValue != "" {
		c.SetCookie(service.KeepLoginCookie, out.KeepLoginValue,
			risego.WithMaxAge(out.KeepLoginTTL),
			risego.WithSecure(ctl.secure),
			risego.WithSameSite(http.SameSiteLaxMode))
	}
	data := map[string]any{
		"url":      "index/index",
		"id":       out.Admin.ID,
		"username": out.Admin.Username,
		"avatar":   out.Admin.Avatar,
	}
	return response.SuccessURL(c, "登录成功!", data, "/admin/index/index", 3)
}

// Captcha GET /admin/api/index/captcha：生成一次性图形验证码（同一会话 60 秒最多 10 次）。
func (ctl *IndexController) Captcha(c *risego.Context) error {
	sess := c.Session()
	if sess == nil {
		return response.Fail(c, "会话不可用")
	}
	now := time.Now().Unix()
	start := sess.GetInt64("admin_captcha_window")
	count := sess.GetInt64("admin_captcha_count")
	if start == 0 || now-start >= 60 {
		start, count = now, 0
	}
	if count >= 10 {
		return response.Fail(c, "验证码请求过于频繁，请稍后再试")
	}
	sess.Set("admin_captcha_window", start)
	sess.Set("admin_captcha_count", count+1)
	code, img, err := captcha.Generate()
	if err != nil {
		return response.Fail(c, "验证码生成失败")
	}
	captcha.Store(sess, code, time.Now().Add(captcha.TTL))
	return response.Success(c, "", map[string]any{"id": sess.ID(), "img": img})
}

// Logout POST /admin/api/index/logout：清 token、销毁会话、清 keeplogin Cookie、写退出日志。
func (ctl *IndexController) Logout(c *risego.Context) error {
	identity := service.IdentityFrom(c)
	var admin *model.Admin
	if identity != nil {
		admin = identity.Admin
	}
	ctl.auth.Logout(c.Request().Context(), admin, c.Session(), c.ClientIP(), c.Request().UserAgent())
	c.ClearCookie(service.KeepLoginCookie, risego.WithSecure(ctl.secure), risego.WithSameSite(http.SameSiteLaxMode))
	return response.SuccessURL(c, "退出成功", nil, "/admin/login", 3)
}

// RefreshMenu POST /admin/api/index/refreshmenu：清规则缓存并返回最新菜单树与权限列表。
func (ctl *IndexController) RefreshMenu(c *risego.Context) error {
	ctx := c.Request().Context()
	ctl.menu.Invalidate(ctx)
	identity := service.IdentityFrom(c)
	if identity == nil || identity.Admin == nil {
		return response.FailURL(c, "请先登录", "/admin/login")
	}
	access, err := ctl.menu.Access(ctx, identity.Admin.ID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"menus": access.Menus(), "rules": access.RuleNames()})
}

// Lang GET /admin/api/index/lang：返回 zh-cn 语言字典（对齐 FastAdmin 语言包）。
func (ctl *IndexController) Lang(c *risego.Context) error {
	return response.Success(c, "", i18n.Dict())
}
