package cms

import (
	"encoding/json"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// SearchLogController 搜索记录管理接口。
type SearchLogController struct {
	svc *domain.Service
}

// NewSearchLogController 构造搜索记录控制器。
func NewSearchLogController(svc *domain.Service) *SearchLogController {
	return &SearchLogController{svc: svc}
}

// Index GET /cms/search_log/index 搜索记录列表。
func (ctl *SearchLogController) Index(c *risego.Context) error {
	total, rows, err := ctl.svc.SearchLogList(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Del POST /cms/search_log/del 删除搜索记录。
func (ctl *SearchLogController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除搜索记录")
	if err := ctl.svc.DeleteSearchLogs(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/search_log/multi 批量删除搜索记录。
func (ctl *SearchLogController) Multi(c *risego.Context) error {
	return ctl.Del(c)
}

// Clear POST /cms/search_log/clear 清空搜索记录。
func (ctl *SearchLogController) Clear(c *risego.Context) error {
	adminservice.SetOperationTitle(c, "清空搜索记录")
	if err := ctl.svc.ClearSearchLogs(c.Request().Context()); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}
