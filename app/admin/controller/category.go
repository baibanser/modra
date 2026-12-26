package controller

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// CategoryController 分类管理接口。
type CategoryController struct {
	categories *service.CategoryService
}

// NewCategoryController 构造分类控制器。
func NewCategoryController(categories *service.CategoryService) *CategoryController {
	return &CategoryController{categories: categories}
}

// Index GET /category/index 分类树（支持 filter[type] 与 search）。
func (ctl *CategoryController) Index(c *risego.Context) error {
	typeFilter := ""
	if raw := c.Query("filter"); raw != "" {
		var f map[string]any
		if json.Unmarshal([]byte(raw), &f) == nil {
			if v, ok := f["type"]; ok {
				if s, ok := v.(string); ok {
					typeFilter = s
				}
			}
		}
	}
	if typeFilter == "" {
		typeFilter = strings.TrimSpace(c.Query("type"))
	}
	total, rows, err := ctl.categories.Tree(c.Request().Context(), typeFilter, c.Query("search"))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Tree(c, total, rows)
}

// Add POST /category/add 新增分类。
func (ctl *CategoryController) Add(c *risego.Context) error {
	var req struct {
		Row service.CategorySaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加分类")
	id, err := ctl.categories.Add(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回分类；POST 保存分类。
func (ctl *CategoryController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		row, err := ctl.categories.EditGet(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                     `json:"id"`
		Row service.CategorySaveInput `json:"row"`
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
	service.SetOperationTitle(c, "编辑分类")
	if err := ctl.categories.EditSave(ctx, id, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /category/del 删除分类。
func (ctl *CategoryController) Del(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "删除分类")
	if _, err := ctl.categories.Del(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /category/multi 批量更新状态（{ids,params:"status=hidden"} 或 {ids,status}）。
func (ctl *CategoryController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Status string          `json:"status"`
		Params json.RawMessage `json:"params"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	status := strings.TrimSpace(req.Status)
	if status == "" && len(req.Params) > 0 {
		var s string
		if json.Unmarshal(req.Params, &s) == nil {
			if vals, err := url.ParseQuery(s); err == nil {
				status = vals.Get("status")
			}
		} else {
			var m map[string]any
			if json.Unmarshal(req.Params, &m) == nil {
				if v, ok := m["status"].(string); ok {
					status = v
				}
			}
		}
	}
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "批量更新分类")
	if _, err := ctl.categories.Multi(c.Request().Context(), ids, status); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// SelectPage GET /category/selectpage 分类选择器。
func (ctl *CategoryController) SelectPage(c *risego.Context) error {
	var pid *int64
	if raw := strings.TrimSpace(c.Query("pid")); raw != "" {
		if v := c.QueryInt64("pid", -1); v >= 0 {
			pid = &v
		}
	}
	res, err := ctl.categories.SelectPage(c.Request().Context(), c.Query("type"), pid,
		c.Query("keyValue"), c.QueryInt("page", 1), c.QueryInt("limit", 1000))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}
