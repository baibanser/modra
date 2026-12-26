package cms

import (
	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// ConfigController CMS 站点配置接口。
type ConfigController struct {
	svc *domain.Service
}

// NewConfigController 构造配置控制器。
func NewConfigController(svc *domain.Service) *ConfigController {
	return &ConfigController{svc: svc}
}

// Index GET/POST /cms/config/index 读取/保存裁剪后的 CMS 配置。
func (ctl *ConfigController) Index(c *risego.Context) error {
	ctx := c.Request().Context()
	if c.Request().Method == "GET" {
		groups, err := ctl.svc.ConfigGroupsData(ctx)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"groups": groups})
	}
	if _, ok := actorFrom(c); !ok {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Row map[string]string `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if len(req.Row) == 0 {
		return response.Fail(c, "参数不能为空")
	}
	adminservice.SetOperationTitle(c, "保存 CMS 配置")
	if err := ctl.svc.SaveConfig(ctx, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Clear POST /cms/config/clear 清除 CMS 配置缓存（对齐原插件「清除CMS缓存」）。
func (ctl *ConfigController) Clear(c *risego.Context) error {
	if _, ok := actorFrom(c); !ok {
		return response.Fail(c, "请先登录")
	}
	adminservice.SetOperationTitle(c, "清除 CMS 缓存")
	ctl.svc.InvalidateConfigCache(c.Request().Context())
	return response.Success(c, "", nil)
}
