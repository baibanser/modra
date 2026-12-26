//go:build integration

package service_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/app/common/query"
	cservice "github.com/baibanser/modra/app/common/service"
	"github.com/baibanser/modra/database/migrations"
	"github.com/baibanser/modra/database/seeders"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/migrate"
)

var memberTables = []string{
	"admin", "admin_log", "area", "attachment", "auth_group", "auth_group_access", "auth_rule",
	"category", "config", "users", "user_group", "user_money_log", "user_rule", "user_score_log",
	"cms_model", "cms_fields", "cms_channel", "cms_channel_admin", "cms_archives",
	"cms_tag", "cms_taggable", "cms_special", "cms_page", "cms_block", "cms_config",
	"cms_comment", "cms_autolink", "cms_search_log", "cms_spider_log",
	"cms_diyform", "cms_collection", "cms_order", "cms_message", "cms_friendlink", "cms_navigation", "rise_migrations",
}

func freshMemberDB(t *testing.T) *database.DB {
	t.Helper()
	dsn := os.Getenv("RISEGO_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("未设置 RISEGO_TEST_PG_DSN，跳过会员域集成测试")
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, database.Options{DSN: dsn})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	db := database.New(pool)
	t.Cleanup(db.Close)
	for _, name := range memberTables {
		if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS "`+name+`" CASCADE`); err != nil {
			t.Fatalf("清理表 %s 失败: %v", name, err)
		}
	}
	if err := migrate.NewRunner(db, nil).Migrate(ctx, migrations.All()); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	pw := password.Test([]byte("member-test-secret-0123456789abcd"))
	if _, err := seeders.Run(ctx, db, seeders.Options{AdminPassword: "Admin@123456", HashPassword: pw.Hash}); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	return db
}

func TestMemberDomainServices(t *testing.T) {
	ctx := context.Background()
	db := freshMemberDB(t)
	pw := password.Test([]byte("member-test-secret-0123456789abcd"))
	users := cservice.NewUserService(db, pw)
	groups := cservice.NewUserGroupService(db)
	rules := cservice.NewUserRuleService(db)

	// ---- 列表 / 编辑 ----
	params := query.Params{FilterRaw: `{"status":"normal"}`, OpRaw: `{"status":"="}`, Search: "admin", Limit: 10}
	list, err := users.List(ctx, params)
	if err != nil || list.Total != 1 || len(list.Rows) != 1 {
		t.Fatalf("会员列表异常: %+v err=%v", list, err)
	}
	if list.Rows[0]["group_name"] != "默认组" || list.Rows[0]["money"] != "0.00" {
		t.Fatalf("会员行字段异常: %+v", list.Rows[0])
	}
	row, glist, err := users.EditGet(ctx, 1)
	if err != nil || row["username"] != "admin" || len(glist) != 1 || row["birthday"] != "2017-04-08" {
		t.Fatalf("会员编辑数据异常: row=%+v groups=%v err=%v", row, glist, err)
	}
	input := cservice.UserEditInput{
		GroupID: 1, Username: "admin", Nickname: "管理员", Email: "admin@163.com", Mobile: "13000000000",
		Password: "User@1234", Avatar: "/assets/img/avatar.png", Level: 2, Gender: 1, Birthday: "2000-01-02",
		Bio: "签名", Money: "12.50", Score: 10, Successions: 1, MaxSuccessions: 1, PrevTime: "", LoginTime: "",
		LoginIP: "", LogFailure: 0, JoinIP: "", JoinTime: "", Status: "normal",
	}
	if err := users.EditSave(ctx, 1, input); err != nil {
		t.Fatalf("编辑会员失败: %v", err)
	}
	// 密码哈希 + 余额/积分日志自动补写
	var hash string
	rows, _ := db.QueryRaw(ctx, `SELECT "password","money"::text AS money,"score" FROM "users" WHERE "id"=1`)
	if len(rows) != 1 {
		t.Fatal("读取会员失败")
	}
	hash = rows[0]["password"].(string)
	if !pw.Verify(hash, "User@1234") || pw.Verify(hash, "Admin@123456") {
		t.Fatal("会员改密哈希未生效")
	}
	mlogs, _ := db.QueryRaw(ctx, `SELECT "money"::text AS m,"before"::text AS b,"after"::text AS a FROM "user_money_log" WHERE "user_id"=1`)
	if len(mlogs) != 1 || mlogs[0]["m"] != "12.50" || mlogs[0]["b"] != "0.00" || mlogs[0]["a"] != "12.50" {
		t.Fatalf("编辑余额未补写日志: %+v", mlogs)
	}
	slogs, _ := db.QueryRaw(ctx, `SELECT "score","before","after" FROM "user_score_log" WHERE "user_id"=1`)
	if len(slogs) != 1 || fmt.Sprint(slogs[0]["before"]) != "0" || fmt.Sprint(slogs[0]["after"]) != "10" {
		t.Fatalf("编辑积分未补写日志: %+v", slogs)
	}
	// 用户名唯一冲突（先插入第二个会员）
	if _, err := db.Exec(ctx, `INSERT INTO "users" ("group_id","username","nickname","email","status") VALUES (1,'bob','Bob','bob@example.com','normal')`); err != nil {
		t.Fatalf("插入第二个会员失败: %v", err)
	}
	dup := input
	dup.Username = "BOB"
	if err := users.EditSave(ctx, 1, dup); err == nil || !strings.Contains(err.Error(), "用户名已存在") {
		t.Fatalf("重名应被拒绝: %v", err)
	}
	dup = input
	dup.Mobile = "13000000000"
	dup.Email = "Bob@Example.com"
	if err := users.EditSave(ctx, 1, dup); err == nil || !strings.Contains(err.Error(), "邮箱已存在") {
		t.Fatalf("邮箱重名应被拒绝: %v", err)
	}

	// ---- 调整：正负、超额、零值 ----
	res, err := users.Adjust(ctx, cservice.AdjustInput{UserID: 1, MoneyDelta: "10.50", ScoreDelta: 5, Memo: "活动奖励"})
	if err != nil || res.Money != "23.00" || res.Score != 15 {
		t.Fatalf("调整失败: %+v err=%v", res, err)
	}
	if _, err := users.Adjust(ctx, cservice.AdjustInput{UserID: 1, MoneyDelta: "-100", Memo: "超额"}); err == nil || !strings.Contains(err.Error(), "不能为负数") {
		t.Fatalf("超额扣款应被拒绝: %v", err)
	}
	if _, err := users.Adjust(ctx, cservice.AdjustInput{UserID: 1, ScoreDelta: -100}); err == nil || !strings.Contains(err.Error(), "不能为负数") {
		t.Fatalf("积分扣减为负应被拒绝: %v", err)
	}
	if _, err := users.Adjust(ctx, cservice.AdjustInput{UserID: 1}); err == nil {
		t.Fatal("零调整应被拒绝")
	}
	// 拒绝后余额/积分应保持不变
	rows, _ = db.QueryRaw(ctx, `SELECT "money"::text AS money,"score" FROM "users" WHERE "id"=1`)
	if rows[0]["money"] != "23.00" || fmt.Sprint(rows[0]["score"]) != "15" {
		t.Fatalf("失败调整不应改动数据: %+v", rows[0])
	}
	// 并发两次 +1.00，不丢更新
	var wg sync.WaitGroup
	errsCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := users.Adjust(ctx, cservice.AdjustInput{UserID: 1, MoneyDelta: "1.00", Memo: "并发"})
			errsCh <- err
		}()
	}
	wg.Wait()
	close(errsCh)
	for err := range errsCh {
		if err != nil {
			t.Fatalf("并发调整失败: %v", err)
		}
	}
	rows, _ = db.QueryRaw(ctx, `SELECT "money"::text AS money FROM "users" WHERE "id"=1`)
	if rows[0]["money"] != "25.00" {
		t.Fatalf("并发调整结果应为 25.00，得到 %v", rows[0]["money"])
	}
	mlogs, _ = db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM "user_money_log" WHERE "user_id"=1`)
	if fmt.Sprint(mlogs[0]["n"]) != "4" { // 编辑 1 + 调整 1 + 并发 2
		t.Fatalf("余额日志数 = %v，期望 4", mlogs[0]["n"])
	}

	// ---- 批量状态 / 日志列表 / 删除保留日志 ----
	if n, err := users.Multi(ctx, []int64{2}, "hidden"); err != nil || n != 1 {
		t.Fatalf("批量更新会员失败: n=%d err=%v", n, err)
	}
	total, logs, err := users.MoneyLogList(ctx, query.Params{FilterRaw: `{"user_id":1}`, OpRaw: `{"user_id":"="}`, Limit: 10})
	if err != nil || total != 4 || len(logs) == 0 || logs[0]["username"] != "admin" {
		t.Fatalf("余额日志列表异常: total=%d logs=%v err=%v", total, logs, err)
	}
	_, slogsList, err := users.ScoreLogList(ctx, query.Params{FilterRaw: `{"user_id":1}`, OpRaw: `{"user_id":"="}`, Limit: 10})
	if err != nil || len(slogsList) != 2 {
		t.Fatalf("积分日志列表异常: %v err=%v", slogsList, err)
	}
	if n, err := users.Del(ctx, []int64{1}); err != nil || n != 1 {
		t.Fatalf("删除会员失败: n=%d err=%v", n, err)
	}
	total, _, _ = users.MoneyLogList(ctx, query.Params{FilterRaw: `{"user_id":1}`, OpRaw: `{"user_id":"="}`, Limit: 10})
	if total != 4 {
		t.Fatalf("删除会员后余额日志应保留历史，实际 %d", total)
	}

	// ---- 会员组 ----
	gid, err := groups.Add(ctx, cservice.UserGroupSaveInput{Name: "VIP", Rules: "1,2"})
	if err != nil {
		t.Fatalf("新增会员组失败: %v", err)
	}
	if _, err := groups.Add(ctx, cservice.UserGroupSaveInput{Name: "Bad", Rules: "999"}); err == nil {
		t.Fatal("不存在的规则 ID 应被拒绝")
	}
	if _, err := db.Exec(ctx, `UPDATE "users" SET "group_id"=$1 WHERE "username"='bob'`, gid); err != nil {
		t.Fatalf("分配会员组失败: %v", err)
	}
	if _, err := groups.Del(ctx, []int64{gid}); err == nil || !strings.Contains(err.Error(), "还有会员") {
		t.Fatalf("被会员引用的会员组应拒绝删除: %v", err)
	}
	if _, err := groups.Multi(ctx, []int64{gid}, "hidden"); err != nil {
		t.Fatalf("会员组批量状态失败: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE "users" SET "group_id"=1 WHERE "username"='bob'`); err != nil {
		t.Fatalf("还原会员组失败: %v", err)
	}
	if _, err := groups.Del(ctx, []int64{gid}); err != nil {
		t.Fatalf("删除会员组失败: %v", err)
	}
	total, glist2, err := groups.List(ctx, query.Params{Limit: 10})
	if err != nil || total != 1 || glist2[0]["members"].(int64) != 1 {
		t.Fatalf("会员组列表异常: total=%d rows=%v err=%v", total, glist2, err)
	}

	// ---- 会员规则 ----
	total, roots, err := rules.Tree(ctx)
	if err != nil || total != 12 || len(roots) == 0 {
		t.Fatalf("会员规则树异常: total=%d roots=%d err=%v", total, len(roots), err)
	}
	pid, err := rules.Add(ctx, cservice.UserRuleSaveInput{PID: 1, Name: "test-parent", Title: "测试父", IsMenu: 1, Weigh: 99, Status: "normal"})
	if err != nil {
		t.Fatalf("新增会员规则失败: %v", err)
	}
	child, err := rules.Add(ctx, cservice.UserRuleSaveInput{PID: pid, Name: "test-child", Title: "测试子", IsMenu: 0, Status: "normal"})
	if err != nil {
		t.Fatalf("新增子规则失败: %v", err)
	}
	if _, err := rules.Add(ctx, cservice.UserRuleSaveInput{PID: 0, Name: "bad-root", Title: "非法", IsMenu: 0}); err == nil {
		t.Fatal("非菜单根节点应被拒绝")
	}
	if err := rules.EditSave(ctx, pid, cservice.UserRuleSaveInput{PID: pid, Name: "test-parent", Title: "测试父", IsMenu: 1}); err == nil || !strings.Contains(err.Error(), "自身") {
		t.Fatalf("父级环应被拒绝: %v", err)
	}
	if _, err := rules.Multi(ctx, []int64{child}, map[string]any{"ismenu": "1", "status": "hidden"}); err != nil {
		t.Fatalf("会员规则 multi 失败: %v", err)
	}
	erow, _ := rules.EditGet(ctx, child)
	if erow["status"] != "hidden" || erow["ismenu"] != 1 {
		t.Fatalf("会员规则 multi 未生效: %+v", erow)
	}
	if n, err := rules.Del(ctx, []int64{pid}); err != nil || n != 2 {
		t.Fatalf("会员规则级联删除异常: n=%d err=%v", n, err)
	}
	if total, _, _ := rules.Tree(ctx); total != 12 {
		t.Fatalf("规则删除后数量异常: %d", total)
	}
}
