package cms

import (
	"encoding/json"
	"strings"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// ModelxController 模型管理接口。
type ModelxController struct {
	svc *domain.Service
}

// NewModelxController 构造模型控制器。
func NewModelxController(svc *domain.Service) *ModelxController {
	return &ModelxController{svc: svc}
}

// Index GET /cms/modelx/index 模型列表（支持 search）。
func (ctl *ModelxController) Index(c *risego.Context) error {
	rows, err := ctl.svc.ListModels(c.Request().Context())
	if err != nil {
		return response.Error(c, err)
	}
	kw := strings.ToLower(strings.TrimSpace(c.Query("search")))
	if kw != "" {
		filtered := make([]domain.Modelx, 0, len(rows))
		for _, m := range rows {
			if strings.Contains(strings.ToLower(m.Name), kw) || strings.Contains(strings.ToLower(m.Table), kw) {
				filtered = append(filtered, m)
			}
		}
		rows = filtered
	}
	return response.Table(c, int64(len(rows)), rows)
}

// Add POST /cms/modelx/add 新增模型（同步创建物理表）。
func (ctl *ModelxController) Add(c *risego.Context) error {
	if _, ok := actorFrom(c); !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row domain.ModelSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加模型")
	id, err := ctl.svc.CreateModel(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/modelx/edit 编辑模型（表名不可修改）。
func (ctl *ModelxController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		row, err := ctl.svc.GetModel(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                 `json:"id"`
		Row domain.ModelSaveInput `json:"row"`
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
	adminservice.SetOperationTitle(c, "编辑模型")
	if err := ctl.svc.UpdateModel(ctx, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/modelx/del 删除模型（默认保留物理表，drop_table=1 时同时删除）。
func (ctl *ModelxController) Del(c *risego.Context) error {
	var req struct {
		IDs       json.RawMessage `json:"ids"`
		DropTable bool            `json:"drop_table"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	if !req.DropTable && strings.TrimSpace(c.Post("drop_table")) == "1" {
		req.DropTable = true
	}
	adminservice.SetOperationTitle(c, "删除模型")
	if err := ctl.svc.DeleteModels(c.Request().Context(), ids, req.DropTable); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/modelx/multi 批量更新模板字段。
func (ctl *ModelxController) Multi(c *risego.Context) error {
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
	params := parseMultiParams(req.Params)
	adminservice.SetOperationTitle(c, "批量更新模型")
	if err := ctl.svc.MultiUpdateModels(c.Request().Context(), ids, params); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Duplicate POST /cms/modelx/duplicate 复制模型（新表 + 复制字段与物理列）。
func (ctl *ModelxController) Duplicate(c *risego.Context) error {
	var req struct {
		ID  int64                 `json:"id"`
		Row domain.ModelSaveInput `json:"row"`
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
	adminservice.SetOperationTitle(c, "复制模型")
	id, err := ctl.svc.DuplicateModel(c.Request().Context(), req.ID, req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

func stringOf(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return strings.TrimSpace(strings.Trim(strings.ReplaceAll(strings.ReplaceAll(jsonString(v), "\"", ""), "\\", ""), " "))
}

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}
