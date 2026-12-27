//go:build integration

package cms_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/risego/v2/errs"
)

func TestFrontService(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	// 模型 1 为种子默认模型，添加一个模型字段用于详情字段展示。
	if _, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: 1, Name: "hits", Type: cms.FieldTypeNumber, Title: "点击数", Status: "normal", IsPublic: 1}); err != nil {
		t.Fatalf("AddField: %v", err)
	}
	// 默认 ispublic=0 的字段不得出现在公开详情中。
	if _, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: 1, Name: "internal_note", Type: cms.FieldTypeString, Title: "内部备注", Status: "normal"}); err != nil {
		t.Fatalf("AddField internal: %v", err)
	}
	chVis, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "公开栏目", Diyname: "vis", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel vis: %v", err)
	}
	chChild, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, ParentID: chVis, Name: "子栏目", Diyname: "child", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel child: %v", err)
	}
	chHidden, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "隐藏栏目", Diyname: "hidden", Status: "hidden", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel hidden: %v", err)
	}
	chOrphan, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, ParentID: chHidden, Name: "隐藏子栏目", Diyname: "orphan", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel orphan: %v", err)
	}
	chLink, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeLink, Name: "外链", Diyname: "go", Outlink: "https://example.com/x", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel link: %v", err)
	}
	_ = chLink

	rawContent := `<p>正文</p><script>alert(1)</script><img src="/uploads/a.png" onerror="x()">`
	a1, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: chVis, Title: "公开文章一", Status: "normal", Tags: "t1,t2", Content: rawContent,
		Fields: map[string]any{"hits": "5", "internal_note": "secret"},
	})
	if err != nil {
		t.Fatalf("SaveArchive a1: %v", err)
	}
	a2, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: chChild, Title: "子栏目文章", Status: "normal", Tags: "t1", Content: "<p>子</p>",
	})
	if err != nil {
		t.Fatalf("SaveArchive a2: %v", err)
	}
	draftID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: chVis, Title: "草稿", Status: cms.ArchivesStatusDraft})
	if err != nil {
		t.Fatalf("SaveArchive draft: %v", err)
	}
	futureID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: chVis, Title: "未来发布", Status: "normal", PublishTime: "2099-01-01 00:00:00"})
	if err != nil {
		t.Fatalf("SaveArchive future: %v", err)
	}
	aHidden, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: chHidden, Title: "隐藏栏目文章", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveArchive hidden: %v", err)
	}
	aOrphan, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: chOrphan, Title: "孤儿栏目文章", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveArchive orphan: %v", err)
	}

	// 栏目可见性：隐藏父链下全部不可见（种子 news 栏目为正常，因模型作用域不受影响）
	tree, err := svc.PublicChannelTree(ctx)
	if err != nil {
		t.Fatalf("PublicChannelTree: %v", err)
	}
	all := map[int64]bool{}
	var walk func(nodes []*cms.FrontChannel)
	walk = func(nodes []*cms.FrontChannel) {
		for _, n := range nodes {
			all[n.ID] = true
			walk(n.Children)
		}
	}
	walk(tree)
	if !all[chVis] || !all[chChild] || all[chHidden] || all[chOrphan] {
		t.Fatalf("公开栏目树可见性错误: %#v", all)
	}
	if _, err := svc.PublicChannelBySlug(ctx, "hidden"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏栏目应 404: %v", err)
	}
	if _, err := svc.PublicChannelBySlug(ctx, "orphan"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏父栏目下的子栏目应 404: %v", err)
	}
	ch, err := svc.PublicChannelBySlug(ctx, "child")
	if err != nil || ch.ID != chChild || ch.URL != "/c/child.html" {
		t.Fatalf("按 diyname 查询栏目错误: %#v %v", ch, err)
	}
	if ch, err := svc.PublicChannelBySlug(ctx, fmt.Sprintf("%d", chVis)); err != nil || ch.ID != chVis {
		t.Fatalf("按数字 id 查询栏目错误: %#v %v", ch, err)
	}

	// 内容列表：排除草稿/未来/隐藏栏目
	page, err := svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10})
	if err != nil {
		t.Fatalf("PublicArchives: %v", err)
	}
	if page.Total != 2 || len(page.Rows) != 2 {
		t.Fatalf("公开内容数量错误: total=%d rows=%+v", page.Total, page.Rows)
	}
	gotIDs := map[int64]bool{}
	for _, r := range page.Rows {
		gotIDs[r.ID] = true
		if r.URL != cms.ArchiveURL(r.ID) || r.ChannelURL == "" {
			t.Fatalf("公开列表链接错误: %+v", r)
		}
	}
	if !gotIDs[a1] || !gotIDs[a2] {
		t.Fatalf("公开列表内容错误: %#v", gotIDs)
	}
	// 按栏目/子栏目
	page, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, ChannelSlug: "vis"})
	if page.Total != 1 || page.Rows[0].ID != a1 {
		t.Fatalf("按栏目过滤错误: total=%d rows=%+v", page.Total, page.Rows)
	}
	page, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, ChannelSlug: "vis", IncludeChildren: true})
	if page.Total != 2 {
		t.Fatalf("含子栏目过滤错误: total=%d", page.Total)
	}
	page, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, ChannelSlug: "hidden"})
	if page.Total != 0 || len(page.Rows) != 0 {
		t.Fatalf("隐藏栏目过滤应返回空: %+v", page)
	}
	// 标签 / 搜索 / 分页 / 排序
	page, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, Tag: "t2"})
	if page.Total != 1 || page.Rows[0].ID != a1 {
		t.Fatalf("标签过滤错误: %+v", page)
	}
	page, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, Keyword: "子栏目"})
	if page.Total != 1 || page.Rows[0].ID != a2 {
		t.Fatalf("关键词搜索错误: %+v", page)
	}
	page, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 1, Sort: "id", Order: "asc"})
	if page.Total != 2 || len(page.Rows) != 1 || page.Rows[0].ID != a1 {
		t.Fatalf("分页/排序错误: %+v", page)
	}

	// 详情：清洗 HTML、公开字段、不可见 404
	detail, err := svc.PublicArchive(ctx, a1)
	if err != nil {
		t.Fatalf("PublicArchive a1: %v", err)
	}
	if detail.Content == "" || strings.Contains(strings.ToLower(detail.Content), "<script") ||
		strings.Contains(strings.ToLower(detail.Content), "onerror") {
		t.Fatalf("正文清洗失败: %q", detail.Content)
	}
	if detail.Fields["hits"] == nil || fmt.Sprint(detail.Fields["hits"]) != "5" {
		t.Fatalf("动态字段缺失: %#v", detail.Fields)
	}
	if _, leaked := detail.Fields["internal_note"]; leaked {
		t.Fatalf("未标记公开的字段不应暴露: %#v", detail.Fields)
	}
	for _, f := range detail.DisplayFields {
		if f.Name == "internal_note" {
			t.Fatalf("未标记公开的字段不应出现在展示字段: %#v", detail.DisplayFields)
		}
	}
	foundHits := false
	for _, f := range detail.DisplayFields {
		if f.Name == "hits" && f.Title == "点击数" && f.Value == "5" {
			foundHits = true
		}
	}
	if !foundHits {
		t.Fatalf("展示字段缺失: %+v", detail.DisplayFields)
	}
	if detail.Channel == nil || detail.Channel.ID != chVis {
		t.Fatalf("详情栏目缺失: %+v", detail.Channel)
	}
	if _, err := svc.PublicArchive(ctx, aHidden); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏栏目详情应 404: %v", err)
	}
	if _, err := svc.PublicArchive(ctx, aOrphan); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("隐藏父栏目下详情应 404: %v", err)
	}
	// 草稿/未来发布内容不可通过 ID 访问（草稿 id 从 3 开始）
	for _, id := range []int64{draftID, futureID} {
		if _, err := svc.PublicArchive(ctx, id); !errors.Is(err, errs.ErrNotFound) {
			t.Fatalf("草稿/未来发布内容 %d 应 404: %v", id, err)
		}
	}

	// 标签列表
	tags, err := svc.PublicTags(ctx, "", 20)
	if err != nil || len(tags) != 2 {
		t.Fatalf("公开标签列表错误: %+v %v", tags, err)
	}
	if tags[0].URL == "" {
		t.Fatalf("标签 URL 缺失: %+v", tags[0])
	}

	// 搜索日志 & 浏览量
	if err := svc.LogSearch(ctx, "测试关键词"); err != nil {
		t.Fatalf("LogSearch: %v", err)
	}
	if err := svc.LogSearch(ctx, "测试关键词"); err != nil {
		t.Fatalf("LogSearch 2: %v", err)
	}
	rows, err := db.Query(ctx, `SELECT "nums" FROM "cms_search_log" WHERE "keywords"='测试关键词'`)
	if err != nil || !rows.Next() {
		t.Fatalf("搜索日志未写入: %v", err)
	}
	var nums int64
	_ = rows.Scan(&nums)
	rows.Close()
	if nums != 2 {
		t.Fatalf("搜索日志计数 = %d，期望 2", nums)
	}
	if err := svc.IncrementArchiveViews(ctx, a1); err != nil {
		t.Fatalf("IncrementArchiveViews: %v", err)
	}
	rows, err = db.Query(ctx, `SELECT "views" FROM "cms_archives" WHERE "id"=$1`, a1)
	if err != nil || !rows.Next() {
		t.Fatalf("查询浏览量失败: %v", err)
	}
	var views int64
	_ = rows.Scan(&views)
	rows.Close()
	if views != 1 {
		t.Fatalf("浏览量 = %d，期望 1", views)
	}
	// 站点配置不泄漏栏目授权
	site := svc.PublicSiteInfo(ctx)
	if site.Sitename != "我的CMS网站" {
		t.Fatalf("站点信息错误: %+v", site)
	}
}
