package cms

import (
	"encoding/json"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// PageController 单页管理接口。
type PageController struct {
	svc *domain.Service
}

// NewPageController 构造单页控制器。
func NewPageController(svc *domain.Service) *PageController {
	return &PageController{svc: svc}
}

func (ctl *PageController) list(c *risego.Context, recycle bool) error {
	total, rows, err := ctl.svc.PageList(c.Request().Context(), domain.PageListParams{
		Query:   query.Parse(c.Request()),
		Recycle: recycle,
	})
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Index GET /cms/page/index 单页列表。
func (ctl *PageController) Index(c *risego.Context) error { return ctl.list(c, false) }

// RecycleBin GET /cms/page/recyclebin 回收站列表。
func (ctl *PageController) RecycleBin(c *risego.Context) error { return ctl.list(c, true) }

// Add POST /cms/page/add 新增单页。
func (ctl *PageController) Add(c *risego.Context) error {
	actor, ok := actorFrom(c)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row domain.PageSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加单页")
	id, err := ctl.svc.SavePage(c.Request().Context(), actor, req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/page/edit 编辑单页。
func (ctl *PageController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		row, err := ctl.svc.GetPage(ctx, id)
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
		ID  int64                `json:"id"`
		Row domain.PageSaveInput `json:"row"`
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
	adminservice.SetOperationTitle(c, "编辑单页")
	if _, err := ctl.svc.SavePage(ctx, actor, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/page/del 批量软删除单页。
func (ctl *PageController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除单页")
	if err := ctl.svc.SetPageDeleted(c.Request().Context(), ids, false); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Restore POST /cms/page/restore 还原单页。
func (ctl *PageController) Restore(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "还原单页")
	if err := ctl.svc.SetPageDeleted(c.Request().Context(), ids, true); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Destroy POST /cms/page/destroy 真实删除单页。
func (ctl *PageController) Destroy(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "真实删除单页")
	if err := ctl.svc.DestroyPages(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/page/multi 批量更新单页。
func (ctl *PageController) Multi(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "批量更新单页")
	if err := ctl.svc.MultiUpdatePages(c.Request().Context(), ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Select GET /cms/page/select 单页下拉（栏目绑定单页使用）。
func (ctl *PageController) Select(c *risego.Context) error {
	rows, err := ctl.svc.PageSelectList(c.Request().Context(), c.Query("keyword"))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"list": rows})
}

// CheckElementAvailable GET/POST /cms/page/check_element_available 唯一性校验。
func (ctl *PageController) CheckElementAvailable(c *risego.Context) error {
	field := firstNonEmpty(c.Query("field"), c.Post("field"), "diyname")
	value := firstNonEmpty(c.Query("value"), c.Post("value"), c.Query("diyname"), c.Post("diyname"))
	excludeID := c.QueryInt64("id", 0)
	if excludeID <= 0 {
		excludeID = c.PostInt64("id")
	}
	ok, err := ctl.svc.ElementAvailable(c.Request().Context(), "cms_page", field, value, excludeID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"available": ok})
}
