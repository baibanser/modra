package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationAddUsersUniqueIndexes 为会员表补齐数据库层唯一约束：
// lower(username)、lower(email) 大小写不敏感唯一索引；mobile 非空部分唯一索引。
// 存量数据存在重复时迁移直接失败并暴露冲突，由人工清理后重试。
type MigrationAddUsersUniqueIndexes struct{}

func (MigrationAddUsersUniqueIndexes) Name() string { return "0009_add_users_unique_indexes" }

func (MigrationAddUsersUniqueIndexes) Up(b *schema.Builder) error {
	createLowerUniqueIndex(b, "users_username_lower_key", "users", "username")
	createLowerUniqueIndex(b, "users_email_lower_key", "users", "email")
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "users_mobile_unique_key" ON "users" ("mobile") WHERE "mobile" IS NOT NULL AND "mobile" <> ''`)
	return nil
}

func (MigrationAddUsersUniqueIndexes) Down(b *schema.Builder) error {
	b.Raw(`DROP INDEX IF EXISTS "users_username_lower_key"`)
	b.Raw(`DROP INDEX IF EXISTS "users_email_lower_key"`)
	b.Raw(`DROP INDEX IF EXISTS "users_mobile_unique_key"`)
	return nil
}
