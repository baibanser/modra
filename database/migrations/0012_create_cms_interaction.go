package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateCMSInteraction 创建 CMS 交互类表：评论、自动链接、搜索日志、蜘蛛访问日志（P2 使用）。
type MigrationCreateCMSInteraction struct{}

func (MigrationCreateCMSInteraction) Name() string { return "0012_create_cms_interaction" }

func (MigrationCreateCMSInteraction) Up(b *schema.Builder) error {
	b.Raw(`CREATE TABLE "cms_comment" (
		"id" BIGSERIAL PRIMARY KEY,
		"user_id" BIGINT NOT NULL DEFAULT 0,
		"type" VARCHAR(30) NOT NULL DEFAULT 'archives',
		"aid" BIGINT NOT NULL DEFAULT 0,
		"pid" BIGINT NOT NULL DEFAULT 0,
		"content" TEXT DEFAULT '',
		"comments" INTEGER NOT NULL DEFAULT 0,
		"ip" VARCHAR(50) DEFAULT '',
		"useragent" VARCHAR(255) DEFAULT '',
		"subscribe" SMALLINT NOT NULL DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"deletetime" TIMESTAMPTZ,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "cms_comment_type_check" CHECK ("type" IN ('archives','page','special')),
		CONSTRAINT "cms_comment_subscribe_check" CHECK ("subscribe" IN (0,1)),
		CONSTRAINT "cms_comment_status_check" CHECK ("status" IN ('normal','hidden'))
	)`)
	createIndex(b, "idx_cms_comment_aid_pid", "cms_comment", `"aid", "pid"`)
	commentTable(b, "cms_comment", "评论表")

	b.Raw(`CREATE TABLE "cms_autolink" (
		"id" BIGSERIAL PRIMARY KEY,
		"title" VARCHAR(100) DEFAULT '',
		"url" VARCHAR(255) DEFAULT '',
		"target" VARCHAR(30) DEFAULT 'blank',
		"weigh" INTEGER DEFAULT 0,
		"views" INTEGER NOT NULL DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"status" VARCHAR(30) DEFAULT 'normal',
		CONSTRAINT "cms_autolink_target_check" CHECK ("target" IN ('self','blank')),
		CONSTRAINT "cms_autolink_status_check" CHECK ("status" IN ('normal','hidden'))
	)`)
	commentTable(b, "cms_autolink", "自动链接表")

	b.Raw(`CREATE TABLE "cms_search_log" (
		"id" BIGSERIAL PRIMARY KEY,
		"keywords" VARCHAR(100) DEFAULT '',
		"nums" INTEGER NOT NULL DEFAULT 0,
		"createtime" TIMESTAMPTZ,
		"status" VARCHAR(50) DEFAULT 'hidden'
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_search_log_keywords_unique" ON "cms_search_log" ("keywords")`)
	commentTable(b, "cms_search_log", "搜索记录表")

	b.Raw(`CREATE TABLE "cms_spider_log" (
		"id" BIGSERIAL PRIMARY KEY,
		"type" VARCHAR(30),
		"aid" BIGINT DEFAULT 0,
		"name" VARCHAR(50) DEFAULT '',
		"url" VARCHAR(255) DEFAULT '',
		"nums" INTEGER NOT NULL DEFAULT 0,
		"firsttime" TIMESTAMPTZ,
		"lastdata" VARCHAR(100) DEFAULT '',
		"lasttime" TIMESTAMPTZ,
		CONSTRAINT "cms_spider_log_type_check" CHECK ("type" IS NULL OR "type" IN ('index','archives','page','special','channel','diyform','tag','user'))
	)`)
	createIndex(b, "idx_cms_spider_log_type_aid", "cms_spider_log", `"type", "aid"`)
	commentTable(b, "cms_spider_log", "搜索引擎来访记录表")

	return nil
}

func (MigrationCreateCMSInteraction) Down(b *schema.Builder) error {
	for _, table := range []string{"cms_spider_log", "cms_search_log", "cms_autolink", "cms_comment"} {
		b.DropTable(table)
	}
	return nil
}
