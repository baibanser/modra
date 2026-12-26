//go:build integration

package cms_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/common/cms"
	domainquery "github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/errs"
)

func TestCMSP2Services(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}

	// ---- 单页 ----
	pageID, err := svc.SavePage(ctx, actor, cms.PageSaveInput{
		Title: "关于我们", Diyname: "about", Type: "single", Content: `<p>简介</p><script>alert(1)</script>`,
		SeoTitle: "关于SEO", Keywords: "关于", Description: "关于描述",
	})
	if err != nil {
		t.Fatalf("SavePage: %v", err)
	}
	if _, err := svc.SavePage(ctx, actor, cms.PageSaveInput{Title: "重复", Diyname: "about"}); err == nil {
		t.Fatal("重复 diyname 应失败")
	}
	// 字段来源 page 动态 DDL
	fieldID, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourcePage, Name: "summary", Type: cms.FieldTypeString, Title: "摘要", Status: "normal"})
	if err != nil {
		t.Fatalf("AddField page: %v", err)
	}
	pf, err := svc.ListFields(ctx, cms.SourcePage, 0)
	if err != nil || len(pf) != 1 {
		t.Fatalf("ListFields page: %+v %v", pf, err)
	}
	if err := svc.DeleteFields(ctx, []int64{fieldID}); err != nil {
		t.Fatalf("DeleteFields page: %v", err)
	}
	// 单页列表/编辑/批量/软删还原
	total, rows, err := svc.PageList(ctx, cms.PageListParams{Query: domainquery.Params{FilterRaw: `{"title":"关于我们"}`}})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Content != "" {
		t.Fatalf("PageList: total=%d rows=%+v err=%v", total, rows, err)
	}
	if err := svc.MultiUpdatePages(ctx, []int64{pageID}, map[string]any{"status": "hidden"}); err != nil {
		t.Fatalf("MultiUpdatePages: %v", err)
	}
	if pg := mustPage(t, svc, pageID); pg.Status != "hidden" {
		t.Fatalf("批量状态未生效: %+v", pg)
	}
	if err := svc.MultiUpdatePages(ctx, []int64{pageID}, map[string]any{"status": "normal"}); err != nil {
		t.Fatalf("MultiUpdatePages normal: %v", err)
	}

	// 公开单页查询 + 清洗
	pubPage, err := svc.PublicPageBySlug(ctx, "about")
	if err != nil || pubPage.ID != pageID || pubPage.URL != "/page/about.html" {
		t.Fatalf("PublicPageBySlug: %+v %v", pubPage, err)
	}
	if strings.Contains(strings.ToLower(pubPage.Content), "<script") {
		t.Fatalf("单页正文未清洗: %q", pubPage.Content)
	}
	if err := svc.IncrementPageViews(ctx, pageID); err != nil {
		t.Fatalf("IncrementPageViews: %v", err)
	}
	if pg := mustPage(t, svc, pageID); pg.Views != 1 {
		t.Fatalf("单页浏览量 = %d", pg.Views)
	}

	// 栏目单页绑定与校验
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "坏绑定", LinkID: 999999, Status: "normal"}); err == nil {
		t.Fatal("绑定不存在的单页应失败")
	}
	pageChID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "关于栏目", Diyname: "about-ch", LinkID: pageID, Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel page: %v", err)
	}
	ch, err := svc.PublicChannelBySlug(ctx, "about-ch")
	if err != nil || ch.Page == nil || ch.Page.ID != pageID {
		t.Fatalf("栏目应关联公开单页: %+v %v", ch, err)
	}
	if err := svc.DestroyPages(ctx, []int64{pageID}); err == nil {
		t.Fatal("被栏目绑定的单页真实删除应失败")
	}
	if err := svc.SetPageDeleted(ctx, []int64{pageID}, false); err != nil {
		t.Fatalf("SetPageDeleted soft: %v", err)
	}
	if _, err := svc.PublicPageBySlug(ctx, "about"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("软删单页应 404: %v", err)
	}
	if err := svc.SetPageDeleted(ctx, []int64{pageID}, true); err != nil {
		t.Fatalf("SetPageDeleted restore: %v", err)
	}
	if err := svc.DeleteChannels(ctx, sc, []int64{pageChID}); err != nil {
		t.Fatalf("DeleteChannels page: %v", err)
	}
	if err := svc.DestroyPages(ctx, []int64{pageID}); err != nil {
		t.Fatalf("DestroyPages: %v", err)
	}

	// ---- 专题 ----
	tagID, err := svc.SaveTag(ctx, cms.TagSaveInput{Name: "专题标签", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveTag: %v", err)
	}
	specialID, err := svc.SaveSpecial(ctx, actor, cms.SpecialSaveInput{
		Title: "专题一", Diyname: "special-one", TagIDs: itoa(tagID), Intro: "专题介绍", SeoTitle: "专题SEO", Status: "normal",
	})
	if err != nil {
		t.Fatalf("SaveSpecial: %v", err)
	}
	if _, err := svc.SaveSpecial(ctx, actor, cms.SpecialSaveInput{Title: "重复专题", Diyname: "special-one"}); err == nil {
		t.Fatal("重复专题 diyname 应失败")
	}
	if _, err := svc.SaveSpecial(ctx, actor, cms.SpecialSaveInput{Title: "坏标签", TagIDs: "999999"}); err == nil {
		t.Fatal("无效专题标签应失败")
	}
	stotal, srows, err := svc.SpecialList(ctx, cms.SpecialListParams{Query: domainquery.Params{FilterRaw: `{"title":"专题一"}`}})
	if err != nil || stotal != 1 || srows[0].TagIDs != itoa(tagID) {
		t.Fatalf("SpecialList: total=%d rows=%+v err=%v", stotal, srows, err)
	}
	pubSpc, err := svc.PublicSpecialBySlug(ctx, "special-one")
	if err != nil || pubSpc.ID != specialID || pubSpc.URL != "/special/special-one.html" || len(pubSpc.Tags) != 1 || pubSpc.Tags[0].Name != "专题标签" {
		t.Fatalf("PublicSpecialBySlug: %+v %v", pubSpc, err)
	}
	if err := svc.IncrementSpecialViews(ctx, specialID); err != nil {
		t.Fatalf("IncrementSpecialViews: %v", err)
	}
	// 内容关联专题（通过 special_ids）与专题过滤
	chID, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: 1, Name: "专题内容栏目", Diyname: "sp-list", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel list: %v", err)
	}
	arcID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: chID, Title: "专题文章", Status: "normal", SpecialIDs: itoa(specialID), Content: "<p>正文</p>",
	})
	if err != nil {
		t.Fatalf("SaveArchive: %v", err)
	}
	apage, err := svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, SpecialSlug: "special-one"})
	if err != nil || apage.Total != 1 || apage.Rows[0].ID != arcID {
		t.Fatalf("专题过滤内容错误: %+v %v", apage, err)
	}
	adetail, err := svc.PublicArchive(ctx, arcID)
	if err != nil || len(adetail.Specials) != 1 || adetail.Specials[0].ID != specialID {
		t.Fatalf("详情专题引用错误: %+v %v", adetail, err)
	}
	// 后台 ArchiveList 专题筛选
	atotal, _, err := svc.ArchiveList(ctx, sc, cms.ArchiveListParams{SpecialID: specialID})
	if err != nil || atotal != 1 {
		t.Fatalf("后台专题筛选错误: total=%d err=%v", atotal, err)
	}
	// 软删专题隐藏后公开不可见
	if err := svc.SetSpecialDeleted(ctx, []int64{specialID}, false); err != nil {
		t.Fatalf("SetSpecialDeleted: %v", err)
	}
	if _, err := svc.PublicSpecialBySlug(ctx, "special-one"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("软删专题应 404: %v", err)
	}
	if apage, _ = svc.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10, SpecialSlug: "special-one"}); apage.Total != 0 {
		t.Fatalf("软删专题过滤应空: %+v", apage)
	}
	if err := svc.SetSpecialDeleted(ctx, []int64{specialID}, true); err != nil {
		t.Fatalf("SetSpecialDeleted restore: %v", err)
	}
	if err := svc.DestroySpecials(ctx, []int64{specialID}); err != nil {
		t.Fatalf("DestroySpecials: %v", err)
	}
	// 真实删除专题后内容 special_ids 被清理
	rowsArc, err := db.Query(ctx, `SELECT COALESCE("special_ids",'') FROM "cms_archives" WHERE "id"=$1`, arcID)
	if err != nil || !rowsArc.Next() {
		t.Fatalf("查询内容失败: %v", err)
	}
	var spAfter string
	_ = rowsArc.Scan(&spAfter)
	rowsArc.Close()
	if spAfter != "" {
		t.Fatalf("删除专题后内容 special_ids 应清理，实际 %q", spAfter)
	}

	// ---- 区块 ----
	activeBlock, err := svc.SaveBlock(ctx, cms.BlockSaveInput{
		Type: "home_banner", Name: "home_banner_main", Title: "首页横幅", Content: `<p>欢迎</p><script>bad()</script>`, Status: "normal", Weigh: 5,
	})
	if err != nil {
		t.Fatalf("SaveBlock active: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_banner", Name: "home_banner_main", Title: "重复"}); err == nil {
		t.Fatal("重复区块标识应失败")
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "notice", Name: "bad-time", Title: "时间倒置", BeginTime: "2026-12-31 00:00:00", EndTime: "2026-01-01 00:00:00"}); err == nil {
		t.Fatal("开始时间晚于结束时间应失败")
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_notice", Name: "notice_expired", Title: "已过期", EndTime: "2020-01-01 00:00:00", Status: "normal"}); err != nil {
		t.Fatalf("SaveBlock expired: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_notice", Name: "notice_future", Title: "未开始", BeginTime: "2099-01-01 00:00:00", Status: "normal"}); err != nil {
		t.Fatalf("SaveBlock future: %v", err)
	}
	if _, err := svc.SaveBlock(ctx, cms.BlockSaveInput{Type: "home_notice", Name: "notice_hidden", Title: "隐藏", Status: "hidden"}); err != nil {
		t.Fatalf("SaveBlock hidden: %v", err)
	}
	blocks, err := svc.PublicBlocks(ctx, "home_banner", "", 20)
	if err != nil || len(blocks) != 1 || blocks[0].ID != activeBlock {
		t.Fatalf("PublicBlocks 类型过滤错误: %+v %v", blocks, err)
	}
	if strings.Contains(strings.ToLower(blocks[0].Content), "<script") {
		t.Fatalf("区块内容未清洗: %q", blocks[0].Content)
	}
	if blocks, _ = svc.PublicBlocks(ctx, "home_notice", "", 20); len(blocks) != 0 {
		t.Fatalf("过期/未来/隐藏区块不应可见: %+v", blocks)
	}
	types, err := svc.BlockTypes(ctx)
	if err != nil || len(types) == 0 {
		t.Fatalf("BlockTypes: %v %v", types, err)
	}
	if err := svc.MultiUpdateBlocks(ctx, []int64{activeBlock}, map[string]any{"status": "hidden"}); err != nil {
		t.Fatalf("MultiUpdateBlocks: %v", err)
	}
	if blocks, _ = svc.PublicBlocks(ctx, "home_banner", "", 20); len(blocks) != 0 {
		t.Fatalf("隐藏区块不应可见: %+v", blocks)
	}
	if err := svc.DeleteBlocks(ctx, []int64{activeBlock}); err != nil {
		t.Fatalf("DeleteBlocks: %v", err)
	}

	// ---- 搜索记录 ----
	for i := 0; i < 2; i++ {
		if err := svc.LogSearch(ctx, "搜索词A"); err != nil {
			t.Fatalf("LogSearch: %v", err)
		}
	}
	if err := svc.LogSearch(ctx, "搜索词B"); err != nil {
		t.Fatalf("LogSearch B: %v", err)
	}
	sltotal, slrows, err := svc.SearchLogList(ctx, domainquery.Params{FilterRaw: `{"keywords":"搜索词"}`, OpRaw: `{"keywords":"LIKE"}`})
	if err != nil || sltotal != 2 || slrows[0].Keywords != "搜索词A" || slrows[0].Nums != 2 {
		t.Fatalf("SearchLogList: total=%d rows=%+v err=%v", sltotal, slrows, err)
	}
	if err := svc.DeleteSearchLogs(ctx, []int64{slrows[1].ID}); err != nil {
		t.Fatalf("DeleteSearchLogs: %v", err)
	}
	if sltotal, _, _ = svc.SearchLogList(ctx, domainquery.Params{FilterRaw: `{}`}); sltotal != 1 {
		t.Fatalf("删除后搜索记录数量 = %d", sltotal)
	}
	if err := svc.ClearSearchLogs(ctx); err != nil {
		t.Fatalf("ClearSearchLogs: %v", err)
	}
	if sltotal, _, _ = svc.SearchLogList(ctx, domainquery.Params{FilterRaw: `{}`}); sltotal != 0 {
		t.Fatalf("清空后搜索记录数量 = %d", sltotal)
	}
}

func mustPage(t *testing.T, svc *cms.Service, id int64) *cms.Page {
	t.Helper()
	pg, err := svc.GetPage(context.Background(), id)
	if err != nil {
		t.Fatalf("GetPage(%d): %v", id, err)
	}
	return pg
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
