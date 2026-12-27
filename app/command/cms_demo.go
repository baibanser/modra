package command

import (
	"fmt"

	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/spf13/cobra"
)

// NewCMSSeedDemoCommand 构造 cms:seed-demo 命令：写入 FastAdmin CMS testdata.sql 转换后的演示数据。
func NewCMSSeedDemoCommand(db *database.DB) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:          "cms:seed-demo",
		Short:        "写入 CMS 演示数据（来源 FastAdmin CMS testdata.sql，默认不随 admin:seed 执行）",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if db == nil {
				return fmt.Errorf("cms:seed-demo: 未配置数据库连接（请设置 RISEGO_DATABASE_DSN）")
			}
			res, err := seeders.SeedDemo(cmd.Context(), db, seeders.DemoOptions{Force: force})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if res.Cleared {
				fmt.Fprintln(out, "已先清空 CMS 模型/字段/栏目/内容/标签/专题/单页/区块数据。")
			}
			fmt.Fprintf(out, "演示数据完成：模型 %d，字段 %d，栏目 %d，内容 %d（模型表 %d），标签 %d，标签关联 %d，专题 %d，单页 %d，区块 %d\n",
				res.Models, res.Fields, res.Channels, res.Archives, res.ModelRows, res.Tags, res.Taggables,
				res.Specials, res.Pages, res.Blocks)
			fmt.Fprintln(out, "演示图片已随仓库提供：/cms-assets/img/（public/cms-assets/img）。")
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "清空已有 CMS 模型/内容/栏目等数据后重新写入演示数据")
	return cmd
}
