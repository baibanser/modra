package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateAttachment 创建附件表 attachment。
type MigrationCreateAttachment struct{}

func (MigrationCreateAttachment) Name() string { return "0004_create_attachment" }

func (MigrationCreateAttachment) Up(b *schema.Builder) error {
	b.Create("attachment", func(t *schema.Table) {
		t.BigIncrements("id").Comment("附件 ID")
		t.String("category", 50).Default("").Comment("类别（对应配置 attachmentcategory 的键）")
		t.BigInteger("admin_id").Default(0).Comment("上传管理员 ID（前台上传为 0）")
		t.BigInteger("user_id").Default(0).Comment("上传会员 ID（后台上传为 0）")
		t.String("url", 255).Default("").Comment("相对访问路径，如 /uploads/20261221/{sha1}.png")
		t.Integer("imagewidth").Default(0).Comment("图片宽度（px）")
		t.Integer("imageheight").Default(0).Comment("图片高度（px）")
		t.String("imagetype", 30).Default("").Comment("图片类型（如 png）")
		t.Integer("imageframes").Default(0).Comment("图片帧数（GIF 多帧）")
		t.String("filename", 100).Default("").Comment("原始文件名")
		t.BigInteger("filesize").Default(0).Comment("文件大小（字节）")
		t.String("mimetype", 100).Default("").Comment("MIME 类型")
		t.String("extparam", 255).Default("").Comment("透传数据（前端附带，原样返回）")
		t.TimestampTZ("createtime").Nullable().Comment("创建时间")
		t.TimestampTZ("updatetime").Nullable().Comment("更新时间")
		t.TimestampTZ("uploadtime").Nullable().Comment("上传完成时间")
		t.String("storage", 100).Default("local").Comment("存储位置：local（首期仅本地）")
		t.String("sha1", 40).Default("").Comment("文件内容 SHA-1（去重/命名）")
		t.Index("sha1").Name("idx_attachment_sha1")
		t.Index("admin_id").Name("idx_attachment_admin_id")
		t.Index("category").Name("idx_attachment_category")
		t.Comment("附件表：上传文件元数据、分类、存储位置与内容指纹")
	})
	createIndex(b, "idx_attachment_createtime", "attachment", `"createtime" DESC`)
	return nil
}

func (MigrationCreateAttachment) Down(b *schema.Builder) error {
	b.DropTable("attachment")
	return nil
}
