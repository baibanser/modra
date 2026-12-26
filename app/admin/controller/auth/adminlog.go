package auth

import (
	"encoding/json"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// AdminLogController 管理员日志接口。
type AdminLogController struct {
	logs *service.LogService
}

// NewAdminLogController 构造管理员日志控制器。
func NewAdminLogController(logs *service.LogService) *AdminLogController {
	return &AdminLogController{logs: logs}
}

// Index GET /auth/adminlog/index 日志分页列表。
func (ctl *AdminLogController) Index(c *risego.Context) error {
	res, err := ctl.logs.List(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}

// Detail GET /auth/adminlog/detail 日志详情。
func (ctl *AdminLogController) Detail(c *risego.Context) error {
	id := c.QueryInt64("id", 0)
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	row, err := ctl.logs.Detail(c.Request().Context(), id)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", row)
}

// Del POST /auth/adminlog/del 删除或清空日志（ids=all）。
func (ctl *AdminLogController) Del(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if berr := c.Bind(&req); berr != nil {
		return response.Fail(c, "参数错误")
	}
	all := false
	raw := strings.TrimSpace(string(req.IDs))
	var str string
	if json.Unmarshal(req.IDs, &str) == nil && strings.EqualFold(strings.TrimSpace(str), "all") {
		all = true
	}
	ids := []int64(nil)
	if !all {
		ids = parseIDsRaw(req.IDs)
		if len(ids) == 0 {
			return response.Fail(c, "参数错误")
		}
	}
	service.SetOperationTitle(c, "删除管理员日志")
	if _, err := ctl.logs.Delete(c.Request().Context(), ids, all); err != nil {
		return response.Error(c, err)
	}
	_ = raw
	return response.Success(c, "", nil)
}
