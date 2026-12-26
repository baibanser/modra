//go:build integration

package cms_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/password"
	domainquery "github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
)

type brokenCache struct{}

func (brokenCache) Get(context.Context, string) ([]byte, error) {
	return nil, errors.New("cache unavailable")
}
func (brokenCache) Set(context.Context, string, []byte, time.Duration) error {
	return errors.New("cache unavailable")
}
func (brokenCache) Delete(context.Context, string) error { return errors.New("cache unavailable") }
func (brokenCache) Exists(context.Context, string) (bool, error) {
	return false, errors.New("cache unavailable")
}
func (brokenCache) Incr(context.Context, string, int64) (int64, error) {
	return 0, errors.New("cache unavailable")
}
func (brokenCache) Expire(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("cache unavailable")
}

func channelItems(t *testing.T, db *database.DB, id int64) int64 {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT "items" FROM "cms_channel" WHERE "id"=$1`, id)
	if err != nil {
		t.Fatalf("查询栏目内容数失败: %v", err)
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("读取栏目内容数失败: %v", err)
		}
	}
	return n
}

func columnMeta(t *testing.T, db *database.DB, table, column string) (string, int64, int64) {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT data_type, COALESCE(character_maximum_length,0), COALESCE(numeric_scale,0)
		FROM information_schema.columns WHERE table_schema=current_schema() AND table_name=$1 AND column_name=$2`, table, column)
	if err != nil {
		t.Fatalf("查询列元数据失败: %v", err)
	}
	defer rows.Close()
	var dt string
	var charMax, scale int64
	if rows.Next() {
		if err := rows.Scan(&dt, &charMax, &scale); err != nil {
			t.Fatalf("读取列元数据失败: %v", err)
		}
	}
	return dt, charMax, scale
}

func openFreshCMS(t *testing.T) (*database.DB, *cms.Service) {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过 CMS 集成测试")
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
	hasher := password.Test([]byte("cms-test-secret-0123456789abcdef"))
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Init@123456", HashPassword: hasher.Hash}); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	return db, cms.New(db, nil)
}

func TestCMSFlow(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	if !sc.All {
		t.Fatal("超管应拥有全部栏目范围")
	}

	// 1) 建模型并添加字段
	modelID, err := svc.CreateModel(ctx, cms.ModelSaveInput{Name: "产品", Table: "product", ChannelTpl: "channel_product", ListTpl: "list_product", ShowTpl: "show_product"})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	if _, err := svc.CreateModel(ctx, cms.ModelSaveInput{Name: "重复", Table: "product"}); err == nil {
		t.Fatal("重复表名应失败")
	}
	fieldHits, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: modelID, Name: "hits", Type: cms.FieldTypeNumber, Title: "点击数", DefaultValue: "5", Status: "normal"})
	if err != nil {
		t.Fatalf("AddField hits: %v", err)
	}
	fieldPhoto, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: modelID, Name: "photo", Type: cms.FieldTypeImages, Title: "产品图", Status: "normal"})
	if err != nil {
		t.Fatalf("AddField photo: %v", err)
	}
	// 模型字段与 cms_archives 主表列冲突应失败
	if _, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: modelID, Name: "title", Type: cms.FieldTypeString, Title: "冲突"}); err == nil {
		t.Fatal("模型字段与 cms_archives 列冲突应失败")
	}
	// 改名 + 改类型
	if err := svc.EditField(ctx, cms.FieldSaveInput{ID: fieldHits, Name: "clicks", Type: cms.FieldTypeNumber, Title: "点击量", DefaultValue: "0", Status: "normal"}); err != nil {
		t.Fatalf("EditField rename: %v", err)
	}
	model, err := svc.GetModel(ctx, modelID)
	if err != nil || model.Fields != "clicks,photo" {
		t.Fatalf("模型字段清单应同步: %+v %v", model, err)
	}

	// 2) 建栏目并发布内容
	ch1, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: modelID, Name: "产品新闻", Diyname: "product-news", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: modelID, Name: "重复栏目", Diyname: "product-news"}); err == nil {
		t.Fatal("重复 diyname 应失败")
	}
	ch2, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: modelID, Name: "产品2", Diyname: "product-two", Status: "normal", IsNav: 1})
	if err != nil {
		t.Fatalf("SaveChannel 2: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{ID: ch1, Type: cms.ChannelTypeList, ModelID: modelID, ParentID: ch1, Name: "产品新闻", Diyname: "product-news"}); err == nil {
		t.Fatal("上级栏目不能是自身")
	}

	// 主表自定义字段（source=archives）
	archiveSrcField, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceArchives, Name: "source", Type: cms.FieldTypeString, Title: "来源", Status: "normal"})
	if err != nil {
		t.Fatalf("AddField archives source: %v", err)
	}
	_ = archiveSrcField
	archiveID, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: ch1, Title: "首款产品", Status: "normal", Tags: "新品,推荐", Content: "<p>正文</p>",
		Fields: map[string]any{"clicks": "12", "photo": "/uploads/a.png,/uploads/b.png", "source": "官网"},
	})
	if err != nil {
		t.Fatalf("SaveArchive: %v", err)
	}
	detail, fields, err := svc.ArchiveDetail(ctx, sc, archiveID)
	if err != nil {
		t.Fatalf("ArchiveDetail: %v", err)
	}
	if detail["content"] != "<p>正文</p>" || detail["title"] != "首款产品" {
		t.Fatalf("详情内容错误: %#v", detail)
	}
	fm, _ := detail["fields"].(map[string]any)
	if len(fm) == 0 || len(fields) < 3 || fm["source"] != "官网" {
		t.Fatalf("动态字段未返回: %#v", detail)
	}
	// 编辑更新（含主表自定义字段与模型字段）
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ID: archiveID, ChannelID: ch1, Title: "首款产品改", Status: "hidden", Tags: "新品", Content: "<p>更新</p>",
		Fields: map[string]any{"clicks": "20", "photo": "", "source": "展会"},
	}); err != nil {
		t.Fatalf("编辑内容失败: %v", err)
	}
	detail, _, err = svc.ArchiveDetail(ctx, sc, archiveID)
	if err != nil || detail["title"] != "首款产品改" || detail["content"] != "<p>更新</p>" {
		t.Fatalf("编辑后详情错误: %#v err=%v", detail, err)
	}
	efm, _ := detail["fields"].(map[string]any)
	if efm["source"] != "展会" || efm["clicks"] == nil {
		t.Fatalf("编辑后动态字段错误: %#v", efm)
	}
	// 编辑时标签从 2 个变为 1 个，原标签计数应为 0
	tagsAfterEdit, _ := svc.TagSelectList(ctx, "")
	for _, tg := range tagsAfterEdit {
		n, _ := tg["nums"].(int64)
		if tg["name"] == "新品" && n != 1 {
			t.Fatalf("标签新品计数异常: %#v", tg)
		}
		if tg["name"] == "推荐" && n != 0 {
			t.Fatalf("移除标签推荐计数应为 0: %#v", tg)
		}
	}
	// 恢复为正常与两个标签，便于后续断言
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ID: archiveID, ChannelID: ch1, Title: "首款产品", Status: "normal", Tags: "新品,推荐", Content: "<p>正文</p>",
		Fields: map[string]any{"clicks": "12", "photo": "/uploads/a.png,/uploads/b.png", "source": "官网"},
	}); err != nil {
		t.Fatalf("再次编辑内容失败: %v", err)
	}
	_, fields, err = svc.ArchiveDetail(ctx, sc, archiveID)
	if err != nil {
		t.Fatalf("再次读取详情失败: %v", err)
	}
	// 标签计数
	tags, _ := svc.TagSelectList(ctx, "")
	if len(tags) != 2 {
		t.Fatalf("标签应自动创建 2 个: %#v", tags)
	}
	for _, tg := range tags {
		if n, _ := tg["nums"].(int64); n != 1 {
			t.Fatalf("标签计数应为 1: %#v", tg)
		}
	}

	// 3) 动态字段筛选/排序
	total, rows, err := svc.ArchiveList(ctx, sc, cms.ArchiveListParams{
		ModelID: modelID,
		Query:   domainquery.Params{FilterRaw: `{"clicks":12}`, OpRaw: `{"clicks":"="}`, Sort: "clicks", Order: "desc"},
	})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("动态字段筛选失败: total=%d rows=%v err=%v", total, rows, err)
	}
	if rows[0]["title"] != "首款产品" || rows[0]["clicks"] == nil {
		t.Fatalf("列表动态列缺失: %#v", rows[0])
	}

	// 4) 复制、移动、回收站、真实删除
	copied, err := svc.CopyArchives(ctx, sc, []int64{archiveID})
	if err != nil || len(copied) != 1 {
		t.Fatalf("CopyArchives: %v %v", copied, err)
	}
	cpDetail, _, err := svc.ArchiveDetail(ctx, sc, copied[0])
	if err != nil {
		t.Fatalf("副本详情: %v", err)
	}
	if cpDetail["content"] != "<p>正文</p>" || cpDetail["status"] != cms.ArchivesStatusDraft {
		t.Fatalf("副本应复制正文且为草稿: %#v", cpDetail)
	}
	cpFields, _ := cpDetail["fields"].(map[string]any)
	if cpFields["photo"] != "/uploads/a.png,/uploads/b.png" {
		t.Fatalf("副本应复制模型字段值: %#v", cpFields)
	}
	if err := svc.MoveArchives(ctx, sc, []int64{archiveID}, ch2); err != nil {
		t.Fatalf("MoveArchives: %v", err)
	}
	if err := svc.SetArchiveDeleted(ctx, sc, []int64{archiveID}, false); err != nil {
		t.Fatalf("软删除: %v", err)
	}
	total, _, err = svc.ArchiveList(ctx, sc, cms.ArchiveListParams{ModelID: modelID})
	if err != nil || total != 1 {
		t.Fatalf("软删除后列表应只剩副本: total=%d err=%v", total, err)
	}
	// 回收站还原再真实删除
	if err := svc.SetArchiveDeleted(ctx, sc, []int64{archiveID}, true); err != nil {
		t.Fatalf("还原: %v", err)
	}
	if err := svc.DestroyArchives(ctx, sc, []int64{archiveID}); err != nil {
		t.Fatalf("真实删除: %v", err)
	}
	// 模型表行应同步删除
	rws, err := db.Query(ctx, `SELECT "id" FROM "cms_m_product" WHERE "id"=$1`, archiveID)
	if err != nil {
		t.Fatalf("查询模型表失败: %v", err)
	}
	if rws.Next() {
		rws.Close()
		t.Fatal("真实删除后模型表行应不存在")
	}
	rws.Close()

	// 5) 栏目授权范围（非超管）
	if _, err := db.Exec(ctx, `UPDATE "cms_config" SET "value"='1'::jsonb WHERE "key"='channelallocate'`); err != nil {
		t.Fatalf("开启栏目授权失败: %v", err)
	}
	svc = cms.New(db, nil) // 清理内存缓存
	if err := svc.SaveChannelAdmin(ctx, 1, []int64{ch1}); err != nil {
		t.Fatalf("SaveChannelAdmin: %v", err)
	}
	limitedActor := cms.Actor{AdminID: 1, Super: false}
	lsc, err := svc.LoadChannelScope(ctx, limitedActor)
	if err != nil || lsc.All || !lsc.Can(ch1) || lsc.Can(ch2) {
		t.Fatalf("栏目授权范围错误: %#v %v", lsc, err)
	}
	total, _, err = svc.ArchiveList(ctx, lsc, cms.ArchiveListParams{ModelID: modelID})
	if err != nil || total != 1 {
		t.Fatalf("授权范围应只看到 ch1 的副本内容: total=%d err=%v", total, err)
	}
	if _, _, err := svc.ArchiveDetail(ctx, lsc, copied[0]); err != nil {
		t.Fatalf("副本在 ch1 应可查看: %v", err)
	}
	if _, err := svc.SaveArchive(ctx, limitedActor, lsc, cms.ArchiveSaveInput{ChannelID: ch2, Title: "越权"}); err == nil {
		t.Fatal("越权向未授权栏目发布应失败")
	}

	// 6) 配置读写 + 默认配置存在（审核/投稿/评论等已裁剪项不应出现）
	groups, err := svc.ConfigGroupsData(ctx)
	if err != nil || len(groups) != 1 || len(groups[0].List) != 6 {
		t.Fatalf("配置分组应只保留基础组 6 项: %+v err=%v", groups, err)
	}
	names := map[string]bool{}
	for _, g := range groups {
		for _, it := range g.List {
			names[it.Name] = true
		}
	}
	for _, removed := range []string{"isarchivesaudit", "iscommentaudit", "iscomment", "channelcontribute", "urlsuffix", "theme"} {
		if names[removed] {
			t.Fatalf("已裁剪配置项 %q 不应再返回", removed)
		}
	}
	if got := svc.ConfigValue(ctx, "sitename"); got != "我的CMS网站" {
		t.Fatalf("默认配置值错误: %q", got)
	}
	if err := svc.SaveConfig(ctx, map[string]string{"sitename": "新站点", "title": "新标题", "isarchivesaudit": "1"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if got := svc.ConfigValue(ctx, "sitename"); got != "新站点" {
		t.Fatalf("保存后配置值错误: %q", got)
	}
	if got := svc.ConfigValue(ctx, "title"); got != "新标题" {
		t.Fatalf("保存后标题配置错误: %q", got)
	}
	// 已裁剪键即使提交也不会写入 cms_config
	rwsCfg, err := db.Query(ctx, `SELECT count(*)::bigint FROM "cms_config" WHERE "key"='isarchivesaudit'`)
	if err != nil {
		t.Fatalf("查询 cms_config 失败: %v", err)
	}
	if rwsCfg.Next() {
		var n int64
		_ = rwsCfg.Scan(&n)
		if n != 0 {
			rwsCfg.Close()
			t.Fatalf("已裁剪配置项 isarchivesaudit 不应写入，实际 %d 行", n)
		}
	}
	rwsCfg.Close()

	// 7) 删除字段（物理删列）与模型删除
	if err := svc.DeleteFields(ctx, []int64{fieldPhoto, archiveSrcField}); err != nil {
		t.Fatalf("DeleteFields: %v", err)
	}
	exists, err := svc.SchemaColumnExists(ctx, "cms_m_product", "photo")
	if err != nil || exists {
		t.Fatalf("删字段后物理列应不存在: exists=%v err=%v", exists, err)
	}
	if err := svc.DeleteModel(ctx, modelID, false); err == nil {
		t.Fatal("存在栏目/内容引用时删除模型应失败")
	}
	// 清理内容与栏目后删除模型
	if err := svc.DestroyArchives(ctx, sc, []int64{copied[0]}); err != nil {
		t.Fatalf("清理副本失败: %v", err)
	}
	if err := svc.DeleteChannels(ctx, sc, []int64{ch1, ch2}); err != nil {
		t.Fatalf("删除栏目失败: %v", err)
	}
	if err := svc.DeleteModel(ctx, modelID, true); err != nil {
		t.Fatalf("删除模型（含物理表）失败: %v", err)
	}
}

// TestCMSRegressions 覆盖审查修复的关键回归场景。
func TestCMSRegressions(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}

	// 1) 字段改长度/小数位必须真正生效，禁用危险转换与主表列冲突改名。
	mid, err := svc.CreateModel(ctx, cms.ModelSaveInput{Name: "回归模型", Table: "regress"})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	fStr, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: mid, Name: "summary", Type: cms.FieldTypeString, Length: 10, Title: "摘要", Status: "normal"})
	if err != nil {
		t.Fatalf("AddField summary: %v", err)
	}
	fNum, err := svc.AddField(ctx, cms.FieldSaveInput{Source: cms.SourceModel, SourceID: mid, Name: "unit_price", Type: cms.FieldTypeNumber, Decimals: 2, Title: "价格", Status: "normal"})
	if err != nil {
		t.Fatalf("AddField unit_price: %v", err)
	}
	if err := svc.EditField(ctx, cms.FieldSaveInput{ID: fStr, Name: "summary", Type: cms.FieldTypeString, Length: 50, Title: "摘要", Status: "normal"}); err != nil {
		t.Fatalf("EditField varchar 扩容失败: %v", err)
	}
	if _, maxLen, _ := columnMeta(t, db, "cms_m_regress", "summary"); maxLen != 50 {
		t.Fatalf("varchar 扩容未生效: character_maximum_length=%d", maxLen)
	}
	if err := svc.EditField(ctx, cms.FieldSaveInput{ID: fNum, Name: "unit_price", Type: cms.FieldTypeNumber, Decimals: 4, Title: "价格", Status: "normal"}); err != nil {
		t.Fatalf("EditField numeric 扩容失败: %v", err)
	}
	if _, _, scale := columnMeta(t, db, "cms_m_regress", "unit_price"); scale != 4 {
		t.Fatalf("numeric 小数位扩容未生效: numeric_scale=%d", scale)
	}
	if err := svc.EditField(ctx, cms.FieldSaveInput{ID: fNum, Name: "unit_price", Type: cms.FieldTypeNumber, Decimals: 0, Title: "价格", Status: "normal"}); err == nil {
		t.Fatal("numeric 缩窄精度应失败")
	}
	if err := svc.EditField(ctx, cms.FieldSaveInput{ID: fStr, Name: "title", Type: cms.FieldTypeString, Length: 50, Title: "改名冲突", Status: "normal"}); err == nil {
		t.Fatal("模型字段改名与主表列冲突应失败")
	}

	// 2) 编辑省略 status 保留原状态；软删/还原/批量状态正确刷新栏目 items；diyname 唯一。
	ch1, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, Name: "回归栏目一", Diyname: "regress-one", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveChannel 1: %v", err)
	}
	ch2, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, Name: "回归栏目二", Diyname: "regress-two", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveChannel 2: %v", err)
	}
	a1, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: ch1, Title: "草稿内容", Status: cms.ArchivesStatusDraft, Diyname: "draft-one", Content: "x",
	})
	if err != nil {
		t.Fatalf("SaveArchive draft: %v", err)
	}
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ID: a1, ChannelID: ch1, Title: "草稿编辑", Content: "y",
	}); err != nil {
		t.Fatalf("SaveArchive edit: %v", err)
	}
	detail, _, err := svc.ArchiveDetail(ctx, sc, a1)
	if err != nil || detail["status"] != cms.ArchivesStatusDraft {
		t.Fatalf("省略 status 编辑不应发布草稿: %#v err=%v", detail, err)
	}
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: ch1, Title: "别名重复", Status: cms.ArchivesStatusNormal, Diyname: "draft-one",
	}); err == nil {
		t.Fatal("重复 diyname 应失败")
	}
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{
		ChannelID: ch1, Title: "副栏目越权", Status: cms.ArchivesStatusNormal, ChannelIDs: "999999",
	}); err == nil {
		t.Fatal("不存在的副栏目应失败")
	}
	if err := svc.MultiUpdateArchives(ctx, sc, []int64{a1}, map[string]any{"status": cms.ArchivesStatusNormal}); err != nil {
		t.Fatalf("MultiUpdateArchives: %v", err)
	}
	if got := channelItems(t, db, ch1); got != 1 {
		t.Fatalf("批量改正常后栏目 items 应为 1，实际 %d", got)
	}
	if err := svc.SetArchiveDeleted(ctx, sc, []int64{a1}, false); err != nil {
		t.Fatalf("软删: %v", err)
	}
	if got := channelItems(t, db, ch1); got != 0 {
		t.Fatalf("软删后栏目 items 应为 0，实际 %d", got)
	}
	if err := svc.SetArchiveDeleted(ctx, sc, []int64{a1}, true); err != nil {
		t.Fatalf("还原: %v", err)
	}
	if got := channelItems(t, db, ch1); got != 1 {
		t.Fatalf("还原后栏目 items 应为 1，实际 %d", got)
	}

	// 3) 批量删除模型原子性（第二个模型被栏目引用时第一个也不得删除）。
	mid2, err := svc.CreateModel(ctx, cms.ModelSaveInput{Name: "被引用模型", Table: "regress_used"})
	if err != nil {
		t.Fatalf("CreateModel 2: %v", err)
	}
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid2, Name: "引用栏目", Status: "normal"}); err != nil {
		t.Fatalf("SaveChannel ref: %v", err)
	}
	if err := svc.DeleteModels(ctx, []int64{mid, mid2}, false); err == nil {
		t.Fatal("存在栏目的模型应阻止整批删除")
	}
	if _, err := svc.GetModel(ctx, mid); err != nil {
		t.Fatalf("批量删除失败后首个模型不应被删: %v", err)
	}

	// 4) 栏目授权边界：新增父级、page 单页内容范围、配置缓存故障 fail-closed。
	if _, err := db.Exec(ctx, `UPDATE "cms_config" SET "value"='1'::jsonb WHERE "key"='channelallocate'`); err != nil {
		t.Fatalf("开启栏目授权失败: %v", err)
	}
	svc = cms.New(db, nil)
	limitedActor := cms.Actor{AdminID: 1, Super: false}
	if err := svc.SaveChannelAdmin(ctx, 1, []int64{ch1}); err != nil {
		t.Fatalf("SaveChannelAdmin: %v", err)
	}
	lsc, err := svc.LoadChannelScope(ctx, limitedActor)
	if err != nil || lsc.All || !lsc.Can(ch1) || lsc.Can(ch2) {
		t.Fatalf("授权范围错误: %#v %v", lsc, err)
	}
	if _, err := svc.SaveChannel(ctx, lsc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, ParentID: ch2, Name: "越权父级"}); err == nil {
		t.Fatal("非授权父级下新增栏目应失败")
	}
	if _, err := svc.SaveChannel(ctx, lsc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, Name: "越权顶级"}); err == nil {
		t.Fatal("非超管新建顶级栏目应失败")
	}
	if _, err := svc.SaveChannel(ctx, lsc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, ParentID: ch1, Name: "授权子栏目"}); err != nil {
		t.Fatalf("授权父级下新增栏目应成功: %v", err)
	}
	pageRows, err := db.Query(ctx, `INSERT INTO "cms_page" ("category_id","type","title","content","status") VALUES (0,'single','秘密单页','<p>机密</p>','normal') RETURNING "id"`)
	if err != nil {
		t.Fatalf("插入单页失败: %v", err)
	}
	var pageID int64
	if !pageRows.Next() || pageRows.Scan(&pageID) != nil {
		pageRows.Close()
		t.Fatal("读取单页 ID 失败")
	}
	pageRows.Close()
	if _, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypePage, Name: "单页栏目", LinkID: pageID, Status: "normal"}); err != nil {
		t.Fatalf("创建单页栏目失败: %v", err)
	}
	if content, err := svc.GetPageContent(ctx, lsc, pageID); err == nil || content != "" {
		t.Fatalf("未授权单页内容应拒绝: content=%q err=%v", content, err)
	}
	if content, err := svc.GetPageContent(ctx, sc, pageID); err != nil || content != "<p>机密</p>" {
		t.Fatalf("超管应可读取单页内容: content=%q err=%v", content, err)
	}
	brokenSvc := cms.New(db, brokenCache{})
	closed, err := brokenSvc.LoadChannelScope(ctx, limitedActor)
	if err != nil || closed.All {
		t.Fatalf("配置读取失败时应 fail-closed: %#v %v", closed, err)
	}
}

// TestCMSArchiveListFilters 覆盖对齐原插件的多栏目选择与状态页签筛选。
func TestCMSArchiveListFilters(t *testing.T) {
	ctx := context.Background()
	db, svc := openFreshCMS(t)
	actor := cms.Actor{AdminID: 1, Super: true}
	sc, err := svc.LoadChannelScope(ctx, actor)
	if err != nil {
		t.Fatalf("LoadChannelScope: %v", err)
	}
	mid, err := svc.CreateModel(ctx, cms.ModelSaveInput{Name: "筛选模型", Table: "filter"})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	ch1, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, Name: "筛选一", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveChannel 1: %v", err)
	}
	ch2, err := svc.SaveChannel(ctx, sc, cms.ChannelSaveInput{Type: cms.ChannelTypeList, ModelID: mid, Name: "筛选二", Status: "normal"})
	if err != nil {
		t.Fatalf("SaveChannel 2: %v", err)
	}
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: ch1, Title: "正常内容", Status: "normal"}); err != nil {
		t.Fatalf("SaveArchive 1: %v", err)
	}
	if _, err := svc.SaveArchive(ctx, actor, sc, cms.ArchiveSaveInput{ChannelID: ch2, Title: "草稿内容", Status: "draft"}); err != nil {
		t.Fatalf("SaveArchive 2: %v", err)
	}
	cases := []struct {
		name   string
		params cms.ArchiveListParams
		want   int64
	}{
		{"全部", cms.ArchiveListParams{}, 2},
		{"多栏目", cms.ArchiveListParams{ChannelIDs: []int64{ch1, ch2}}, 2},
		{"单栏目", cms.ArchiveListParams{ChannelIDs: []int64{ch1}}, 1},
		{"状态草稿", cms.ArchiveListParams{Status: "draft"}, 1},
		{"栏目加状态", cms.ArchiveListParams{ChannelIDs: []int64{ch1, ch2}, Status: "normal"}, 1},
	}
	for _, tc := range cases {
		total, _, err := svc.ArchiveList(ctx, sc, tc.params)
		if err != nil || total != tc.want {
			t.Fatalf("%s: total=%d want=%d err=%v", tc.name, total, tc.want, err)
		}
	}
	// 非超管授权范围仍需与多栏目选择取交集
	if _, err := db.Exec(ctx, `UPDATE "cms_config" SET "value"='1'::jsonb WHERE "key"='channelallocate'`); err != nil {
		t.Fatalf("开启栏目授权失败: %v", err)
	}
	svc = cms.New(db, nil)
	if err := svc.SaveChannelAdmin(ctx, 1, []int64{ch1}); err != nil {
		t.Fatalf("SaveChannelAdmin: %v", err)
	}
	lsc, err := svc.LoadChannelScope(ctx, cms.Actor{AdminID: 1, Super: false})
	if err != nil {
		t.Fatalf("LoadChannelScope limited: %v", err)
	}
	total, _, err := svc.ArchiveList(ctx, lsc, cms.ArchiveListParams{ChannelIDs: []int64{ch1, ch2}})
	if err != nil || total != 1 {
		t.Fatalf("授权范围应缩小到 ch1: total=%d err=%v", total, err)
	}
}
