package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationAddQueryIndexes 为会员搜索与余额/积分日志列表补充查询索引：
// pg_trgm GIN 索引支撑 ILIKE '%kw%'，日志表 createtime 索引支撑默认倒序分页。
type MigrationAddQueryIndexes struct{}

func (MigrationAddQueryIndexes) Name() string { return "0010_add_query_indexes" }

func (MigrationAddQueryIndexes) Up(b *schema.Builder) error {
	b.Raw(`CREATE EXTENSION IF NOT EXISTS pg_trgm`)
	b.Raw(`CREATE INDEX IF NOT EXISTS "idx_users_username_trgm" ON "users" USING gin ("username" gin_trgm_ops)`)
	b.Raw(`CREATE INDEX IF NOT EXISTS "idx_users_nickname_trgm" ON "users" USING gin ("nickname" gin_trgm_ops)`)
	createIndex(b, "idx_user_money_log_createtime", "user_money_log", `"createtime" DESC, "id" DESC`)
	createIndex(b, "idx_user_score_log_createtime", "user_score_log", `"createtime" DESC, "id" DESC`)
	return nil
}

func (MigrationAddQueryIndexes) Down(b *schema.Builder) error {
	b.Raw(`DROP INDEX IF EXISTS "idx_users_username_trgm"`)
	b.Raw(`DROP INDEX IF EXISTS "idx_users_nickname_trgm"`)
	b.Raw(`DROP INDEX IF EXISTS "idx_user_money_log_createtime"`)
	b.Raw(`DROP INDEX IF EXISTS "idx_user_score_log_createtime"`)
	return nil
}
