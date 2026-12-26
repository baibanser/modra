package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateAdminAuth 创建权限域四表：admin、auth_group、auth_group_access、auth_rule。
// admin.loginfailure 与 auth_rule.ismenu 为 SMALLINT，schema.Table 无对应助手，因此这两张表使用
// 完整 raw DDL；其余两表使用 schema.Builder。
type MigrationCreateAdminAuth struct{}

func (MigrationCreateAdminAuth) Name() string { return "0001_create_admin_auth" }

func (MigrationCreateAdminAuth) Up(b *schema.Builder) error {
	// ---- admin（含 SMALLINT 列 loginfailure）----
	b.Raw(`CREATE TABLE "admin" (
		"id" BIGSERIAL PRIMARY KEY,
		"username" VARCHAR(20) DEFAULT '',
		"nickname" VARCHAR(50) DEFAULT '',
		"password" VARCHAR(255) DEFAULT '',
		"avatar" VARCHAR(255) DEFAULT '',
		"email" VARCHAR(100) DEFAULT '',
		"mobile" VARCHAR(11) DEFAULT '',
		"loginfailure" SMALLINT NOT NULL DEFAULT 0,
		"logintime" TIMESTAMPTZ,
		"loginip" VARCHAR(50),
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"token" VARCHAR(59) DEFAULT '',
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "admin_status_check" CHECK ("status" IN ('normal', 'hidden'))
	)`)
	createLowerUniqueIndex(b, "admin_username_lower_key", "admin", "username")
	createIndex(b, "idx_admin_status", "admin", `"status"`)
	commentTable(b, "admin", "管理员表：后台管理员账号、登录状态与安全字段")
	commentColumns(b, "admin",
		[2]string{"id", "管理员 ID"},
		[2]string{"username", "用户名；长度 3–20；唯一索引为 lower(username)"},
		[2]string{"nickname", "昵称"},
		[2]string{"password", "密码：Argon2id PHC 串（crypt，不兼容旧 MD5，无盐列）"},
		[2]string{"avatar", "头像 URL"},
		[2]string{"email", "电子邮箱"},
		[2]string{"mobile", "手机号码"},
		[2]string{"loginfailure", "连续登录失败次数（≥10 且 24h 内锁定）"},
		[2]string{"logintime", "最近登录时间"},
		[2]string{"loginip", "最近登录 IP（loginip_check 校验）"},
		[2]string{"createtime", "创建时间"},
		[2]string{"updatetime", "更新时间（失败次数变更也刷新）"},
		[2]string{"token", "会话令牌（登录时随机生成；login_unique 校验）"},
		[2]string{"status", "状态：normal 正常 / hidden 禁用"},
	)

	// ---- auth_group ----
	b.Create("auth_group", func(t *schema.Table) {
		t.BigIncrements("id").Comment("组 ID")
		t.BigInteger("pid").Default(0).Comment("父组 ID（0 为顶级组）")
		t.String("name", 100).Default("").Comment("组名")
		t.Text("rules").Comment("规则 ID 集合：*（超级管理员）或逗号分隔 ID")
		t.TimestampTZ("createtime").Nullable().Comment("创建时间")
		t.TimestampTZ("updatetime").Nullable().Comment("更新时间")
		t.String("status", 30).Default("normal").Comment("状态：normal 正常 / hidden 禁用")
		t.Check("status IN ('normal', 'hidden')")
		t.Index("pid").Name("idx_auth_group_pid")
		t.Comment("角色组表：后台角色组（树形继承）及其权限规则集合")
	})

	// ---- auth_group_access ----
	b.Create("auth_group_access", func(t *schema.Table) {
		t.BigInteger("admin_id").Comment("管理员 ID（admin.id；原 uid 重命名）")
		t.BigInteger("group_id").Comment("角色组 ID（auth_group.id）")
		t.PrimaryKey("admin_id", "group_id")
		t.Index("group_id").Name("idx_auth_group_access_group_id")
		t.Comment("权限分组表：管理员与角色组的多对多关系（复合主键 admin_id, group_id）")
	})

	// ---- auth_rule（含 SMALLINT 列 ismenu）----
	b.Raw(`CREATE TABLE "auth_rule" (
		"id" BIGSERIAL PRIMARY KEY,
		"type" VARCHAR(10) NOT NULL DEFAULT 'file',
		"pid" BIGINT NOT NULL DEFAULT 0,
		"name" VARCHAR(100) DEFAULT '',
		"title" VARCHAR(50) DEFAULT '',
		"icon" VARCHAR(50) DEFAULT '',
		"url" VARCHAR(255) DEFAULT '',
		"condition" VARCHAR(255) DEFAULT '',
		"remark" VARCHAR(255) DEFAULT '',
		"ismenu" SMALLINT NOT NULL DEFAULT 0,
		"menutype" VARCHAR(20),
		"extend" VARCHAR(255) DEFAULT '',
		"py" VARCHAR(30) DEFAULT '',
		"pinyin" VARCHAR(100) DEFAULT '',
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"weigh" INTEGER NOT NULL DEFAULT 0,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		CONSTRAINT "auth_rule_type_check" CHECK ("type" IN ('menu', 'file')),
		CONSTRAINT "auth_rule_menutype_check" CHECK ("menutype" IS NULL OR "menutype" IN ('addtabs', 'blank', 'dialog', 'ajax')),
		CONSTRAINT "auth_rule_status_check" CHECK ("status" IN ('normal', 'hidden'))
	)`)
	createLowerUniqueIndex(b, "auth_rule_name_lower_key", "auth_rule", "name")
	createIndex(b, "idx_auth_rule_pid", "auth_rule", `"pid"`)
	createIndex(b, "idx_auth_rule_weigh", "auth_rule", `"weigh"`)
	createIndex(b, "idx_auth_rule_ismenu_status", "auth_rule", `"ismenu", "status"`)
	commentTable(b, "auth_rule", "权限规则表：菜单 + 权限节点树（name 同时是鉴权路径）")
	commentColumns(b, "auth_rule",
		[2]string{"id", "规则 ID"},
		[2]string{"type", "类型：menu 菜单 / file 权限节点"},
		[2]string{"pid", "父级 ID（0 为顶级）"},
		[2]string{"name", "规则名称/鉴权路径（唯一，lower(name)）"},
		[2]string{"title", "标题（菜单显示名）"},
		[2]string{"icon", "图标类名（如 fa fa-dashboard）"},
		[2]string{"url", "规则 URL（一般留空，由 name 推导）"},
		[2]string{"condition", "条件表达式（保留字段，首期不求值）"},
		[2]string{"remark", "备注/提示"},
		[2]string{"ismenu", "是否菜单：1 是 / 0 否"},
		[2]string{"menutype", "菜单打开方式：addtabs/blank/dialog/ajax；NULL 等价 addtabs"},
		[2]string{"extend", "扩展属性（如 badge=hot）"},
		[2]string{"py", "拼音首字母（菜单搜索）"},
		[2]string{"pinyin", "拼音全拼（菜单搜索）"},
		[2]string{"createtime", "创建时间"},
		[2]string{"updatetime", "更新时间"},
		[2]string{"weigh", "权重（降序排序；拖拽排序字段）"},
		[2]string{"status", "状态：normal 正常 / hidden 隐藏"},
	)
	return nil
}

func (MigrationCreateAdminAuth) Down(b *schema.Builder) error {
	b.DropTable("auth_rule")
	b.DropTable("auth_group_access")
	b.DropTable("auth_group")
	b.DropTable("admin")
	return nil
}
