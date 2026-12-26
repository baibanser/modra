package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateConfig 创建系统配置表 config（group 列重命名为 group_key，避开 PG 保留字）。
type MigrationCreateConfig struct{}

func (MigrationCreateConfig) Name() string { return "0003_create_config" }

func (MigrationCreateConfig) Up(b *schema.Builder) error {
	b.Create("config", func(t *schema.Table) {
		t.BigIncrements("id").Comment("配置 ID")
		t.String("name", 30).Default("").Comment("变量名（唯一，lower(name)）")
		t.String("group_key", 30).Default("").Comment("分组键（原 group 列，PG 保留字重命名）：basic/email/dictionary/user/example")
		t.String("title", 100).Default("").Comment("变量标题")
		t.String("tip", 100).Default("").Comment("变量描述/提示")
		t.String("type", 30).Default("").Comment("控件类型（对齐 FastAdmin 23 种）")
		t.String("visible", 255).Default("").Comment("可见条件（favisible 规则）")
		t.Text("value").Nullable().Comment("变量值（array 类型为 JSON 文本）")
		t.Text("content").Nullable().Comment("变量字典数据（JSON 文本）")
		t.String("rule", 100).Default("").Comment("校验规则（如 required）")
		t.String("extend", 255).Default("").Comment("扩展属性（预留）")
		t.String("setting", 255).Default("").Comment("配置（预留）")
		t.Index("group_key").Name("idx_config_group_key")
		t.Comment("系统配置表：站点配置项（分组、类型、值、校验规则）")
	})
	createLowerUniqueIndex(b, "config_name_lower_key", "config", "name")
	return nil
}

func (MigrationCreateConfig) Down(b *schema.Builder) error {
	b.DropTable("config")
	return nil
}
