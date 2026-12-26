package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateCMSFormOrder 创建 CMS 表单/交易/留言/友链/导航表（P2/P3 使用，一期先建表不暴露后台入口）。
type MigrationCreateCMSFormOrder struct{}

func (MigrationCreateCMSFormOrder) Name() string { return "0013_create_cms_form_order" }

func (MigrationCreateCMSFormOrder) Up(b *schema.Builder) error {
	b.Raw(`CREATE TABLE "cms_diyform" (
		"id" BIGSERIAL PRIMARY KEY,
		"admin_id" BIGINT DEFAULT 0,
		"name" VARCHAR(30) DEFAULT '',
		"title" VARCHAR(100) DEFAULT '',
		"seotitle" VARCHAR(255) DEFAULT '',
		"posttitle" VARCHAR(255) DEFAULT '',
		"keywords" VARCHAR(100) DEFAULT '',
		"description" VARCHAR(255) DEFAULT '',
		"table" VARCHAR(50) DEFAULT '',
		"fields" TEXT DEFAULT '',
		"isguest" SMALLINT DEFAULT 0,
		"needlogin" SMALLINT NOT NULL DEFAULT 0,
		"isedit" SMALLINT DEFAULT 0,
		"iscaptcha" SMALLINT DEFAULT 0,
		"successtips" VARCHAR(255) DEFAULT '',
		"redirecturl" VARCHAR(255) DEFAULT '',
		"posttpl" VARCHAR(50) DEFAULT '',
		"listtpl" VARCHAR(50) DEFAULT '',
		"showtpl" VARCHAR(50) DEFAULT '',
		"diyname" VARCHAR(100) DEFAULT '',
		"usermode" VARCHAR(30) DEFAULT 'all',
		"statusmode" VARCHAR(30) DEFAULT 'all',
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"setting" JSONB NOT NULL DEFAULT '{}'::jsonb,
		"status" VARCHAR(30) DEFAULT 'hidden',
		CONSTRAINT "cms_diyform_usermode_check" CHECK ("usermode" IN ('all','user')),
		CONSTRAINT "cms_diyform_statusmode_check" CHECK ("statusmode" IN ('all','normal','hidden')),
		CONSTRAINT "cms_diyform_status_check" CHECK ("status" IN ('normal','hidden')),
		CONSTRAINT "cms_diyform_isguest_check" CHECK ("isguest" IN (0,1)),
		CONSTRAINT "cms_diyform_needlogin_check" CHECK ("needlogin" IN (0,1)),
		CONSTRAINT "cms_diyform_isedit_check" CHECK ("isedit" IN (0,1)),
		CONSTRAINT "cms_diyform_iscaptcha_check" CHECK ("iscaptcha" IN (0,1))
	)`)
	createIndex(b, "idx_cms_diyform_diyname", "cms_diyform", `"diyname"`)
	commentTable(b, "cms_diyform", "自定义表单表")

	b.Raw(`CREATE TABLE "cms_collection" (
		"id" BIGSERIAL PRIMARY KEY,
		"type" VARCHAR(30) DEFAULT NULL,
		"aid" BIGINT DEFAULT 0,
		"user_id" BIGINT DEFAULT NULL,
		"title" VARCHAR(255) DEFAULT NULL,
		"image" VARCHAR(255) DEFAULT NULL,
		"url" VARCHAR(255) DEFAULT NULL,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		CONSTRAINT "cms_collection_type_check" CHECK ("type" IS NULL OR "type" IN ('archives','special','page','diyform'))
	)`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "cms_collection_type_aid_user_unique" ON "cms_collection" ("type", "aid", "user_id")`)
	commentTable(b, "cms_collection", "收藏表")

	b.Raw(`CREATE TABLE "cms_order" (
		"id" BIGSERIAL PRIMARY KEY,
		"orderid" VARCHAR(50) DEFAULT '',
		"user_id" BIGINT DEFAULT 0,
		"archives_id" BIGINT DEFAULT 0,
		"title" VARCHAR(100) DEFAULT NULL,
		"amount" NUMERIC(10,2) DEFAULT 0,
		"payamount" NUMERIC(10,2) DEFAULT 0,
		"paytype" VARCHAR(50) DEFAULT NULL,
		"paytime" TIMESTAMPTZ,
		"method" VARCHAR(100) DEFAULT '',
		"transmissonid" VARCHAR(100) DEFAULT NULL,
		"refundtime" TIMESTAMPTZ,
		"ip" VARCHAR(50) DEFAULT NULL,
		"useragent" VARCHAR(255) DEFAULT NULL,
		"memo" VARCHAR(255) DEFAULT NULL,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"status" VARCHAR(50) DEFAULT 'created'
	)`)
	createIndex(b, "idx_cms_order_archives_id", "cms_order", `"archives_id"`)
	createIndex(b, "idx_cms_order_orderid", "cms_order", `"orderid"`)
	commentTable(b, "cms_order", "订单表（支付能力裁剪，一期仅保留表结构）")

	b.Raw(`CREATE TABLE "cms_message" (
		"id" BIGSERIAL PRIMARY KEY,
		"user_id" BIGINT DEFAULT NULL,
		"name" VARCHAR(50) DEFAULT '',
		"telephone" VARCHAR(100) DEFAULT '',
		"qq" VARCHAR(30) DEFAULT '',
		"content" TEXT DEFAULT '',
		"os" VARCHAR(30) DEFAULT 'windows',
		"language" VARCHAR(255) DEFAULT '',
		"address" VARCHAR(255) DEFAULT '',
		"category" VARCHAR(255) DEFAULT '',
		"memo" VARCHAR(255) DEFAULT '',
		"image" VARCHAR(500) DEFAULT '',
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"status" VARCHAR(30) DEFAULT 'normal',
		CONSTRAINT "cms_message_os_check" CHECK ("os" IN ('windows','mac')),
		CONSTRAINT "cms_message_status_check" CHECK ("status" IN ('normal','hidden','rejected'))
	)`)
	createIndex(b, "idx_cms_message_user_id", "cms_message", `"user_id"`)
	createIndex(b, "idx_cms_message_createtime", "cms_message", `"createtime"`)
	commentTable(b, "cms_message", "站内留言表")

	b.Raw(`CREATE TABLE "cms_friendlink" (
		"id" BIGSERIAL PRIMARY KEY,
		"user_id" BIGINT DEFAULT NULL,
		"title" VARCHAR(255) DEFAULT '',
		"image" VARCHAR(1500) DEFAULT '',
		"website" VARCHAR(100) DEFAULT '',
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"memo" VARCHAR(1500) DEFAULT '',
		"status" VARCHAR(30) DEFAULT 'hidden',
		"intro" VARCHAR(255) DEFAULT '',
		CONSTRAINT "cms_friendlink_status_check" CHECK ("status" IN ('normal','hidden','rejected'))
	)`)
	createIndex(b, "idx_cms_friendlink_user_id", "cms_friendlink", `"user_id"`)
	createIndex(b, "idx_cms_friendlink_createtime", "cms_friendlink", `"createtime"`)
	commentTable(b, "cms_friendlink", "友情链接表")

	b.Raw(`CREATE TABLE "cms_navigation" (
		"id" BIGSERIAL PRIMARY KEY,
		"user_id" BIGINT DEFAULT NULL,
		"title" VARCHAR(255) DEFAULT '',
		"image" VARCHAR(255) DEFAULT '',
		"website" VARCHAR(255) DEFAULT '',
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"memo" VARCHAR(1500) DEFAULT '',
		"status" VARCHAR(30) DEFAULT 'hidden',
		"intro" VARCHAR(255) DEFAULT '',
		CONSTRAINT "cms_navigation_status_check" CHECK ("status" IN ('normal','hidden','rejected'))
	)`)
	createIndex(b, "idx_cms_navigation_user_id", "cms_navigation", `"user_id"`)
	createIndex(b, "idx_cms_navigation_createtime", "cms_navigation", `"createtime"`)
	commentTable(b, "cms_navigation", "热门导航表")

	return nil
}

func (MigrationCreateCMSFormOrder) Down(b *schema.Builder) error {
	for _, table := range []string{
		"cms_navigation", "cms_friendlink", "cms_message", "cms_order", "cms_collection", "cms_diyform",
	} {
		b.DropTable(table)
	}
	return nil
}
