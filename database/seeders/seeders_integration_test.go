//go:build integration

package seeders_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
)

var allTables = []string{
	"admin", "admin_log", "area", "attachment", "auth_group", "auth_group_access", "auth_rule",
	"category", "config", "users", "user_group", "user_money_log", "user_rule", "user_score_log",
	"cms_model", "cms_fields", "cms_channel", "cms_channel_admin", "cms_archives",
	"cms_tag", "cms_taggable", "cms_special", "cms_page", "cms_block", "cms_config",
	"cms_comment", "cms_autolink", "cms_search_log", "cms_spider_log",
	"cms_diyform", "cms_collection", "cms_order", "cms_message", "cms_friendlink", "cms_navigation",
	"cms_m_news",
	"rise_migrations",
}

func openFresh(t *testing.T) *database.DB {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过种子集成测试")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, database.Options{DSN: dsn})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	db := database.New(pool)
	t.Cleanup(db.Close)
	for _, name := range allTables {
		if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS "`+name+`" CASCADE`); err != nil {
			t.Fatalf("清理表 %s 失败: %v", name, err)
		}
	}
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return db
}

func count(t *testing.T, db *database.DB, table string) int {
	t.Helper()
	rows, err := db.QueryRaw(context.Background(), `SELECT count(*)::int AS n FROM "`+table+`"`)
	if err != nil || len(rows) != 1 {
		t.Fatalf("统计 %s 失败: %v", table, err)
	}
	var n int
	if _, err := fmt.Sscan(fmt.Sprint(rows[0]["n"]), &n); err != nil {
		t.Fatalf("解析计数失败: %v", err)
	}
	return n
}

func TestSeedersIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openFresh(t)
	hasher := password.Test([]byte("seed-test-secret-0123456789abcdef"))

	first, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Init@123456", HashPassword: hasher.Hash})
	if err != nil {
		t.Fatalf("首次种子失败: %v", err)
	}
	if first.Rules != 74 || first.Groups != 5 || first.GroupAccess != 1 || first.Configs != 18 ||
		first.Categories != 13 || first.UserGroups != 1 || first.UserRules != 12 || first.Users != 1 || first.Attachments != 1 {
		t.Fatalf("首次种子写入数量异常: %+v", first)
	}
	if first.CMSRules != 71 || first.CMSConfigs != 6 || first.CMSModels != 1 || first.CMSChannels != 1 {
		t.Fatalf("首次 CMS 种子写入数量异常: %+v", first)
	}
	if !first.AdminCreated || first.GeneratedPlain != "" {
		t.Fatalf("初始管理员结果异常: %+v", first)
	}
	// 校验密码可验证
	rows, err := db.QueryRaw(ctx, `SELECT "password" FROM "admin" WHERE "username"='admin'`)
	if err != nil || len(rows) != 1 {
		t.Fatalf("查询管理员失败: %v", err)
	}
	if !hasher.Verify(fmt.Sprint(rows[0]["password"]), "Init@123456") {
		t.Fatal("初始管理员密码哈希无法通过校验")
	}

	expected := map[string]int{
		"auth_rule": 145, "auth_group": 5, "auth_group_access": 1, "config": 18,
		"category": 13, "user_group": 1, "user_rule": 12, "users": 1, "attachment": 1, "admin": 1,
		"cms_config": 6, "cms_model": 1, "cms_channel": 1,
	}
	for table, want := range expected {
		if got := count(t, db, table); got != want {
			t.Fatalf("%s 行数 = %d，期望 %d", table, got, want)
		}
	}

	// 第二次（无密码）应完全幂等，且不覆盖管理员密码
	second, err := seeders.Run(ctx, db, seeders.Options{HashPassword: hasher.Hash})
	if err != nil {
		t.Fatalf("二次种子失败: %v", err)
	}
	if second.Rules != 0 || second.Groups != 0 || second.Configs != 0 || second.Categories != 0 ||
		second.CMSRules != 0 || second.CMSConfigs != 0 || second.CMSModels != 0 || second.CMSChannels != 0 ||
		second.AdminCreated || second.GeneratedPlain != "" {
		t.Fatalf("二次种子应无新增: %+v", second)
	}
	for table, want := range expected {
		if got := count(t, db, table); got != want {
			t.Fatalf("二次种子后 %s 行数 = %d，期望 %d", table, got, want)
		}
	}
	rows, _ = db.QueryRaw(ctx, `SELECT "password" FROM "admin" WHERE "username"='admin'`)
	if !hasher.Verify(fmt.Sprint(rows[0]["password"]), "Init@123456") {
		t.Fatal("二次种子覆盖了管理员密码")
	}

	// setval 校正后，显式 ID 表可继续自增插入
	n, err := db.Exec(ctx, `INSERT INTO "auth_rule" ("type","pid","name","title","ismenu","status") VALUES ('file',0,'zzz/new','New',0,'normal')`)
	if err != nil {
		t.Fatalf("序列校正后插入新规则失败: %v", err)
	}
	if n.RowsAffected() != 1 {
		t.Fatal("插入新规则影响行数异常")
	}
	if _, err := db.Exec(ctx, `DELETE FROM "auth_rule" WHERE "name"='zzz/new'`); err != nil {
		t.Fatalf("清理临时规则失败: %v", err)
	}
	if got := count(t, db, "auth_rule"); got != 145 {
		t.Fatalf("清理后规则数 = %d", got)
	}

	// CMS 权限节点：父节点存在、按 name 全部可查（防 ID 冲突静默跳过）
	rows, _ = db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM "auth_rule" c
		WHERE c."name" LIKE 'cms/%' OR c."name"='cms'`)
	if strings.TrimSpace(fmt.Sprint(rows[0]["n"])) != "71" {
		t.Fatalf("CMS 规则节点数异常: %v", rows)
	}
	rows, _ = db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM "auth_rule" c
		LEFT JOIN "auth_rule" p ON p."id"=c."pid"
		WHERE (c."name" LIKE 'cms/%' OR c."name"='cms') AND c."pid"<>0 AND p."id" IS NULL`)
	if strings.TrimSpace(fmt.Sprint(rows[0]["n"])) != "0" {
		t.Fatalf("存在父节点缺失的 CMS 节点: %v", rows)
	}
	// 默认模型物理表存在
	rows, _ = db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM information_schema.tables
		WHERE table_schema=current_schema() AND table_name='cms_m_news'`)
	if strings.TrimSpace(fmt.Sprint(rows[0]["n"])) != "1" {
		t.Fatalf("默认模型物理表 cms_m_news 不存在")
	}

	// 规则名不含插件节点
	rows, _ = db.QueryRaw(ctx, `SELECT "name" FROM "auth_rule" WHERE lower("name") LIKE 'addon%'`)
	if len(rows) != 0 {
		t.Fatalf("种子不应包含 addon 节点: %v", rows)
	}
	// 74 条规则无 condition（首期不支持条件表达式）
	rows, _ = db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM "auth_rule" WHERE COALESCE("condition",'')<>''`)
	if strings.TrimSpace(fmt.Sprint(rows[0]["n"])) != "0" {
		t.Fatal("种子规则不应包含 condition")
	}
}
