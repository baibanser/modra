package user

import (
	"encoding/json"
	"net/http"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/risego/v2"
)

// GroupController 会员组管理接口。
type GroupController struct {
	groups *cservice.UserGroupService
}

// NewGroupController 构造会员组控制器。
func NewGroupController(groups *cservice.UserGroupService) *GroupController {
	return &GroupController{groups: groups}
}

// Index GET /user/group/index 会员组分页列表。
func (ctl *GroupController) Index(c *risego.Context) error {
	total, rows, err := ctl.groups.List(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Add POST /user/group/add 新增会员组。
func (ctl *GroupController) Add(c *risego.Context) error {
	var req struct {
		Row cservice.UserGroupSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加会员组")
	id, err := ctl.groups.Add(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回会员组；POST 保存会员组。
func (ctl *GroupController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if c.Request().Method == http.MethodGet {
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, err := ctl.groups.EditGet(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                       `json:"id"`
		Row cservice.UserGroupSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if id <= 0 {
		id = req.ID
	}
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "编辑会员组")
	if err := ctl.groups.EditSave(ctx, id, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /user/group/del 删除会员组（有会员引用时拒绝）。
func (ctl *GroupController) Del(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "删除会员组")
	if _, err := ctl.groups.Del(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /user/group/multi 批量启停。
func (ctl *GroupController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Status string          `json:"status"`
		Params json.RawMessage `json:"params"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	status := req.Status
	if status == "" {
		if pm := parseParams(req.Params); pm != nil {
			if v, ok := pm["status"].(string); ok {
				status = v
			}
		}
	}
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "批量更新会员组")
	if _, err := ctl.groups.Multi(c.Request().Context(), ids, status); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}
