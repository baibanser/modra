package auth

import (
	"encoding/json"
	"net/http"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// GroupController 角色组管理接口。
type GroupController struct {
	groups *service.GroupService
	scopes *service.ScopeService
}

// NewGroupController 构造角色组控制器。
func NewGroupController(groups *service.GroupService, scopes *service.ScopeService) *GroupController {
	return &GroupController{groups: groups, scopes: scopes}
}

func (ctl *GroupController) identityScope(c *risego.Context) (*service.Identity, *service.Scope, error) {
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

type groupRowReq struct {
	PID    int64  `json:"pid"`
	Name   string `json:"name"`
	Rules  string `json:"rules"`
	Status string `json:"status"`
}

type groupSaveReq struct {
	ID  int64       `json:"id"`
	Row groupRowReq `json:"row"`
}

func (r groupSaveReq) toInput() service.GroupSaveInput {
	return service.GroupSaveInput{PID: r.Row.PID, Name: r.Row.Name, Rules: r.Row.Rules, Status: r.Row.Status}
}

// Index GET /auth/group/index 角色组树形平铺列表。
func (ctl *GroupController) Index(c *risego.Context) error {
	_, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	rows, lerr := ctl.groups.List(c.Request().Context(), sc)
	if lerr != nil {
		return response.Error(c, lerr)
	}
	return response.Table(c, int64(len(rows)), rows)
}

// Add POST /auth/group/add 新增角色组。
func (ctl *GroupController) Add(c *risego.Context) error {
	identity, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	var req groupSaveReq
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加角色组")
	id, aerr := ctl.groups.Add(c.Request().Context(), sc, identity.Access, req.toInput())
	if aerr != nil {
		return response.Error(c, aerr)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回编辑数据；POST 保存修改。
func (ctl *GroupController) Edit(c *risego.Context) error {
	identity, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodGet {
		id := c.QueryInt64("id", 0)
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, gerr := ctl.groups.EditGet(ctx, sc, id)
		if gerr != nil {
			return response.Error(c, gerr)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req groupSaveReq
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	id := requestID(c, req.ID)
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "编辑角色组")
	if serr := ctl.groups.EditSave(ctx, sc, identity.Access, id, req.toInput()); serr != nil {
		return response.Error(c, serr)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /auth/group/del 删除角色组。
func (ctl *GroupController) Del(c *risego.Context) error {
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
	ownGroups, gerr := ctl.scopes.AdminGroupIDs(c.Request().Context(), identity.Admin.ID)
	if gerr != nil {
		return response.Error(c, gerr)
	}
	service.SetOperationTitle(c, "删除角色组")
	for _, id := range ids {
		if derr := ctl.groups.Del(c.Request().Context(), sc, ownGroups, id); derr != nil {
			return response.Error(c, derr)
		}
	}
	return response.Success(c, "", nil)
}

// Multi POST /auth/group/multi 始终禁用（与 FastAdmin 一致）。
func (ctl *GroupController) Multi(c *risego.Context) error {
	return response.Fail(c, "组别禁止批量操作")
}

// RoleTree POST /auth/group/roletree 角色组授权树数据。
func (ctl *GroupController) RoleTree(c *risego.Context) error {
	identity, sc, err := ctl.identityScope(c)
	if err != nil {
		return response.Error(c, err)
	}
	var req struct {
		ID  int64 `json:"id"`
		PID int64 `json:"pid"`
	}
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	res, rerr := ctl.groups.RoleTree(c.Request().Context(), sc, identity.Access, req.ID, req.PID)
	if rerr != nil {
		return response.Error(c, rerr)
	}
	return response.Success(c, "", res)
}
