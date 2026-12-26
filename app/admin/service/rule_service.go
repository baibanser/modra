package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/modra/app/common/pinyin"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// RuleService 菜单/权限规则 CRUD（auth/rule，控制器层另有仅超管守卫）。
type RuleService struct {
	db   *database.DB
	menu *MenuService
}

// NewRuleService 构造规则服务。
func NewRuleService(db *database.DB, menu *MenuService) *RuleService {
	return &RuleService{db: db, menu: menu}
}

// RuleNode 是规则树节点（含列表页需要的全部字段）。
type RuleNode struct {
	ID        int64      `json:"id"`
	Type      string     `json:"type"`
	PID       int64      `json:"pid"`
	Name      string     `json:"name"`
	Title     string     `json:"title"`
	Icon      string     `json:"icon"`
	URL       string     `json:"url"`
	Condition string     `json:"condition"`
	Remark    string     `json:"remark"`
	IsMenu    int        `json:"ismenu"`
	MenuType  *string    `json:"menutype"`
	Extend    string     `json:"extend"`
	Py        string     `json:"py"`
	Pinyin    string     `json:"pinyin"`
	Weigh     int        `json:"weigh"`
	Status    string     `json:"status"`
	Children  []RuleNode `json:"children"`
}

// RuleSaveInput 规则新增/编辑入参。
type RuleSaveInput struct {
	PID       int64
	IsMenu    int
	Name      string
	Title     string
	Icon      string
	URL       string
	Condition string
	MenuType  string
	Extend    string
	Py        string
	Pinyin    string
	Weigh     int
	Status    string
	Remark    string
}

func ruleInvalid(msg string) error { return errs.NewError("rule.invalid", msg) }

var allowedMenuTypes = map[string]bool{"": true, "addtabs": true, "blank": true, "dialog": true, "ajax": true}

func (s *RuleService) allRules(ctx context.Context) ([]RuleNode, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","type","pid",COALESCE("name",''),COALESCE("title",''),COALESCE("icon",''),
		COALESCE("url",''),COALESCE("condition",''),COALESCE("remark",''),"ismenu","menutype",COALESCE("extend",''),
		COALESCE("py",''),COALESCE("pinyin",''),"weigh",COALESCE("status",'normal')
		FROM "auth_rule" ORDER BY "weigh" DESC, "id" ASC`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询规则失败")
	}
	defer rows.Close()
	out := make([]RuleNode, 0, 96)
	for rows.Next() {
		var n RuleNode
		if err := rows.Scan(&n.ID, &n.Type, &n.PID, &n.Name, &n.Title, &n.Icon, &n.URL, &n.Condition, &n.Remark,
			&n.IsMenu, &n.MenuType, &n.Extend, &n.Py, &n.Pinyin, &n.Weigh, &n.Status); err != nil {
			return nil, dberr.Wrap(err, "读取规则失败")
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func buildRuleTree(nodes []RuleNode, rootPID int64) []RuleNode {
	children := make(map[int64][]RuleNode)
	for _, n := range nodes {
		children[n.PID] = append(children[n.PID], n)
	}
	visited := make(map[int64]bool, len(nodes))
	var build func(pid int64) []RuleNode
	build = func(pid int64) []RuleNode {
		out := make([]RuleNode, 0)
		for _, n := range children[pid] {
			if visited[n.ID] {
				continue
			}
			visited[n.ID] = true
			n.Children = build(n.ID)
			if n.Children == nil {
				n.Children = []RuleNode{}
			}
			out = append(out, n)
		}
		return out
	}
	return build(rootPID)
}

func ruleDescendantIDs(nodes []RuleNode, id int64) []int64 {
	children := map[int64][]int64{}
	for _, n := range nodes {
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

// Tree 返回嵌套规则树；status 为空不过滤，isMenu<0 不过滤。
func (s *RuleService) Tree(ctx context.Context, status string, isMenu int) (int64, []RuleNode, error) {
	all, err := s.allRules(ctx)
	if err != nil {
		return 0, nil, err
	}
	selected, total := ancestorClosure(all,
		func(n RuleNode) int64 { return n.ID },
		func(n RuleNode) int64 { return n.PID },
		func(n RuleNode) bool {
			if status != "" && n.Status != status {
				return false
			}
			if isMenu >= 0 && n.IsMenu != isMenu {
				return false
			}
			return true
		})
	visible := make([]RuleNode, 0, len(selected))
	for _, n := range all {
		if !selected[n.ID] {
			continue
		}
		n.Title = i18n.T(n.Title)
		n.Remark = i18n.T(n.Remark)
		visible = append(visible, n)
	}
	roots := buildRuleTree(visible, 0)
	return int64(total), roots, nil
}

func (s *RuleService) loadRule(ctx context.Context, id int64) (*RuleNode, error) {
	all, err := s.allRules(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			n := all[i]
			return &n, nil
		}
	}
	return nil, nil
}

func (s *RuleService) normalizeRuleInput(ctx context.Context, in *RuleSaveInput, selfID int64) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Title = strings.TrimSpace(in.Title)
	in.Icon = strings.TrimSpace(in.Icon)
	in.URL = strings.TrimSpace(in.URL)
	in.Condition = strings.TrimSpace(in.Condition)
	in.MenuType = strings.TrimSpace(in.MenuType)
	in.Extend = strings.TrimSpace(in.Extend)
	in.Py = strings.TrimSpace(in.Py)
	in.Pinyin = strings.TrimSpace(in.Pinyin)
	in.Status = strings.TrimSpace(in.Status)
	in.Remark = strings.TrimSpace(in.Remark)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return ruleInvalid("状态非法")
	}
	if in.IsMenu != 0 && in.IsMenu != 1 {
		return ruleInvalid("是否菜单参数非法")
	}
	if in.Name == "" || len([]rune(in.Name)) > 100 {
		return ruleInvalid("规则名称不能为空且不超过100个字符")
	}
	if in.Title == "" || len([]rune(in.Title)) > 50 {
		return ruleInvalid("标题不能为空且不超过50个字符")
	}
	if !allowedMenuTypes[in.MenuType] {
		return ruleInvalid("菜单类型非法")
	}
	if in.PID < 0 {
		return ruleInvalid("父级规则非法")
	}
	if in.IsMenu == 0 && in.PID == 0 {
		return ruleInvalid("非菜单规则必须选择父级")
	}
	all, err := s.allRules(ctx)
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
			return ruleInvalid("父级规则不存在")
		}
		if selfID > 0 {
			if in.PID == selfID {
				return ruleInvalid("不能将父级设置为自身")
			}
			for _, did := range ruleDescendantIDs(all, selfID) {
				if did == in.PID {
					return ruleInvalid("不能将父级设置为子节点")
				}
			}
		}
	}
	if in.Icon == "" {
		in.Icon = "fa fa-circle-o"
	}
	if in.Py == "" || in.Pinyin == "" {
		py, full := pinyin.Convert(in.Title)
		if in.Py == "" {
			in.Py = py
		}
		if in.Pinyin == "" {
			in.Pinyin = full
		}
	}
	// 名称唯一（大小写不敏感）
	n, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "auth_rule" WHERE lower("name")=lower($1) AND "id"<>$2`, in.Name, selfID)
	if err != nil {
		return dberr.Wrap(err, "校验规则名称失败")
	}
	if n > 0 {
		return ruleInvalid("规则名称已存在")
	}
	return nil
}

// Add 新增规则并清菜单缓存。
func (s *RuleService) Add(ctx context.Context, in RuleSaveInput) (int64, error) {
	if err := s.normalizeRuleInput(ctx, &in, 0); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	var mt any
	if in.MenuType != "" {
		mt = in.MenuType
	}
	rows, err := s.db.Query(ctx, `INSERT INTO "auth_rule"
		("type","pid","name","title","icon","url","condition","remark","ismenu","menutype","extend","py","pinyin","createtime","updatetime","weigh","status")
		VALUES ('file',$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13,$14,$15) RETURNING "id"`,
		in.PID, in.Name, in.Title, in.Icon, in.URL, in.Condition, in.Remark, in.IsMenu, mt, in.Extend, in.Py, in.Pinyin, now, in.Weigh, in.Status)
	if err != nil {
		return 0, dberr.Wrap(err, "新增规则失败")
	}
	defer rows.Close()
	if !rows.Next() {
		iterErr := rows.Err()
		if iterErr != nil {
			return 0, dberr.Wrap(iterErr, "新增规则失败")
		}
		return 0, errs.NewError("internal_error", "新增规则失败")
	}
	var id int64
	if err := rows.Scan(&id); err != nil {
		return 0, dberr.Wrap(err, "读取规则 ID 失败")
	}
	if err := rows.Err(); err != nil {
		return 0, dberr.Wrap(err, "新增规则失败")
	}
	s.menu.Invalidate(ctx)
	return id, nil
}

// EditGet 返回规则编辑数据。
func (s *RuleService) EditGet(ctx context.Context, id int64) (map[string]any, error) {
	n, err := s.loadRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, errs.NewError("not_found", "未找到记录")
	}
	return map[string]any{
		"id": n.ID, "type": n.Type, "pid": n.PID, "name": n.Name, "title": n.Title, "icon": n.Icon, "url": n.URL,
		"condition": n.Condition, "remark": n.Remark, "ismenu": n.IsMenu, "menutype": n.MenuType, "extend": n.Extend,
		"py": n.Py, "pinyin": n.Pinyin, "weigh": n.Weigh, "status": n.Status,
	}, nil
}

// EditSave 保存规则编辑并清菜单缓存。
func (s *RuleService) EditSave(ctx context.Context, id int64, in RuleSaveInput) error {
	existing, err := s.loadRule(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return errs.NewError("not_found", "未找到记录")
	}
	if err := s.normalizeRuleInput(ctx, &in, id); err != nil {
		return err
	}
	now := time.Now().UTC()
	var mt any
	if in.MenuType != "" {
		mt = in.MenuType
	}
	if _, err := s.db.Exec(ctx, `UPDATE "auth_rule" SET "pid"=$1,"name"=$2,"title"=$3,"icon"=$4,"url"=$5,"condition"=$6,
		"remark"=$7,"ismenu"=$8,"menutype"=$9,"extend"=$10,"py"=$11,"pinyin"=$12,"updatetime"=$13,"weigh"=$14,"status"=$15
		WHERE "id"=$16`,
		in.PID, in.Name, in.Title, in.Icon, in.URL, in.Condition, in.Remark, in.IsMenu, mt, in.Extend, in.Py, in.Pinyin, now, in.Weigh, in.Status, id); err != nil {
		return dberr.Wrap(err, "保存规则失败")
	}
	s.menu.Invalidate(ctx)
	return nil
}

// Del 删除规则并级联删除全部子节点；返回删除行数。
func (s *RuleService) Del(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	all, err := s.allRules(ctx)
	if err != nil {
		return 0, err
	}
	set := map[int64]bool{}
	var add func(id int64)
	add = func(id int64) {
		if set[id] {
			return
		}
		set[id] = true
		for _, did := range ruleDescendantIDs(all, id) {
			if !set[did] {
				set[did] = true
			}
		}
	}
	for _, id := range ids {
		add(id)
	}
	allIDs := make([]int64, 0, len(set))
	for id := range set {
		allIDs = append(allIDs, id)
	}
	sort.Slice(allIDs, func(i, j int) bool { return allIDs[i] < allIDs[j] })
	r, err := s.db.Exec(ctx, `DELETE FROM "auth_rule" WHERE "id" = ANY($1::bigint[])`, allIDs)
	if err != nil {
		return 0, dberr.Wrap(err, "删除规则失败")
	}
	s.menu.Invalidate(ctx)
	return r.RowsAffected(), nil
}

// Multi 批量更新规则（仅允许 ismenu 与 status）；params 由控制器从表单串或对象解析而来。
func (s *RuleService) Multi(ctx context.Context, ids []int64, params map[string]any) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	sets := make([]string, 0, 2)
	args := make([]any, 0, 4)
	if v, ok := params["ismenu"]; ok {
		n, err := strconv.Atoi(strings.TrimSpace(toString(v)))
		if err != nil || (n != 0 && n != 1) {
			return 0, ruleInvalid("是否菜单参数非法")
		}
		sets = append(sets, `"ismenu"=`+addArg(&args, n))
	}
	if v, ok := params["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return 0, ruleInvalid("状态非法")
		}
		sets = append(sets, `"status"=`+addArg(&args, st))
	}
	if len(sets) == 0 {
		return 0, ruleInvalid("参数错误")
	}
	sets = append(sets, `"updatetime"=`+addArg(&args, time.Now().UTC()))
	idsArg := addArg(&args, ids)
	r, err := s.db.Exec(ctx, `UPDATE "auth_rule" SET `+strings.Join(sets, ", ")+` WHERE "id" = ANY(`+idsArg+`::bigint[])`, args...)
	if err != nil {
		return 0, dberr.Wrap(err, "批量更新规则失败")
	}
	s.menu.Invalidate(ctx)
	return r.RowsAffected(), nil
}

func toString(v any) string {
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
