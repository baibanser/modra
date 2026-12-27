package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationAddCMSFieldPublic 为 CMS 字段元数据增加独立的前台公开标记 ispublic（默认 0）。
// 仅显式 ispublic=1 且 status=normal 的字段才会由公开接口输出，避免新增内部字段被自动暴露。
// 存量 status=normal 字段此前均默认公开，升级时标记为 1 以保持现有站点展示行为。
type MigrationAddCMSFieldPublic struct{}

func (MigrationAddCMSFieldPublic) Name() string { return "0016_add_cms_field_public" }

func (MigrationAddCMSFieldPublic) Up(b *schema.Builder) error {
	b.Raw(`ALTER TABLE "cms_fields" ADD COLUMN IF NOT EXISTS "ispublic" SMALLINT NOT NULL DEFAULT 0`)
	b.Raw(`ALTER TABLE "cms_fields" DROP CONSTRAINT IF EXISTS "cms_fields_ispublic_check"`)
	b.Raw(`ALTER TABLE "cms_fields" ADD CONSTRAINT "cms_fields_ispublic_check" CHECK ("ispublic" IN (0,1))`)
	b.Raw(`UPDATE "cms_fields" SET "ispublic"=1 WHERE "status"='normal'`)
	return nil
}

func (MigrationAddCMSFieldPublic) Down(b *schema.Builder) error {
	b.Raw(`ALTER TABLE "cms_fields" DROP COLUMN IF EXISTS "ispublic"`)
	return nil
}
