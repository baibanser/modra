// 模块入口：由 rise 创建并维护标记区；不执行运行时目录扫描、init() 或反射自动发现。
// 前台 CMS 页面路由统一由 Mount（app/index/mount.go）注册到 routes.RegisterCMSRoutes。

package index

import (
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/database"
	// <rise:imports>
	// </rise:imports>
)

// Register 注册本模块全部路由；由 routes.RegisterIndex 显式调用。
func Register(g *risego.Group, db *database.DB, auth func(risego.Handler) risego.Handler) {
	// <rise:resources>
	// 占位路由已由 CMS 伪静态页面替代，路由见 app/index/routes/cms.go。
	// </rise:resources>
}
