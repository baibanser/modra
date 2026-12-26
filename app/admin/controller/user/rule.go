package user

import (
	"encoding/json"
	"net/http"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/risego/v2"
)

// RuleController 会员规则管理接口。
type RuleController struct {
	rules *cservice.UserRuleService
}

// NewRuleController 构造会员规则控制器。
func NewRuleController(rules *cservice.UserRuleService) *RuleController {
	return &RuleController{rules: rules}
}

// Index GET /user/rule/index 嵌套会员规则树。
func (ctl *RuleController) Index(c *risego.Context) error {
	total, rows, err := ctl.rules.Tree(c.Request().Context())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Tree(c, total, rows)
}

// Add POST /user/rule/add 新增会员规则。
func (ctl *RuleController) Add(c *risego.Context) error {
	var req struct {
		Row cservice.UserRuleSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加会员规则")
	id, err := ctl.rules.Add(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回规则；POST 保存规则。
func (ctl *RuleController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if c.Request().Method == http.MethodGet {
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, err := ctl.rules.EditGet(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                      `json:"id"`
		Row cservice.UserRuleSaveInput `json:"row"`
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
	service.SetOperationTitle(c, "编辑会员规则")
	if err := ctl.rules.EditSave(ctx, id, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /user/rule/del 删除会员规则（级联子节点）。
func (ctl *RuleController) Del(c *risego.Context) error {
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
	service.SetOperationTitle(c, "删除会员规则")
	if _, err := ctl.rules.Del(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /user/rule/multi 批量更新 ismenu/status。
func (ctl *RuleController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Params json.RawMessage `json:"params"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	params := parseParams(req.Params)
	if len(ids) == 0 || len(params) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "批量更新会员规则")
	if _, err := ctl.rules.Multi(c.Request().Context(), ids, params); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}
