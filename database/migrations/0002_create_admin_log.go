package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateAdminLog 创建管理员日志表 admin_log。
type MigrationCreateAdminLog struct{}

func (MigrationCreateAdminLog) Name() string { return "0002_create_admin_log" }

func (MigrationCreateAdminLog) Up(b *schema.Builder) error {
	b.Create("admin_log", func(t *schema.Table) {
		t.BigIncrements("id").Comment("日志 ID")
		t.BigInteger("admin_id").Default(0).Comment("管理员 ID")
		t.String("username", 30).Default("").Comment("管理员用户名（冗余，便于检索）")
		t.String("url", 1500).Default("").Comment("操作页面路径（截断 1500）")
		t.String("title", 100).Default("").Comment("日志标题（如添加管理员、登录）")
		t.Text("content").Comment("内容：JSON 文本（脱敏参数、结果、错误信息）")
		t.String("ip", 50).Default("").Comment("操作 IP")
		t.String("useragent", 255).Default("").Comment("User-Agent（截断 255）")
		t.TimestampTZ("createtime").Nullable().Comment("操作时间")
		t.Index("username").Name("idx_admin_log_username")
		t.Index("admin_id").Name("idx_admin_log_admin_id")
		t.Comment("管理员日志表：后台操作与登录审计日志")
	})
	createIndex(b, "idx_admin_log_createtime", "admin_log", `"createtime" DESC`)
	return nil
}

func (MigrationCreateAdminLog) Down(b *schema.Builder) error {
	b.DropTable("admin_log")
	return nil
}
