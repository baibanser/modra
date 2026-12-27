//go:build integration

package service_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/admin/settings"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
	"github.com/baibanser/risego/v2/session"
	"github.com/baibanser/risego/v2/session/memory"
)

var authTables = []string{
	"admin", "admin_log", "area", "attachment", "auth_group", "auth_group_access", "auth_rule",
	"category", "config", "users", "user_group", "user_money_log", "user_rule", "user_score_log",
	"cms_model", "cms_fields", "cms_channel", "cms_channel_admin", "cms_archives",
	"cms_tag", "cms_taggable", "cms_special", "cms_page", "cms_block", "cms_config",
	"cms_comment", "cms_autolink", "cms_search_log", "cms_spider_log",
	"cms_diyform", "cms_collection", "cms_order", "cms_message", "cms_friendlink", "cms_navigation",
	"rise_migrations",
}

func newAuthEnv(t *testing.T, maxFailure int) (*database.DB, *service.AuthService) {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过认证集成测试")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, database.Options{DSN: dsn})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	db := database.New(pool)
	t.Cleanup(db.Close)
	for _, name := range authTables {
		if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS "`+name+`" CASCADE`); err != nil {
			t.Fatalf("清理表 %s 失败: %v", name, err)
		}
	}
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	pw := password.Test([]byte("auth-test-secret-0123456789abcdef"))
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Admin@123456", HashPassword: pw.Hash}); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	cfg := settings.Config{
		SessionCookieName: "fastadmin_session", SessionIdleTimeout: 30 * time.Minute,
		SessionAbsoluteTimeout: 24 * time.Hour, SessionInsecure: true,
		Login: settings.LoginConfig{FailureRetry: true, IPCheck: true, KeepHours: 24, MaxFailure: maxFailure},
	}.WithDefaults()
	return db, service.NewAuthService(db, cfg, pw, nil)
}

func newSession(t *testing.T) *session.Session {
	t.Helper()
	s, err := session.Load(context.Background(), memory.New(), session.Config{
		CookieName: "fastadmin_session", Secure: false, AllowInsecure: true, SameSite: "Lax",
	}, "", time.Now().UTC())
	if err != nil {
		t.Fatalf("创建测试会话失败: %v", err)
	}
	return s
}

func TestLoginSuccessAndVerifySession(t *testing.T) {
	ctx := context.Background()
	db, auth := newAuthEnv(t, 10)
	sess := newSession(t)
	out, err := auth.Login(ctx, service.LoginInput{Username: "admin", Password: "Admin@123456", IP: "127.0.0.1", UserAgent: "test", Session: sess})
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	if out.Admin.ID != 1 || out.Admin.Token == "" {
		t.Fatalf("登录结果异常: %+v", out.Admin)
	}
	if sess.GetInt64(service.SessionAdminID) != 1 || sess.GetString(service.SessionSafe) == "" {
		t.Fatal("登录后会话未写入 admin_id/safecode")
	}
	admin, ok := auth.VerifySession(ctx, 1, sess.GetString(service.SessionToken), sess.GetString(service.SessionSafe), "127.0.0.1")
	if !ok || admin == nil {
		t.Fatal("合法会话校验失败")
	}
	if _, ok := auth.VerifySession(ctx, 1, "wrong-token", sess.GetString(service.SessionSafe), "127.0.0.1"); ok {
		// unique=false 时 token 不参与校验；IP 校验必须生效
		t.Log("unique=false 时 token 不参与校验（符合默认配置）")
	}
	if _, ok := auth.VerifySession(ctx, 1, sess.GetString(service.SessionToken), sess.GetString(service.SessionSafe), "10.0.0.9"); ok {
		t.Fatal("登录 IP 变化后会话仍有效")
	}
	if _, ok := auth.VerifySession(ctx, 1, sess.GetString(service.SessionToken), "bad-safecode", "127.0.0.1"); ok {
		t.Fatal("safecode 不匹配仍有效")
	}
	// 登录日志已写入
	rows, _ := db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM "admin_log" WHERE "title"='登录' AND "admin_id"=1`)
	if fmt.Sprint(rows[0]["n"]) != "1" {
		t.Fatalf("登录日志数量 = %v", rows[0]["n"])
	}
	// 用户名大小写不敏感
	if _, err := auth.Login(ctx, service.LoginInput{Username: "ADMIN", Password: "Admin@123456", IP: "127.0.0.1", Session: newSession(t)}); err != nil {
		t.Fatalf("大写用户名登录失败: %v", err)
	}
}

func TestLoginFailureAndLock(t *testing.T) {
	ctx := context.Background()
	_, auth := newAuthEnv(t, 3)
	sess := newSession(t)
	for i := 1; i <= 3; i++ {
		_, err := auth.Login(ctx, service.LoginInput{Username: "admin", Password: "wrong-pass", IP: "127.0.0.1", Session: sess})
		if err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
			t.Fatalf("第 %d 次错误密码应返回统一失败文案，得到 %v", i, err)
		}
	}
	_, err := auth.Login(ctx, service.LoginInput{Username: "admin", Password: "Admin@123456", IP: "127.0.0.1", Session: sess})
	if err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("连续失败达到上限后应返回统一失败文案，得到 %v", err)
	}
	_, err = auth.Login(ctx, service.LoginInput{Username: "nobody", Password: "whatever", IP: "127.0.0.1", Session: sess})
	if err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("不存在账号应返回统一文案，得到 %v", err)
	}
}

func TestKeepLoginAndLogout(t *testing.T) {
	ctx := context.Background()
	db, auth := newAuthEnv(t, 10)
	sess := newSession(t)
	out, err := auth.Login(ctx, service.LoginInput{Username: "admin", Password: "Admin@123456", KeepLogin: true, IP: "127.0.0.1", Session: sess})
	if err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	if out.KeepLoginValue == "" || out.KeepLoginTTL != 24*time.Hour {
		t.Fatalf("keeplogin 结果异常: %q / %v", out.KeepLoginValue, out.KeepLoginTTL)
	}
	// 新匿名会话用 keeplogin Cookie 自动登录
	sess2 := newSession(t)
	admin, err := auth.TryKeepLogin(ctx, sess2, out.KeepLoginValue, "127.0.0.1")
	if err != nil || admin == nil || admin.ID != 1 {
		t.Fatalf("keeplogin 自动登录失败: admin=%v err=%v", admin, err)
	}
	// IP 变化不通过
	if a, _ := auth.TryKeepLogin(ctx, newSession(t), out.KeepLoginValue, "10.0.0.9"); a != nil {
		t.Fatal("keelogin 在 IP 变化后不应自动登录")
	}
	// 退出：清 token、销毁会话、keelogin 失效
	auth.Logout(ctx, out.Admin, sess2, "127.0.0.1", "test")
	rows, _ := db.QueryRaw(ctx, `SELECT COALESCE("token",'') AS t FROM "admin" WHERE "id"=1`)
	if fmt.Sprint(rows[0]["t"]) != "" {
		t.Fatalf("退出后 token 未清空: %v", rows[0]["t"])
	}
	if a, _ := auth.TryKeepLogin(ctx, newSession(t), out.KeepLoginValue, "127.0.0.1"); a != nil {
		t.Fatal("退出后旧 keeplogin Cookie 仍可自动登录")
	}
	// 退出所用会话被 Destroy（由 Session 中间件在响应保存阶段清除存储），
	// 其余设备会话在 login_unique=false 时与 FastAdmin 一样保持有效。
}
