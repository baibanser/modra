package cms

import (
	"encoding/json"
	"strings"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// FieldsController 字段管理接口（页面内嵌模型管理，节点 cms/fields/* 仅作权限控制）。
type FieldsController struct {
	svc *domain.Service
}

// NewFieldsController 构造字段控制器。
func NewFieldsController(svc *domain.Service) *FieldsController {
	return &FieldsController{svc: svc}
}

// Index GET /cms/fields/index 字段列表（按 source/source_id 过滤，支持 search）。
func (ctl *FieldsController) Index(c *risego.Context) error {
	source := strings.TrimSpace(c.Query("source"))
	sourceID := c.QueryInt64("source_id", 0)
	if source == "" {
		source = domain.SourceModel
	}
	rows, err := ctl.svc.ListFields(c.Request().Context(), source, sourceID)
	if err != nil {
		return response.Error(c, err)
	}
	kw := strings.ToLower(strings.TrimSpace(c.Query("search")))
	if kw != "" {
		filtered := make([]domain.FieldMeta, 0, len(rows))
		for _, f := range rows {
			if strings.Contains(strings.ToLower(f.Name), kw) || strings.Contains(strings.ToLower(f.Title), kw) {
				filtered = append(filtered, f)
			}
		}
		rows = filtered
	}
	return response.Table(c, int64(len(rows)), rows)
}

// Add POST /cms/fields/add 新增字段（同步加物理列）。
func (ctl *FieldsController) Add(c *risego.Context) error {
	if _, ok := actorFrom(c); !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row domain.FieldSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if req.Row.Source == "" {
		req.Row.Source = strings.TrimSpace(c.Post("source"))
	}
	if req.Row.SourceID == 0 {
		req.Row.SourceID = c.PostInt64("source_id")
	}
	adminservice.SetOperationTitle(c, "添加字段")
	id, err := ctl.svc.AddField(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/fields/edit 编辑字段（物理列改名/改类型同事务）。
func (ctl *FieldsController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		row, err := ctl.svc.GetField(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                 `json:"id"`
		Row domain.FieldSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if req.ID <= 0 {
		req.ID = req.Row.ID
	}
	if req.ID <= 0 {
		return response.Fail(c, "参数错误")
	}
	req.Row.ID = req.ID
	adminservice.SetOperationTitle(c, "编辑字段")
	if err := ctl.svc.EditField(ctx, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/fields/del 删除字段（物理删列 + 元数据）。
func (ctl *FieldsController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除字段")
	if err := ctl.svc.DeleteFields(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/fields/multi 批量更新字段元数据（不触发 DDL）。
func (ctl *FieldsController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Params json.RawMessage `json:"params"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "批量更新字段")
	if err := ctl.svc.MultiUpdateFields(c.Request().Context(), ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Duplicate POST /cms/fields/duplicate 复制字段。
func (ctl *FieldsController) Duplicate(c *risego.Context) error {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if req.ID <= 0 {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "复制字段")
	id, err := ctl.svc.DuplicateField(c.Request().Context(), req.ID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// RuleList GET /cms/fields/rulelist 返回字段校验规则清单。
func (ctl *FieldsController) RuleList(c *risego.Context) error {
	return response.Success(c, "", map[string]any{"rules": ctl.svc.RuleList(), "types": domain.FieldTypeList()})
}
