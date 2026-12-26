package middleware

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// OperationLog 在响应完成后记录后台写操作（POST/PUT/PATCH/DELETE）。
// index/*（登录、退出、init、验证码）不在此记录：登录/退出由 AuthService 显式写日志。
// 控制器可用 service.SetOperationTitle 注入标题；密码/token/验证码等参数自动脱敏。
func OperationLog(logs *service.LogService) risego.Middleware {
	return func(next risego.Handler) risego.Handler {
		return func(c *risego.Context) error {
			req := c.Request()
			switch req.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				return next(c)
			}
			path := service.PathFromURL(req.URL.Path)
			if strings.HasPrefix(path, "index/") {
				return next(c)
			}
			identity := service.IdentityFrom(c)
			// 上传/分片接口不解析 multipart 表单，避免操作日志中间件读取整份上传请求体。
			params := map[string]any{}
			if !strings.HasPrefix(path, "ajax/upload") &&
				!strings.HasPrefix(strings.ToLower(req.Header.Get("Content-Type")), "multipart/") {
				params = c.All()
			}
			err := next(c)
			// 控制器在 next(c) 内通过 SetOperationTitle 写入标题，必须在 next 之后读取。
			title := service.OperationTitle(c)
			if title == "" {
				title = path
			}
			if identity == nil || identity.Admin == nil {
				return err
			}
			result, msg := "成功", ""
			if err != nil {
				result, msg = "失败", response.MessageFor(err)
			} else {
				var env struct {
					Code int    `json:"code"`
					Msg  string `json:"msg"`
				}
				body := c.Response().Body()
				if len(body) > 0 && json.Unmarshal(body, &env) == nil && env.Code == 0 {
					result, msg = "失败", env.Msg
				}
			}
			logs.Write(req.Context(), model.AdminLog{
				AdminID:    identity.Admin.ID,
				Username:   identity.Admin.Username,
				URL:        req.URL.Path,
				Title:      title,
				Content:    service.BuildLogContent(params, result, msg),
				IP:         c.ClientIP(),
				UserAgent:  req.UserAgent(),
				CreateTime: nowUTC(),
			})
			return err
		}
	}
}
