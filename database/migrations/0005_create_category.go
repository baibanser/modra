package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateCategory 创建通用无限级分类表 category。
type MigrationCreateCategory struct{}

func (MigrationCreateCategory) Name() string { return "0005_create_category" }

func (MigrationCreateCategory) Up(b *schema.Builder) error {
	b.Create("category", func(t *schema.Table) {
		t.BigIncrements("id").Comment("分类 ID")
		t.BigInteger("pid").Default(0).Comment("父级 ID（0 为顶级）")
		t.String("type", 30).Default("").Comment("栏目类型（取值来自配置 categorytype）")
		t.String("name", 30).Default("").Comment("分类名称")
		t.String("nickname", 50).Default("").Comment("别名（英文标识）")
		t.String("flag", 255).Default("").Comment("标志（多选，逗号分隔）：hot 热门 / index 首页 / recommend 推荐")
		t.String("image", 100).Default("").Comment("图片 URL")
		t.String("keywords", 255).Default("").Comment("关键字（SEO）")
		t.String("description", 255).Default("").Comment("描述（SEO）")
		t.String("diyname", 30).Default("").Comment("自定义名称（URL 别名）")
		t.TimestampTZ("createtime").Nullable().Comment("创建时间")
		t.TimestampTZ("updatetime").Nullable().Comment("更新时间")
		t.Integer("weigh").Default(0).Comment("权重（降序）")
		t.String("status", 30).Default("normal").Comment("状态：normal 正常 / hidden 隐藏")
		t.Check("status IN ('normal', 'hidden')")
		t.Index("weigh", "id").Name("idx_category_weigh")
		t.Index("pid").Name("idx_category_pid")
		t.Index("type").Name("idx_category_type")
		t.Comment("分类表：通用无限级分类（类型、标志、自定义名）")
	})
	return nil
}

func (MigrationCreateCategory) Down(b *schema.Builder) error {
	b.DropTable("category")
	return nil
}
