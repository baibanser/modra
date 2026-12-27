//go:build integration

package seeders_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/baibanser/risego/v2/migrate"
)

func openFreshDemo(t *testing.T) *database.DB {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过演示数据集成测试")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, database.Options{DSN: dsn})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	db := database.New(pool)
	t.Cleanup(db.Close)
	if _, err := db.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE`); err != nil {
		t.Fatalf("清理 schema 失败: %v", err)
	}
	if _, err := db.Exec(ctx, `CREATE SCHEMA public`); err != nil {
		t.Fatalf("重建 schema 失败: %v", err)
	}
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	hasher := password.Test([]byte("cms-demo-test-secret-0123456789"))
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Init@123456", HashPassword: hasher.Hash}); err != nil {
		t.Fatalf("基础种子失败: %v", err)
	}
	return db
}

func demoCount(t *testing.T, db *database.DB, table string) int {
	t.Helper()
	rows, err := db.QueryRaw(context.Background(), `SELECT count(*)::int AS n FROM "`+table+`"`)
	if err != nil || len(rows) != 1 {
		t.Fatalf("统计 %s 失败: %v", table, err)
	}
	var n int
	if _, err := fmt.Sscan(fmt.Sprint(rows[0]["n"]), &n); err != nil {
		t.Fatalf("解析 %s 计数失败: %v", table, err)
	}
	return n
}

func demoScalarInt(t *testing.T, db *database.DB, sql string, args ...any) int {
	t.Helper()
	rows, err := db.QueryRaw(context.Background(), sql, args...)
	if err != nil || len(rows) != 1 {
		t.Fatalf("查询失败: %v\nSQL: %s", err, sql)
	}
	var n int
	if _, err := fmt.Sscan(fmt.Sprint(rows[0]["n"]), &n); err != nil {
		t.Fatalf("解析计数失败: %v\nSQL: %s", err, sql)
	}
	return n
}

func TestCMSSeedDemo(t *testing.T) {
	ctx := context.Background()
	db := openFreshDemo(t)
	if got := demoCount(t, db, "cms_model"); got != 1 {
		t.Fatalf("基础种子模型数 = %d，期望 1", got)
	}

	res, err := seeders.SeedDemo(ctx, db, seeders.DemoOptions{})
	if err != nil {
		for e := err; e != nil; e = errors.Unwrap(e) {
			t.Logf("cause: %T %v", e, e)
		}
		t.Fatalf("SeedDemo: %v", err)
	}
	if res.Models != 3 || res.Fields != 9 || res.Channels != 19 || res.Archives != 94 ||
		res.Tags != 60 || res.Taggables != 92 || res.Specials != 1 || res.Pages != 3 || res.Blocks != 8 || res.Cleared {
		t.Fatalf("演示数据写入统计异常: %+v", res)
	}
	expected := map[string]int{
		"cms_model": 3, "cms_fields": 9, "cms_channel": 19, "cms_archives": 94,
		"cms_tag": 60, "cms_taggable": 92, "cms_special": 1, "cms_page": 3, "cms_block": 8,
		"cms_m_news": 20, "cms_m_product": 18, "cms_m_download": 56,
	}
	for table, want := range expected {
		if got := demoCount(t, db, table); got != want {
			t.Fatalf("%s 行数 = %d，期望 %d", table, got, want)
		}
	}
	for table, cols := range map[string]int{
		"cms_m_news": 3, "cms_m_product": 3, "cms_m_download": 9,
	} {
		if got := demoScalarInt(t, db, `SELECT count(*)::int AS n FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name=$1`, table); got != cols {
			t.Fatalf("%s 列数 = %d，期望 %d", table, got, cols)
		}
	}
	if got := demoScalarInt(t, db, `SELECT count(*)::int AS n FROM "cms_m_news" WHERE "author" <> ''`); got == 0 {
		t.Fatal("模型字段 author 数据缺失")
	}
	rows, err := db.QueryRaw(ctx, `SELECT "os","downloads","screenshots" FROM "cms_m_download" WHERE "id"=40`)
	if err != nil || len(rows) != 1 || !strings.Contains(fmt.Sprint(rows[0]["os"]), "windows") {
		t.Fatalf("模型字段下载数据异常: %v %v", rows, err)
	}
	if got := demoScalarInt(t, db, `SELECT count(*)::int AS n FROM "cms_archives" WHERE "special_ids"='1'`); got != 13 {
		t.Fatalf("专题关联内容数 = %d，期望 13", got)
	}

	svc := cms.New(db, nil)
	page, err := svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10})
	if err != nil || page.Total != 94 || len(page.Rows) != 10 {
		t.Fatalf("PublicArchives 异常: page=%+v err=%v", page, err)
	}
	ch, err := svc.PublicChannelBySlug(ctx, "news")
	if err != nil || ch.Name != "新闻中心" || ch.Type != cms.ChannelTypeChannel {
		t.Fatalf("PublicChannelBySlug news: %+v %v", ch, err)
	}
	if _, err := svc.PublicChannelBySlug(ctx, "message"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏留言板栏目应不可见: %v", err)
	}
	linkCh, err := svc.PublicChannelBySlug(ctx, "baidu")
	if err != nil || linkCh.Outlink != "https://www.baidu.com" {
		t.Fatalf("外链栏目异常: %+v %v", linkCh, err)
	}
	pg, err := svc.PublicPageBySlug(ctx, "aboutus")
	if err != nil || !strings.Contains(pg.Content, "关于我们的内容") {
		t.Fatalf("PublicPageBySlug aboutus: %+v %v", pg, err)
	}
	specials, err := svc.PublicSpecials(ctx, 10)
	if err != nil || len(specials) != 1 || len(specials[0].Tags) != 3 {
		t.Fatalf("PublicSpecials: %+v %v", specials, err)
	}
	specPage, err := svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, SpecialSlug: "it"})
	if err != nil || specPage.Total != 13 {
		t.Fatalf("专题内容分页异常: %+v %v", specPage, err)
	}
	blocks, err := svc.PublicBlocks(ctx, "home_banner", "", 10)
	if err != nil || len(blocks) != 3 {
		t.Fatalf("home_banner 区块异常: %d %v", len(blocks), err)
	}
	for _, b := range blocks {
		if !strings.HasPrefix(b.Image, "/cms-assets/img/") {
			t.Fatalf("区块图片路径未转换: %q", b.Image)
		}
	}
	if b, err := svc.PublicBlocks(ctx, "channel_sidebar", "", 10); err != nil || len(b) != 3 {
		t.Fatalf("channel_sidebar 区块异常: %d %v", len(b), err)
	}
	if b, err := svc.PublicBlocks(ctx, "home_bottom", "", 10); err != nil || len(b) != 2 {
		t.Fatalf("home_bottom 区块异常: %d %v", len(b), err)
	}
	detail, err := svc.PublicArchive(ctx, 1)
	if err != nil || !strings.Contains(detail.Content, "/cms-assets/img/800x600.png") {
		t.Fatalf("PublicArchive 1 正文异常: %+v %v", detail, err)
	}
	tags, err := svc.PublicTags(ctx, "", 100)
	if err != nil || len(tags) != 60 {
		t.Fatalf("PublicTags 数量异常: %d %v", len(tags), err)
	}

	second, err := seeders.SeedDemo(ctx, db, seeders.DemoOptions{})
	if err != nil {
		t.Fatalf("二次 SeedDemo: %v", err)
	}
	if second.Models != 3 || second.Cleared {
		t.Fatalf("二次 SeedDemo 结果异常: %+v", second)
	}
	for table, want := range expected {
		if got := demoCount(t, db, table); got != want {
			t.Fatalf("二次写入后 %s 行数 = %d，期望 %d", table, got, want)
		}
	}

	if _, err := db.Exec(ctx, `INSERT INTO "cms_tag" ("id","name","nums","status") VALUES (9999,'自定义标签',0,'normal')`); err != nil {
		t.Fatalf("写入冲突标签失败: %v", err)
	}
	if _, err := seeders.SeedDemo(ctx, db, seeders.DemoOptions{}); err == nil {
		t.Fatal("存在非演示数据时未 force 应失败")
	}
	forced, err := seeders.SeedDemo(ctx, db, seeders.DemoOptions{Force: true})
	if err != nil || !forced.Cleared {
		t.Fatalf("Force SeedDemo: %+v %v", forced, err)
	}
	for table, want := range expected {
		if got := demoCount(t, db, table); got != want {
			t.Fatalf("Force 后 %s 行数 = %d，期望 %d", table, got, want)
		}
	}
	if got := demoScalarInt(t, db, `SELECT count(*)::int AS n FROM "cms_tag" WHERE "id"=9999`); got != 0 {
		t.Fatalf("Force 未清理冲突标签: %d", got)
	}
}
