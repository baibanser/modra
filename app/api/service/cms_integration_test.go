//go:build integration

package service_test

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/baibanser/risego/v2/migrate"
)

func openFreshAPICMS(t *testing.T) (*database.DB, *cms.Service) {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过 CMS API 集成测试")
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
	hasher := password.Test([]byte("cms-api-test-secret-0123456789abcdef"))
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Init@123456", HashPassword: hasher.Hash}); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	return db, cms.New(db, nil)
}

func TestCMSServicePublicRead(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshAPICMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	chID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "技术", Diyname: "tech", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel: %v", err)
	}
	hiddenCh, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "隐藏", Diyname: "hidden-ch", Status: "hidden", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel hidden: %v", err)
	}
	visibleID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: chID, Title: "API 可见文章", Status: "normal", Tags: "Go",
		Content: `<p>hello</p><script>alert(1)</script>`,
	})
	if err != nil {
		t.Fatalf("SaveArchive: %v", err)
	}
	draftID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: chID, Title: "草稿文章", Status: cms.ArchivesStatusDraft})
	if err != nil {
		t.Fatalf("SaveArchive draft: %v", err)
	}
	hiddenID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: hiddenCh, Title: "隐藏栏目文章", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveArchive hidden: %v", err)
	}

	apiSvc := service.NewCMSService(db, nil)
	site := apiSvc.Site(ctx)
	if site.Sitename != "我的CMS网站" {
		t.Fatalf("站点信息错误: %+v", site)
	}
	channels, err := apiSvc.Channels(ctx)
	if err != nil {
		t.Fatalf("Channels: %v", err)
	}
	foundTech, foundHidden := false, false
	for _, c := range channels {
		if c.Diyname == "tech" {
			foundTech = c.URL == "/c/tech.html"
		}
		if c.Diyname == "hidden-ch" {
			foundHidden = true
		}
	}
	if !foundTech || foundHidden {
		t.Fatalf("栏目可见性错误: tech=%v hidden=%v", foundTech, foundHidden)
	}
	ch, err := apiSvc.Channel(ctx, "tech")
	if err != nil || ch.ID != chID {
		t.Fatalf("Channel: %+v %v", ch, err)
	}
	if _, err := apiSvc.Channel(ctx, "hidden-ch"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏栏目应 not_found: %v", err)
	}
	page, err := apiSvc.Archives(ctx, cms.FrontArchiveQuery{ChannelSlug: "tech", Page: 1, Limit: 10})
	if err != nil || page.Total != 1 || len(page.Rows) != 1 || page.Rows[0].ID != visibleID {
		t.Fatalf("Archives 过滤错误: %+v %v", page, err)
	}
	if page.Rows[0].Tags == nil || len(page.Rows[0].Tags) != 1 || page.Rows[0].Tags[0] != "Go" {
		t.Fatalf("标签序列化错误: %+v", page.Rows[0].Tags)
	}
	detail, err := apiSvc.Archive(ctx, visibleID)
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if strings.Contains(strings.ToLower(detail.Content), "<script") {
		t.Fatalf("详情未清洗脚本: %q", detail.Content)
	}
	for _, blocked := range []int64{draftID, hiddenID} {
		if _, err := apiSvc.Archive(ctx, blocked); !errors.Is(err, errs.ErrNotFound) {
			t.Fatalf("不可见内容 %d 应 not_found: %v", blocked, err)
		}
	}
	tags, err := apiSvc.Tags(ctx, "", 20)
	if err != nil || len(tags) != 1 || tags[0].ID <= 0 || tags[0].URL == "" {
		t.Fatalf("Tags 错误: %+v %v", tags, err)
	}
	// 搜索记录日志
	page, err = apiSvc.Search(ctx, cms.FrontArchiveQuery{Keyword: "可见", Page: 1, Limit: 10})
	if err != nil || page.Total != 1 {
		t.Fatalf("Search 错误: %+v %v", page, err)
	}
	rows, err := db.Query(ctx, `SELECT "nums" FROM "cms_search_log" WHERE "keywords"='可见'`)
	if err != nil || !rows.Next() {
		t.Fatalf("搜索日志缺失: %v", err)
	}
	var nums int64
	_ = rows.Scan(&nums)
	rows.Close()
	if nums != 1 {
		t.Fatalf("搜索日志计数 = %d", nums)
	}
}

func TestCMSServiceP2(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshAPICMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	pageID, err := svc.SavePage(ctx, actor, cms.PageSaveInput{
		Title: "关于我们", Diyname: "about", Type: "single", Content: `<p>简介</p><script>evil()</script>`,
		SeoTitle: "关于SEO", Keywords: "关于", Description: "关于描述",
	})
	if err != nil {
		t.Fatalf("SavePage: %v", err)
	}
	hiddenPageID, err := svc.SavePage(ctx, actor, cms.PageSaveInput{Title: "隐藏页", Diyname: "hidden-page", Status: "hidden"})
	if err != nil {
		t.Fatalf("SavePage hidden: %v", err)
	}
	tagID, err := svc.SaveTag(ctx, cms.TagSaveInput{Name: "专题标签", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveTag: %v", err)
	}
	specialID, err := svc.SaveSpecial(ctx, actor, cms.SpecialSaveInput{
		Title: "专题一", Diyname: "special-one", TagIDs: strconv.FormatInt(tagID, 10), Intro: "专题介绍", Status: "normal",
	})
	if err != nil {
		t.Fatalf("SaveSpecial: %v", err)
	}
	chID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "列表栏目", Diyname: "list-ch", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel list: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "单页栏目", Diyname: "about-ch", LinkID: pageID, Status: "normal", IsNav: 1}); err != nil {
		t.Fatalf("SaveChannel page: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "隐藏单页栏目", Diyname: "hidden-page-ch", LinkID: hiddenPageID, Status: "normal", IsNav: 1}); err != nil {
		t.Fatalf("SaveChannel hidden page: %v", err)
	}
	arcID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: chID, Title: "专题文章", Status: "normal", SpecialIDs: strconv.FormatInt(specialID, 10), Content: "<p>正文</p>",
	})
	if err != nil {
		t.Fatalf("SaveArchive: %v", err)
	}
	blockID, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_banner", Name: "banner", Title: "横幅", Content: "<p>欢迎</p><script>x()</script>", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveBlock: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_notice", Name: "expired", Title: "过期", EndTime: "2020-01-01 00:00:00", Status: "normal"}); err != nil {
		t.Fatalf("SaveBlock expired: %v", err)
	}

	apiSvc := service.NewCMSService(db, nil)
	// 单页
	pages, err := apiSvc.Pages(ctx)
	if err != nil || len(pages) != 1 || pages[0].ID != pageID || pages[0].URL != "/page/about.html" {
		t.Fatalf("Pages: %+v %v", pages, err)
	}
	pg, err := apiSvc.Page(ctx, "about")
	if err != nil || pg.ID != pageID || strings.Contains(strings.ToLower(pg.Content), "<script") {
		t.Fatalf("Page: %+v %v", pg, err)
	}
	for _, blocked := range []string{"hidden-page", "missing"} {
		if _, err := apiSvc.Page(ctx, blocked); !errors.Is(err, errs.ErrNotFound) {
			t.Fatalf("Page(%s) 应 not_found: %v", blocked, err)
		}
	}
	// 专题
	specials, err := apiSvc.Specials(ctx, 20)
	if err != nil || len(specials) != 1 || specials[0].ID != specialID || len(specials[0].Tags) != 1 {
		t.Fatalf("Specials: %+v %v", specials, err)
	}
	sp, err := apiSvc.Special(ctx, "special-one")
	if err != nil || sp.URL != "/special/special-one.html" || len(sp.Tags) != 1 || sp.Tags[0].URL == "" {
		t.Fatalf("Special: %+v %v", sp, err)
	}
	// 内容专题过滤 + 专题引用
	res, err := apiSvc.Archives(ctx, cms.FrontArchiveQuery{SpecialSlug: "special-one", Page: 1, Limit: 10})
	if err != nil || res.Total != 1 || res.Rows[0].ID != arcID {
		t.Fatalf("Archives special filter: %+v %v", res, err)
	}
	arc, err := apiSvc.Archive(ctx, arcID)
	if err != nil || len(arc.Specials) != 1 || arc.Specials[0].ID != specialID {
		t.Fatalf("Archive specials: %+v %v", arc, err)
	}
	// 区块
	blocks, err := apiSvc.Blocks(ctx, "home_banner", "", 20)
	if err != nil || len(blocks) != 1 || blocks[0].ID != blockID || strings.Contains(strings.ToLower(blocks[0].Content), "<script") {
		t.Fatalf("Blocks: %+v %v", blocks, err)
	}
	if blocks, _ = apiSvc.Blocks(ctx, "home_notice", "", 20); len(blocks) != 0 {
		t.Fatalf("过期区块不应返回: %+v", blocks)
	}
	// 栏目单页绑定
	ch, err := apiSvc.Channel(ctx, "about-ch")
	if err != nil || ch.Page == nil || ch.Page.ID != pageID {
		t.Fatalf("Channel page relation: %+v %v", ch, err)
	}
	chHidden, err := apiSvc.Channel(ctx, "hidden-page-ch")
	if err != nil || chHidden.Page != nil {
		t.Fatalf("隐藏单页不应暴露到栏目: %+v %v", chHidden, err)
	}
}
