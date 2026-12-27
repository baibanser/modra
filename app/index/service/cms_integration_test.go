//go:build integration

package service_test

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/password"
	indexsvc "github.com/baibanser/modra/app/index/service"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/baibanser/risego/v2/migrate"
)

func openFreshIndexCMS(t *testing.T) (*database.DB, *cms.Service) {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过 CMS Index 集成测试")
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
	hasher := password.Test([]byte("cms-index-test-secret-0123456789ab"))
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Init@123456", HashPassword: hasher.Hash}); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	return db, cms.New(db, nil)
}

func TestIndexServiceViews(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshIndexCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	chID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "新闻资讯", Diyname: "news-room", SeoTitle: "新闻SEO", Keywords: "新闻关键字", Description: "新闻描述", Status: "normal", IsNav: 1, Pagesize: 2})
	if err != nil {
		t.Fatalf("SaveChannel: %v", err)
	}
	linkID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeLink, Name: "外部链接", Diyname: "external", Outlink: "https://example.com/a", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel link: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeLink, Name: "非法链接", Diyname: "badlink", Outlink: "javascript:alert(1)", Status: "normal", IsNav: 1}); err != nil {
		t.Fatalf("SaveChannel bad link: %v", err)
	}
	pageID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "单页栏目", Diyname: "page-ch", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel page: %v", err)
	}
	_ = pageID
	var ids []int64
	for i := 0; i < 3; i++ {
		id, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
			ChannelID: chID, Title: "资讯文章" + string(rune('A'+i)), Status: "normal", Tags: "新闻", Content: "<p>正文" + string(rune('A'+i)) + "</p>",
		})
		if err != nil {
			t.Fatalf("SaveArchive: %v", err)
		}
		ids = append(ids, id)
	}

	isvc := indexsvc.NewCMSService(db, nil)
	home, err := isvc.Home(ctx)
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	if len(home.Archives) != 3 || home.Meta.Canonical != "/" {
		t.Fatalf("首页视图错误: %d %+v", len(home.Archives), home.Meta)
	}
	if !strings.Contains(home.Meta.Title, "我的CMS网站") {
		t.Fatalf("首页标题错误: %q", home.Meta.Title)
	}
	// 导航：含 isnav 栏目且过滤隐藏栏
	foundNav := false
	for _, n := range home.Nav {
		if n.URL == "/c/news-room.html" && n.Name == "新闻资讯" {
			foundNav = true
		}
	}
	if !foundNav {
		t.Fatalf("导航缺失栏目: %+v", home.Nav)
	}

	// 栏目列表 + 伪静态分页
	chv, err := isvc.Channel(ctx, "news-room", 1)
	if err != nil {
		t.Fatalf("Channel page1: %v", err)
	}
	if chv.Meta.Title != "新闻SEO - 我的CMS网站" || chv.Meta.Keywords != "新闻关键字" {
		t.Fatalf("栏目 SEO 错误: %+v", chv.Meta)
	}
	if len(chv.Archives) != 2 || chv.Pagination.TotalPages != 2 || !chv.Pagination.HasNext || chv.Pagination.NextURL != "/c/news-room/2.html" {
		t.Fatalf("栏目分页错误: archives=%d pager=%+v", len(chv.Archives), chv.Pagination)
	}
	chv2, err := isvc.Channel(ctx, "news-room", 2)
	if err != nil || len(chv2.Archives) != 1 || !chv2.Pagination.HasPrev || chv2.Pagination.PrevURL != "/c/news-room.html" {
		t.Fatalf("栏目第 2 页错误: %+v %v", chv2, err)
	}
	// 越界页码收敛到最后一页
	chv99, err := isvc.Channel(ctx, "news-room", 99)
	if err != nil || len(chv99.Archives) != 1 {
		t.Fatalf("越界页码应回到最后一页: %v %d", err, len(chv99.Archives))
	}
	// 外链栏目：合法 302，非法链接 404
	linkv, err := isvc.Channel(ctx, "external", 1)
	if err != nil || linkv.RedirectURL != "https://example.com/a" {
		t.Fatalf("外链栏目错误: %+v %v", linkv, err)
	}
	if _, err := isvc.Channel(ctx, "badlink", 1); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("非法外链应 404: %v", err)
	}
	// 单页栏目占位提示
	pagev, err := isvc.Channel(ctx, "page-ch", 1)
	if err != nil || pagev.Notice == "" {
		t.Fatalf("单页栏目应返回占位提示: %+v %v", pagev, err)
	}
	_ = linkID

	// 详情：浏览量自增 + HTML 安全字段 + 上一篇/下一篇
	av, err := isvc.Archive(ctx, ids[0])
	if err != nil {
		t.Fatalf("Archive view: %v", err)
	}
	if av.Archive.Views != 1 || !strings.Contains(string(av.ContentSafe), "<p>正文A</p>") {
		t.Fatalf("详情视图错误: views=%d content=%q", av.Archive.Views, string(av.ContentSafe))
	}
	av2, _ := isvc.Archive(ctx, ids[0])
	if av2.Archive.Views != 2 {
		t.Fatalf("浏览量未累加: %d", av2.Archive.Views)
	}

	// 标签页与搜索页
	tv, err := isvc.Tag(ctx, "新闻", 1)
	if err != nil || len(tv.Archives) != 3 || tv.Pagination.Total != 3 {
		t.Fatalf("标签页错误: %+v %v", tv, err)
	}
	sv, err := isvc.Search(ctx, "资讯", 1)
	if err != nil || sv.Total != 3 || sv.Pagination.TotalPages != 1 {
		t.Fatalf("搜索页错误: %+v %v", sv, err)
	}
	rows, err := db.Query(ctx, `SELECT "nums" FROM "cms_search_log" WHERE "keywords"='资讯'`)
	if err != nil || !rows.Next() {
		t.Fatalf("搜索日志未写入: %v", err)
	}
	var nums int64
	_ = rows.Scan(&nums)
	rows.Close()
	if nums != 1 {
		t.Fatalf("搜索日志计数 = %d", nums)
	}
	// 空搜索不查询不记录
	empty, err := isvc.Search(ctx, "", 1)
	if err != nil || empty.Total != 0 || len(empty.Archives) != 0 {
		t.Fatalf("空搜索错误: %+v %v", empty, err)
	}
	nf := isvc.NotFound(ctx, "")
	if nf.Meta.Title == "" || nf.Message == "" {
		t.Fatalf("404 视图错误: %+v", nf)
	}
}

func TestIndexServiceP2(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshIndexCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	pageID, err := svc.SavePage(ctx, actor, cms.PageSaveInput{
		Title: "关于我们", Diyname: "about", Type: "single", Content: `<p>关于正文</p><script>bad()</script>`,
		SeoTitle: "关于SEO", Keywords: "关于关键字", Description: "关于描述", Status: "normal",
	})
	if err != nil {
		t.Fatalf("SavePage: %v", err)
	}
	if _, err := svc.SavePage(ctx, actor, cms.PageSaveInput{Title: "隐藏页", Diyname: "hidden-about", Status: "hidden"}); err != nil {
		t.Fatalf("SavePage hidden: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "关于栏目", Diyname: "about-page", LinkID: pageID, Status: "normal", IsNav: 1}); err != nil {
		t.Fatalf("SaveChannel page: %v", err)
	}
	tagID, err := svc.SaveTag(ctx, cms.TagSaveInput{Name: "专题标签", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveTag: %v", err)
	}
	specialID, err := svc.SaveSpecial(ctx, actor, cms.SpecialSaveInput{
		Title: "专题一", Diyname: "special-one", TagIDs: strconv.FormatInt(tagID, 10), Intro: "专题介绍",
		SeoTitle: "专题SEO", Keywords: "专题关键字", Description: "专题描述", Status: "normal",
	})
	if err != nil {
		t.Fatalf("SaveSpecial: %v", err)
	}
	chID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "列表栏目", Diyname: "list-p2", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel list: %v", err)
	}
	arcID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: chID, Title: "专题文章", Status: "normal", Tags: "专题标签",
		SpecialIDs: strconv.FormatInt(specialID, 10), Content: "<p>正文</p>",
	})
	if err != nil {
		t.Fatalf("SaveArchive: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_banner", Name: "home-banner-main", Title: "首页横幅", Content: `<p>欢迎</p><script>bad()</script>`, Status: "normal"}); err != nil {
		t.Fatalf("SaveBlock banner: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_notice", Name: "notice-expired", Title: "过期公告", EndTime: "2020-01-01 00:00:00", Status: "normal"}); err != nil {
		t.Fatalf("SaveBlock expired: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "archive_bottom", Name: "archive-bottom-main", Title: "详情底部", Content: "<p>底部区块</p>", Status: "normal"}); err != nil {
		t.Fatalf("SaveBlock archive bottom: %v", err)
	}

	isvc := indexsvc.NewCMSService(db, nil)
	// 单页视图
	pv, err := isvc.Page(ctx, "about")
	if err != nil {
		t.Fatalf("Page view: %v", err)
	}
	if pv.Meta.Title != "关于SEO - 我的CMS网站" || pv.Meta.Keywords != "关于关键字" {
		t.Fatalf("单页 SEO 错误: %+v", pv.Meta)
	}
	if !strings.Contains(string(pv.ContentSafe), "<p>关于正文</p>") || strings.Contains(strings.ToLower(string(pv.ContentSafe)), "<script") {
		t.Fatalf("单页正文渲染/清洗错误: %q", string(pv.ContentSafe))
	}
	if pv.Page.Views != 1 {
		t.Fatalf("单页浏览量 = %d", pv.Page.Views)
	}
	if _, err := isvc.Page(ctx, "hidden-about"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏单页应 404: %v", err)
	}
	// 栏目绑定单页
	cv, err := isvc.Channel(ctx, "about-page", 1)
	if err != nil {
		t.Fatalf("Channel page view: %v", err)
	}
	if cv.Page == nil || cv.Notice != "" || !strings.Contains(string(cv.PageContentSafe), "<p>关于正文</p>") {
		t.Fatalf("栏目单页视图错误: page=%v notice=%q content=%q", cv.Page, cv.Notice, string(cv.PageContentSafe))
	}
	// 专题视图
	spv, err := isvc.Special(ctx, "special-one", 1)
	if err != nil {
		t.Fatalf("Special view: %v", err)
	}
	if spv.Meta.Title != "专题SEO - 我的CMS网站" || spv.Meta.Keywords != "专题关键字" {
		t.Fatalf("专题 SEO 错误: %+v", spv.Meta)
	}
	if len(spv.Special.Tags) != 1 || spv.Special.Tags[0].Name != "专题标签" {
		t.Fatalf("专题标签视图错误: %+v", spv.Special.Tags)
	}
	if len(spv.Archives) != 1 || spv.Archives[0].ID != arcID || spv.Pagination.Total != 1 {
		t.Fatalf("专题内容列表错误: %+v pager=%+v", spv.Archives, spv.Pagination)
	}
	if spv.Special.Views != 1 {
		t.Fatalf("专题浏览量 = %d", spv.Special.Views)
	}
	// 首页区块（过滤过期区块 + 清洗）
	home, err := isvc.Home(ctx)
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	if len(home.Blocks["home_banner"]) != 1 || !strings.Contains(string(home.Blocks["home_banner"][0].ContentSafe), "<p>欢迎</p>") ||
		strings.Contains(strings.ToLower(string(home.Blocks["home_banner"][0].ContentSafe)), "<script") {
		t.Fatalf("首页区块错误: %+v", home.Blocks)
	}
	if len(home.Blocks["home_notice"]) != 0 {
		t.Fatalf("过期区块不应渲染: %+v", home.Blocks["home_notice"])
	}
	// 内容详情：专题链接与底部区块
	av, err := isvc.Archive(ctx, arcID)
	if err != nil {
		t.Fatalf("Archive view: %v", err)
	}
	if len(av.Archive.Specials) != 1 || av.Archive.Specials[0].URL != "/special/special-one.html" {
		t.Fatalf("详情专题链接缺失: %+v", av.Archive.Specials)
	}
	if len(av.Blocks["archive_bottom"]) != 1 {
		t.Fatalf("详情底部区块缺失: %+v", av.Blocks)
	}
}
