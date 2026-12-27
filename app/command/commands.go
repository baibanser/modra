// 应用自定义命令注册表：由 rise make:command 维护标记区；不执行 init() 自动注册。
// Modra 约定：All 显式接收数据库依赖（由 bootstrap.Execute 注入），命令本体不读全局容器。

package command

import (
	"github.com/baibanser/risego/v2/database"
	"github.com/spf13/cobra"
)

// All 返回应用注册的全部自定义命令；由 bootstrap 显式传入 cli.Options.Commands。
func All(db *database.DB) []*cobra.Command {
	return []*cobra.Command{
		// <rise:commands>
		NewAdminSeedCommand(db),
		NewAdminImportAreaCommand(db),
		NewAdminResetPasswordCommand(db),
		NewAdminCleanTempCommand(),
		NewAdminCleanLogsCommand(db),
		NewCMSSeedDemoCommand(db),
		// </rise:commands>
	}
}
