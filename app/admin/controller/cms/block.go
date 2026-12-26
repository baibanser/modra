package cms

import (
	"encoding/json"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// BlockController 区块管理接口。
type BlockController struct {
	svc *domain.Service
}

// NewBlockController 构造区块控制器。
func NewBlockController(svc *domain.Service) *BlockController {
	return &BlockController{svc: svc}
}

// Index GET /cms/block/index 区块列表。
func (ctl *BlockController) Index(c *risego.Context) error {
	total, rows, err := ctl.svc.BlockList(c.Request().Context(), domain.BlockListParams{Query: query.Parse(c.Request())})
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Add POST /cms/block/add 新增区块。
func (ctl *BlockController) Add(c *risego.Context) error {
	var req struct {
		Row domain.BlockSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加区块")
	id, err := ctl.svc.SaveBlock(c.Request().Context(), req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/block/edit 编辑区块。
func (ctl *BlockController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		row, err := ctl.svc.GetBlock(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                 `json:"id"`
		Row domain.BlockSaveInput `json:"row"`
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
	adminservice.SetOperationTitle(c, "编辑区块")
	if _, err := ctl.svc.SaveBlock(ctx, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/block/del 删除区块。
func (ctl *BlockController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除区块")
	if err := ctl.svc.DeleteBlocks(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/block/multi 批量更新区块。
func (ctl *BlockController) Multi(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "批量更新区块")
	if err := ctl.svc.MultiUpdateBlocks(c.Request().Context(), ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// SelectPageType GET /cms/block/selectpage_type 已使用区块类型列表。
func (ctl *BlockController) SelectPageType(c *risego.Context) error {
	types, err := ctl.svc.BlockTypes(c.Request().Context())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"list": types})
}

// CheckElementAvailable GET/POST /cms/block/check_element_available 唯一性校验。
func (ctl *BlockController) CheckElementAvailable(c *risego.Context) error {
	field := firstNonEmpty(c.Query("field"), c.Post("field"), "name")
	value := firstNonEmpty(c.Query("value"), c.Post("value"), c.Query("name"), c.Post("name"))
	excludeID := c.QueryInt64("id", 0)
	if excludeID <= 0 {
		excludeID = c.PostInt64("id")
	}
	ok, err := ctl.svc.ElementAvailable(c.Request().Context(), "cms_block", field, value, excludeID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"available": ok})
}
