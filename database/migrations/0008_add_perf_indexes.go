package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationAddPerfIndexes 为会员时间字段增加索引：支撑按登录/注册时间排序的 10 万行列表分页
// （P5 压测实测未建索引时 P95 约 303ms，超过 200ms 目标）以及仪表盘活跃统计。
type MigrationAddPerfIndexes struct{}

func (MigrationAddPerfIndexes) Name() string { return "0008_add_perf_indexes" }

func (MigrationAddPerfIndexes) Up(b *schema.Builder) error {
	createIndex(b, "idx_users_logintime", "users", `"logintime" DESC`)
	createIndex(b, "idx_users_jointime", "users", `"jointime" DESC`)
	createIndex(b, "idx_users_prevtime", "users", `"prevtime"`)
	return nil
}

func (MigrationAddPerfIndexes) Down(b *schema.Builder) error {
	b.Raw(`DROP INDEX IF EXISTS "idx_users_logintime"`)
	b.Raw(`DROP INDEX IF EXISTS "idx_users_jointime"`)
	b.Raw(`DROP INDEX IF EXISTS "idx_users_prevtime"`)
	return nil
}
