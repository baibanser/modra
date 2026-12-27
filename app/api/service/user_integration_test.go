//go:build integration

package service_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/modra/app/api/settings"
	"github.com/baibanser/modra/app/common/password"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	cachememory "github.com/baibanser/risego/v2/cache/memory"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
)

var apiUserTables = []string{
	"admin", "admin_log", "area", "attachment", "auth_group", "auth_group_access", "auth_rule",
	"category", "config", "users", "user_group", "user_money_log", "user_rule", "user_score_log",
	"cms_model", "cms_fields", "cms_channel", "cms_channel_admin", "cms_archives",
	"cms_tag", "cms_taggable", "cms_special", "cms_page", "cms_block", "cms_config",
	"cms_comment", "cms_autolink", "cms_search_log", "cms_spider_log",
	"cms_diyform", "cms_collection", "cms_order", "cms_message", "cms_friendlink", "cms_navigation", "rise_migrations",
}

func newAPIUserEnv(t *testing.T) (*database.DB, *service.UserService, *password.Manager) {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过 API 会员集成测试")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, database.Options{DSN: dsn})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	db := database.New(pool)
	t.Cleanup(db.Close)
	for _, name := range apiUserTables {
		if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS "`+name+`" CASCADE`); err != nil {
			t.Fatalf("清理表 %s 失败: %v", name, err)
		}
	}
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	secret := []byte("api-user-integration-secret-0123456789")
	pw := password.Test(secret)
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Admin@123456", HashPassword: pw.Hash}); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	cfg := settings.Config{
		TokenTTL:       time.Hour,
		DefaultGroupID: 1,
		Login: settings.LoginConfig{
			FailureRetry: true, MaxFailure: 3, LockHours: 24, RateAccount: 100, RateIP: 100,
		},
		Register: settings.RegisterConfig{RateIP: 100},
	}.WithDefaults()
	tokens := cservice.NewUserTokenService(pw, cachememory.New(), secret, cfg.TokenTTL)
	return db, service.NewUserService(db, pw, cfg, tokens, nil), pw
}

func sp(s string) *string { return &s }
func ip(v int) *int       { return &v }

func TestAPIUserRegisterLoginProfilePassword(t *testing.T) {
	ctx := context.Background()
	db, users, pw := newAPIUserEnv(t)

	// ---- 注册校验 ----
	for _, tc := range []service.RegisterInput{
		{Username: "ab", Password: "Secret123", Email: "ab@example.com"},
		{Username: "alice", Password: "123", Email: "alice@example.com"},
		{Username: "alice", Password: "Secret123", PasswordConfirm: "Other123", Email: "alice@example.com"},
		{Username: "alice", Password: "Secret123", Email: "bad-email"},
		{Username: "alice", Password: "Secret123", Email: "alice@example.com", Mobile: "12345"},
		{Username: "admin", Password: "Secret123", Email: "alice@example.com"},
		{Username: "alice", Password: "Secret123", Email: "admin@163.com"},
		{Username: "alice", Password: "Secret123", Email: "alice@example.com", Mobile: "13000000000"},
	} {
		if _, err := users.Register(ctx, tc); err == nil {
			t.Fatalf("非法注册应失败: %+v", tc)
		}
	}

	profile, err := users.Register(ctx, service.RegisterInput{
		Username: "alice", Password: "Secret123", PasswordConfirm: "Secret123",
		Email: "Alice@Example.com", Mobile: "13800138000", Nickname: "", IP: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if profile.ID <= 1 || profile.Username != "alice" || profile.Nickname != "alice" || profile.GroupID != 1 || profile.GroupName != "默认组" {
		t.Fatalf("注册结果异常: %+v", profile)
	}
	if profile.Email != "Alice@Example.com" || profile.Mobile != "13800138000" || profile.Money != "0.00" || profile.JoinTime == nil {
		t.Fatalf("注册资料异常: %+v", profile)
	}
	rows, err := db.QueryRaw(ctx, `SELECT "password","status","joinip","loginfailure" FROM "users" WHERE "id"=$1`, profile.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("读取注册会员失败: %v rows=%v", err, rows)
	}
	hash := rows[0]["password"].(string)
	if !pw.Verify(hash, "Secret123") || pw.Verify(hash, "wrong") {
		t.Fatal("注册密码哈希不正确")
	}
	if rows[0]["status"] != "normal" || rows[0]["joinip"] != "127.0.0.1" || fmt.Sprint(rows[0]["loginfailure"]) != "0" {
		t.Fatalf("注册字段异常: %+v", rows[0])
	}

	// 重复注册（大小写不敏感 / 手机号 / 邮箱）
	for _, tc := range []service.RegisterInput{
		{Username: "ALICE", Password: "Secret123", Email: "other@example.com"},
		{Username: "alice2", Password: "Secret123", Email: "alice@example.com"},
		{Username: "alice3", Password: "Secret123", Email: "other2@example.com", Mobile: "13800138000"},
	} {
		if _, err := users.Register(ctx, tc); err == nil || !strings.Contains(err.Error(), "已存在") {
			t.Fatalf("重复注册应被拒绝: %+v err=%v", tc, err)
		}
	}

	// 可注册无手机号会员（mobile 部分唯一索引不冲突）
	bob, err := users.Register(ctx, service.RegisterInput{
		Username: "bob", Password: "BobSecret1", Email: "bob@example.com", IP: "127.0.0.2",
	})
	if err != nil {
		t.Fatalf("无手机号注册失败: %v", err)
	}
	carol, err := users.Register(ctx, service.RegisterInput{
		Username: "carol", Password: "CarolSecret1", Email: "carol@example.com", Nickname: "Carol",
	})
	if err != nil {
		t.Fatalf("第二个无手机号注册失败: %v", err)
	}
	if bob.Mobile != "" || carol.Nickname != "Carol" {
		t.Fatalf("注册资料异常: bob=%+v carol=%+v", bob, carol)
	}

	// ---- 唯一性检查 ----
	if ok, err := users.CheckAvailable(ctx, "username", "alice"); err != nil || ok {
		t.Fatalf("已存在用户名应不可用: ok=%v err=%v", ok, err)
	}
	if ok, err := users.CheckAvailable(ctx, "username", "newbie"); err != nil || !ok {
		t.Fatalf("新用户名应可用: ok=%v err=%v", ok, err)
	}
	if ok, err := users.CheckAvailable(ctx, "email", "ALICE@example.com"); err != nil || ok {
		t.Fatalf("已存在邮箱应不可用: ok=%v err=%v", ok, err)
	}
	if ok, err := users.CheckAvailable(ctx, "mobile", "13800138000"); err != nil || ok {
		t.Fatalf("已存在手机号应不可用: ok=%v err=%v", ok, err)
	}
	if ok, err := users.CheckAvailable(ctx, "mobile", "13900139000"); err != nil || !ok {
		t.Fatalf("新手机号应可用: ok=%v err=%v", ok, err)
	}
	if _, err := users.CheckAvailable(ctx, "nickname", "x"); err == nil {
		t.Fatal("非法检查字段应失败")
	}

	// ---- 登录 ----
	if _, err := users.Login(ctx, service.LoginInput{Account: "alice", Password: "wrong", IP: "10.0.0.1"}); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("错误密码登录应失败: %v", err)
	}
	rows, _ = db.QueryRaw(ctx, `SELECT "loginfailure" FROM "users" WHERE "id"=$1`, profile.ID)
	if fmt.Sprint(rows[0]["loginfailure"]) != "1" {
		t.Fatalf("登录失败次数未累加: %+v", rows[0])
	}
	if _, err := users.Login(ctx, service.LoginInput{Account: "nobody", Password: "whatever"}); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("不存在账号应返回统一文案: %v", err)
	}
	loginRes, err := users.Login(ctx, service.LoginInput{Account: "ALICE@example.com", Password: "Secret123", IP: "10.0.0.1"})
	if err != nil {
		t.Fatalf("邮箱大小写不敏感登录失败: %v", err)
	}
	if loginRes.Token == "" || loginRes.TokenType != "Bearer" || loginRes.ExpiresIn != 3600 || loginRes.User.Username != "alice" {
		t.Fatalf("登录结果异常: %+v", loginRes)
	}
	rows, _ = db.QueryRaw(ctx, `SELECT "loginfailure","logintime","loginip","successions" FROM "users" WHERE "id"=$1`, profile.ID)
	if fmt.Sprint(rows[0]["loginfailure"]) != "0" || rows[0]["logintime"] == nil || rows[0]["loginip"] != "10.0.0.1" {
		t.Fatalf("登录统计未更新: %+v", rows[0])
	}
	// 手机号登录
	if _, err := users.Login(ctx, service.LoginInput{Account: "13800138000", Password: "Secret123", IP: "10.0.0.2"}); err != nil {
		t.Fatalf("手机号登录失败: %v", err)
	}

	// ---- Token 鉴权 ----
	ident, err := users.Authenticate(ctx, loginRes.Token)
	if err != nil || ident.User.ID != profile.ID || ident.Token.JTI == "" {
		t.Fatalf("Token 鉴权失败: ident=%+v err=%v", ident, err)
	}
	if _, err := users.Authenticate(ctx, loginRes.Token+"tampered"); err == nil {
		t.Fatal("篡改 Token 应鉴权失败")
	}

	// ---- 会员中心 / 资料 ----
	center, err := users.Center(ctx, ident)
	if err != nil {
		t.Fatalf("会员中心失败: %v", err)
	}
	rules, _ := center["rules"].([]string)
	if len(rules) != 12 || !containsString(rules, "api/user/login") {
		t.Fatalf("会员权限规则异常: %v", center["rules"])
	}
	if got, err := users.Profile(ctx, ident); err != nil || got.ID != profile.ID {
		t.Fatalf("获取资料失败: %+v err=%v", got, err)
	}
	if _, err := users.UpdateProfile(ctx, ident, service.ProfileUpdateInput{Email: sp("admin@163.com")}); err == nil || !strings.Contains(err.Error(), "邮箱已存在") {
		t.Fatalf("邮箱冲突应被拒绝: %v", err)
	}
	if _, err := users.UpdateProfile(ctx, ident, service.ProfileUpdateInput{Birthday: sp("bad-date")}); err == nil {
		t.Fatal("非法生日应被拒绝")
	}
	if _, err := users.UpdateProfile(ctx, ident, service.ProfileUpdateInput{Birthday: sp("2999-01-01")}); err == nil {
		t.Fatal("未来生日应被拒绝")
	}
	updated, err := users.UpdateProfile(ctx, ident, service.ProfileUpdateInput{
		Nickname: sp("Alice2"), Email: sp("alice2@example.com"), Mobile: sp(""), Avatar: sp("/avatar.png"),
		Gender: ip(2), Birthday: sp("1995-05-20"), Bio: sp("hello"),
	})
	if err != nil {
		t.Fatalf("更新资料失败: %v", err)
	}
	if updated.Nickname != "Alice2" || updated.Email != "alice2@example.com" || updated.Mobile != "" ||
		updated.Avatar != "/avatar.png" || updated.Gender != 2 || updated.Birthday != "1995-05-20" || updated.Bio != "hello" {
		t.Fatalf("更新后资料异常: %+v", updated)
	}

	// ---- 修改密码 ----
	if _, err := users.ChangePassword(ctx, ident, service.ChangePasswordInput{OldPassword: "wrong", NewPassword: "NewSecret456", ConfirmPassword: "NewSecret456"}); err == nil || !strings.Contains(err.Error(), "原密码错误") {
		t.Fatalf("原密码错误应拒绝: %v", err)
	}
	if _, err := users.ChangePassword(ctx, ident, service.ChangePasswordInput{OldPassword: "Secret123", NewPassword: "NewSecret456", ConfirmPassword: "Other789"}); err == nil {
		t.Fatal("确认密码不一致应拒绝")
	}
	if _, err := users.ChangePassword(ctx, ident, service.ChangePasswordInput{OldPassword: "Secret123", NewPassword: "Secret123"}); err == nil {
		t.Fatal("新旧密码相同应拒绝")
	}
	changed, err := users.ChangePassword(ctx, ident, service.ChangePasswordInput{OldPassword: "Secret123", NewPassword: "NewSecret456", ConfirmPassword: "NewSecret456"})
	if err != nil {
		t.Fatalf("修改密码失败: %v", err)
	}
	if changed.Token == "" || changed.Token == loginRes.Token {
		t.Fatalf("改密后应返回新 Token: %+v", changed)
	}
	if _, err := users.Authenticate(ctx, loginRes.Token); err == nil {
		t.Fatal("改密后旧 Token 应失效")
	}
	ident2, err := users.Authenticate(ctx, changed.Token)
	if err != nil {
		t.Fatalf("改密后新 Token 应有效: %v", err)
	}
	if _, err := users.Login(ctx, service.LoginInput{Account: "alice", Password: "Secret123"}); err == nil {
		t.Fatal("旧密码登录应失败")
	}
	if _, err := users.Login(ctx, service.LoginInput{Account: "alice", Password: "NewSecret456"}); err != nil {
		t.Fatalf("新密码登录应成功: %v", err)
	}
	// 登录与会话无关：新密码重新登录得到另一枚有效 Token
	verification, _ := db.QueryRaw(ctx, `SELECT "password" FROM "users" WHERE "id"=$1`, profile.ID)
	if !pw.Verify(verification[0]["password"].(string), "NewSecret456") {
		t.Fatal("新密码哈希未写入数据库")
	}

	// ---- 刷新 Token ----
	refreshed, err := users.Refresh(ctx, ident2)
	if err != nil || refreshed.Token == "" || refreshed.Token == changed.Token {
		t.Fatalf("刷新 Token 失败: %+v err=%v", refreshed, err)
	}
	if _, err := users.Authenticate(ctx, changed.Token); err == nil {
		t.Fatal("刷新后旧 Token 应吊销")
	}
	ident3, err := users.Authenticate(ctx, refreshed.Token)
	if err != nil {
		t.Fatalf("刷新后新 Token 应有效: %v", err)
	}

	// ---- 退出登录 ----
	if err := users.Logout(ctx, ident3); err != nil {
		t.Fatalf("退出登录失败: %v", err)
	}
	if _, err := users.Authenticate(ctx, refreshed.Token); err == nil {
		t.Fatal("退出后 Token 应失效")
	}
	if err := users.Logout(ctx, nil); err == nil {
		t.Fatal("无身份退出应失败")
	}

	// ---- 禁用账号 ----
	bobLogin, err := users.Login(ctx, service.LoginInput{Account: "bob", Password: "BobSecret1", IP: "10.0.0.3"})
	if err != nil {
		t.Fatalf("bob 登录失败: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE "users" SET "status"='hidden' WHERE "id"=$1`, bob.ID); err != nil {
		t.Fatalf("禁用 bob 失败: %v", err)
	}
	if _, err := users.Login(ctx, service.LoginInput{Account: "bob", Password: "BobSecret1"}); err == nil || !strings.Contains(err.Error(), "已被禁用") {
		t.Fatalf("禁用账号登录应失败: %v", err)
	}
	if _, err := users.Authenticate(ctx, bobLogin.Token); err == nil || !strings.Contains(err.Error(), "已被禁用") {
		t.Fatalf("禁用账号旧 Token 应失效: %v", err)
	}

	// ---- 连续失败锁定 ----
	for i := 0; i < 3; i++ {
		if _, err := users.Login(ctx, service.LoginInput{Account: "carol", Password: "wrong-pass"}); err == nil {
			t.Fatalf("第 %d 次错误密码应失败", i+1)
		}
	}
	if _, err := users.Login(ctx, service.LoginInput{Account: "carol", Password: "CarolSecret1"}); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("连续失败达到上限后应返回统一失败文案: %v", err)
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
