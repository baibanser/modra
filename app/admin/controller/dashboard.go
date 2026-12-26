package controller

import (
	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// DashboardController 仪表盘接口。
type DashboardController struct {
	dashboard *service.DashboardService
}

// NewDashboardController 构造仪表盘控制器。
func NewDashboardController(dashboard *service.DashboardService) *DashboardController {
	return &DashboardController{dashboard: dashboard}
}

// Index GET /dashboard/index 统计卡片、7 日注册趋势与系统信息。
func (ctl *DashboardController) Index(c *risego.Context) error {
	data, err := ctl.dashboard.Data(c.Request().Context())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", data)
}
