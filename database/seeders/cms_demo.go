package seeders

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

//go:embed cms_demo_data.json
var cmsDemoDataFS embed.FS

// DemoOptions 控制演示数据写入行为。
type DemoOptions struct {
	// Force 为真时先清空 CMS 模型/字段/栏目/内容/标签/专题/单页/区块数据，再写入演示数据。
	Force bool
}

// DemoResult 汇总本次演示数据写入的行数。
type DemoResult struct {
	Models    int  `json:"models"`
	Fields    int  `json:"fields"`
	Channels  int  `json:"channels"`
	Archives  int  `json:"archives"`
	ModelRows int  `json:"model_rows"`
	Tags      int  `json:"tags"`
	Taggables int  `json:"taggables"`
	Specials  int  `json:"specials"`
	Pages     int  `json:"pages"`
	Blocks    int  `json:"blocks"`
	Cleared   bool `json:"cleared"`
}

type demoDataset struct {
	Source   string         `json:"source"`
	Note     string         `json:"note"`
	Models   []demoModel    `json:"models"`
	Fields   []demoField    `json:"fields"`
	Channels []demoChannel  `json:"channels"`
	Archives []demoArchive  `json:"archives"`
	Tags     []demoTag      `json:"tags"`
	Taggable []demoTaggable `json:"taggable"`
	Specials []demoSpecial  `json:"specials"`
	Pages    []demoPage     `json:"pages"`
	Blocks   []demoBlock    `json:"blocks"`
}

type demoModel struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Table      string `json:"table"`
	Fields     string `json:"fields"`
	ChannelTpl string `json:"channeltpl"`
	ListTpl    string `json:"listtpl"`
	ShowTpl    string `json:"showtpl"`
	CreateTime int64  `json:"createtime"`
	UpdateTime int64  `json:"updatetime"`
	Setting    string `json:"setting"`
}

type demoField struct {
	ID           int64  `json:"id"`
	Source       string `json:"source"`
	SourceID     int64  `json:"source_id"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	FilterList   string `json:"filterlist"`
	DefaultValue string `json:"defaultvalue"`
	Rule         string `json:"rule"`
	Msg          string `json:"msg"`
	Ok           string `json:"ok"`
	Tip          string `json:"tip"`
	Decimals     int64  `json:"decimals"`
	Length       int64  `json:"length"`
	Minimum      int64  `json:"minimum"`
	Maximum      int64  `json:"maximum"`
	Extend       string `json:"extend"`
	Setting      string `json:"setting"`
	Weigh        int64  `json:"weigh"`
	CreateTime   int64  `json:"createtime"`
	UpdateTime   int64  `json:"updatetime"`
	IsOrder      int64  `json:"isorder"`
	IsContribute int64  `json:"iscontribute"`
	IsFilter     int64  `json:"isfilter"`
	Status       string `json:"status"`
}

type demoChannel struct {
	ID           int64  `json:"id"`
	Type         string `json:"type"`
	ModelID      int64  `json:"model_id"`
	ParentID     int64  `json:"parent_id"`
	Name         string `json:"name"`
	Image        string `json:"image"`
	Flag         string `json:"flag"`
	SeoTitle     string `json:"seotitle"`
	Keywords     string `json:"keywords"`
	Description  string `json:"description"`
	Diyname      string `json:"diyname"`
	Outlink      string `json:"outlink"`
	Items        int64  `json:"items"`
	Weigh        int64  `json:"weigh"`
	ChannelTpl   string `json:"channeltpl"`
	ListTpl      string `json:"listtpl"`
	ShowTpl      string `json:"showtpl"`
	Pagesize     int64  `json:"pagesize"`
	IsContribute int64  `json:"iscontribute"`
	IsNav        int64  `json:"isnav"`
	IsNewTab     int64  `json:"isnewtab"`
	CreateTime   int64  `json:"createtime"`
	UpdateTime   int64  `json:"updatetime"`
	Status       string `json:"status"`
}

type demoArchive struct {
	ID          int64             `json:"id"`
	UserID      int64             `json:"user_id"`
	ChannelID   int64             `json:"channel_id"`
	ChannelIDs  string            `json:"channel_ids"`
	ModelID     int64             `json:"model_id"`
	SpecialIDs  string            `json:"special_ids"`
	AdminID     int64             `json:"admin_id"`
	Title       string            `json:"title"`
	Style       string            `json:"style"`
	Flag        string            `json:"flag"`
	Image       string            `json:"image"`
	Images      string            `json:"images"`
	SeoTitle    string            `json:"seotitle"`
	Keywords    string            `json:"keywords"`
	Description string            `json:"description"`
	Tags        string            `json:"tags"`
	Weigh       int64             `json:"weigh"`
	Views       int64             `json:"views"`
	Comments    int64             `json:"comments"`
	Likes       int64             `json:"likes"`
	Dislikes    int64             `json:"dislikes"`
	Diyname     string            `json:"diyname"`
	IsGuest     int64             `json:"isguest"`
	IsComment   int64             `json:"iscomment"`
	CreateTime  int64             `json:"createtime"`
	UpdateTime  int64             `json:"updatetime"`
	PublishTime int64             `json:"publishtime"`
	Memo        string            `json:"memo"`
	Status      string            `json:"status"`
	Content     string            `json:"content"`
	Extra       map[string]string `json:"extra"`
}

type demoTag struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Nums        int64  `json:"nums"`
	SeoTitle    string `json:"seotitle"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Views       int64  `json:"views"`
	CreateTime  int64  `json:"createtime"`
	UpdateTime  int64  `json:"updatetime"`
	Status      string `json:"status"`
}

type demoTaggable struct {
	ID         int64 `json:"id"`
	TagID      int64 `json:"tag_id"`
	ArchivesID int64 `json:"archives_id"`
	CreateTime int64 `json:"createtime"`
}

type demoSpecial struct {
	ID          int64  `json:"id"`
	AdminID     int64  `json:"admin_id"`
	Title       string `json:"title"`
	TagIDs      string `json:"tag_ids"`
	Flag        string `json:"flag"`
	Label       string `json:"label"`
	Image       string `json:"image"`
	Banner      string `json:"banner"`
	Diyname     string `json:"diyname"`
	SeoTitle    string `json:"seotitle"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Intro       string `json:"intro"`
	Views       int64  `json:"views"`
	Comments    int64  `json:"comments"`
	IsComment   int64  `json:"iscomment"`
	CreateTime  int64  `json:"createtime"`
	UpdateTime  int64  `json:"updatetime"`
	Template    string `json:"template"`
	Status      string `json:"status"`
}

type demoPage struct {
	ID          int64  `json:"id"`
	CategoryID  int64  `json:"category_id"`
	AdminID     int64  `json:"admin_id"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	SeoTitle    string `json:"seotitle"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Flag        string `json:"flag"`
	Image       string `json:"image"`
	Content     string `json:"content"`
	Icon        string `json:"icon"`
	Views       int64  `json:"views"`
	Likes       int64  `json:"likes"`
	Dislikes    int64  `json:"dislikes"`
	Comments    int64  `json:"comments"`
	Diyname     string `json:"diyname"`
	ShowTpl     string `json:"showtpl"`
	IsComment   int64  `json:"iscomment"`
	CreateTime  int64  `json:"createtime"`
	UpdateTime  int64  `json:"updatetime"`
	Weigh       int64  `json:"weigh"`
	Status      string `json:"status"`
}

type demoBlock struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Image      string `json:"image"`
	URL        string `json:"url"`
	Content    string `json:"content"`
	Weigh      int64  `json:"weigh"`
	CreateTime int64  `json:"createtime"`
	UpdateTime int64  `json:"updatetime"`
	BeginTime  *int64 `json:"begintime"`
	EndTime    *int64 `json:"endtime"`
	Status     string `json:"status"`
}

func loadDemoDataset() (*demoDataset, error) {
	raw, err := cmsDemoDataFS.ReadFile("cms_demo_data.json")
	if err != nil {
		return nil, errs.NewError("internal_error", "读取 CMS 演示数据失败")
	}
	var data demoDataset
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, errs.NewError("internal_error", "解析 CMS 演示数据失败")
	}
	return &data, nil
}

func demoTime(sec int64) time.Time {
	return time.Unix(sec, 0).UTC()
}

func demoOptTime(sec *int64) any {
	if sec == nil {
		return nil
	}
	return demoTime(*sec)
}

func demoIDs[T any](items []T, id func(T) int64) []int64 {
	out := make([]int64, 0, len(items))
	for _, it := range items {
		out = append(out, id(it))
	}
	return out
}

func demoQueryCount(ctx context.Context, tx *database.Tx, sql string, args ...any) (int64, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return 0, dberr.Wrap(err, "查询 CMS 演示数据状态失败")
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, dberr.Wrap(err, "读取 CMS 演示数据状态失败")
		}
	}
	if err := rows.Err(); err != nil {
		return 0, dberr.Wrap(err, "查询 CMS 演示数据状态失败")
	}
	return n, nil
}

func demoTableExists(ctx context.Context, tx *database.Tx, table string) (bool, error) {
	n, err := demoQueryCount(ctx, tx, `SELECT count(*)::bigint FROM information_schema.tables
		WHERE table_schema=current_schema() AND table_name=$1`, table)
	return n > 0, err
}

func demoColumnExists(ctx context.Context, tx *database.Tx, table, column string) (bool, error) {
	n, err := demoQueryCount(ctx, tx, `SELECT count(*)::bigint FROM information_schema.columns
		WHERE table_schema=current_schema() AND table_name=$1 AND column_name=$2`, table, column)
	return n > 0, err
}

// SeedDemo 把 FastAdmin CMS 2.4.3-basic 的 testdata.sql 演示数据写入 PostgreSQL。
// 首次写入前若检测到非演示数据，将拒绝执行；传入 Force 可清空 CMS 内容数据后重建。
func SeedDemo(ctx context.Context, db *database.DB, opts DemoOptions) (DemoResult, error) {
	var res DemoResult
	if db == nil {
		return res, errs.NewError("invalid_argument", "seeders: 数据库未配置")
	}
	data, err := loadDemoDataset()
	if err != nil {
		return res, err
	}
	svc := cms.New(db, nil)
	err = db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(736728200)); err != nil {
			return dberr.Wrap(err, "获取 CMS 演示数据锁失败")
		}
		if opts.Force {
			if err := clearCMSDemoData(ctx, tx, svc, data); err != nil {
				return err
			}
			res.Cleared = true
		} else if err := checkDemoConflicts(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoModels(ctx, tx, svc, data); err != nil {
			return err
		}
		if err := seedDemoFields(ctx, tx, svc, data); err != nil {
			return err
		}
		if err := seedDemoChannels(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoTags(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoArchives(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoModelRows(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoTaggable(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoSpecials(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoPages(ctx, tx, data); err != nil {
			return err
		}
		if err := seedDemoBlocks(ctx, tx, data); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE "cms_channel" c SET "items"=(
			SELECT count(*) FROM "cms_archives" a WHERE a."channel_id"=c."id" AND a."deletetime" IS NULL AND a."status"='normal'
		)`); err != nil {
			return dberr.Wrap(err, "刷新栏目内容数失败")
		}
		for _, table := range []string{
			"cms_model", "cms_fields", "cms_channel", "cms_archives",
			"cms_tag", "cms_taggable", "cms_special", "cms_page", "cms_block",
		} {
			if _, err := tx.Exec(ctx, fmt.Sprintf(
				`SELECT setval(pg_get_serial_sequence('%s','id'), COALESCE((SELECT MAX("id") FROM "%s"), 1), true)`, table, table)); err != nil {
				return dberr.Wrap(err, "校正序列 "+table+" 失败")
			}
		}
		return nil
	})
	if err != nil {
		return DemoResult{}, err
	}
	res.Models = len(data.Models)
	res.Fields = len(data.Fields)
	res.Channels = len(data.Channels)
	res.Archives = len(data.Archives)
	res.ModelRows = len(data.Archives)
	res.Tags = len(data.Tags)
	res.Taggables = len(data.Taggable)
	res.Specials = len(data.Specials)
	res.Pages = len(data.Pages)
	res.Blocks = len(data.Blocks)
	return res, nil
}

func clearCMSDemoData(ctx context.Context, tx *database.Tx, svc *cms.Service, data *demoDataset) error {
	tableSet := map[string]bool{}
	for _, m := range data.Models {
		tableSet[m.Table] = true
	}
	rows, err := tx.Query(ctx, `SELECT COALESCE("table",'') FROM "cms_model"`)
	if err != nil {
		return dberr.Wrap(err, "查询模型表失败")
	}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return dberr.Wrap(err, "读取模型表失败")
		}
		if strings.TrimSpace(t) != "" {
			tableSet[strings.TrimSpace(t)] = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return dberr.Wrap(err, "查询模型表失败")
	}
	rows.Close()
	for t := range tableSet {
		if !cms.ValidModelTable(t) {
			return errs.NewError("cms.invalid", "模型表名非法："+t)
		}
		if err := svc.DropModelTableTx(ctx, tx, t); err != nil {
			return err
		}
	}
	for _, stmt := range []string{
		`DELETE FROM "cms_taggable"`,
		`DELETE FROM "cms_archives"`,
		`DELETE FROM "cms_channel_admin"`,
		`DELETE FROM "cms_fields"`,
		`DELETE FROM "cms_channel"`,
		`DELETE FROM "cms_model"`,
		`DELETE FROM "cms_tag"`,
		`DELETE FROM "cms_special"`,
		`DELETE FROM "cms_page"`,
		`DELETE FROM "cms_block"`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return dberr.Wrap(err, "清空 CMS 演示相关数据失败")
		}
	}
	return nil
}

func checkDemoConflicts(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	check := func(label, sql string, ids []int64) error {
		if len(ids) == 0 {
			return nil
		}
		n, err := demoQueryCount(ctx, tx, sql, ids)
		if err != nil {
			return err
		}
		if n > 0 {
			return errs.NewError("cms.demo_conflict", fmt.Sprintf("CMS %s 已存在非演示数据（%d 行），请使用 --force 清空后重试", label, n))
		}
		return nil
	}
	if err := check("模型", `SELECT count(*)::bigint FROM "cms_model" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Models, func(m demoModel) int64 { return m.ID })); err != nil {
		return err
	}
	if err := check("模型字段", `SELECT count(*)::bigint FROM "cms_fields" WHERE "source"='model' AND NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Fields, func(f demoField) int64 { return f.ID })); err != nil {
		return err
	}
	fieldIDs := demoIDs(data.Fields, func(f demoField) int64 { return f.ID })
	if len(fieldIDs) > 0 {
		n, err := demoQueryCount(ctx, tx, `SELECT count(*)::bigint FROM "cms_fields"
			WHERE "id"=ANY($1::bigint[]) AND "source"<>'model'`, fieldIDs)
		if err != nil {
			return err
		}
		if n > 0 {
			return errs.NewError("cms.demo_conflict", "CMS 字段 ID 与演示字段冲突，请使用 --force 清空后重试")
		}
	}
	if err := check("栏目", `SELECT count(*)::bigint FROM "cms_channel" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Channels, func(c demoChannel) int64 { return c.ID })); err != nil {
		return err
	}
	if err := check("内容", `SELECT count(*)::bigint FROM "cms_archives" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Archives, func(a demoArchive) int64 { return a.ID })); err != nil {
		return err
	}
	if err := check("标签", `SELECT count(*)::bigint FROM "cms_tag" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Tags, func(t demoTag) int64 { return t.ID })); err != nil {
		return err
	}
	if err := check("标签关联", `SELECT count(*)::bigint FROM "cms_taggable" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Taggable, func(t demoTaggable) int64 { return t.ID })); err != nil {
		return err
	}
	if err := check("专题", `SELECT count(*)::bigint FROM "cms_special" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Specials, func(s demoSpecial) int64 { return s.ID })); err != nil {
		return err
	}
	if err := check("单页", `SELECT count(*)::bigint FROM "cms_page" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Pages, func(p demoPage) int64 { return p.ID })); err != nil {
		return err
	}
	if err := check("区块", `SELECT count(*)::bigint FROM "cms_block" WHERE NOT ("id"=ANY($1::bigint[]))`,
		demoIDs(data.Blocks, func(b demoBlock) int64 { return b.ID })); err != nil {
		return err
	}
	byModel := map[int64][]int64{}
	for _, a := range data.Archives {
		byModel[a.ModelID] = append(byModel[a.ModelID], a.ID)
	}
	for _, m := range data.Models {
		table := cms.ModelTableName(m.Table)
		exists, err := demoTableExists(ctx, tx, table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		n, err := demoQueryCount(ctx, tx, `SELECT count(*)::bigint FROM `+cms.QuoteIdent(table)+` WHERE NOT ("id"=ANY($1::bigint[]))`, byModel[m.ID])
		if err != nil {
			return err
		}
		if n > 0 {
			return errs.NewError("cms.demo_conflict", fmt.Sprintf("模型表 %s 已存在非演示数据（%d 行），请使用 --force 清空后重试", table, n))
		}
	}
	return nil
}

func seedDemoModels(ctx context.Context, tx *database.Tx, svc *cms.Service, data *demoDataset) error {
	for _, m := range data.Models {
		if !cms.ValidModelTable(m.Table) {
			return errs.NewError("cms.invalid", "模型表名非法："+m.Table)
		}
		table := cms.ModelTableName(m.Table)
		exists, err := demoTableExists(ctx, tx, table)
		if err != nil {
			return err
		}
		if !exists {
			if err := svc.CreateModelTableTx(ctx, tx, m.Table); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_model"
			("id","name","table","fields","channeltpl","listtpl","showtpl","createtime","updatetime","setting")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb)
			ON CONFLICT ("id") DO UPDATE SET "name"=EXCLUDED."name","table"=EXCLUDED."table","fields"=EXCLUDED."fields",
			"channeltpl"=EXCLUDED."channeltpl","listtpl"=EXCLUDED."listtpl","showtpl"=EXCLUDED."showtpl",
			"createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime","setting"=EXCLUDED."setting"`,
			m.ID, m.Name, m.Table, m.Fields, m.ChannelTpl, m.ListTpl, m.ShowTpl,
			demoTime(m.CreateTime), demoTime(m.UpdateTime), m.Setting); err != nil {
			return dberr.Wrap(err, "写入演示模型失败")
		}
	}
	return nil
}

func seedDemoFields(ctx context.Context, tx *database.Tx, svc *cms.Service, data *demoDataset) error {
	modelTable := map[int64]string{}
	for _, m := range data.Models {
		modelTable[m.ID] = m.Table
	}
	for _, f := range data.Fields {
		if !cms.ValidFieldName(f.Name) {
			return errs.NewError("cms.invalid", "字段名称非法："+f.Name)
		}
		logical, ok := modelTable[f.SourceID]
		if !ok {
			return errs.NewError("cms.invalid", "演示字段引用了不存在的模型")
		}
		table := cms.ModelTableName(logical)
		exists, err := demoColumnExists(ctx, tx, table, f.Name)
		if err != nil {
			return err
		}
		if !exists {
			if err := svc.AddFieldColumnTx(ctx, tx, table, cms.FieldSaveInput{
				Source: f.Source, SourceID: f.SourceID, Name: f.Name, Type: f.Type, Title: f.Title,
				Content: f.Content, FilterList: f.FilterList, DefaultValue: f.DefaultValue,
				Decimals: f.Decimals, Length: f.Length, Minimum: f.Minimum, Maximum: f.Maximum,
				Extend: f.Extend, Setting: f.Setting, Status: f.Status,
			}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_fields"
			("id","source","source_id","name","type","title","content","filterlist","defaultvalue","rule","msg","ok","tip",
			 "decimals","length","minimum","maximum","extend","setting","favisible","weigh","createtime","updatetime",
			 "isorder","iscontribute","isfilter","ispublic","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19::jsonb,'{}'::jsonb,
			 $20,$21,$22,$23,$24,$25,1,$26)
			ON CONFLICT ("id") DO UPDATE SET "source"=EXCLUDED."source","source_id"=EXCLUDED."source_id",
			"name"=EXCLUDED."name","type"=EXCLUDED."type","title"=EXCLUDED."title","content"=EXCLUDED."content",
			"filterlist"=EXCLUDED."filterlist","defaultvalue"=EXCLUDED."defaultvalue","rule"=EXCLUDED."rule",
			"msg"=EXCLUDED."msg","ok"=EXCLUDED."ok","tip"=EXCLUDED."tip","decimals"=EXCLUDED."decimals",
			"length"=EXCLUDED."length","minimum"=EXCLUDED."minimum","maximum"=EXCLUDED."maximum",
			"extend"=EXCLUDED."extend","setting"=EXCLUDED."setting","weigh"=EXCLUDED."weigh",
			"createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime","isorder"=EXCLUDED."isorder",
			"iscontribute"=EXCLUDED."iscontribute","isfilter"=EXCLUDED."isfilter","ispublic"=EXCLUDED."ispublic","status"=EXCLUDED."status"`,
			f.ID, f.Source, f.SourceID, f.Name, f.Type, f.Title, f.Content, f.FilterList, f.DefaultValue,
			f.Rule, f.Msg, f.Ok, f.Tip, f.Decimals, f.Length, f.Minimum, f.Maximum, f.Extend, f.Setting,
			f.Weigh, demoTime(f.CreateTime), demoTime(f.UpdateTime), f.IsOrder, f.IsContribute, f.IsFilter,
			f.Status); err != nil {
			return dberr.Wrap(err, "写入演示字段失败")
		}
	}
	return nil
}

func seedDemoChannels(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	for _, c := range data.Channels {
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_channel"
			("id","type","model_id","parent_id","name","image","flag","seotitle","keywords","description","diyname","outlink",
			 "items","weigh","channeltpl","listtpl","showtpl","pagesize","iscontribute","isnav","isnewtab","createtime",
			 "updatetime","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
			ON CONFLICT ("id") DO UPDATE SET "type"=EXCLUDED."type","model_id"=EXCLUDED."model_id",
			"parent_id"=EXCLUDED."parent_id","name"=EXCLUDED."name","image"=EXCLUDED."image","flag"=EXCLUDED."flag",
			"seotitle"=EXCLUDED."seotitle","keywords"=EXCLUDED."keywords","description"=EXCLUDED."description",
			"diyname"=EXCLUDED."diyname","outlink"=EXCLUDED."outlink","items"=EXCLUDED."items","weigh"=EXCLUDED."weigh",
			"channeltpl"=EXCLUDED."channeltpl","listtpl"=EXCLUDED."listtpl","showtpl"=EXCLUDED."showtpl",
			"pagesize"=EXCLUDED."pagesize","iscontribute"=EXCLUDED."iscontribute","isnav"=EXCLUDED."isnav",
			"isnewtab"=EXCLUDED."isnewtab","createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime",
			"status"=EXCLUDED."status"`,
			c.ID, c.Type, c.ModelID, c.ParentID, c.Name, c.Image, c.Flag, c.SeoTitle, c.Keywords, c.Description,
			c.Diyname, c.Outlink, c.Items, c.Weigh, c.ChannelTpl, c.ListTpl, c.ShowTpl, c.Pagesize,
			c.IsContribute, c.IsNav, c.IsNewTab, demoTime(c.CreateTime), demoTime(c.UpdateTime), c.Status); err != nil {
			return dberr.Wrap(err, "写入演示栏目失败")
		}
	}
	return nil
}

func seedDemoTags(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	for _, t := range data.Tags {
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_tag"
			("id","name","nums","seotitle","keywords","description","views","createtime","updatetime","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT ("id") DO UPDATE SET "name"=EXCLUDED."name","nums"=EXCLUDED."nums",
			"seotitle"=EXCLUDED."seotitle","keywords"=EXCLUDED."keywords","description"=EXCLUDED."description",
			"views"=EXCLUDED."views","createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime",
			"status"=EXCLUDED."status"`,
			t.ID, t.Name, t.Nums, t.SeoTitle, t.Keywords, t.Description, t.Views,
			demoTime(t.CreateTime), demoTime(t.UpdateTime), t.Status); err != nil {
			return dberr.Wrap(err, "写入演示标签失败")
		}
	}
	return nil
}

func demoServerEncoding(ctx context.Context, tx *database.Tx) (string, error) {
	rows, err := tx.Query(ctx, `SELECT current_setting('server_encoding')`)
	if err != nil {
		return "", dberr.Wrap(err, "读取数据库编码失败")
	}
	defer rows.Close()
	var enc string
	if rows.Next() {
		if err := rows.Scan(&enc); err != nil {
			return "", dberr.Wrap(err, "读取数据库编码失败")
		}
	}
	if err := rows.Err(); err != nil {
		return "", dberr.Wrap(err, "读取数据库编码失败")
	}
	return enc, nil
}

// demoClampBytes 按字节上限截断字符串（仅用于 SQL_ASCII 等按字节计长的数据库）。
func demoClampBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	out := make([]rune, 0, len(s))
	n := 0
	for _, r := range s {
		rn := len(string(r))
		if n+rn > max {
			break
		}
		out = append(out, r)
		n += rn
	}
	return string(out)
}

func seedDemoArchives(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	enc, err := demoServerEncoding(ctx, tx)
	if err != nil {
		return err
	}
	clampDescription := !strings.EqualFold(strings.TrimSpace(enc), "UTF8")
	for _, a := range data.Archives {
		description := a.Description
		if clampDescription {
			description = demoClampBytes(description, 255)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_archives"
			("id","user_id","channel_id","channel_ids","model_id","special_ids","admin_id","title","style","flag",
			 "image","images","seotitle","keywords","description","tags","weigh","views","comments","likes","dislikes",
			 "diyname","isguest","iscomment","createtime","updatetime","publishtime","deletetime","memo","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,NULL,$28,$29)
			ON CONFLICT ("id") DO UPDATE SET "user_id"=EXCLUDED."user_id","channel_id"=EXCLUDED."channel_id",
			"channel_ids"=EXCLUDED."channel_ids","model_id"=EXCLUDED."model_id","special_ids"=EXCLUDED."special_ids",
			"admin_id"=EXCLUDED."admin_id","title"=EXCLUDED."title","style"=EXCLUDED."style","flag"=EXCLUDED."flag",
			"image"=EXCLUDED."image","images"=EXCLUDED."images","seotitle"=EXCLUDED."seotitle",
			"keywords"=EXCLUDED."keywords","description"=EXCLUDED."description","tags"=EXCLUDED."tags",
			"weigh"=EXCLUDED."weigh","views"=EXCLUDED."views","comments"=EXCLUDED."comments",
			"likes"=EXCLUDED."likes","dislikes"=EXCLUDED."dislikes","diyname"=EXCLUDED."diyname",
			"isguest"=EXCLUDED."isguest","iscomment"=EXCLUDED."iscomment","createtime"=EXCLUDED."createtime",
			"updatetime"=EXCLUDED."updatetime","publishtime"=EXCLUDED."publishtime",
			"deletetime"=EXCLUDED."deletetime","memo"=EXCLUDED."memo","status"=EXCLUDED."status"`,
			a.ID, a.UserID, a.ChannelID, a.ChannelIDs, a.ModelID, a.SpecialIDs, a.AdminID, a.Title, a.Style,
			a.Flag, a.Image, a.Images, a.SeoTitle, a.Keywords, description, a.Tags, a.Weigh, a.Views,
			a.Comments, a.Likes, a.Dislikes, a.Diyname, a.IsGuest, a.IsComment, demoTime(a.CreateTime),
			demoTime(a.UpdateTime), demoTime(a.PublishTime), a.Memo, a.Status); err != nil {
			return dberr.Wrap(err, "写入演示内容失败")
		}
	}
	return nil
}

func seedDemoModelRows(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	fieldsByModel := map[int64][]string{}
	for _, f := range data.Fields {
		if f.Source == cms.SourceModel {
			fieldsByModel[f.SourceID] = append(fieldsByModel[f.SourceID], f.Name)
		}
	}
	tableByModel := map[int64]string{}
	for _, m := range data.Models {
		tableByModel[m.ID] = cms.ModelTableName(m.Table)
	}
	for _, a := range data.Archives {
		phys, ok := tableByModel[a.ModelID]
		if !ok {
			return errs.NewError("cms.invalid", "演示内容引用了不存在的模型")
		}
		cols := []string{"id", "content"}
		cols = append(cols, fieldsByModel[a.ModelID]...)
		ph := make([]string, len(cols))
		vals := make([]any, 0, len(cols))
		vals = append(vals, a.ID, a.Content)
		for i, name := range fieldsByModel[a.ModelID] {
			ph[i+2] = "$" + itoaDemo(i+3)
			vals = append(vals, a.Extra[name])
		}
		ph[0], ph[1] = "$1", "$2"
		quoted := make([]string, len(cols))
		for i, c := range cols {
			quoted[i] = cms.QuoteIdent(c)
		}
		sets := make([]string, 0, len(cols)-1)
		for _, c := range cols[1:] {
			sets = append(sets, cms.QuoteIdent(c)+"=EXCLUDED."+cms.QuoteIdent(c))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO `+cms.QuoteIdent(phys)+` (`+strings.Join(quoted, ",")+`)
			VALUES (`+strings.Join(ph, ",")+`) ON CONFLICT ("id") DO UPDATE SET `+strings.Join(sets, ","), vals...); err != nil {
			return dberr.Wrap(err, "写入演示模型内容失败")
		}
	}
	return nil
}

func itoaDemo(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func seedDemoTaggable(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	for _, t := range data.Taggable {
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_taggable" ("id","tag_id","archives_id","createtime")
			VALUES ($1,$2,$3,$4)
			ON CONFLICT ("id") DO UPDATE SET "tag_id"=EXCLUDED."tag_id","archives_id"=EXCLUDED."archives_id",
			"createtime"=EXCLUDED."createtime"`,
			t.ID, t.TagID, t.ArchivesID, demoTime(t.CreateTime)); err != nil {
			return dberr.Wrap(err, "写入演示标签关联失败")
		}
	}
	return nil
}

func seedDemoSpecials(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	for _, s := range data.Specials {
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_special"
			("id","admin_id","title","tag_ids","flag","label","image","banner","diyname","seotitle","keywords",
			 "description","intro","views","comments","iscomment","createtime","updatetime","deletetime","template","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,NULL,$19,$20)
			ON CONFLICT ("id") DO UPDATE SET "admin_id"=EXCLUDED."admin_id","title"=EXCLUDED."title",
			"tag_ids"=EXCLUDED."tag_ids","flag"=EXCLUDED."flag","label"=EXCLUDED."label","image"=EXCLUDED."image",
			"banner"=EXCLUDED."banner","diyname"=EXCLUDED."diyname","seotitle"=EXCLUDED."seotitle",
			"keywords"=EXCLUDED."keywords","description"=EXCLUDED."description","intro"=EXCLUDED."intro",
			"views"=EXCLUDED."views","comments"=EXCLUDED."comments","iscomment"=EXCLUDED."iscomment",
			"createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime",
			"deletetime"=EXCLUDED."deletetime","template"=EXCLUDED."template","status"=EXCLUDED."status"`,
			s.ID, s.AdminID, s.Title, s.TagIDs, s.Flag, s.Label, s.Image, s.Banner, s.Diyname, s.SeoTitle,
			s.Keywords, s.Description, s.Intro, s.Views, s.Comments, s.IsComment,
			demoTime(s.CreateTime), demoTime(s.UpdateTime), s.Template, s.Status); err != nil {
			return dberr.Wrap(err, "写入演示专题失败")
		}
	}
	return nil
}

func seedDemoPages(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	for _, p := range data.Pages {
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_page"
			("id","category_id","admin_id","type","title","seotitle","keywords","description","flag","image","content",
			 "icon","views","likes","dislikes","comments","diyname","showtpl","iscomment","createtime","updatetime",
			 "deletetime","weigh","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,NULL,$22,$23)
			ON CONFLICT ("id") DO UPDATE SET "category_id"=EXCLUDED."category_id","admin_id"=EXCLUDED."admin_id",
			"type"=EXCLUDED."type","title"=EXCLUDED."title","seotitle"=EXCLUDED."seotitle",
			"keywords"=EXCLUDED."keywords","description"=EXCLUDED."description","flag"=EXCLUDED."flag",
			"image"=EXCLUDED."image","content"=EXCLUDED."content","icon"=EXCLUDED."icon","views"=EXCLUDED."views",
			"likes"=EXCLUDED."likes","dislikes"=EXCLUDED."dislikes","comments"=EXCLUDED."comments",
			"diyname"=EXCLUDED."diyname","showtpl"=EXCLUDED."showtpl","iscomment"=EXCLUDED."iscomment",
			"createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime","deletetime"=EXCLUDED."deletetime",
			"weigh"=EXCLUDED."weigh","status"=EXCLUDED."status"`,
			p.ID, p.CategoryID, p.AdminID, p.Type, p.Title, p.SeoTitle, p.Keywords, p.Description, p.Flag,
			p.Image, p.Content, p.Icon, p.Views, p.Likes, p.Dislikes, p.Comments, p.Diyname, p.ShowTpl,
			p.IsComment, demoTime(p.CreateTime), demoTime(p.UpdateTime), p.Weigh, p.Status); err != nil {
			return dberr.Wrap(err, "写入演示单页失败")
		}
	}
	return nil
}

func seedDemoBlocks(ctx context.Context, tx *database.Tx, data *demoDataset) error {
	for _, b := range data.Blocks {
		if _, err := tx.Exec(ctx, `INSERT INTO "cms_block"
			("id","type","name","title","image","url","content","parsetpl","weigh","createtime","updatetime",
			 "begintime","endtime","status")
			VALUES ($1,$2,$3,$4,$5,$6,$7,0,$8,$9,$10,$11,$12,$13)
			ON CONFLICT ("id") DO UPDATE SET "type"=EXCLUDED."type","name"=EXCLUDED."name","title"=EXCLUDED."title",
			"image"=EXCLUDED."image","url"=EXCLUDED."url","content"=EXCLUDED."content","parsetpl"=EXCLUDED."parsetpl",
			"weigh"=EXCLUDED."weigh","createtime"=EXCLUDED."createtime","updatetime"=EXCLUDED."updatetime",
			"begintime"=EXCLUDED."begintime","endtime"=EXCLUDED."endtime","status"=EXCLUDED."status"`,
			b.ID, b.Type, b.Name, b.Title, b.Image, b.URL, b.Content, b.Weigh,
			demoTime(b.CreateTime), demoTime(b.UpdateTime), demoOptTime(b.BeginTime), demoOptTime(b.EndTime), b.Status); err != nil {
			return dberr.Wrap(err, "写入演示区块失败")
		}
	}
	return nil
}
