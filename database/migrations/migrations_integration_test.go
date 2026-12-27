//go:build integration

package migrations_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
)

// businessTables 是生产迁移应创建的全部业务表（14 张核心表 + 21 张 CMS 表）。
var businessTables = []string{
	"admin", "admin_log", "area", "attachment",
	"auth_group", "auth_group_access", "auth_rule",
	"category", "config",
	"users", "user_group", "user_money_log", "user_rule", "user_score_log",
	"cms_model", "cms_fields", "cms_channel", "cms_channel_admin", "cms_archives",
	"cms_tag", "cms_taggable", "cms_special", "cms_page", "cms_block", "cms_config",
	"cms_comment", "cms_autolink", "cms_search_log", "cms_spider_log",
	"cms_diyform", "cms_collection", "cms_order", "cms_message", "cms_friendlink", "cms_navigation",
}

// dropAll 清空测试库中的业务表与迁移版本表（仅用于一次性测试库 modra_test）。
func dropAll(t *testing.T, ctx context.Context, db *database.DB) {
	t.Helper()
	for _, table := range businessTables {
		if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS "`+table+`" CASCADE`); err != nil {
			t.Fatalf("清理表 %s 失败: %v", table, err)
		}
	}
	if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS "rise_migrations"`); err != nil {
		t.Fatalf("清理迁移版本表失败: %v", err)
	}
}

func tableCount(t *testing.T, ctx context.Context, db *database.DB) int {
	t.Helper()
	placeholders := make([]string, 0, len(businessTables))
	args := make([]any, 0, len(businessTables))
	for i, name := range businessTables {
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, name)
	}
	rows, err := db.QueryRaw(ctx,
		`SELECT count(*)::int AS n FROM information_schema.tables
		 WHERE table_schema = current_schema() AND table_name IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		t.Fatalf("查询表数量失败: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("表数量查询结果异常: %v", rows)
	}
	var n int
	if _, err := fmt.Sscan(fmt.Sprint(rows[0]["n"]), &n); err != nil {
		t.Fatalf("解析表数量失败: %v", err)
	}
	return n
}

func scalarCount(t *testing.T, ctx context.Context, db *database.DB, sql string, args ...any) int {
	t.Helper()
	rows, err := db.QueryRaw(ctx, sql, args...)
	if err != nil {
		t.Fatalf("查询失败: %v\nSQL: %s", err, sql)
	}
	if len(rows) != 1 {
		t.Fatalf("查询结果异常: %v\nSQL: %s", rows, sql)
	}
	var n int
	if _, err := fmt.Sscan(fmt.Sprint(rows[0]["n"]), &n); err != nil {
		t.Fatalf("解析计数失败: %v", err)
	}
	return n
}

func TestMigrationsUpDownUp(t *testing.T) {
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过迁移集成测试")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, database.Options{DSN: dsn})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	db := database.New(pool)
	t.Cleanup(db.Close)

	dropAll(t, ctx, db)
	runner := migrate.NewRunner(db, nil)
	all := migrations.All()
	if len(all) != 16 {
		t.Fatalf("迁移数量 = %d，期望 16", len(all))
	}

	// 1) 空库 Up：35 张业务表
	if err := runner.Migrate(ctx, all); err != nil {
		t.Fatalf("首次 Migrate 失败: %v", err)
	}
	if n := tableCount(t, ctx, db); n != len(businessTables) {
		t.Fatalf("迁移后业务表数量 = %d，期望 %d", n, len(businessTables))
	}

	// 2) 重复 Migrate 幂等
	if err := runner.Migrate(ctx, all); err != nil {
		t.Fatalf("重复 Migrate 失败: %v", err)
	}
	if n := tableCount(t, ctx, db); n != len(businessTables) {
		t.Fatalf("重复迁移后业务表数量 = %d，期望 %d", n, len(businessTables))
	}

	// 3) 关键索引存在且语义正确（lower 函数唯一索引、DESC 索引）
	for _, idx := range []string{
		"admin_username_lower_key", "auth_rule_name_lower_key", "config_name_lower_key",
		"users_username_lower_key", "users_email_lower_key", "users_mobile_unique_key",
		"idx_admin_log_createtime", "idx_attachment_createtime",
		"idx_user_money_log_user_id", "idx_user_score_log_user_id",
		"idx_user_money_log_createtime", "idx_user_score_log_createtime",
		"idx_users_username_trgm", "idx_users_nickname_trgm",
		"idx_auth_rule_ismenu_status", "idx_category_weigh",
	} {
		if n := scalarCount(t, ctx, db,
			`SELECT count(*)::int AS n FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1`, idx); n != 1 {
			t.Fatalf("缺少索引 %s", idx)
		}
	}
	if n := scalarCount(t, ctx, db,
		`SELECT count(*)::int AS n FROM pg_indexes
		 WHERE schemaname = current_schema() AND indexname = 'admin_username_lower_key' AND indexdef ILIKE '%lower(%'`); n != 1 {
		t.Fatal("admin_username_lower_key 不是 lower() 函数唯一索引")
	}
	if n := scalarCount(t, ctx, db,
		`SELECT count(*)::int AS n FROM pg_indexes
		 WHERE schemaname = current_schema() AND indexname = 'idx_admin_log_createtime' AND indexdef ILIKE '%DESC%'`); n != 1 {
		t.Fatal("idx_admin_log_createtime 不是 DESC 索引")
	}

	// 4) CHECK 与 lower() 唯一约束生效
	if _, err := db.Exec(ctx, `INSERT INTO "category" ("status") VALUES ('bad')`); err == nil {
		t.Fatal("category.status CHECK 未生效")
	}
	if _, err := db.Exec(ctx, `INSERT INTO "area" ("level") VALUES (9)`); err == nil {
		t.Fatal("area.level CHECK 未生效")
	}
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("status") VALUES ('bad')`); err == nil {
		t.Fatal("users.status CHECK 未生效")
	}
	if _, err := db.Exec(ctx, `INSERT INTO "admin" ("username") VALUES ('Admin')`); err != nil {
		t.Fatalf("插入首个管理员失败: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO "admin" ("username") VALUES ('admin')`); err == nil {
		t.Fatal("admin.username lower() 唯一索引未生效")
	}
	// users lower() 唯一约束与 mobile 非空唯一约束
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("group_id","username","email","mobile") VALUES (1,'Alice','Alice@Example.com','13000000001')`); err != nil {
		t.Fatalf("插入首个会员失败: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("group_id","username","email","mobile") VALUES (1,'alice','other@example.com','13000000002')`); err == nil {
		t.Fatal("users.username lower() 唯一索引未生效")
	}
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("group_id","username","email","mobile") VALUES (1,'other','alice@example.com','13000000002')`); err == nil {
		t.Fatal("users.email lower() 唯一索引未生效")
	}
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("group_id","username","email","mobile") VALUES (1,'other','other@example.com','13000000001')`); err == nil {
		t.Fatal("users.mobile 非空部分唯一索引未生效")
	}
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("group_id","username","email","mobile") VALUES (1,'empty1','e1@example.com',''),(1,'empty2','e2@example.com','')`); err != nil {
		t.Fatalf("空手机号不应触发 mobile 唯一约束: %v", err)
	}

	// 5) Down 回滚后业务表应清空，再次 Up 应成功
	if err := runner.Rollback(ctx, all, 1); err != nil {
		t.Fatalf("Rollback 失败: %v", err)
	}
	if n := tableCount(t, ctx, db); n != 0 {
		t.Fatalf("回滚后业务表数量 = %d，期望 0", n)
	}
	if err := runner.Migrate(ctx, all); err != nil {
		t.Fatalf("回滚后重新 Migrate 失败: %v", err)
	}
	if n := tableCount(t, ctx, db); n != len(businessTables) {
		t.Fatalf("重新迁移后业务表数量 = %d，期望 %d", n, len(businessTables))
	}

	// 清理为干净状态，便于重复运行
	dropAll(t, ctx, db)
}
