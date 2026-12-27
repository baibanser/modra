package general

import (
	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// ProfileController 个人资料接口。
type ProfileController struct {
	profiles *service.ProfileService
	logs     *service.LogService
	auth     *service.AuthService
}

// NewProfileController 构造个人资料控制器。
func NewProfileController(profiles *service.ProfileService, logs *service.LogService, auth *service.AuthService) *ProfileController {
	return &ProfileController{profiles: profiles, logs: logs, auth: auth}
}

// Index GET /general/profile/index 返回个人资料 + 本人操作日志（logs 分页）。
func (ctl *ProfileController) Index(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil || id.Admin == nil {
		return response.Fail(c, "请先登录")
	}
	ctx := c.Request().Context()
	profile, groups, err := ctl.profiles.Get(ctx, id.Admin.ID)
	if err != nil {
		return response.Error(c, err)
	}
	q := query.Parse(c.Request())
	if q.Limit <= 0 {
		q.Limit = 10
	}
	q.Sort = "createtime"
	q.Order = "desc"
	// 归属条件由 BuildWithFixed 固定注入，避免客户端 filter/op 覆盖或非法 JSON 静默吞错。
	logs, lerr := ctl.logs.ListByAdmin(ctx, id.Admin.ID, q)
	if lerr != nil {
		return response.Error(c, lerr)
	}
	return response.Success(c, "", map[string]any{
		"profile": profile, "group_names": groups,
		"logs": map[string]any{"total": logs.Total, "rows": logs.Rows},
	})
}

// Update POST /general/profile/update 更新个人资料（密码可选）。
func (ctl *ProfileController) Update(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil || id.Admin == nil {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row struct {
			Nickname    string `json:"nickname"`
			Email       string `json:"email"`
			Mobile      string `json:"mobile"`
			Avatar      string `json:"avatar"`
			Password    string `json:"password"`
			OldPassword string `json:"oldpassword"`
		} `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "更新个人资料")
	ctx := c.Request().Context()
	changed, err := ctl.profiles.Update(ctx, id.Admin.ID, service.ProfileInput{
		Nickname: req.Row.Nickname, Email: req.Row.Email, Mobile: req.Row.Mobile, Avatar: req.Row.Avatar,
		Password: req.Row.Password, OldPassword: req.Row.OldPassword,
	})
	if err != nil {
		return response.Error(c, err)
	}
	if changed {
		if rerr := ctl.auth.RefreshSession(ctx, c.Session(), id.Admin.ID); rerr != nil {
			return response.Error(c, rerr)
		}
	}
	return response.Success(c, "", map[string]any{"password_changed": changed})
}
