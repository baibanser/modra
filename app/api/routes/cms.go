package routes

import (
	"github.com/baibanser/modra/app/api/controller"
	"github.com/baibanser/risego/v2"
)

// RegisterCMSRoutes 注册 /api/v1/cms/* 公开只读内容接口（无认证）。
func RegisterCMSRoutes(g *risego.Group, ctl *controller.CMSController) {
	g.Get("/cms/site", ctl.Site)
	g.Get("/cms/channels", ctl.Channels)
	g.Get("/cms/channels/{slug}", ctl.Channel)
	g.Get("/cms/archives", ctl.Archives)
	g.Get("/cms/archives/{id}", ctl.Archive)
	g.Get("/cms/tags", ctl.Tags)
	g.Get("/cms/search", ctl.Search)
	g.Get("/cms/pages", ctl.Pages)
	g.Get("/cms/pages/{slug}", ctl.Page)
	g.Get("/cms/specials", ctl.Specials)
	g.Get("/cms/specials/{slug}", ctl.Special)
	g.Get("/cms/blocks", ctl.Blocks)
}
