package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCMSConstraints 补齐 CMS 业务唯一约束（与 P1 唯一性校验对齐）。
type MigrationCMSConstraints struct{}

func (MigrationCMSConstraints) Name() string { return "0014_cms_constraints" }

func (MigrationCMSConstraints) Up(b *schema.Builder) error {
	// 内容 diyname：空值不参与唯一性（与 cms_channel.diyname、ElementAvailable 一致）。
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_archives_diyname" ON "cms_archives" ("diyname") WHERE COALESCE("diyname",'') <> ''`)
	// 字段定义：同一来源下字段名唯一，避免重复字段与物理列冲突。
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_fields_source_name" ON "cms_fields" ("source", "source_id", "name")`)
	// 订单号、区块名、专题/单页/自定义表单别名：非空时唯一。
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_order_orderid" ON "cms_order" ("orderid") WHERE COALESCE("orderid",'') <> ''`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_block_name" ON "cms_block" ("name") WHERE COALESCE("name",'') <> ''`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_special_diyname" ON "cms_special" ("diyname") WHERE COALESCE("diyname",'') <> ''`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_page_diyname" ON "cms_page" ("diyname") WHERE COALESCE("diyname",'') <> ''`)
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_diyform_diyname" ON "cms_diyform" ("diyname") WHERE COALESCE("diyname",'') <> ''`)
	// 游客收藏（user_id IS NULL）时现有三列唯一索引因 NULL 互不相等而失效，补表达式部分唯一索引。
	b.Raw(`CREATE UNIQUE INDEX IF NOT EXISTS "uidx_cms_collection_guest" ON "cms_collection" ("type", "aid") WHERE "user_id" IS NULL`)
	return nil
}

func (MigrationCMSConstraints) Down(b *schema.Builder) error {
	for _, name := range []string{
		"uidx_cms_collection_guest",
		"uidx_cms_diyform_diyname",
		"uidx_cms_page_diyname",
		"uidx_cms_special_diyname",
		"uidx_cms_block_name",
		"uidx_cms_order_orderid",
		"uidx_cms_fields_source_name",
		"uidx_cms_archives_diyname",
	} {
		b.Raw(`DROP INDEX IF EXISTS "` + name + `"`)
	}
	return nil
}
