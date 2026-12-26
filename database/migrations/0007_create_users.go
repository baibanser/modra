package migrations

import "github.com/baibanser/risego/v2/schema"

// MigrationCreateUsers 创建会员域五表：users、user_group、user_rule、user_money_log、user_score_log。
// users/level、gender、birthday 与 user_rule.ismenu 涉及 SMALLINT/DATE，
// 这两张表使用完整 raw DDL；其余三表使用 schema.Builder。
type MigrationCreateUsers struct{}

func (MigrationCreateUsers) Name() string { return "0007_create_users" }

func (MigrationCreateUsers) Up(b *schema.Builder) error {
	// ---- users（含 SMALLINT / DATE 列）----
	b.Raw(`CREATE TABLE "users" (
		"id" BIGSERIAL PRIMARY KEY,
		"group_id" BIGINT NOT NULL DEFAULT 0,
		"username" VARCHAR(32) DEFAULT '',
		"nickname" VARCHAR(50) DEFAULT '',
		"password" VARCHAR(255) DEFAULT '',
		"email" VARCHAR(100) DEFAULT '',
		"mobile" VARCHAR(11) DEFAULT '',
		"avatar" VARCHAR(255) DEFAULT '',
		"level" SMALLINT NOT NULL DEFAULT 0,
		"gender" SMALLINT NOT NULL DEFAULT 0,
		"birthday" DATE,
		"bio" VARCHAR(100) DEFAULT '',
		"money" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
		"score" INTEGER NOT NULL DEFAULT 0,
		"successions" INTEGER NOT NULL DEFAULT 1,
		"maxsuccessions" INTEGER NOT NULL DEFAULT 1,
		"prevtime" TIMESTAMPTZ,
		"logintime" TIMESTAMPTZ,
		"loginip" VARCHAR(50) DEFAULT '',
		"loginfailure" SMALLINT NOT NULL DEFAULT 0,
		"loginfailuretime" TIMESTAMPTZ,
		"joinip" VARCHAR(50) DEFAULT '',
		"jointime" TIMESTAMPTZ,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"status" VARCHAR(30) NOT NULL DEFAULT 'normal',
		"verification" VARCHAR(255) DEFAULT '',
		CONSTRAINT "users_status_check" CHECK ("status" IN ('normal', 'hidden'))
	)`)
	createIndex(b, "idx_users_username", "users", `"username"`)
	createIndex(b, "idx_users_email", "users", `"email"`)
	createIndex(b, "idx_users_mobile", "users", `"mobile"`)
	createIndex(b, "idx_user_group_id", "users", `"group_id"`)
	commentTable(b, "users", "会员表：会员账号、资料、余额、积分、登录统计与状态")
	commentColumns(b, "users",
		[2]string{"id", "会员 ID"},
		[2]string{"group_id", "组别 ID（user_group.id）"},
		[2]string{"username", "用户名"},
		[2]string{"nickname", "昵称"},
		[2]string{"password", "密码：Argon2id PHC 串（无盐列）"},
		[2]string{"email", "电子邮箱"},
		[2]string{"mobile", "手机号"},
		[2]string{"avatar", "头像"},
		[2]string{"level", "等级"},
		[2]string{"gender", "性别：0 保密 / 1 男 / 2 女"},
		[2]string{"birthday", "生日"},
		[2]string{"bio", "格言/签名"},
		[2]string{"money", "余额（元）"},
		[2]string{"score", "积分"},
		[2]string{"successions", "连续登录天数"},
		[2]string{"maxsuccessions", "最大连续登录天数"},
		[2]string{"prevtime", "上次登录时间"},
		[2]string{"logintime", "本次登录时间"},
		[2]string{"loginip", "登录 IP"},
		[2]string{"loginfailure", "连续登录失败次数"},
		[2]string{"loginfailuretime", "最后登录失败时间"},
		[2]string{"joinip", "注册 IP"},
		[2]string{"jointime", "注册时间"},
		[2]string{"createtime", "创建时间"},
		[2]string{"updatetime", "更新时间"},
		[2]string{"status", "状态：normal 正常 / hidden 禁用"},
		[2]string{"verification", "验证信息（预留）"},
	)

	// ---- user_group ----
	b.Create("user_group", func(t *schema.Table) {
		t.BigIncrements("id").Comment("会员组 ID")
		t.String("name", 50).Default("").Comment("组名")
		t.Text("rules").Nullable().Comment("权限节点 ID 集合（逗号分隔）")
		t.TimestampTZ("createtime").Nullable().Comment("添加时间")
		t.TimestampTZ("updatetime").Nullable().Comment("更新时间")
		t.String("status", 10).Default("normal").Comment("状态：normal 正常 / hidden 隐藏")
		t.Check("status IN ('normal', 'hidden')")
		t.Comment("会员组表：前台会员分组与权限节点集合")
	})

	// ---- user_rule（含 SMALLINT 列 ismenu）----
	b.Raw(`CREATE TABLE "user_rule" (
		"id" BIGSERIAL PRIMARY KEY,
		"pid" BIGINT,
		"name" VARCHAR(50),
		"title" VARCHAR(50) DEFAULT '',
		"remark" VARCHAR(100),
		"ismenu" SMALLINT,
		"createtime" TIMESTAMPTZ,
		"updatetime" TIMESTAMPTZ,
		"weigh" INTEGER DEFAULT 0,
		"status" VARCHAR(10) NOT NULL DEFAULT 'normal',
		CONSTRAINT "user_rule_status_check" CHECK ("status" IN ('normal', 'hidden'))
	)`)
	createIndex(b, "idx_user_rule_pid", "user_rule", `"pid"`)
	commentTable(b, "user_rule", "会员规则表：前台会员权限规则树")
	commentColumns(b, "user_rule",
		[2]string{"id", "规则 ID"},
		[2]string{"pid", "父级 ID"},
		[2]string{"name", "规则名称/路径（如 index/user/login）"},
		[2]string{"title", "标题"},
		[2]string{"remark", "备注"},
		[2]string{"ismenu", "是否菜单：1 是 / 0 否"},
		[2]string{"createtime", "创建时间"},
		[2]string{"updatetime", "更新时间"},
		[2]string{"weigh", "权重"},
		[2]string{"status", "状态：normal 正常 / hidden 隐藏"},
	)

	// ---- user_money_log ----
	b.Create("user_money_log", func(t *schema.Table) {
		t.BigIncrements("id").Comment("流水 ID")
		t.BigInteger("user_id").Default(0).Comment("会员 ID")
		t.Decimal("money", 10, 2).Default("0.00").Comment("变更金额（正数增加，负数减少）")
		t.Decimal("before", 10, 2).Default("0.00").Comment("变更前余额")
		t.Decimal("after", 10, 2).Default("0.00").Comment("变更后余额")
		t.String("memo", 255).Default("").Comment("备注/原因")
		t.TimestampTZ("createtime").Nullable().Comment("创建时间")
		t.Comment("会员余额变动表：余额变更流水（before + money = after 由 service 断言）")
	})
	createIndex(b, "idx_user_money_log_user_id", "user_money_log", `"user_id", "createtime" DESC`)

	// ---- user_score_log ----
	b.Create("user_score_log", func(t *schema.Table) {
		t.BigIncrements("id").Comment("流水 ID")
		t.BigInteger("user_id").Default(0).Comment("会员 ID")
		t.Integer("score").Default(0).Comment("变更积分（可负）")
		t.Integer("before").Default(0).Comment("变更前积分")
		t.Integer("after").Default(0).Comment("变更后积分")
		t.String("memo", 255).Default("").Comment("备注")
		t.TimestampTZ("createtime").Nullable().Comment("创建时间")
		t.Comment("会员积分变动表：积分变更流水（与 users.score 更新同事务）")
	})
	createIndex(b, "idx_user_score_log_user_id", "user_score_log", `"user_id", "createtime" DESC`)
	return nil
}

func (MigrationCreateUsers) Down(b *schema.Builder) error {
	b.DropTable("user_score_log")
	b.DropTable("user_money_log")
	b.DropTable("user_rule")
	b.DropTable("user_group")
	b.DropTable("users")
	return nil
}
