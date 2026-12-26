package auth

import (
	"encoding/json"
	"net/http"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// RuleController 菜单/权限规则管理接口（/auth/rule/* 仅超管，由 AdminPerm 强制）。
type RuleController struct {
	rules *service.RuleService
}

// NewRuleController 构造规则控制器。
func NewRuleController(rules *service.RuleService) *RuleController {
	return &RuleController{rules: rules}
}

type ruleRowReq struct {
	PID       int64  `json:"pid"`
	IsMenu    int    `json:"ismenu"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Icon      string `json:"icon"`
	URL       string `json:"url"`
	Condition string `json:"condition"`
	MenuType  string `json:"menutype"`
	Extend    string `json:"extend"`
	Py        string `json:"py"`
	Pinyin    string `json:"pinyin"`
	Weigh     int    `json:"weigh"`
	Status    string `json:"status"`
	Remark    string `json:"remark"`
}

type ruleSaveReq struct {
	ID  int64      `json:"id"`
	Row ruleRowReq `json:"row"`
}

func (r ruleSaveReq) toInput() service.RuleSaveInput {
	row := r.Row
	return service.RuleSaveInput{
		PID: row.PID, IsMenu: row.IsMenu, Name: row.Name, Title: row.Title, Icon: row.Icon, URL: row.URL,
		Condition: row.Condition, MenuType: row.MenuType, Extend: row.Extend, Py: row.Py, Pinyin: row.Pinyin,
		Weigh: row.Weigh, Status: row.Status, Remark: row.Remark,
	}
}

// Index GET /auth/rule/index 规则树（嵌套 children）。
func (ctl *RuleController) Index(c *risego.Context) error {
	status := ""
	isMenu := -1
	if raw := c.Query("filter"); raw != "" {
		var f map[string]any
		if json.Unmarshal([]byte(raw), &f) == nil {
			if v, ok := f["status"]; ok {
				status = stringify(v)
			}
			if v, ok := f["ismenu"]; ok {
				switch stringify(v) {
				case "1":
					isMenu = 1
				case "0":
					isMenu = 0
				}
			}
		}
	}
	total, rows, err := ctl.rules.Tree(c.Request().Context(), status, isMenu)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Tree(c, total, rows)
}

// Add POST /auth/rule/add 新增规则。
func (ctl *RuleController) Add(c *risego.Context) error {
	var req ruleSaveReq
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加规则")
	id, err := ctl.rules.Add(c.Request().Context(), req.toInput())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回编辑数据；POST 保存修改。
func (ctl *RuleController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodGet {
		id := c.QueryInt64("id", 0)
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, err := ctl.rules.EditGet(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req ruleSaveReq
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	id := requestID(c, req.ID)
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "编辑规则")
	if err := ctl.rules.EditSave(ctx, id, req.toInput()); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /auth/rule/del 删除规则（级联子节点）。
func (ctl *RuleController) Del(c *risego.Context) error {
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
	service.SetOperationTitle(c, "删除规则")
	if _, err := ctl.rules.Del(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /auth/rule/multi 批量更新 ismenu/status。
func (ctl *RuleController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Params json.RawMessage `json:"params"`
	}
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDsRaw(req.IDs)
	params := parseParamsRaw(req.Params)
	if len(ids) == 0 || len(params) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "批量更新规则")
	if _, err := ctl.rules.Multi(c.Request().Context(), ids, params); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

func stringify(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == 1 {
			return "1"
		}
		if x == 0 {
			return "0"
		}
	}
	return ""
}
