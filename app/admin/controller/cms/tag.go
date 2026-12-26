package cms

import (
	"encoding/json"
	"strings"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// TagController 标签管理接口。
type TagController struct {
	svc *domain.Service
}

// NewTagController 构造标签控制器。
func NewTagController(svc *domain.Service) *TagController {
	return &TagController{svc: svc}
}

// Index GET /cms/tag/index 标签列表。
func (ctl *TagController) Index(c *risego.Context) error {
	total, rows, err := ctl.svc.TagList(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Add POST /cms/tag/add 新增标签。
func (ctl *TagController) Add(c *risego.Context) error {
	if _, ok := actorFrom(c); !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row domain.TagSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加标签")
	id, err := ctl.svc.SaveTag(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/tag/edit 编辑标签。
func (ctl *TagController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		rows, err := ctl.svc.TagSelectList(ctx, "")
		if err != nil {
			return response.Error(c, err)
		}
		_ = rows
		total, list, err := ctl.svc.TagList(ctx, query.Params{FilterRaw: `{"id":` + itoa64(id) + `}`, Limit: 1})
		if err != nil {
			return response.Error(c, err)
		}
		if total == 0 || len(list) == 0 {
			return response.Fail(c, "标签不存在")
		}
		return response.Success(c, "", map[string]any{"row": list[0]})
	}
	var req struct {
		ID  int64               `json:"id"`
		Row domain.TagSaveInput `json:"row"`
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
	adminservice.SetOperationTitle(c, "编辑标签")
	if _, err := ctl.svc.SaveTag(ctx, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/tag/del 删除标签。
func (ctl *TagController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除标签")
	if err := ctl.svc.DeleteTags(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/tag/multi 批量更新标签（status/autolink）。
func (ctl *TagController) Multi(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "批量更新标签")
	if err := ctl.svc.MultiUpdateTags(c.Request().Context(), ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// SelectPage GET /cms/tag/selectpage 标签选择器（FaSelectPage 兼容 {total, rows}）。
func (ctl *TagController) SelectPage(c *risego.Context) error {
	kw := strings.TrimSpace(c.Query("keyValue"))
	rows, err := ctl.svc.TagSelectList(c.Request().Context(), kw)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, int64(len(rows)), rows)
}

// Autocomplete GET /cms/tag/autocomplete 标签自动完成。
func (ctl *TagController) Autocomplete(c *risego.Context) error {
	kw := strings.TrimSpace(c.Query("q"))
	if kw == "" {
		kw = strings.TrimSpace(c.Query("keyword"))
	}
	rows, err := ctl.svc.TagSelectList(c.Request().Context(), kw)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"list": rows})
}
