package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateCMSCore 创建 CMS 一期核心表（10 张插件核心表 + cms_config）。
// 说明：所有 MySQL smallint/tinyint(1) 开关映射为 SMALLINT + CHECK (IN (0,1))，
// enum/set 映射为 VARCHAR + CHECK，时间戳映射为 TIMESTAMPTZ。
type MigrationCreateCMSCore struct{}

func (MigrationCreateCMSCore) Name() string { return "0011_create_cms_core" }

func (MigrationCreateCMSCore) Up(b *schema.Builder) error {
	// ---- cms_model ----
	b.Raw(`CREATE TABLE "cms_model" (
		"id" BIGSERIAL PRIMARY KEY,
		"name" VARCHAR(30) DEFAULT '',
		"table" VARCHAR(20) DEFAULT '',
		"fields" TEXT DEFAULT '',
		"channeltpl" VARCHAR(100) DEFAULT '',
		"listtpl" VARCHAR(100) DEFAULT '',
		"showtpl" VARCHAR(100) DEFAULT '',
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"setting" JSONB NOT NULL DEFAULT '{}'::jsonb
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_model_table_unique" ON "cms_model" ("table") WHERE "table" <> ''`)
	commentTable(b, "cms_model", "内容模型表：table 为逻辑表名，物理表固定为 cms_m_<table>")

	// ---- cms_fields ----
	b.Raw(`CREATE TABLE "cms_fields" (
		"id" BIGSERIAL PRIMARY KEY,
		"source" VARCHAR(30) DEFAULT '',
		"source_id" BIGINT NOT NULL DEFAULT 0,
		"name" VARCHAR(30) DEFAULT '',
		"type" VARCHAR(30) DEFAULT '',
		"title" VARCHAR(30) DEFAULT '',
		"content" JSONB NOT NULL DEFAULT '{}'::jsonb,
		"filterlist" JSONB NOT NULL DEFAULT '{}'::jsonb,
		"defaultvalue" VARCHAR(100) DEFAULT '',
		"rule" VARCHAR(100) DEFAULT '',
		"msg" VARCHAR(100) DEFAULT '',
		"ok" VARCHAR(100) DEFAULT '',
		"tip" VARCHAR(100) DEFAULT '',
		"decimals" SMALLINT DEFAULT 0,
		"length" INTEGER,
		"minimum" INTEGER,
		"maximum" INTEGER NOT NULL DEFAULT 0,
		"extend" VARCHAR(255) DEFAULT '',
		"setting" JSONB NOT NULL DEFAULT '{}'::jsonb,
		"favisible" JSONB NOT NULL DEFAULT '{}'::jsonb,
		"weigh" INTEGER NOT NULL DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"isorder" SMALLINT NOT NULL DEFAULT 0,
		"iscontribute" SMALLINT NOT NULL DEFAULT 0,
		"isfilter" SMALLINT NOT NULL DEFAULT 0,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_fields_isorder_check" CHECK ("isorder" IN (0,1)),
		CONSTRAINT "cms_fields_iscontribute_check" CHECK ("iscontribute" IN (0,1)),
		CONSTRAINT "cms_fields_isfilter_check" CHECK ("isfilter" IN (0,1)),
		CONSTRAINT "cms_fields_status_check" CHECK ("status" IN ('normal','hidden'))
	)`)
	createIndex(b, "idx_cms_fields_source", "cms_fields", `"source", "source_id"`)
	createIndex(b, "idx_cms_fields_weigh", "cms_fields", `"weigh" DESC, "id" ASC`)
	commentTable(b, "cms_fields", "模型字段表：source=model/archives/channel 等来源的字段元数据")

	// ---- cms_channel ----
	b.Raw(`CREATE TABLE "cms_channel" (
		"id" BIGSERIAL PRIMARY KEY,
		"type" VARCHAR(30) NOT NULL DEFAULT 'list',
		"model_id" BIGINT NOT NULL DEFAULT 0,
		"parent_id" BIGINT NOT NULL DEFAULT 0,
		"name" VARCHAR(30) DEFAULT '',
		"image" VARCHAR(255) DEFAULT '',
		"flag" VARCHAR(100) DEFAULT '',
		"seotitle" VARCHAR(255) DEFAULT '',
		"keywords" VARCHAR(255) DEFAULT '',
		"description" VARCHAR(255) DEFAULT '',
		"diyname" VARCHAR(100) DEFAULT '',
		"outlink" VARCHAR(255) DEFAULT '',
		"linktype" VARCHAR(100) DEFAULT '',
		"linkid" BIGINT DEFAULT 0,
		"items" INTEGER NOT NULL DEFAULT 0,
		"weigh" INTEGER NOT NULL DEFAULT 0,
		"channeltpl" VARCHAR(100) DEFAULT '',
		"listtpl" VARCHAR(100) DEFAULT '',
		"showtpl" VARCHAR(100) DEFAULT '',
		"pagesize" INTEGER NOT NULL DEFAULT 0,
		"vip" SMALLINT DEFAULT 0,
		"listtype" SMALLINT DEFAULT 0,
		"iscontribute" SMALLINT NOT NULL DEFAULT 0,
		"isnav" SMALLINT NOT NULL DEFAULT 1,
		"isnewtab" SMALLINT NOT NULL DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_channel_type_check" CHECK ("type" IN ('channel','page','link','list')),
		CONSTRAINT "cms_channel_status_check" CHECK ("status" IN ('normal','hidden')),
		CONSTRAINT "cms_channel_iscontribute_check" CHECK ("iscontribute" IN (0,1)),
		CONSTRAINT "cms_channel_isnav_check" CHECK ("isnav" IN (0,1)),
		CONSTRAINT "cms_channel_isnewtab_check" CHECK ("isnewtab" IN (0,1))
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_channel_diyname_unique" ON "cms_channel" ("diyname") WHERE "diyname" <> ''`)
	createIndex(b, "idx_cms_channel_type", "cms_channel", `"type"`)
	createIndex(b, "idx_cms_channel_parent_id", "cms_channel", `"parent_id"`)
	createIndex(b, "idx_cms_channel_weigh", "cms_channel", `"weigh" DESC, "id" ASC`)
	commentTable(b, "cms_channel", "栏目表：无限级树、类型（channel/list/page/link）与模型绑定")

	// ---- cms_channel_admin ----
	b.Raw(`CREATE TABLE "cms_channel_admin" (
		"id" BIGSERIAL PRIMARY KEY,
		"admin_id" BIGINT NOT NULL DEFAULT 0,
		"channel_id" BIGINT NOT NULL DEFAULT 0
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_channel_admin_admin_id_channel_id_unique" ON "cms_channel_admin" ("admin_id", "channel_id")`)
	createIndex(b, "idx_cms_channel_admin_channel_id", "cms_channel_admin", `"channel_id"`)
	commentTable(b, "cms_channel_admin", "栏目权限表：管理员可管理的栏目授权")

	// ---- cms_archives（不含 content，正文与自定义字段存 cms_m_<table>）----
	b.Raw(`CREATE TABLE "cms_archives" (
		"id" BIGSERIAL PRIMARY KEY,
		"user_id" BIGINT NOT NULL DEFAULT 0,
		"channel_id" BIGINT NOT NULL DEFAULT 0,
		"channel_ids" VARCHAR(100) DEFAULT '',
		"model_id" BIGINT NOT NULL DEFAULT 0,
		"special_ids" VARCHAR(100) DEFAULT '',
		"admin_id" BIGINT DEFAULT 0,
		"title" VARCHAR(255) DEFAULT '',
		"flag" VARCHAR(100) DEFAULT '',
		"style" VARCHAR(100) DEFAULT '',
		"image" VARCHAR(255) DEFAULT '',
		"images" VARCHAR(1500) DEFAULT '',
		"seotitle" VARCHAR(255) DEFAULT '',
		"keywords" VARCHAR(255) DEFAULT '',
		"description" VARCHAR(255) DEFAULT '',
		"tags" VARCHAR(255) DEFAULT '',
		"price" NUMERIC(10,2) DEFAULT 0,
		"outlink" VARCHAR(255) DEFAULT '',
		"weigh" INTEGER NOT NULL DEFAULT 0,
		"views" INTEGER NOT NULL DEFAULT 0,
		"comments" INTEGER NOT NULL DEFAULT 0,
		"likes" INTEGER NOT NULL DEFAULT 0,
		"dislikes" INTEGER NOT NULL DEFAULT 0,
		"diyname" VARCHAR(100) DEFAULT '',
		"isguest" SMALLINT DEFAULT 1,
		"iscomment" SMALLINT DEFAULT 1,
		"isvirtualpay" SMALLINT,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"publishtime" TIMESTAMPTZ,
		"deletetime" TIMESTAMPTZ,
		"createby" VARCHAR(30) DEFAULT '',
		"memo" VARCHAR(100) DEFAULT '',
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_archives_status_check" CHECK ("status" IN ('normal','hidden','draft','prepare','rejected','pulloff')),
		CONSTRAINT "cms_archives_isguest_check" CHECK ("isguest" IS NULL OR "isguest" IN (0,1)),
		CONSTRAINT "cms_archives_iscomment_check" CHECK ("iscomment" IS NULL OR "iscomment" IN (0,1)),
		CONSTRAINT "cms_archives_isvirtualpay_check" CHECK ("isvirtualpay" IS NULL OR "isvirtualpay" IN (0,1))
	)`)
	createIndex(b, "idx_cms_archives_channel_id", "cms_archives", `"channel_id"`)
	createIndex(b, "idx_cms_archives_model_id", "cms_archives", `"model_id"`)
	createIndex(b, "idx_cms_archives_diyname", "cms_archives", `"diyname"`)
	createIndex(b, "idx_cms_archives_weigh_publishtime", "cms_archives", `"weigh", "publishtime"`)
	createIndex(b, "idx_cms_archives_status", "cms_archives", `"status"`)
	b.Raw(`CREATE INDEX IF NOT EXISTS "idx_cms_archives_alive_channel" ON "cms_archives" ("channel_id") WHERE "deletetime" IS NULL`)
	b.Raw(`CREATE INDEX IF NOT EXISTS "idx_cms_archives_alive_weigh" ON "cms_archives" ("weigh", "publishtime") WHERE "deletetime" IS NULL`)
	createIndex(b, "idx_cms_archives_deletetime", "cms_archives", `"deletetime"`)
	commentTable(b, "cms_archives", "内容主表：公共字段；正文 content 与模型自定义字段存 cms_m_<table>，id 一一对应")

	// ---- cms_tag ----
	b.Raw(`CREATE TABLE "cms_tag" (
		"id" BIGSERIAL PRIMARY KEY,
		"name" VARCHAR(50) DEFAULT '',
		"nums" INTEGER NOT NULL DEFAULT 0,
		"seotitle" VARCHAR(100) DEFAULT '',
		"keywords" VARCHAR(255) DEFAULT '',
		"description" VARCHAR(255) DEFAULT '',
		"views" INTEGER,
		"autolink" SMALLINT NOT NULL DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"status" VARCHAR(30) DEFAULT 'normal',
		CONSTRAINT "cms_tag_autolink_check" CHECK ("autolink" IN (0,1)),
		CONSTRAINT "cms_tag_status_check" CHECK ("status" IN ('normal','hidden'))
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_tag_name_unique" ON "cms_tag" ("name")`)
	createIndex(b, "idx_cms_tag_nums", "cms_tag", `"nums" DESC`)
	commentTable(b, "cms_tag", "标签表：内容标签与文档数量统计")

	// ---- cms_taggable ----
	b.Raw(`CREATE TABLE "cms_taggable" (
		"id" BIGSERIAL PRIMARY KEY,
		"tag_id" BIGINT DEFAULT NULL,
		"archives_id" BIGINT DEFAULT NULL,
		"createtime" TIMESTAMPTZ
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_taggable_tag_archives_unique" ON "cms_taggable" ("tag_id", "archives_id")`)
	createIndex(b, "idx_cms_taggable_archives_id", "cms_taggable", `"archives_id"`)
	commentTable(b, "cms_taggable", "标签关联表：标签与内容的对应关系")

	// ---- cms_special ----
	b.Raw(`CREATE TABLE "cms_special" (
		"id" BIGSERIAL PRIMARY KEY,
		"admin_id" BIGINT DEFAULT 0,
		"title" VARCHAR(100) DEFAULT '',
		"tag_ids" VARCHAR(1500) DEFAULT '',
		"flag" VARCHAR(100) DEFAULT '',
		"label" VARCHAR(50) DEFAULT '',
		"image" VARCHAR(255) DEFAULT '',
		"banner" VARCHAR(255) DEFAULT '',
		"diyname" VARCHAR(100) DEFAULT '',
		"seotitle" VARCHAR(255) DEFAULT '',
		"keywords" VARCHAR(100) DEFAULT '',
		"description" VARCHAR(255) DEFAULT '',
		"intro" VARCHAR(255) DEFAULT '',
		"views" INTEGER NOT NULL DEFAULT 0,
		"comments" INTEGER NOT NULL DEFAULT 0,
		"iscomment" SMALLINT DEFAULT 1,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"deletetime" TIMESTAMPTZ,
		"template" VARCHAR(100) DEFAULT '',
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_special_status_check" CHECK ("status" IN ('normal','hidden')),
		CONSTRAINT "cms_special_iscomment_check" CHECK ("iscomment" IS NULL OR "iscomment" IN (0,1))
	)`)
	createIndex(b, "idx_cms_special_diyname", "cms_special", `"diyname"`)
	commentTable(b, "cms_special", "专题表：标签集合与模板配置")

	// ---- cms_page ----
	b.Raw(`CREATE TABLE "cms_page" (
		"id" BIGSERIAL PRIMARY KEY,
		"category_id" BIGINT NOT NULL DEFAULT 0,
		"admin_id" BIGINT DEFAULT 0,
		"type" VARCHAR(50) DEFAULT '',
		"title" VARCHAR(50) DEFAULT '',
		"seotitle" VARCHAR(255) DEFAULT '',
		"keywords" VARCHAR(255) DEFAULT '',
		"description" VARCHAR(255) DEFAULT '',
		"flag" VARCHAR(100) DEFAULT '',
		"image" VARCHAR(255) DEFAULT '',
		"content" TEXT DEFAULT '',
		"icon" VARCHAR(50) DEFAULT '',
		"views" INTEGER NOT NULL DEFAULT 0,
		"likes" INTEGER NOT NULL DEFAULT 0,
		"dislikes" INTEGER NOT NULL DEFAULT 0,
		"comments" INTEGER NOT NULL DEFAULT 0,
		"diyname" VARCHAR(100) DEFAULT '',
		"showtpl" VARCHAR(50) DEFAULT '',
		"iscomment" SMALLINT DEFAULT 1,
		"parsetpl" SMALLINT DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"deletetime" TIMESTAMPTZ,
		"weigh" INTEGER NOT NULL DEFAULT 0,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_page_status_check" CHECK ("status" IN ('normal','hidden')),
		CONSTRAINT "cms_page_iscomment_check" CHECK ("iscomment" IS NULL OR "iscomment" IN (0,1)),
		CONSTRAINT "cms_page_parsetpl_check" CHECK ("parsetpl" IS NULL OR "parsetpl" IN (0,1))
	)`)
	createIndex(b, "idx_cms_page_diyname", "cms_page", `"diyname"`)
	createIndex(b, "idx_cms_page_type", "cms_page", `"type"`)
	commentTable(b, "cms_page", "单页表：独立页面内容与模板")

	// ---- cms_block ----
	b.Raw(`CREATE TABLE "cms_block" (
		"id" BIGSERIAL PRIMARY KEY,
		"type" VARCHAR(30) DEFAULT '',
		"name" VARCHAR(50) DEFAULT '',
		"title" VARCHAR(100) DEFAULT '',
		"image" VARCHAR(255) DEFAULT '',
		"url" VARCHAR(255) DEFAULT '',
		"content" TEXT DEFAULT '',
		"parsetpl" SMALLINT DEFAULT 0,
		"weigh" INTEGER DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"begintime" TIMESTAMPTZ,
		"endtime" TIMESTAMPTZ,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_block_status_check" CHECK ("status" IN ('normal','hidden')),
		CONSTRAINT "cms_block_parsetpl_check" CHECK ("parsetpl" IS NULL OR "parsetpl" IN (0,1))
	)`)
	createIndex(b, "idx_cms_block_name", "cms_block", `"name"`)
	commentTable(b, "cms_block", "区块表：自定义内容片段（广告、脚本、焦点图等）")

	// ---- cms_config ----
	b.Raw(`CREATE TABLE "cms_config" (
		"key" VARCHAR(64) PRIMARY KEY,
		"value" JSONB NOT NULL DEFAULT '{}'::jsonb,
		"updated_at" TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	commentTable(b, "cms_config", "CMS 配置表：仅存 key/value；元数据由代码常量定义，避免污染全局 config")

	return nil
}

func (MigrationCreateCMSCore) Down(b *schema.Builder) error {
	for _, table := range []string{
		"cms_config", "cms_block", "cms_page", "cms_special", "cms_taggable", "cms_tag",
		"cms_archives", "cms_channel_admin", "cms_channel", "cms_fields", "cms_model",
	} {
		b.DropTable(table)
	}
	return nil
}
