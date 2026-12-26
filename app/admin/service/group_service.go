package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// GroupService 角色组 CRUD 与树形授权（受 Scope 与父组规则范围约束）。
type GroupService struct {
	db   *database.DB
	menu *MenuService
}

// NewGroupService 构造角色组服务。
func NewGroupService(db *database.DB, menu *MenuService) *GroupService {
	return &GroupService{db: db, menu: menu}
}

// GroupSaveInput 角色组新增/编辑入参。
type GroupSaveInput struct {
	PID    int64
	Name   string
	Rules  string
	Status string
}

func groupInvalid(msg string) error { return errs.NewError("group.invalid", msg) }

// List 返回可见角色组的深度优先平铺列表（含 level 与成员数），不分页。
func (s *GroupService) List(ctx context.Context, scope *Scope) ([]map[string]any, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","pid",COALESCE("name",''),COALESCE("rules",''),COALESCE("status",'normal')
		FROM "auth_group" ORDER BY "id" ASC`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询角色组失败")
	}
	type grp struct {
		id, pid int64
		name    string
		rules   string
		status  string
	}
	all := make([]grp, 0, 16)
	for rows.Next() {
		var g grp
		if err := rows.Scan(&g.id, &g.pid, &g.name, &g.rules, &g.status); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取角色组失败")
		}
		all = append(all, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 成员数
	members := map[int64]int64{}
	mrows, err := s.db.Query(ctx, `SELECT "group_id", count(*)::bigint FROM "auth_group_access" GROUP BY "group_id"`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "统计角色组成员失败")
	}
	for mrows.Next() {
		var gid, n int64
		if err := mrows.Scan(&gid, &n); err != nil {
			mrows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取角色组成员失败")
		}
		members[gid] = n
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return nil, err
	}

	children := map[int64][]grp{}
	names := map[int64]string{}
	for _, g := range all {
		children[g.pid] = append(children[g.pid], g)
		names[g.id] = g.name
	}
	// 可见根：父节点不在可见范围内（超管 pid=0 为根）。
	roots := make([]grp, 0)
	for _, g := range all {
		if !scope.CanGroup(g.id) {
			continue
		}
		if g.pid == 0 || !scope.CanGroup(g.pid) {
			roots = append(roots, g)
		}
	}
	out := make([]map[string]any, 0, len(all))
	var walk func(nodes []grp, level int)
	walk = func(nodes []grp, level int) {
		for _, g := range nodes {
			if !scope.CanGroup(g.id) {
				continue
			}
			parentName := ""
			if g.pid != 0 {
				parentName = names[g.pid]
			}
			out = append(out, map[string]any{
				"id": g.id, "pid": g.pid, "name": g.name, "rules": g.rules, "status": g.status,
				"members": members[g.id], "level": level, "parent_name": parentName,
			})
			walk(children[g.id], level+1)
		}
	}
	walk(roots, 0)
	return out, nil
}

type groupRow struct {
	ID, PID int64
	Name    string
	Rules   string
	Status  string
}

func (s *GroupService) loadGroup(ctx context.Context, id int64) (*groupRow, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","pid",COALESCE("name",''),COALESCE("rules",''),COALESCE("status",'normal')
		FROM "auth_group" WHERE "id"=$1 LIMIT 1`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询角色组失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var g groupRow
	if err := rows.Scan(&g.ID, &g.PID, &g.Name, &g.Rules, &g.Status); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取角色组失败")
	}
	return &g, rows.Err()
}

// groupTree 返回 id -> pid 映射。
func (s *GroupService) groupTree(ctx context.Context) (map[int64]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","pid" FROM "auth_group"`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询角色组树失败")
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, pid int64
		if err := rows.Scan(&id, &pid); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取角色组树失败")
		}
		out[id] = pid
	}
	return out, rows.Err()
}

// descendants 返回 id 的全部后代组 ID（不含自身）。
func descendants(tree map[int64]int64, id int64) []int64 {
	children := map[int64][]int64{}
	for gid, pid := range tree {
		children[pid] = append(children[pid], gid)
	}
	visited := map[int64]bool{id: true}
	out := make([]int64, 0)
	queue := append([]int64(nil), children[id]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		out = append(out, cur)
		queue = append(queue, children[cur]...)
	}
	return out
}

// validateGroupInput 校验角色组入参；返回规范化后的 rules 串。
func (s *GroupService) validateGroupInput(ctx context.Context, scope *Scope, actor *Access, selfID int64, in *GroupSaveInput) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return "", groupInvalid("状态非法")
	}
	if in.Name == "" || len([]rune(in.Name)) > 100 {
		return "", groupInvalid("角色组名称不能为空且不超过100个字符")
	}
	if in.PID < 0 {
		return "", groupInvalid("父级角色组非法")
	}
	if in.PID == 0 {
		if !scope.Super {
			return "", groupInvalid("请选择父级角色组")
		}
	} else {
		if !scope.CanGroup(in.PID) {
			return "", groupInvalid("父级角色组超出权限范围")
		}
		if selfID > 0 {
			if in.PID == selfID {
				return "", groupInvalid("不能将父级设置为自身")
			}
			tree, err := s.groupTree(ctx)
			if err != nil {
				return "", err
			}
			for _, did := range descendants(tree, selfID) {
				if did == in.PID {
					return "", groupInvalid("不能将父级设置为子节点")
				}
			}
		}
	}

	normal, err := s.menu.NormalRules(ctx)
	if err != nil {
		return "", err
	}
	normalByID := make(map[int64]model.AuthRule, len(normal))
	for _, r := range normal {
		normalByID[r.ID] = r
	}

	// 父组允许的规则集合
	parentAll := true
	parentSet := map[int64]bool{}
	if in.PID > 0 {
		parent, err := s.loadGroup(ctx, in.PID)
		if err != nil {
			return "", err
		}
		if parent == nil {
			return "", groupInvalid("父级角色组不存在")
		}
		if strings.TrimSpace(parent.Rules) != "*" {
			parentAll = false
			for _, id := range parseRuleIDs(parent.Rules) {
				parentSet[id] = true
			}
		}
	}

	ids := parseRuleIDs(in.Rules)
	// 去重并排序
	seen := map[int64]bool{}
	clean := make([]int64, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		rule, ok := normalByID[id]
		if !ok {
			return "", groupInvalid("包含不存在或已隐藏的权限节点")
		}
		if !parentAll && !parentSet[id] {
			return "", groupInvalid("权限节点超出父级角色组范围")
		}
		if actor != nil && !actor.Super && !actor.HasNode(rule.Name) {
			return "", groupInvalid("权限节点超出当前管理员的权限范围")
		}
		clean = append(clean, id)
	}
	sort.Slice(clean, func(i, j int) bool { return clean[i] < clean[j] })
	parts := make([]string, 0, len(clean))
	for _, id := range clean {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ","), nil
}

// Add 新增角色组，返回 ID。
func (s *GroupService) Add(ctx context.Context, scope *Scope, actor *Access, in GroupSaveInput) (int64, error) {
	in.PID = normalizedPID(in)
	rules, err := s.validateGroupInput(ctx, scope, actor, 0, &in)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	rows, err := s.db.Query(ctx, `INSERT INTO "auth_group" ("pid","name","rules","status","createtime","updatetime")
		VALUES ($1,$2,$3,$4,$5,$5) RETURNING "id"`, in.PID, in.Name, rules, in.Status, now)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增角色组失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, errs.NewError("internal_error", "新增角色组失败")
	}
	var id int64
	if err := rows.Scan(&id); err != nil {
		rows.Close()
		return 0, errs.Wrap(err, "internal_error", "读取角色组 ID 失败")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if s.menu != nil {
		s.menu.Invalidate(ctx)
	}
	return id, nil
}

func normalizedPID(in GroupSaveInput) int64 { return in.PID }

// EditGet 返回角色组编辑数据。
func (s *GroupService) EditGet(ctx context.Context, scope *Scope, id int64) (map[string]any, error) {
	if !scope.CanGroup(id) {
		return nil, groupInvalid("你没有权限操作该角色组")
	}
	g, err := s.loadGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, errs.NewError("not_found", "未找到记录")
	}
	return map[string]any{"id": g.ID, "pid": g.PID, "name": g.Name, "rules": g.Rules, "status": g.Status}, nil
}

// EditSave 保存角色组编辑。
func (s *GroupService) EditSave(ctx context.Context, scope *Scope, actor *Access, id int64, in GroupSaveInput) error {
	if !scope.CanGroup(id) {
		return groupInvalid("你没有权限操作该角色组")
	}
	existing, err := s.loadGroup(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return errs.NewError("not_found", "未找到记录")
	}
	rules, err := s.validateGroupInput(ctx, scope, actor, id, &in)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(ctx, `UPDATE "auth_group" SET "pid"=$1,"name"=$2,"rules"=$3,"status"=$4,"updatetime"=$5 WHERE "id"=$6`,
		in.PID, in.Name, rules, in.Status, now, id); err != nil {
		return errs.Wrap(err, "internal_error", "保存角色组失败")
	}
	if s.menu != nil {
		s.menu.Invalidate(ctx)
	}
	return nil
}

// Del 删除角色组：不能删自己所属组、有子组或有成员时拒绝。
func (s *GroupService) Del(ctx context.Context, scope *Scope, actorGroupIDs []int64, id int64) error {
	if !scope.CanGroup(id) {
		return groupInvalid("你没有权限操作该角色组")
	}
	for _, gid := range actorGroupIDs {
		if gid == id {
			return groupInvalid("不能删除自己所属的角色组")
		}
	}
	existing, err := s.loadGroup(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return errs.NewError("not_found", "未找到记录")
	}
	children, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "auth_group" WHERE "pid"=$1`, id)
	if err != nil {
		return errs.Wrap(err, "internal_error", "检查子角色组失败")
	}
	if children > 0 {
		return groupInvalid("存在子角色组，无法删除")
	}
	members, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "auth_group_access" WHERE "group_id"=$1`, id)
	if err != nil {
		return errs.Wrap(err, "internal_error", "检查角色组成员失败")
	}
	if members > 0 {
		return groupInvalid("该角色组下还有管理员，无法删除")
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM "auth_group" WHERE "id"=$1`, id); err != nil {
		return errs.Wrap(err, "internal_error", "删除角色组失败")
	}
	if s.menu != nil {
		s.menu.Invalidate(ctx)
	}
	return nil
}

// RoleTree 计算角色组授权树：可选树 = 父组规则 ∩ normal ∩ 当前管理员可授予范围；checked = 当前组已选 ∩ 可选树。
func (s *GroupService) RoleTree(ctx context.Context, scope *Scope, actor *Access, groupID, pid int64) (*RoleTreeResult, error) {
	if groupID > 0 && !scope.CanGroup(groupID) {
		return nil, groupInvalid("你没有权限操作该角色组")
	}
	if pid < 0 {
		return nil, groupInvalid("父级角色组非法")
	}
	if pid == 0 {
		if !scope.Super {
			return nil, groupInvalid("请选择父级角色组")
		}
	} else {
		if !scope.CanGroup(pid) {
			return nil, groupInvalid("父级角色组超出权限范围")
		}
		if groupID > 0 {
			if pid == groupID {
				return nil, groupInvalid("不能将父级设置为自身")
			}
			tree, err := s.groupTree(ctx)
			if err != nil {
				return nil, err
			}
			for _, did := range descendants(tree, groupID) {
				if did == pid {
					return nil, groupInvalid("不能将父级设置为子节点")
				}
			}
		}
	}

	rules, err := s.menu.NormalRules(ctx)
	if err != nil {
		return nil, err
	}
	parentAll := true
	parentSet := map[int64]bool{}
	if pid > 0 {
		parent, err := s.loadGroup(ctx, pid)
		if err != nil {
			return nil, err
		}
		if parent == nil {
			return nil, groupInvalid("父级角色组不存在")
		}
		if strings.TrimSpace(parent.Rules) != "*" {
			parentAll = false
			for _, id := range parseRuleIDs(parent.Rules) {
				parentSet[id] = true
			}
		}
	}
	allowed := map[int64]bool{}
	for _, r := range rules {
		if !parentAll && !parentSet[r.ID] {
			continue
		}
		if actor != nil && !actor.Super && !actor.HasNode(r.Name) {
			continue
		}
		allowed[r.ID] = true
	}

	checked := make([]int64, 0)
	if groupID > 0 {
		cur, err := s.loadGroup(ctx, groupID)
		if err != nil {
			return nil, err
		}
		if cur != nil {
			if strings.TrimSpace(cur.Rules) == "*" {
				for id := range allowed {
					checked = append(checked, id)
				}
			} else {
				for _, id := range parseRuleIDs(cur.Rules) {
					if allowed[id] {
						checked = append(checked, id)
					}
				}
			}
			sort.Slice(checked, func(i, j int) bool { return checked[i] < checked[j] })
		}
	}

	children := map[int64][]model.AuthRule{}
	for _, r := range rules {
		if allowed[r.ID] {
			children[r.PID] = append(children[r.PID], r)
		}
	}
	var build func(pid int64) []MenuItem
	build = func(pid int64) []MenuItem {
		out := make([]MenuItem, 0)
		for _, r := range children[pid] {
			item := MenuItem{ID: r.ID, PID: r.PID, Name: r.Name, Title: i18n.T(r.Title), Icon: r.Icon, URL: r.URL,
				MenuType: r.MenuType, Extend: r.Extend, Py: r.Py, Pinyin: r.Pinyin, Children: build(r.ID)}
			if item.Children == nil {
				item.Children = []MenuItem{}
			}
			out = append(out, item)
		}
		return out
	}
	return &RoleTreeResult{Tree: build(0), Checked: checked}, nil
}
