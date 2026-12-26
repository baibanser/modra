package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// UserGroupService 会员组管理。
type UserGroupService struct {
	db *database.DB
}

// NewUserGroupService 构造会员组服务。
func NewUserGroupService(db *database.DB) *UserGroupService {
	return &UserGroupService{db: db}
}

// UserGroupSaveInput 会员组新增/编辑入参。
type UserGroupSaveInput struct {
	Name   string `json:"name"`
	Rules  string `json:"rules"`
	Status string `json:"status"`
}

var ugListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"name":       {Kind: query.KindText},
	"status":     {Kind: query.KindText},
	"createtime": {Kind: query.KindTime},
}

// List 会员组分页列表（含成员数）。
func (s *UserGroupService) List(ctx context.Context, p query.Params) (int64, []map[string]any, error) {
	sql, err := query.Build(p, ugListFields, []string{"name"}, "id", "asc")
	if err != nil {
		return 0, nil, errs.NewError("invalid_argument", "查询参数错误")
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	total, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "user_group"`+where, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "统计会员组失败")
	}
	args := append([]any{}, sql.Args...)
	lp := commonAddArg(&args, sql.Limit)
	op := commonAddArg(&args, sql.Offset)
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("name",''),COALESCE("rules",''),COALESCE("status",'normal'),"createtime","updatetime",
		(SELECT count(*)::bigint FROM "users" u WHERE u."group_id"="user_group"."id") AS members
		FROM "user_group"`+where+` ORDER BY `+sql.OrderBy+` LIMIT `+lp+` OFFSET `+op, args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询会员组失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, sql.Limit)
	for rows.Next() {
		var id, members int64
		var name, rules, status string
		var ct, ut *time.Time
		if err := rows.Scan(&id, &name, &rules, &status, &ct, &ut, &members); err != nil {
			return 0, nil, errs.Wrap(err, "internal_error", "读取会员组失败")
		}
		out = append(out, map[string]any{
			"id": id, "name": name, "rules": rules, "status": status,
			"createtime": unixOrNilPub(ct), "updatetime": unixOrNilPub(ut), "members": members,
		})
	}
	return total, out, rows.Err()
}

func (s *UserGroupService) loadUG(ctx context.Context, id int64) (map[string]any, error) {
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("name",''),COALESCE("rules",''),COALESCE("status",'normal') FROM "user_group" WHERE "id"=$1 LIMIT 1`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询会员组失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var rid int64
	var name, rules, status string
	if err := rows.Scan(&rid, &name, &rules, &status); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取会员组失败")
	}
	return map[string]any{"id": rid, "name": name, "rules": rules, "status": status}, nil
}

func (s *UserGroupService) normalizeUG(ctx context.Context, in *UserGroupSaveInput) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return "", userInvalid("状态非法")
	}
	if in.Name == "" || len([]rune(in.Name)) > 50 {
		return "", userInvalid("会员组名称不能为空且不超过50个字符")
	}
	seen := map[int64]bool{}
	ids := make([]int64, 0)
	for _, tok := range strings.Split(in.Rules, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		id, err := strconv.ParseInt(tok, 10, 64)
		if err != nil || id <= 0 {
			return "", userInvalid("规则 ID 非法")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		n, cerr := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "user_rule" WHERE "id" = ANY($1::bigint[])`, ids)
		if cerr != nil {
			return "", cerr
		}
		if n != int64(len(ids)) {
			return "", userInvalid("包含不存在的会员规则节点")
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ","), nil
}

// Add 新增会员组。
func (s *UserGroupService) Add(ctx context.Context, in UserGroupSaveInput) (int64, error) {
	rules, err := s.normalizeUG(ctx, &in)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	rows, err := s.db.Query(ctx, `INSERT INTO "user_group" ("name","rules","status","createtime","updatetime")
		VALUES ($1,$2,$3,$4,$4) RETURNING "id"`, in.Name, rules, in.Status, now)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增会员组失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, errs.NewError("internal_error", "新增会员组失败")
	}
	var id int64
	if err := rows.Scan(&id); err != nil {
		return 0, errs.Wrap(err, "internal_error", "读取会员组 ID 失败")
	}
	return id, rows.Err()
}

// EditSave 保存会员组。
func (s *UserGroupService) EditSave(ctx context.Context, id int64, in UserGroupSaveInput) error {
	cur, err := s.loadUG(ctx, id)
	if err != nil {
		return err
	}
	if cur == nil {
		return errs.NewError("not_found", "未找到记录")
	}
	rules, err := s.normalizeUG(ctx, &in)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE "user_group" SET "name"=$1,"rules"=$2,"status"=$3,"updatetime"=$4 WHERE "id"=$5`,
		in.Name, rules, in.Status, time.Now().UTC(), id); err != nil {
		return errs.Wrap(err, "internal_error", "保存会员组失败")
	}
	return nil
}

// EditGet 返回会员组编辑数据。
func (s *UserGroupService) EditGet(ctx context.Context, id int64) (map[string]any, error) {
	cur, err := s.loadUG(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, errs.NewError("not_found", "未找到记录")
	}
	return cur, nil
}

// Del 删除会员组（有会员引用时拒绝）。
func (s *UserGroupService) Del(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	for _, id := range ids {
		n, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "users" WHERE "group_id"=$1`, id)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return 0, userInvalid("该会员组下还有会员，无法删除")
		}
	}
	r, err := s.db.Exec(ctx, `DELETE FROM "user_group" WHERE "id" = ANY($1::bigint[])`, ids)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "删除会员组失败")
	}
	return r.RowsAffected(), nil
}

// Multi 批量更新会员组状态。
func (s *UserGroupService) Multi(ctx context.Context, ids []int64, status string) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	status = strings.TrimSpace(status)
	if status != "normal" && status != "hidden" {
		return 0, userInvalid("状态非法")
	}
	r, err := s.db.Exec(ctx, `UPDATE "user_group" SET "status"=$1,"updatetime"=$2 WHERE "id" = ANY($3::bigint[])`,
		status, time.Now().UTC(), ids)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "批量更新会员组失败")
	}
	return r.RowsAffected(), nil
}

// ---------- 会员规则 ----------

// UserRuleService 会员规则树管理。
type UserRuleService struct {
	db *database.DB
}

// NewUserRuleService 构造会员规则服务。
func NewUserRuleService(db *database.DB) *UserRuleService {
	return &UserRuleService{db: db}
}

// UserRuleNode 会员规则树节点。
type UserRuleNode struct {
	ID       int64          `json:"id"`
	PID      int64          `json:"pid"`
	Name     string         `json:"name"`
	Title    string         `json:"title"`
	Remark   string         `json:"remark"`
	IsMenu   int            `json:"ismenu"`
	Weigh    int            `json:"weigh"`
	Status   string         `json:"status"`
	Children []UserRuleNode `json:"children"`
}

// UserRuleSaveInput 会员规则新增/编辑入参。
type UserRuleSaveInput struct {
	PID    int64  `json:"pid"`
	Name   string `json:"name"`
	Title  string `json:"title"`
	Remark string `json:"remark"`
	IsMenu int    `json:"ismenu"`
	Weigh  int    `json:"weigh"`
	Status string `json:"status"`
}

func (s *UserRuleService) all(ctx context.Context) ([]UserRuleNode, error) {
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("pid",0),COALESCE("name",''),COALESCE("title",''),COALESCE("remark",''),
		COALESCE("ismenu",0),"weigh",COALESCE("status",'normal') FROM "user_rule" ORDER BY "weigh" DESC, "id" ASC`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询会员规则失败")
	}
	defer rows.Close()
	out := make([]UserRuleNode, 0, 16)
	for rows.Next() {
		var n UserRuleNode
		if err := rows.Scan(&n.ID, &n.PID, &n.Name, &n.Title, &n.Remark, &n.IsMenu, &n.Weigh, &n.Status); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取会员规则失败")
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func buildUserRuleTree(nodes []UserRuleNode, pid int64) []UserRuleNode {
	children := map[int64][]UserRuleNode{}
	for _, n := range nodes {
		children[n.PID] = append(children[n.PID], n)
	}
	visited := make(map[int64]bool, len(nodes))
	var build func(pid int64) []UserRuleNode
	build = func(pid int64) []UserRuleNode {
		out := make([]UserRuleNode, 0)
		for _, n := range children[pid] {
			if visited[n.ID] {
				continue
			}
			visited[n.ID] = true
			n.Children = build(n.ID)
			if n.Children == nil {
				n.Children = []UserRuleNode{}
			}
			out = append(out, n)
		}
		return out
	}
	return build(pid)
}

// Tree 返回嵌套会员规则树。
func (s *UserRuleService) Tree(ctx context.Context) (int64, []UserRuleNode, error) {
	all, err := s.all(ctx)
	if err != nil {
		return 0, nil, err
	}
	for i := range all {
		all[i].Title = i18n.T(all[i].Title)
		all[i].Remark = i18n.T(all[i].Remark)
	}
	return int64(len(all)), buildUserRuleTree(all, 0), nil
}

func userRuleDescendants(all []UserRuleNode, id int64) []int64 {
	children := map[int64][]int64{}
	for _, n := range all {
		children[n.PID] = append(children[n.PID], n.ID)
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

func (s *UserRuleService) normalize(ctx context.Context, in *UserRuleSaveInput, selfID int64) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Title = strings.TrimSpace(in.Title)
	in.Remark = strings.TrimSpace(in.Remark)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return userInvalid("状态非法")
	}
	if in.IsMenu != 0 && in.IsMenu != 1 {
		return userInvalid("是否菜单参数非法")
	}
	if in.Title == "" || len([]rune(in.Title)) > 50 {
		return userInvalid("标题不能为空且不超过50个字符")
	}
	if len(in.Name) > 50 || len(in.Remark) > 100 {
		return userInvalid("字段长度超出限制")
	}
	if in.PID < 0 {
		return userInvalid("父级规则非法")
	}
	if in.IsMenu == 0 && in.PID == 0 {
		return userInvalid("非菜单规则必须选择父级")
	}
	all, err := s.all(ctx)
	if err != nil {
		return err
	}
	if in.PID > 0 {
		found := false
		for _, n := range all {
			if n.ID == in.PID {
				found = true
				break
			}
		}
		if !found {
			return userInvalid("父级规则不存在")
		}
		if selfID > 0 {
			if in.PID == selfID {
				return userInvalid("不能将父级设置为自身")
			}
			for _, did := range userRuleDescendants(all, selfID) {
				if did == in.PID {
					return userInvalid("不能将父级设置为子节点")
				}
			}
		}
	}
	return nil
}

// Add 新增会员规则。
func (s *UserRuleService) Add(ctx context.Context, in UserRuleSaveInput) (int64, error) {
	if err := s.normalize(ctx, &in, 0); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	rows, err := s.db.Query(ctx, `INSERT INTO "user_rule" ("pid","name","title","remark","ismenu","createtime","updatetime","weigh","status")
		VALUES ($1,$2,$3,$4,$5,$6,$6,$7,$8) RETURNING "id"`,
		in.PID, in.Name, in.Title, in.Remark, in.IsMenu, now, in.Weigh, in.Status)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增会员规则失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, errs.NewError("internal_error", "新增会员规则失败")
	}
	var id int64
	if err := rows.Scan(&id); err != nil {
		return 0, errs.Wrap(err, "internal_error", "读取会员规则 ID 失败")
	}
	return id, rows.Err()
}

// EditGet 返回会员规则编辑数据。
func (s *UserRuleService) EditGet(ctx context.Context, id int64) (map[string]any, error) {
	all, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range all {
		if n.ID == id {
			return map[string]any{"id": n.ID, "pid": n.PID, "name": n.Name, "title": n.Title, "remark": n.Remark,
				"ismenu": n.IsMenu, "weigh": n.Weigh, "status": n.Status}, nil
		}
	}
	return nil, errs.NewError("not_found", "未找到记录")
}

// EditSave 保存会员规则。
func (s *UserRuleService) EditSave(ctx context.Context, id int64, in UserRuleSaveInput) error {
	all, err := s.all(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, n := range all {
		if n.ID == id {
			found = true
			break
		}
	}
	if !found {
		return errs.NewError("not_found", "未找到记录")
	}
	if err := s.normalize(ctx, &in, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE "user_rule" SET "pid"=$1,"name"=$2,"title"=$3,"remark"=$4,"ismenu"=$5,"weigh"=$6,
		"status"=$7,"updatetime"=$8 WHERE "id"=$9`,
		in.PID, in.Name, in.Title, in.Remark, in.IsMenu, in.Weigh, in.Status, time.Now().UTC(), id); err != nil {
		return errs.Wrap(err, "internal_error", "保存会员规则失败")
	}
	return nil
}

// Del 删除会员规则并级联删除全部子孙节点。
func (s *UserRuleService) Del(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	all, err := s.all(ctx)
	if err != nil {
		return 0, err
	}
	set := map[int64]bool{}
	for _, id := range ids {
		set[id] = true
		for _, did := range userRuleDescendants(all, id) {
			set[did] = true
		}
	}
	allIDs := make([]int64, 0, len(set))
	for id := range set {
		allIDs = append(allIDs, id)
	}
	r, err := s.db.Exec(ctx, `DELETE FROM "user_rule" WHERE "id" = ANY($1::bigint[])`, allIDs)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "删除会员规则失败")
	}
	return r.RowsAffected(), nil
}

// Multi 批量更新会员规则（ismenu/status）。
func (s *UserRuleService) Multi(ctx context.Context, ids []int64, params map[string]any) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	sets := make([]string, 0, 2)
	args := make([]any, 0, 4)
	if v, ok := params["ismenu"]; ok {
		n, err := strconv.Atoi(strings.TrimSpace(valueToString(v)))
		if err != nil || (n != 0 && n != 1) {
			return 0, userInvalid("是否菜单参数非法")
		}
		sets = append(sets, `"ismenu"=`+commonAddArg(&args, n))
	}
	if v, ok := params["status"]; ok {
		st := strings.TrimSpace(valueToString(v))
		if st != "normal" && st != "hidden" {
			return 0, userInvalid("状态非法")
		}
		sets = append(sets, `"status"=`+commonAddArg(&args, st))
	}
	if len(sets) == 0 {
		return 0, userInvalid("参数错误")
	}
	sets = append(sets, `"updatetime"=`+commonAddArg(&args, time.Now().UTC()))
	idsArg := commonAddArg(&args, ids)
	r, err := s.db.Exec(ctx, `UPDATE "user_rule" SET `+strings.Join(sets, ", ")+` WHERE "id" = ANY(`+idsArg+`::bigint[])`, args...)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "批量更新会员规则失败")
	}
	return r.RowsAffected(), nil
}

func valueToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "1"
		}
		return "0"
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return ""
	}
}

// ---------- 余额/积分日志列表 ----------

var moneyLogFields = map[string]query.Field{
	"user_id":    {Kind: query.KindInt},
	"memo":       {Kind: query.KindText},
	"createtime": {Kind: query.KindTime},
	"id":         {Kind: query.KindInt},
}

var scoreLogFields = map[string]query.Field{
	"user_id":    {Kind: query.KindInt},
	"memo":       {Kind: query.KindText},
	"createtime": {Kind: query.KindTime},
	"id":         {Kind: query.KindInt},
}

// MoneyLogList 余额变动日志分页列表（关联会员用户名/昵称）。
func (s *UserService) MoneyLogList(ctx context.Context, p query.Params) (int64, []map[string]any, error) {
	sql, err := query.Build(p, moneyLogFields, []string{"memo"}, "createtime", "desc")
	if err != nil {
		return 0, nil, errs.NewError("invalid_argument", "查询参数错误")
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	total, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "user_money_log"`+where, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "统计余额日志失败")
	}
	args := append([]any{}, sql.Args...)
	lp := commonAddArg(&args, sql.Limit)
	op := commonAddArg(&args, sql.Offset)
	inner := `(SELECT "id","user_id","money"::text AS money,"before"::text AS before,"after"::text AS after,
		COALESCE("memo",'') AS memo,"createtime"
		FROM "user_money_log"` + where + ` ORDER BY ` + sql.OrderBy + `, "id" DESC LIMIT ` + lp + ` OFFSET ` + op + `) l`
	rows, err := s.db.Query(ctx, `SELECT l."id",l."user_id",COALESCE(u."username",''),COALESCE(u."nickname",''),
		l."money",l."before",l."after",l."memo",l."createtime"
		FROM `+inner+` LEFT JOIN "users" u ON u."id"=l."user_id"
		ORDER BY `+orderByAlias(sql.OrderBy, "l")+`, l."id" DESC`, args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询余额日志失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, sql.Limit)
	for rows.Next() {
		var id, userID int64
		var username, nickname, money, before, after, memo string
		var ct *time.Time
		if err := rows.Scan(&id, &userID, &username, &nickname, &money, &before, &after, &memo, &ct); err != nil {
			return 0, nil, errs.Wrap(err, "internal_error", "读取余额日志失败")
		}
		out = append(out, map[string]any{"id": id, "user_id": userID, "username": username, "nickname": nickname,
			"money": FormatMoney(money), "before": FormatMoney(before), "after": FormatMoney(after), "memo": memo, "createtime": unixOrNilPub(ct)})
	}
	return total, out, rows.Err()
}

// ScoreLogList 积分变动日志分页列表。
func (s *UserService) ScoreLogList(ctx context.Context, p query.Params) (int64, []map[string]any, error) {
	sql, err := query.Build(p, scoreLogFields, []string{"memo"}, "createtime", "desc")
	if err != nil {
		return 0, nil, errs.NewError("invalid_argument", "查询参数错误")
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	total, err := commonCount(ctx, s.db, `SELECT count(*)::bigint FROM "user_score_log"`+where, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "统计积分日志失败")
	}
	args := append([]any{}, sql.Args...)
	lp := commonAddArg(&args, sql.Limit)
	op := commonAddArg(&args, sql.Offset)
	inner := `(SELECT "id","user_id","score","before","after",COALESCE("memo",'') AS memo,"createtime"
		FROM "user_score_log"` + where + ` ORDER BY ` + sql.OrderBy + `, "id" DESC LIMIT ` + lp + ` OFFSET ` + op + `) l`
	rows, err := s.db.Query(ctx, `SELECT l."id",l."user_id",COALESCE(u."username",''),COALESCE(u."nickname",''),
		l."score",l."before",l."after",l."memo",l."createtime"
		FROM `+inner+` LEFT JOIN "users" u ON u."id"=l."user_id"
		ORDER BY `+orderByAlias(sql.OrderBy, "l")+`, l."id" DESC`, args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询积分日志失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, sql.Limit)
	for rows.Next() {
		var id, userID int64
		var score, before, after int
		var username, nickname, memo string
		var ct *time.Time
		if err := rows.Scan(&id, &userID, &username, &nickname, &score, &before, &after, &memo, &ct); err != nil {
			return 0, nil, errs.Wrap(err, "internal_error", "读取积分日志失败")
		}
		out = append(out, map[string]any{"id": id, "user_id": userID, "username": username, "nickname": nickname,
			"score": score, "before": before, "after": after, "memo": memo, "createtime": unixOrNilPub(ct)})
	}
	return total, out, rows.Err()
}

// orderByAlias 给 query.Build 生成的多列 ORDER BY 每项加上表别名前缀。
func orderByAlias(orderBy, alias string) string {
	parts := strings.Split(orderBy, ", ")
	for i, part := range parts {
		parts[i] = alias + "." + strings.TrimSpace(part)
	}
	return strings.Join(parts, ", ")
}
