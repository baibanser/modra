package auth

import (
	"encoding/json"
	"net/http"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// AdminController 管理员管理接口。
type AdminController struct {
	admins *service.AdminService
	scopes *service.ScopeService
}

// NewAdminController 构造管理员控制器。
func NewAdminController(admins *service.AdminService, scopes *service.ScopeService) *AdminController {
	return &AdminController{admins: admins, scopes: scopes}
}

func (ctl *AdminController) identityScope(c *risego.Context) (*service.Identity, *service.Scope, error) {
	id := service.IdentityFrom(c)
	if id == nil || id.Admin == nil {
		return nil, nil, service.ErrNoIdentity
	}
	sc, err := ctl.scopes.For(c.Request().Context(), id.Admin.ID, id.Access.Super)
	if err != nil {
		return nil, nil, err
	}
	return id, sc, nil
}

type adminRowReq struct {
	Username     string `json:"username"`
	Nickname     string `json:"nickname"`
	Email        string `json:"email"`
	Mobile       string `json:"mobile"`
	Password     string `json:"password"`
	Status       string `json:"status"`
	Loginfailure *int   `json:"loginfailure"`
}

type adminSaveReq struct {
	ID    int64       `json:"id"`
	Row   adminRowReq `json:"row"`
	Group []int64     `json:"group"`
}

func (r adminSaveReq) toInput() service.AdminSaveInput {
	return service.AdminSaveInput{
		Username: r.Row.Username, Nickname: r.Row.Nickname, Email: r.Row.Email, Mobile: r.Row.Mobile,
		Password: r.Row.Password, Status: r.Row.Status, Loginfailure: r.Row.Loginfailure, Groups: r.Group,
	}
}

// Index GET /auth/admin/index 管理员列表。
func (ctl *AdminController) Index(c *risego.Context) error {
	_, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	res, err := ctl.admins.List(c.Request().Context(), sc, query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}

// Add POST /auth/admin/add 新增管理员。
func (ctl *AdminController) Add(c *risego.Context) error {
	identity, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	var req adminSaveReq
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加管理员")
	id, err := ctl.admins.Add(c.Request().Context(), sc, identity.Access, req.toInput())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回编辑数据；POST 保存修改。
func (ctl *AdminController) Edit(c *risego.Context) error {
	_, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodGet {
		id := c.QueryInt64("id", 0)
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, gerr := ctl.admins.EditGet(ctx, sc, id)
		if gerr != nil {
			return response.Error(c, gerr)
		}
		return response.Success(c, "", map[string]any{"row": row, "group_ids": row["group_ids"]})
	}
	var req adminSaveReq
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	id := requestID(c, req.ID)
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	identity := service.IdentityFrom(c)
	service.SetOperationTitle(c, "编辑管理员")
	relogin, serr := ctl.admins.EditSave(ctx, sc, identity.Access, identity.Admin.ID, id, req.toInput())
	if serr != nil {
		return response.Error(c, serr)
	}
	return response.Success(c, "", map[string]any{"id": id, "relogin": relogin})
}

// Del POST /auth/admin/del 删除管理员。
func (ctl *AdminController) Del(c *risego.Context) error {
	identity, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDsRaw(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "删除管理员")
	if _, derr := ctl.admins.Del(c.Request().Context(), sc, identity.Admin.ID, ids); derr != nil {
		return response.Error(c, derr)
	}
	return response.Success(c, "", nil)
}

// Multi POST /auth/admin/multi 始终禁用（与 FastAdmin 一致）。
func (ctl *AdminController) Multi(c *risego.Context) error {
	return response.Fail(c, "管理员禁止批量操作")
}

// SelectPage GET /auth/admin/selectpage 管理员远程搜索（仅超管或拥有对应节点）。
func (ctl *AdminController) SelectPage(c *risego.Context) error {
	_, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	res, serr := ctl.admins.SelectPage(c.Request().Context(), sc,
		c.Query("keyField"), c.Query("keyValue"), c.QueryInt("page", 1), c.QueryInt("limit", 10))
	if serr != nil {
		return response.Error(c, serr)
	}
	return response.Table(c, res.Total, res.Rows)
}
