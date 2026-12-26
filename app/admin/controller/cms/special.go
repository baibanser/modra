package cms

import (
	"encoding/json"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// SpecialController 专题管理接口。
type SpecialController struct {
	svc *domain.Service
}

// NewSpecialController 构造专题控制器。
func NewSpecialController(svc *domain.Service) *SpecialController {
	return &SpecialController{svc: svc}
}

func (ctl *SpecialController) list(c *risego.Context, recycle bool) error {
	total, rows, err := ctl.svc.SpecialList(c.Request().Context(), domain.SpecialListParams{
		Query:   query.Parse(c.Request()),
		Recycle: recycle,
	})
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Index GET /cms/special/index 专题列表。
func (ctl *SpecialController) Index(c *risego.Context) error { return ctl.list(c, false) }

// RecycleBin GET /cms/special/recyclebin 回收站列表。
func (ctl *SpecialController) RecycleBin(c *risego.Context) error { return ctl.list(c, true) }

// Add POST /cms/special/add 新增专题。
func (ctl *SpecialController) Add(c *risego.Context) error {
	actor, ok := actorFrom(c)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row domain.SpecialSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加专题")
	id, err := ctl.svc.SaveSpecial(c.Request().Context(), actor, req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/special/edit 编辑专题。
func (ctl *SpecialController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		row, err := ctl.svc.GetSpecial(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	actor, ok := actorFrom(c)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		ID  int64                   `json:"id"`
		Row domain.SpecialSaveInput `json:"row"`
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
	adminservice.SetOperationTitle(c, "编辑专题")
	if _, err := ctl.svc.SaveSpecial(ctx, actor, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/special/del 批量软删除专题。
func (ctl *SpecialController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除专题")
	if err := ctl.svc.SetSpecialDeleted(c.Request().Context(), ids, false); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Restore POST /cms/special/restore 还原专题。
func (ctl *SpecialController) Restore(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "还原专题")
	if err := ctl.svc.SetSpecialDeleted(c.Request().Context(), ids, true); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Destroy POST /cms/special/destroy 真实删除专题。
func (ctl *SpecialController) Destroy(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "真实删除专题")
	if err := ctl.svc.DestroySpecials(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/special/multi 批量更新专题。
func (ctl *SpecialController) Multi(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "批量更新专题")
	if err := ctl.svc.MultiUpdateSpecials(c.Request().Context(), ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Select GET /cms/special/select 专题下拉（内容关联专题使用）。
func (ctl *SpecialController) Select(c *risego.Context) error {
	rows, err := ctl.svc.SpecialSelectList(c.Request().Context(), c.Query("keyword"))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"list": rows})
}

// CheckElementAvailable GET/POST /cms/special/check_element_available 唯一性校验。
func (ctl *SpecialController) CheckElementAvailable(c *risego.Context) error {
	field := firstNonEmpty(c.Query("field"), c.Post("field"), "diyname")
	value := firstNonEmpty(c.Query("value"), c.Post("value"), c.Query("diyname"), c.Post("diyname"))
	excludeID := c.QueryInt64("id", 0)
	if excludeID <= 0 {
		excludeID = c.PostInt64("id")
	}
	ok, err := ctl.svc.ElementAvailable(c.Request().Context(), "cms_special", field, value, excludeID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"available": ok})
}
