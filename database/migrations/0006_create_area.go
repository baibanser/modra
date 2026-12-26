package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateArea 创建地区字典表 area（含 SMALLINT 列 level，使用完整 raw DDL）。
type MigrationCreateArea struct{}

func (MigrationCreateArea) Name() string { return "0006_create_area" }

func (MigrationCreateArea) Up(b *schema.Builder) error {
	b.Raw(`CREATE TABLE "area" (
		"id" BIGSERIAL PRIMARY KEY,
		"pid" BIGINT,
		"shortname" VARCHAR(100),
		"name" VARCHAR(100),
		"mergename" VARCHAR(255),
		"level" SMALLINT,
		"pinyin" VARCHAR(100),
		"code" VARCHAR(100),
		"zip" VARCHAR(100),
		"first" VARCHAR(50),
		"lng" VARCHAR(100),
		"lat" VARCHAR(100),
		CONSTRAINT "area_level_check" CHECK ("level" IN (1, 2, 3))
	)`)
	createIndex(b, "idx_area_pid", "area", `"pid"`)
	createIndex(b, "idx_area_pid_level", "area", `"pid", "level"`)
	commentTable(b, "area", "地区表：省/市/区县三级行政区划字典")
	commentColumns(b, "area",
		[2]string{"id", "地区 ID"},
		[2]string{"pid", "父级 ID（省级为 0）"},
		[2]string{"shortname", "简称（如京）"},
		[2]string{"name", "名称（如北京市）"},
		[2]string{"mergename", "全称（如中国,北京市,北京市）"},
		[2]string{"level", "层级：1 省 / 2 市 / 3 区县"},
		[2]string{"pinyin", "拼音"},
		[2]string{"code", "长途区号"},
		[2]string{"zip", "邮编"},
		[2]string{"first", "首字母（如 B）"},
		[2]string{"lng", "经度"},
		[2]string{"lat", "纬度"},
	)
	return nil
}

func (MigrationCreateArea) Down(b *schema.Builder) error {
	b.DropTable("area")
	return nil
}
