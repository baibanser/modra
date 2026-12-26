package routes

import (
	"github.com/baibanser/modra/app/index/controller"
	"github.com/baibanser/risego/v2"
)

// RegisterCMSRoutes 注册 CMS 前台伪静态页面路由（全部以 .html 结尾）。
// 说明：Go ServeMux 通配符必须独占一个路径段，因此带 .html 后缀的文件名作为单段参数传入，
// 控制器负责校验后缀并解析 slug/id/name；分页固定为 /{栏目}/{page}.html、/tag/{name}/{page}.html。
func RegisterCMSRoutes(g *risego.Group, ctl *controller.CMSController) {
	g.Get("/", ctl.Home)
	g.Get("/index.html", ctl.Home)
	g.Get("/index", ctl.OldIndex)

	g.Get("/c/{file}", ctl.Channel)
	g.Get("/c/{slug}/{page}", ctl.ChannelPage)
	g.Get("/article/{file}", ctl.Article)

	g.Get("/tag/{file}", ctl.Tag)
	g.Get("/tag/{name}/{page}", ctl.TagPage)
	g.Get("/page/{file}", ctl.Page)
	g.Get("/special/{file}", ctl.Special)
	g.Get("/special/{slug}/{page}", ctl.SpecialPage)
	g.Get("/search.html", ctl.Search)
}
