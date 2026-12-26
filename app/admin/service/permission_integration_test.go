//go:build integration

package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
)

func countOfTest(ctx context.Context, db *database.DB, table, col string, id int64) (int, error) {
	rows, err := db.QueryRaw(ctx, `SELECT count(*)::int AS n FROM "`+table+`" WHERE "`+col+`"=$1`, id)
	if err != nil || len(rows) != 1 {
		return 0, err
	}
	var n int
	_, err = fmt.Sscan(fmt.Sprint(rows[0]["n"]), &n)
	return n, err
}

func mustContain(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), sub) {
		t.Fatalf("期望错误包含 %q，得到 %v", sub, err)
	}
}

func TestPermissionCRUDAndScope(t *testing.T) {
	ctx := context.Background()
	db, auth := newAuthEnv(t, 10)
	pw := password.Test([]byte("auth-test-secret-0123456789abcdef"))
	scopes := service.NewScopeService(db)
	menu := service.NewMenuService(db, nil, nil)
	adminSvc := service.NewAdminService(db, pw)
	groupSvc := service.NewGroupService(db, menu)
	ruleSvc := service.NewRuleService(db, menu)
	logSvc := service.NewLogService(db, nil)
	superScope, err := scopes.For(ctx, 1, true)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	superAccess := &service.Access{Super: true, Nodes: map[string]struct{}{}}

	// ---------- 管理员 CRUD ----------
	editorID, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "Editor1", Nickname: "编辑", Email: "editor1@example.com", Password: "Editor@123", Status: "normal", Groups: []int64{4},
	})
	if err != nil {
		t.Fatalf("新增管理员失败: %v", err)
	}
	if _, err := auth.Login(ctx, service.LoginInput{Username: "editor1", Password: "Editor@123", IP: "127.0.0.1", Session: newSession(t)}); err != nil {
		t.Fatalf("新管理员无法登录: %v", err)
	}
	// 重名（大小写不敏感）
	_, err = adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "editor1", Nickname: "X", Email: "other@example.com", Password: "Editor@123", Groups: []int64{4},
	})
	mustContain(t, err, "用户名已存在")
	// 不能禁用自己
	_, err = adminSvc.EditSave(ctx, superScope, superAccess, 1, 1, service.AdminSaveInput{
		Username: "admin", Nickname: "Admin", Email: "admin@example.com", Password: "", Status: "hidden", Groups: []int64{1},
	})
	mustContain(t, err, "不能禁用自己")
	// 状态带空白字符同样不能绕过
	_, err = adminSvc.EditSave(ctx, superScope, superAccess, 1, 1, service.AdminSaveInput{
		Username: "admin", Nickname: "Admin", Email: "admin@example.com", Password: "", Status: " hidden ", Groups: []int64{1},
	})
	mustContain(t, err, "不能禁用自己")
	// 编辑改密 + 改组
	relogin, err := adminSvc.EditSave(ctx, superScope, superAccess, 1, editorID, service.AdminSaveInput{
		Username: "editor1", Nickname: "编辑2", Email: "editor1@example.com", Password: "NewPass@123", Status: "normal", Groups: []int64{4},
	})
	if err != nil || relogin {
		t.Fatalf("编辑管理员失败: relogin=%v err=%v", relogin, err)
	}
	if _, err := auth.Login(ctx, service.LoginInput{Username: "editor1", Password: "NewPass@123", IP: "127.0.0.1", Session: newSession(t)}); err != nil {
		t.Fatalf("改密后新密码登录失败: %v", err)
	}
	if _, err := auth.Login(ctx, service.LoginInput{Username: "editor1", Password: "Editor@123", IP: "127.0.0.1", Session: newSession(t)}); err == nil {
		t.Fatal("旧密码仍可登录")
	}
	// 不能删除自己
	_, err = adminSvc.Del(ctx, superScope, 1, []int64{1})
	mustContain(t, err, "不能删除自己")
	// 删除并清理 group_access
	if _, err := adminSvc.Del(ctx, superScope, 1, []int64{editorID}); err != nil {
		t.Fatalf("删除管理员失败: %v", err)
	}
	if n, _ := countOfTest(ctx, db, "auth_group_access", "admin_id", editorID); n != 0 {
		t.Fatalf("删除管理员后 auth_group_access 仍残留 %d 行", n)
	}

	// ---------- 角色组 CRUD + roletree ----------
	gid, err := groupSvc.Add(ctx, superScope, superAccess, service.GroupSaveInput{PID: 2, Name: "Temp group", Rules: "1,13", Status: "normal"})
	if err != nil {
		t.Fatalf("新增角色组失败: %v", err)
	}
	_, err = groupSvc.Add(ctx, superScope, superAccess, service.GroupSaveInput{PID: 2, Name: "Bad", Rules: "1,66", Status: "normal"})
	mustContain(t, err, "超出父级角色组范围")
	rt, err := groupSvc.RoleTree(ctx, superScope, superAccess, gid, 2)
	if err != nil {
		t.Fatalf("roletree: %v", err)
	}
	has1, has13 := false, false
	for _, id := range rt.Checked {
		if id == 1 {
			has1 = true
		}
		if id == 13 {
			has13 = true
		}
	}
	if !has1 || !has13 || len(rt.Tree) == 0 {
		t.Fatalf("roletree checked 应含 1,13 且树非空: checked=%v roots=%d", rt.Checked, len(rt.Tree))
	}
	// 把自己设为父级
	err = groupSvc.EditSave(ctx, superScope, superAccess, gid, service.GroupSaveInput{PID: gid, Name: "Temp group", Rules: "1,13", Status: "normal"})
	mustContain(t, err, "自身")
	// 父子约束：给 gid 建子组后不能删除 gid
	childGID, err := groupSvc.Add(ctx, superScope, superAccess, service.GroupSaveInput{PID: gid, Name: "Child group", Rules: "1", Status: "normal"})
	if err != nil {
		t.Fatalf("新增子组失败: %v", err)
	}
	err = groupSvc.EditSave(ctx, superScope, superAccess, gid, service.GroupSaveInput{PID: childGID, Name: "Temp group", Rules: "1,13", Status: "normal"})
	mustContain(t, err, "子节点")
	mustContain(t, groupSvc.Del(ctx, superScope, nil, gid), "存在子角色组")
	// 自己的组不能删（即使无子组）
	if err := groupSvc.Del(ctx, superScope, []int64{childGID}, childGID); err == nil || !strings.Contains(err.Error(), "自己所属") {
		t.Fatalf("不能删除自己所属组: %v", err)
	}
	if err := groupSvc.Del(ctx, superScope, nil, childGID); err != nil {
		t.Fatalf("删除子组失败: %v", err)
	}
	if err := groupSvc.Del(ctx, superScope, nil, gid); err != nil {
		t.Fatalf("删除临时组失败: %v", err)
	}

	// ---------- 规则 CRUD ----------
	_, err = ruleSvc.Add(ctx, service.RuleSaveInput{Name: "bad/root", Title: "Bad", IsMenu: 0, PID: 0, Status: "normal"})
	mustContain(t, err, "非菜单规则必须选择父级")
	parentID, err := ruleSvc.Add(ctx, service.RuleSaveInput{Name: "test/parent", Title: "测试父节点", IsMenu: 1, PID: 1, Status: "normal"})
	if err != nil {
		t.Fatalf("新增父规则失败: %v", err)
	}
	row, err := ruleSvc.EditGet(ctx, parentID)
	if err != nil || row["py"] != "csfjd" || row["pinyin"] != "ceshifujiedian" {
		t.Fatalf("拼音生成异常: %+v err=%v", row, err)
	}
	childID, err := ruleSvc.Add(ctx, service.RuleSaveInput{Name: "test/parent/child", Title: "测试子节点", IsMenu: 0, PID: parentID, Status: "normal"})
	if err != nil {
		t.Fatalf("新增子规则失败: %v", err)
	}
	_, err = ruleSvc.Add(ctx, service.RuleSaveInput{Name: "TEST/PARENT", Title: "重名", IsMenu: 1, PID: 1, Status: "normal"})
	mustContain(t, err, "规则名称已存在")
	mustContain(t, ruleSvc.EditSave(ctx, parentID, service.RuleSaveInput{Name: "test/parent", Title: "测试父节点", IsMenu: 1, PID: parentID, Status: "normal"}), "自身")
	mustContain(t, ruleSvc.EditSave(ctx, parentID, service.RuleSaveInput{Name: "test/parent", Title: "测试父节点", IsMenu: 1, PID: childID, Status: "normal"}), "子节点")
	if _, err := ruleSvc.Multi(ctx, []int64{childID}, map[string]any{"ismenu": "1", "status": "hidden"}); err != nil {
		t.Fatalf("规则 multi 失败: %v", err)
	}
	crow, _ := ruleSvc.EditGet(ctx, childID)
	if crow["status"] != "hidden" || crow["ismenu"] != 1 {
		t.Fatalf("规则 multi 未生效: %+v", crow)
	}
	total, roots, err := ruleSvc.Tree(ctx, "", -1)
	if err != nil || total < 74 || len(roots) == 0 {
		t.Fatalf("规则树异常: total=%d roots=%d err=%v", total, len(roots), err)
	}
	// 级联删除：删父节点应同时删子节点
	if _, err := ruleSvc.Del(ctx, []int64{parentID}); err != nil {
		t.Fatalf("级联删除规则失败: %v", err)
	}
	if n, _ := countOfTest(ctx, db, "auth_rule", "id", childID); n != 0 {
		t.Fatalf("子规则未被级联删除")
	}

	// ---------- 日志列表/详情/删除 ----------
	logSvc.Write(ctx, model.AdminLog{AdminID: 1, Username: "admin", URL: "/x", Title: "集成测试日志", Content: `{"a":1}`, IP: "127.0.0.1"})
	if err := logSvc.Flush(ctx); err != nil {
		t.Fatalf("刷新操作日志失败: %v", err)
	}
	list, err := logSvc.List(ctx, query.Params{FilterRaw: `{"title":"集成测试"}`, OpRaw: `{"title":"LIKE %...%"}`, Limit: 10})
	if err != nil || list.Total < 1 || len(list.Rows) == 0 {
		t.Fatalf("日志列表异常: %+v err=%v", list, err)
	}
	logID := list.Rows[0]["id"].(int64)
	detail, err := logSvc.Detail(ctx, logID)
	if err != nil || detail["title"] != "集成测试日志" {
		t.Fatalf("日志详情异常: %+v err=%v", detail, err)
	}
	if _, err := logSvc.Delete(ctx, []int64{logID}, false); err != nil {
		t.Fatalf("删除日志失败: %v", err)
	}
	if _, err := logSvc.Delete(ctx, nil, true); err != nil {
		t.Fatalf("清空日志失败: %v", err)
	}
	empty, _ := logSvc.List(ctx, query.Params{Limit: 10})
	if empty.Total != 0 {
		t.Fatalf("清空后日志数 = %d", empty.Total)
	}

	// ---------- 受限角色范围 ----------
	limitedID, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "limited1", Nickname: "受限", Email: "limited1@example.com", Password: "Limited@123", Groups: []int64{2},
	})
	if err != nil {
		t.Fatalf("新增受限管理员失败: %v", err)
	}
	limScope, err := scopes.For(ctx, limitedID, false)
	if err != nil {
		t.Fatalf("受限 scope: %v", err)
	}
	limAccess, err := menu.Access(ctx, limitedID)
	if err != nil {
		t.Fatalf("受限 access: %v", err)
	}
	alist, err := adminSvc.List(ctx, limScope, query.Params{Limit: 50})
	if err != nil || alist.Total != 1 || alist.Rows[0]["id"].(int64) != limitedID {
		t.Fatalf("受限管理员应只看到自己: %+v err=%v", alist, err)
	}
	_, err = adminSvc.EditGet(ctx, limScope, 1)
	mustContain(t, err, "没有权限")
	_, err = adminSvc.Add(ctx, limScope, limAccess, service.AdminSaveInput{Username: "hacker1", Nickname: "H", Email: "h1@example.com", Password: "Hacker@123", Groups: []int64{1}})
	mustContain(t, err, "角色组超出权限范围")
	glist, err := groupSvc.List(ctx, limScope)
	if err != nil || len(glist) != 3 {
		t.Fatalf("受限角色组应只看到 3 个组: %d err=%v", len(glist), err)
	}
	// 同时属于高权限组（1）与可见组（2）的管理员不得进入受限范围，防止越权改密/改组/删除
	mixedID, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "mixed1", Nickname: "混合组", Email: "mixed1@example.com", Password: "Mixed@1234", Status: "normal", Groups: []int64{1, 2},
	})
	if err != nil {
		t.Fatalf("新增混合组管理员失败: %v", err)
	}
	if limScope.CanAdmin(mixedID) {
		t.Fatal("同时属于高权限组的管理员不应在受限范围内")
	}
	alist, err = adminSvc.List(ctx, limScope, query.Params{Limit: 50})
	if err != nil || alist.Total != 1 || alist.Rows[0]["id"].(int64) != limitedID {
		t.Fatalf("受限列表不应包含跨组管理员: %+v err=%v", alist, err)
	}
	_, err = adminSvc.EditGet(ctx, limScope, mixedID)
	mustContain(t, err, "没有权限")
	_, err = adminSvc.EditSave(ctx, limScope, limAccess, limitedID, mixedID, service.AdminSaveInput{
		Username: "mixed1", Nickname: "被篡改", Email: "mixed1@example.com", Password: "Hacked@123", Status: "normal", Groups: []int64{2},
	})
	mustContain(t, err, "没有权限")
	_, err = adminSvc.Del(ctx, limScope, limitedID, []int64{mixedID})
	mustContain(t, err, "没有权限")
	// 仅属于可见子组（3）的管理员仍可正常管理
	childAdminID, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "childgm1", Nickname: "子组管理员", Email: "childgm1@example.com", Password: "Child@1234", Status: "normal", Groups: []int64{3},
	})
	if err != nil {
		t.Fatalf("新增子组管理员失败: %v", err)
	}
	limScope, err = scopes.For(ctx, limitedID, false)
	if err != nil {
		t.Fatalf("重新加载受限 scope: %v", err)
	}
	if !limScope.CanAdmin(childAdminID) {
		t.Fatal("可见子组管理员应在受限范围内")
	}
	if _, err := adminSvc.EditGet(ctx, limScope, childAdminID); err != nil {
		t.Fatalf("受限管理员应可编辑可见子组管理员: %v", err)
	}
	_, err = groupSvc.RoleTree(ctx, limScope, limAccess, 0, 1)
	mustContain(t, err, "超出权限范围")
}

func TestHiddenGroupDisablesAccessAndScope(t *testing.T) {
	ctx := context.Background()
	db, _ := newAuthEnv(t, 10)
	pw := password.Test([]byte("auth-test-secret-0123456789abcdef"))
	scopes := service.NewScopeService(db)
	menu := service.NewMenuService(db, nil, nil)
	adminSvc := service.NewAdminService(db, pw)
	superScope, err := scopes.For(ctx, 1, true)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	superAccess := &service.Access{Super: true, Nodes: map[string]struct{}{}}

	hiddenMember, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "hiddenmember", Nickname: "隐藏组", Email: "hiddenmember@example.com", Password: "Hidden@123", Status: "normal", Groups: []int64{3},
	})
	if err != nil {
		t.Fatalf("新增隐藏组成员失败: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE "auth_group" SET "status"='hidden' WHERE "id"=3`); err != nil {
		t.Fatalf("隐藏角色组失败: %v", err)
	}
	access, err := menu.Access(ctx, hiddenMember)
	if err != nil {
		t.Fatalf("读取隐藏组权限失败: %v", err)
	}
	if access.Super || len(access.Nodes) != 0 {
		t.Fatalf("隐藏角色组不应再授予权限: super=%v nodes=%d", access.Super, len(access.Nodes))
	}
	scope, err := scopes.For(ctx, hiddenMember, false)
	if err != nil {
		t.Fatalf("读取隐藏组成员范围失败: %v", err)
	}
	if scope.CanGroup(3) {
		t.Fatal("隐藏角色组不应在可见组范围内")
	}

	limitedID, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "visiblemgr", Nickname: "可见组管理", Email: "visiblemgr@example.com", Password: "Visible@123", Status: "normal", Groups: []int64{2},
	})
	if err != nil {
		t.Fatalf("新增可见组管理员失败: %v", err)
	}
	limScope, err := scopes.For(ctx, limitedID, false)
	if err != nil {
		t.Fatalf("读取可见组管理员范围失败: %v", err)
	}
	if limScope.CanGroup(3) {
		t.Fatal("隐藏子组不应进入上级组管理员范围")
	}
	if limScope.CanAdmin(hiddenMember) {
		t.Fatal("隐藏组成员不应进入上级组管理员范围")
	}
}

func TestAdminGroupDelegationSubset(t *testing.T) {
	ctx := context.Background()
	db, _ := newAuthEnv(t, 10)
	pw := password.Test([]byte("auth-test-secret-0123456789abcdef"))
	scopes := service.NewScopeService(db)
	menu := service.NewMenuService(db, nil, nil)
	adminSvc := service.NewAdminService(db, pw)
	superScope, err := scopes.For(ctx, 1, true)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	superAccess := &service.Access{Super: true, Nodes: map[string]struct{}{}}

	limitedID, err := adminSvc.Add(ctx, superScope, superAccess, service.AdminSaveInput{
		Username: "delegator", Nickname: "委托者", Email: "delegator@example.com", Password: "Delegator@123", Status: "normal", Groups: []int64{2},
	})
	if err != nil {
		t.Fatalf("新增委托管理员失败: %v", err)
	}
	limScope, err := scopes.For(ctx, limitedID, false)
	if err != nil || !limScope.CanGroup(3) {
		t.Fatalf("可见子组范围异常: %v scope=%v", err, limScope)
	}
	limAccess, err := menu.Access(ctx, limitedID)
	if err != nil {
		t.Fatalf("读取委托者权限失败: %v", err)
	}
	// 构造“父组规则收缩后子组残留额外规则”的漂移数据：规则 35 不在组 2 规则中。
	var driftID int64
	rows, err := db.Query(ctx, `INSERT INTO "auth_group" ("pid","name","rules","status","createtime","updatetime")
		VALUES (2,'Drift group','35','normal',now(),now()) RETURNING "id"`)
	if err != nil {
		t.Fatalf("构造漂移角色组失败: %v", err)
	}
	if rows.Next() {
		if err := rows.Scan(&driftID); err != nil {
			rows.Close()
			t.Fatalf("读取漂移角色组 ID 失败: %v", err)
		}
	}
	rows.Close()
	if driftID == 0 {
		t.Fatal("未创建漂移角色组")
	}
	_, err = adminSvc.Add(ctx, limScope, limAccess, service.AdminSaveInput{
		Username: "driftgm", Nickname: "漂移组员", Email: "driftgm@example.com", Password: "Drift@1234", Status: "normal", Groups: []int64{driftID},
	})
	mustContain(t, err, "超出权限范围")
	// 规则子集合法的子组仍允许委托。
	if _, err := adminSvc.Add(ctx, limScope, limAccess, service.AdminSaveInput{
		Username: "okgm", Nickname: "合法子组", Email: "okgm@example.com", Password: "Okay@1234", Status: "normal", Groups: []int64{3},
	}); err != nil {
		t.Fatalf("合法子组委托失败: %v", err)
	}
}
