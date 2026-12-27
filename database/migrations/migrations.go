// 迁移清单：0001–0007 建 14 张业务表，0008–0010 为性能/唯一约束/查询索引迁移，
// 0011–0013 建 21 张 CMS 表，0014 补 CMS 唯一约束，0015 清理已裁剪的 CMS 配置项，
// 0016 为 CMS 字段增加前台公开标记（不含种子与 test fixture）。
// rise make:resource 在 rise:generated 标记区自动追加生成迁移；
// 手工迁移请在标记区外把对应 Migration 类型加入 All()。
package migrations

import "github.com/baibanser/risego/v2/migrate"

// All 返回全部迁移，供 cli.Options.Migrations 注入。
func All() []migrate.Migration {
	return []migrate.Migration{
		MigrationCreateAdminAuth{},
		MigrationCreateAdminLog{},
		MigrationCreateConfig{},
		MigrationCreateAttachment{},
		MigrationCreateCategory{},
		MigrationCreateArea{},
		MigrationCreateUsers{},
		MigrationAddPerfIndexes{},
		MigrationAddUsersUniqueIndexes{},
		MigrationAddQueryIndexes{},
		MigrationCreateCMSCore{},
		MigrationCreateCMSInteraction{},
		MigrationCreateCMSFormOrder{},
		MigrationCMSConstraints{},
		MigrationCMSConfigPrune{},
		MigrationAddCMSFieldPublic{},
		// rise:generated:begin
		// rise:generated:end
	}
}
