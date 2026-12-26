package command

import (
	"fmt"
	"os"

	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/spf13/cobra"
)

// NewAdminSeedCommand 构造 admin:seed 命令：幂等写入规则、角色组、配置、分类、会员示例与初始管理员。
func NewAdminSeedCommand(db *database.DB) *cobra.Command {
	return &cobra.Command{
		Use:          "admin:seed",
		Short:        "写入后台初始化种子数据（幂等）",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if db == nil {
				return fmt.Errorf("admin:seed: 未配置数据库连接（请设置 RISEGO_DATABASE_DSN）")
			}
			hasher := password.Default(nil)
			res, err := seeders.Run(cmd.Context(), db, seeders.Options{
				AdminPassword: os.Getenv("ADMIN_INIT_PASSWORD"),
				HashPassword:  hasher.Hash,
			})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "种子完成：规则 %d，角色组 %d，分组关系 %d，配置 %d，分类 %d，会员组 %d，会员规则 %d，会员 %d，附件 %d；CMS 规则 %d，CMS 配置 %d，CMS 模型 %d，CMS 栏目 %d\n",
				res.Rules, res.Groups, res.GroupAccess, res.Configs, res.Categories,
				res.UserGroups, res.UserRules, res.Users, res.Attachments,
				res.CMSRules, res.CMSConfigs, res.CMSModels, res.CMSChannels)
			if res.AdminCreated {
				if res.GeneratedPlain != "" {
					fmt.Fprintf(out, "已创建初始管理员 admin，随机密码（仅本次显示）：%s\n", res.GeneratedPlain)
				} else {
					fmt.Fprintln(out, "已创建初始管理员 admin（密码取自 ADMIN_INIT_PASSWORD）")
				}
			} else {
				fmt.Fprintln(out, "初始管理员已存在，未修改密码")
			}
			return nil
		},
	}
}
