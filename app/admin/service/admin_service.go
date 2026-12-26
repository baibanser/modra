package service

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/modra/app/common/password"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// AdminService 管理员 CRUD（受 Scope 可见范围约束）。
type AdminService struct {
	db   *database.DB
	pw   *password.Manager
	menu *MenuService
}

// NewAdminService 构造管理员服务。
func NewAdminService(db *database.DB, pw *password.Manager) *AdminService {
	return &AdminService{db: db, pw: pw}
}

// WithMenu 注入菜单服务，用于管理员/角色组变更后及时失效权限缓存。
func (s *AdminService) WithMenu(menu *MenuService) *AdminService {
	s.menu = menu
	return s
}

func (s *AdminService) invalidateMenu(ctx context.Context) {
	if s.menu != nil {
		s.menu.Invalidate(ctx)
	}
}

var (
	emailRe  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	mobileRe = regexp.MustCompile(`^1[3-9]\d{9}$`)
)

var adminListFields = map[string]query.Field{
	"id":        {Kind: query.KindInt},
	"username":  {Kind: query.KindText},
	"nickname":  {Kind: query.KindText},
	"email":     {Kind: query.KindText},
	"mobile":    {Kind: query.KindText},
	"status":    {Kind: query.KindText},
	"logintime": {Kind: query.KindTime},
}

// AdminListResult 管理员分页列表。
type AdminListResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

// AdminSaveInput 新增/编辑管理员入参。
type AdminSaveInput struct {
	Username     string
	Nickname     string
	Email        string
	Mobile       string
	Password     string
	Status       string
	Loginfailure *int
	Groups       []int64
}

func adminInvalid(msg string) error { return errs.NewError("admin.invalid", msg) }

// List 分页查询可见范围内的管理员，并附带 groups/groups_text（仅范围内角色组）。
func (s *AdminService) List(ctx context.Context, scope *Scope, p query.Params) (*AdminListResult, error) {
	sql, err := query.Build(p, adminListFields, []string{"username", "nickname", "id"}, "id", "desc")
	if err != nil {
		return nil, errs.NewError("invalid_argument", "查询参数错误")
	}
	args := append([]any{}, sql.Args...)
	conds := make([]string, 0, 2)
	if sql.Where != "" {
		conds = append(conds, "("+sql.Where+")")
	}
	if !scope.Super {
		ids := make([]int64, 0, len(scope.AdminIDs))
		for id := range scope.AdminIDs {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		conds = append(conds, `"id" = ANY(`+addArg(&args, ids)+`::bigint[])`)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	cr, err := s.db.Query(ctx, `SELECT count(*)::bigint FROM "admin"`+where, args...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "统计管理员失败")
	}
	if cr.Next() {
		if err := cr.Scan(&total); err != nil {
			cr.Close()
			return nil, errs.Wrap(err, "internal_error", "读取管理员数量失败")
		}
	}
	cr.Close()
	if err := cr.Err(); err != nil {
		return nil, err
	}

	qargs := append([]any{}, args...)
	limitPh := addArg(&qargs, sql.Limit)
	offsetPh := addArg(&qargs, sql.Offset)
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("email",''),
		COALESCE("mobile",''),COALESCE("status",'normal'),"logintime" FROM "admin"`+where+
		` ORDER BY `+sql.OrderBy+limitPhOrder(limitPh, offsetPh), qargs...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询管理员失败")
	}
	out := make([]map[string]any, 0, sql.Limit)
	ids := make([]int64, 0, sql.Limit)
	for rows.Next() {
		var id int64
		var username, nickname, email, mobile, status string
		var loginTime *time.Time
		if err := rows.Scan(&id, &username, &nickname, &email, &mobile, &status, &loginTime); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取管理员失败")
		}
		ids = append(ids, id)
		out = append(out, map[string]any{
			"id": id, "username": username, "nickname": nickname, "email": email, "mobile": mobile,
			"status": status, "logintime": unixOrNil(loginTime), "groups": "", "groups_text": "",
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) > 0 {
		gargs := []any{ids}
		gwhere := `a."admin_id" = ANY($1::bigint[])`
		if !scope.Super {
			gids := scope.GroupIDsList()
			gwhere += ` AND g."id" = ANY(` + addArg(&gargs, gids) + `::bigint[])`
		}
		grows, gerr := s.db.Query(ctx, `SELECT a."admin_id", g."id", COALESCE(g."name",'')
			FROM "auth_group_access" a INNER JOIN "auth_group" g ON g."id"=a."group_id"
			WHERE `+gwhere+` ORDER BY g."id"`, gargs...)
		if gerr != nil {
			return nil, errs.Wrap(gerr, "internal_error", "查询管理员角色组失败")
		}
		groupIDs := make(map[int64][]string, len(ids))
		groupNames := make(map[int64][]string, len(ids))
		for grows.Next() {
			var aid, gid int64
			var gname string
			if err := grows.Scan(&aid, &gid, &gname); err != nil {
				grows.Close()
				return nil, errs.Wrap(err, "internal_error", "读取管理员角色组失败")
			}
			groupIDs[aid] = append(groupIDs[aid], strconv.FormatInt(gid, 10))
			groupNames[aid] = append(groupNames[aid], i18n.T(gname))
		}
		grows.Close()
		if err := grows.Err(); err != nil {
			return nil, err
		}
		for _, row := range out {
			aid := row["id"].(int64)
			row["groups"] = strings.Join(groupIDs[aid], ",")
			row["groups_text"] = strings.Join(groupNames[aid], ",")
		}
	}
	return &AdminListResult{Total: total, Rows: out}, nil
}

// limitPhOrder 生成 ORDER BY 之后的 LIMIT/OFFSET 片段（带前导逗号补 id 兜底排序）。
func limitPhOrder(limitPh, offsetPh string) string {
	return `, "id" DESC LIMIT ` + limitPh + ` OFFSET ` + offsetPh
}

func (s *AdminService) validateAdminInput(ctx context.Context, in *AdminSaveInput, selfID int64, isAdd bool) (groups []int64, err error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Nickname = strings.TrimSpace(in.Nickname)
	in.Email = strings.TrimSpace(in.Email)
	in.Mobile = strings.TrimSpace(in.Mobile)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return nil, adminInvalid("状态非法")
	}
	if n := len([]rune(in.Username)); n < 3 || n > 20 {
		return nil, adminInvalid("用户名长度必须在3-20位")
	}
	if in.Nickname == "" || len([]rune(in.Nickname)) > 50 {
		return nil, adminInvalid("昵称不能为空且不超过50个字符")
	}
	if in.Email == "" || !emailRe.MatchString(in.Email) || len(in.Email) > 100 {
		return nil, adminInvalid("邮箱格式不正确")
	}
	if in.Mobile != "" && !mobileRe.MatchString(in.Mobile) {
		return nil, adminInvalid("手机号格式不正确")
	}
	if isAdd {
		if n := len(in.Password); n < 6 || n > 30 {
			return nil, adminInvalid("密码长度必须在6-30位")
		}
	} else if in.Password != "" {
		if n := len(in.Password); n < 6 || n > 30 {
			return nil, adminInvalid("密码长度必须在6-30位")
		}
	}
	if len(in.Groups) == 0 {
		return nil, adminInvalid("请选择角色组")
	}
	seen := map[int64]bool{}
	for _, gid := range in.Groups {
		if gid <= 0 {
			return nil, adminInvalid("角色组参数非法")
		}
		if !seen[gid] {
			seen[gid] = true
			groups = append(groups, gid)
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i] < groups[j] })

	// 唯一性校验（大小写不敏感）
	var n int64
	if n, err = countOf(ctx, s.db, `SELECT count(*)::bigint FROM "admin" WHERE lower("username")=lower($1) AND "id"<>$2`, in.Username, selfID); err != nil {
		return nil, errs.Wrap(err, "internal_error", "校验用户名失败")
	}
	if n > 0 {
		return nil, adminInvalid("用户名已存在")
	}
	if n, err = countOf(ctx, s.db, `SELECT count(*)::bigint FROM "admin" WHERE lower("email")=lower($1) AND "id"<>$2`, in.Email, selfID); err != nil {
		return nil, errs.Wrap(err, "internal_error", "校验邮箱失败")
	}
	if n > 0 {
		return nil, adminInvalid("邮箱已存在")
	}
	if in.Mobile != "" {
		if n, err = countOf(ctx, s.db, `SELECT count(*)::bigint FROM "admin" WHERE "mobile"=$1 AND "id"<>$2`, in.Mobile, selfID); err != nil {
			return nil, errs.Wrap(err, "internal_error", "校验手机号失败")
		}
		if n > 0 {
			return nil, adminInvalid("手机号已存在")
		}
	}
	return groups, nil
}

// validateAssignableGroups 校验当前管理员可委托的角色组：非超管只能分配
// 状态正常且权限规则完全属于自身权限集合的组，避免通过后代组获得额外权限。
func (s *AdminService) validateAssignableGroups(ctx context.Context, actor *Access, groups []int64) error {
	if actor != nil && actor.Super {
		return nil
	}
	if actor == nil {
		return adminInvalid("你没有权限操作该管理员")
	}
	if len(groups) == 0 {
		return adminInvalid("请选择角色组")
	}
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("rules",''),"status" FROM "auth_group" WHERE "id" = ANY($1::bigint[])`, groups)
	if err != nil {
		return errs.Wrap(err, "internal_error", "查询角色组失败")
	}
	defer rows.Close()
	seen := make(map[int64]bool, len(groups))
	for rows.Next() {
		var gid int64
		var rules, status string
		if err := rows.Scan(&gid, &rules, &status); err != nil {
			return errs.Wrap(err, "internal_error", "读取角色组失败")
		}
		seen[gid] = true
		if status != "normal" {
			return adminInvalid("角色组已禁用")
		}
		if strings.TrimSpace(rules) == "*" {
			return adminInvalid("角色组超出权限范围")
		}
		for _, rid := range parseRuleIDs(rules) {
			if _, ok := actor.RuleIDs[rid]; !ok {
				return adminInvalid("角色组超出权限范围")
			}
		}
	}
	if err := rows.Err(); err != nil {
		return errs.Wrap(err, "internal_error", "读取角色组失败")
	}
	if len(seen) != len(groups) {
		return adminInvalid("角色组不存在")
	}
	return nil
}

// Add 新增管理员并写入角色组关系。
func (s *AdminService) Add(ctx context.Context, scope *Scope, actor *Access, in AdminSaveInput) (int64, error) {
	groups, err := s.validateAdminInput(ctx, &in, 0, true)
	if err != nil {
		return 0, err
	}
	for _, gid := range groups {
		if !scope.CanGroup(gid) {
			return 0, adminInvalid("角色组超出权限范围")
		}
	}
	if err := s.validateAssignableGroups(ctx, actor, groups); err != nil {
		return 0, err
	}
	hash, err := s.pw.Hash(in.Password)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "密码加密失败")
	}
	now := time.Now().UTC()
	var id int64
	err = s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		rows, err := tx.Query(ctx, `INSERT INTO "admin"
			("username","nickname","password","avatar","email","mobile","status","loginfailure","createtime","updatetime")
			VALUES ($1,$2,$3,'/assets/img/avatar.png',$4,$5,$6,0,$7,$7) RETURNING "id"`,
			in.Username, in.Nickname, hash, in.Email, in.Mobile, in.Status, now)
		if err != nil {
			return errs.Wrap(err, "internal_error", "新增管理员失败")
		}
		if !rows.Next() {
			rows.Close()
			return errs.NewError("internal_error", "新增管理员失败")
		}
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return errs.Wrap(err, "internal_error", "读取新管理员 ID 失败")
		}
		rows.Close()
		for _, gid := range groups {
			if _, err := tx.Exec(ctx, `INSERT INTO "auth_group_access" ("admin_id","group_id") VALUES ($1,$2)`, id, gid); err != nil {
				return errs.Wrap(err, "internal_error", "写入管理员角色组失败")
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateMenu(ctx)
	return id, nil
}

// EditGet 返回编辑表单数据（不含密码）。
func (s *AdminService) EditGet(ctx context.Context, scope *Scope, id int64) (map[string]any, error) {
	if !scope.CanAdmin(id) {
		return nil, adminInvalid("你没有权限操作该管理员")
	}
	row, err := s.loadAdminRaw(ctx, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, errs.NewError("not_found", "未找到记录")
	}
	delete(row, "_password")
	return row, nil
}

func (s *AdminService) loadAdminRaw(ctx context.Context, id int64) (map[string]any, error) {
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("email",''),
		COALESCE("mobile",''),COALESCE("status",'normal'),"loginfailure","logintime","createtime","updatetime","password"
		FROM "admin" WHERE "id"=$1 LIMIT 1`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询管理员失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var rid int64
	var username, nickname, email, mobile, status, pass string
	var failure int
	var loginTime, ct, ut *time.Time
	if err := rows.Scan(&rid, &username, &nickname, &email, &mobile, &status, &failure, &loginTime, &ct, &ut, &pass); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取管理员失败")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取管理员失败")
	}
	grows, err := s.db.Query(ctx, `SELECT "group_id" FROM "auth_group_access" WHERE "admin_id"=$1 ORDER BY "group_id"`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询管理员角色组失败")
	}
	groupIDs := make([]int64, 0, 4)
	for grows.Next() {
		var gid int64
		if err := grows.Scan(&gid); err != nil {
			grows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取管理员角色组失败")
		}
		groupIDs = append(groupIDs, gid)
	}
	grows.Close()
	if err := grows.Err(); err != nil {
		return nil, err
	}
	// 保留隐藏字段供 EditSave 比较，但不序列化给前端。
	out := map[string]any{
		"id": rid, "username": username, "nickname": nickname, "email": email, "mobile": mobile,
		"status": status, "loginfailure": failure, "logintime": unixOrNil(loginTime),
		"createtime": unixOrNil(ct), "updatetime": unixOrNil(ut), "group_ids": groupIDs,
		"_password": pass,
	}
	return out, nil
}

// EditSave 保存管理员编辑；返回是否需要重新登录（修改了自己的用户名或密码）。
func (s *AdminService) EditSave(ctx context.Context, scope *Scope, actor *Access, actorID, id int64, in AdminSaveInput) (bool, error) {
	if !scope.CanAdmin(id) {
		return false, adminInvalid("你没有权限操作该管理员")
	}
	in.Status = strings.TrimSpace(in.Status)
	if id == actorID && in.Status == "hidden" {
		return false, adminInvalid("不能禁用自己")
	}
	before, err := s.loadAdminRaw(ctx, id)
	if err != nil {
		return false, err
	}
	if before == nil {
		return false, errs.NewError("not_found", "未找到记录")
	}
	groups, err := s.validateAdminInput(ctx, &in, id, false)
	if err != nil {
		return false, err
	}
	for _, gid := range groups {
		if !scope.CanGroup(gid) {
			return false, adminInvalid("角色组超出权限范围")
		}
	}
	if err := s.validateAssignableGroups(ctx, actor, groups); err != nil {
		return false, err
	}
	hash := ""
	if in.Password != "" {
		hash, err = s.pw.Hash(in.Password)
		if err != nil {
			return false, errs.Wrap(err, "internal_error", "密码加密失败")
		}
	}
	// 未显式传入 loginfailure 时保留原值，避免写入 NULL。
	failure := 0
	if v, ok := before["loginfailure"].(int); ok {
		failure = v
	}
	if in.Loginfailure != nil {
		failure = *in.Loginfailure
	}
	now := time.Now().UTC()
	err = s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if hash != "" {
			if _, err := tx.Exec(ctx, `UPDATE "admin" SET "username"=$1,"nickname"=$2,"email"=$3,"mobile"=$4,"status"=$5,
				"password"=$6,"loginfailure"=$7,"updatetime"=$8 WHERE "id"=$9`,
				in.Username, in.Nickname, in.Email, in.Mobile, in.Status, hash, failure, now, id); err != nil {
				return errs.Wrap(err, "internal_error", "保存管理员失败")
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE "admin" SET "username"=$1,"nickname"=$2,"email"=$3,"mobile"=$4,"status"=$5,
				"loginfailure"=$6,"updatetime"=$7 WHERE "id"=$8`,
				in.Username, in.Nickname, in.Email, in.Mobile, in.Status, failure, now, id); err != nil {
				return errs.Wrap(err, "internal_error", "保存管理员失败")
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM "auth_group_access" WHERE "admin_id"=$1`, id); err != nil {
			return errs.Wrap(err, "internal_error", "更新管理员角色组失败")
		}
		for _, gid := range groups {
			if _, err := tx.Exec(ctx, `INSERT INTO "auth_group_access" ("admin_id","group_id") VALUES ($1,$2)`, id, gid); err != nil {
				return errs.Wrap(err, "internal_error", "写入管理员角色组失败")
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	s.invalidateMenu(ctx)
	changedCredential := in.Username != before["username"] || hash != ""
	return id == actorID && changedCredential, nil
}

// Del 删除可见范围内的管理员（排除自己），同时清 auth_group_access。
func (s *AdminService) Del(ctx context.Context, scope *Scope, actorID int64, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	valid := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == actorID {
			return 0, adminInvalid("不能删除自己")
		}
		if !scope.CanAdmin(id) {
			return 0, adminInvalid("你没有权限操作该管理员")
		}
		valid = append(valid, id)
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i] < valid[j] })
	var affected int64
	err := s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM "auth_group_access" WHERE "admin_id" = ANY($1::bigint[])`, valid); err != nil {
			return errs.Wrap(err, "internal_error", "删除管理员角色组失败")
		}
		r, err := tx.Exec(ctx, `DELETE FROM "admin" WHERE "id" = ANY($1::bigint[])`, valid)
		if err != nil {
			return errs.Wrap(err, "internal_error", "删除管理员失败")
		}
		affected = r.RowsAffected()
		return nil
	})
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, errs.NewError("not_found", "未找到记录")
	}
	s.invalidateMenu(ctx)
	return affected, nil
}

// SelectPageResult 管理员选择器结果。
type SelectPageResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

// SelectPage 远程分页搜索管理员（keyField 仅支持 id/username/nickname）。
func (s *AdminService) SelectPage(ctx context.Context, scope *Scope, keyField, keyValue string, page, limit int) (*SelectPageResult, error) {
	switch keyField {
	case "", "username", "nickname", "id":
	default:
		keyField = "username"
	}
	if page <= 0 {
		page = 1
	}
	limit = query.NormalizeLimit(limit)
	where := make([]string, 0, 3)
	args := make([]any, 0, 4)
	if !scope.Super {
		ids := make([]int64, 0, len(scope.AdminIDs))
		for id := range scope.AdminIDs {
			ids = append(ids, id)
		}
		where = append(where, `"id" = ANY(`+addArg(&args, ids)+`::bigint[])`)
	}
	kw := strings.TrimSpace(keyValue)
	if kw != "" {
		if keyField == "id" {
			if n, err := strconv.ParseInt(kw, 10, 64); err == nil {
				where = append(where, `"id" = `+addArg(&args, n))
			} else {
				where = append(where, "FALSE")
			}
		} else {
			ph := addArg(&args, "%"+likeEscape(kw)+"%")
			where = append(where, `(COALESCE("username",'') ILIKE `+ph+` ESCAPE '\' OR COALESCE("nickname",'') ILIKE `+ph+` ESCAPE '\')`)
		}
	}
	w := ""
	if len(where) > 0 {
		w = " WHERE " + strings.Join(where, " AND ")
	}
	total, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "admin"`+w, args...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "统计管理员失败")
	}
	qargs := append([]any{}, args...)
	lp := addArg(&qargs, limit)
	op := addArg(&qargs, (page-1)*limit)
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("username",''),COALESCE("nickname",''),COALESCE("avatar",'')
		FROM "admin"`+w+` ORDER BY "id" ASC LIMIT `+lp+` OFFSET `+op, qargs...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询管理员失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, limit)
	for rows.Next() {
		var id int64
		var username, nickname, avatar string
		if err := rows.Scan(&id, &username, &nickname, &avatar); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取管理员失败")
		}
		out = append(out, map[string]any{"id": id, "username": username, "nickname": nickname, "avatar": avatar})
	}
	return &SelectPageResult{Total: total, Rows: out}, rows.Err()
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
